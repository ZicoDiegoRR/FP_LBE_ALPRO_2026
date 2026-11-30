package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"pmo/backend/internal/model"
	"pmo/backend/internal/repository"
	"pmo/backend/internal/security"
)

var (
	ErrVaultForbidden   = errors.New("tidak memiliki izin mengakses dokumen")
	ErrUnsupportedMedia = errors.New("format berkas tidak didukung (hanya JPG, PNG, PDF, MP4, WebM)")
	ErrIntegrityMismatch = errors.New("verifikasi integritas berkas gagal")
)

type VaultService struct {
	repo     *repository.VaultRepository
	envelope *security.EnvelopeManager
	vaultDir string
}

func NewVaultService(repo *repository.VaultRepository, envelope *security.EnvelopeManager, vaultDir string) *VaultService {
	return &VaultService{repo: repo, envelope: envelope, vaultDir: vaultDir}
}

func (s *VaultService) UploadDocument(
	ctx context.Context,
	ownerID int64,
	category, title, description, originalName, cipherMode string,
	plaintext []byte,
	ip, ua string,
) (*model.Document, error) {
	if !isValidCategory(category) || strings.TrimSpace(title) == "" || len(plaintext) == 0 {
		return nil, ErrInvalidInput
	}

	if cipherMode != "DES-CBC-HMAC" && cipherMode != "RC4-HMAC" {
		cipherMode = "AES-256-GCM"
	}

	mimeType, err := detectAllowedVaultMIME(plaintext)
	if err != nil {
		return nil, err
	}

	sum := sha256.Sum256(plaintext)
	hashHex := hex.EncodeToString(sum[:])
	storageKey := "vault_" + uuid.NewString()
	aad := documentAAD(ownerID, storageKey)

	var cipherBlob []byte
	var wrappedDEK, dekNonce, fileNonce []byte
	keyVersion := s.envelope.KeyVersion()

	if cipherMode == "AES-256-GCM" {
		pkg, err := s.envelope.EncryptFile(plaintext, aad)
		if err != nil {
			return nil, err
		}
		cipherBlob = pkg.CipherBlob
		wrappedDEK = pkg.WrappedDEK
		dekNonce = pkg.DEKNonce
		fileNonce = pkg.FileNonce
		keyVersion = pkg.KeyVersion
	} else {
		// Demonstrasi Akademik: DES-CBC-HMAC atau RC4-HMAC
		dek := make([]byte, security.AES256KeySize)
		if _, err := io.ReadFull(rand.Reader, dek); err != nil {
			return nil, err
		}
		defer clear(dek)

		wrappedDEK, dekNonce, err = s.envelope.WrapDEK(dek, aad)
		if err != nil {
			return nil, err
		}

		if cipherMode == "DES-CBC-HMAC" {
			cipherBlob, err = security.EncryptDESCBC(dek, plaintext)
		} else {
			cipherBlob, err = security.EncryptRC4(dek, plaintext)
		}
		if err != nil {
			return nil, err
		}
	}

	destPath := filepath.Join(s.vaultDir, storageKey)
	if err := os.WriteFile(destPath, cipherBlob, 0o640); err != nil {
		return nil, err
	}

	doc := &model.Document{
		OwnerID:       ownerID,
		Category:      category,
		Title:         strings.TrimSpace(title),
		Description:   strings.TrimSpace(description),
		OriginalName:  filepath.Base(originalName),
		StorageKey:    storageKey,
		MimeType:      mimeType,
		SizeBytes:     int64(len(plaintext)),
		SHA256:        hashHex,
		EncryptionAlg: cipherMode,
		CipherMode:    cipherMode,
		FormatVersion: 1,
		KeyVersion:    keyVersion,
		WrappedDEK:    wrappedDEK,
		DEKNonce:      dekNonce,
		FileNonce:     fileNonce,
	}

	docID, err := s.repo.CreateDocumentWithAudit(ctx, doc, ip, ua)
	if err != nil {
		_ = os.Remove(destPath)
		return nil, err
	}
	doc.ID = docID
	return doc, nil
}

func (s *VaultService) ListMyDocuments(ctx context.Context, ownerID int64, category string) ([]model.Document, error) {
	return s.repo.ListDocumentsByOwner(ctx, ownerID, category)
}

func (s *VaultService) DownloadOwnDocument(ctx context.Context, docID, actorID int64, ip, ua string) (*model.Document, []byte, error) {
	doc, err := s.repo.GetDocumentByID(ctx, docID)
	if err != nil {
		return nil, nil, err
	}
	if doc.OwnerID != actorID {
		_ = s.repo.RecordAudit(ctx, docID, actorID, "denied_access", nil, ip, ua)
		return nil, nil, ErrVaultForbidden
	}

	cipherBlob, err := os.ReadFile(filepath.Join(s.vaultDir, filepath.Base(doc.StorageKey)))
	if err != nil {
		return nil, nil, err
	}

	aad := documentAAD(doc.OwnerID, doc.StorageKey)
	dek, err := s.envelope.UnwrapDEK(doc.WrappedDEK, doc.DEKNonce, aad)
	if err != nil {
		return nil, nil, err
	}
	defer clear(dek)

	var plaintext []byte
	switch doc.CipherMode {
	case "DES-CBC-HMAC":
		plaintext, err = security.DecryptDESCBC(dek, cipherBlob)
	case "RC4-HMAC":
		plaintext, err = security.DecryptRC4(dek, cipherBlob)
	default:
		plaintext, err = security.DecryptBlobWithDEK(cipherBlob, dek, aad)
	}
	if err != nil {
		return nil, nil, err
	}

	sum := sha256.Sum256(plaintext)
	if hex.EncodeToString(sum[:]) != doc.SHA256 {
		return nil, nil, ErrIntegrityMismatch
	}

	_ = s.repo.RecordAudit(ctx, docID, actorID, "download", nil, ip, ua)
	return doc, plaintext, nil
}

func (s *VaultService) DeleteOwnDocument(ctx context.Context, docID, actorID int64, ip, ua string) error {
	storageKey, err := s.repo.SoftDeleteDocument(ctx, docID, actorID, ip, ua)
	if err != nil {
		if err.Error() == "forbidden" {
			_ = s.repo.RecordAudit(ctx, docID, actorID, "denied_access", nil, ip, ua)
			return ErrVaultForbidden
		}
		return err
	}
	if storageKey != "" {
		_ = os.Remove(filepath.Join(s.vaultDir, filepath.Base(storageKey)))
	}
	return nil
}

func (s *VaultService) ListDocumentAudit(ctx context.Context, docID, actorID int64) ([]model.DocumentAuditLog, error) {
	doc, err := s.repo.GetDocumentByID(ctx, docID)
	if err != nil {
		return nil, err
	}
	if doc.OwnerID != actorID {
		return nil, ErrVaultForbidden
	}
	return s.repo.ListAuditByDocument(ctx, docID)
}

// --- Keypair & Private Document Sharing (Tahap 2.4) ---

func (s *VaultService) InitUserKeypair(ctx context.Context, userID int64, passphrase string) error {
	if len(passphrase) < 8 {
		return ErrInvalidInput
	}
	pub, encPriv, privNonce, salt, err := security.GenerateEncryptedKeypair(passphrase)
	if err != nil {
		return err
	}
	return s.repo.UpsertUserKeypair(ctx, &model.UserKeypair{
		UserID:              userID,
		PublicKey:           pub,
		EncryptedPrivateKey: encPriv,
		PrivNonce:           privNonce,
		KDFSalt:             salt,
	})
}

func (s *VaultService) HasUserKeypair(ctx context.Context, userID int64) bool {
	_, err := s.repo.GetUserKeypair(ctx, userID)
	return err == nil
}

func (s *VaultService) RequestDocumentShare(ctx context.Context, docID, requesterID int64, note, ip, ua string) (int64, error) {
	doc, err := s.repo.GetDocumentByID(ctx, docID)
	if err != nil {
		return 0, err
	}
	if doc.OwnerID == requesterID {
		return 0, ErrInvalidInput
	}
	if _, err := s.repo.GetUserKeypair(ctx, requesterID); err != nil {
		return 0, errors.New("penerima wajib menginisialisasi kunci brankas terlebih dahulu")
	}
	return s.repo.CreateShareRequest(ctx, docID, doc.OwnerID, requesterID, strings.TrimSpace(note), ip, ua)
}

func (s *VaultService) ListShareRequests(ctx context.Context, userID int64, incoming bool) ([]model.ShareRequest, error) {
	return s.repo.ListShareRequests(ctx, userID, incoming)
}

func (s *VaultService) ApproveShareRequest(ctx context.Context, reqID, ownerID int64, passphrase, ip, ua string) (string, error) {
	sr, err := s.repo.GetShareRequestByID(ctx, reqID)
	if err != nil {
		return "", err
	}
	if sr.OwnerID != ownerID {
		return "", ErrVaultForbidden
	}
	if sr.Status != "pending" {
		return "", errors.New("permintaan berbagi tidak berstatus pending")
	}

	doc, err := s.repo.GetDocumentByID(ctx, sr.DocumentID)
	if err != nil {
		return "", err
	}
	ownerKP, err := s.repo.GetUserKeypair(ctx, ownerID)
	if err != nil {
		return "", err
	}
	recipKP, err := s.repo.GetUserKeypair(ctx, sr.RequesterID)
	if err != nil {
		return "", err
	}

	info := fmt.Sprintf("pmo-share-doc-%d-req-%d", doc.ID, sr.ID)
	wrapKey, err := security.DeriveShareWrapKey(
		ownerKP.EncryptedPrivateKey, ownerKP.PrivNonce, ownerKP.KDFSalt, passphrase, recipKP.PublicKey, info,
	)
	if err != nil {
		return "", err
	}
	defer clear(wrapKey)

	dek, err := s.envelope.UnwrapDEK(doc.WrappedDEK, doc.DEKNonce, documentAAD(doc.OwnerID, doc.StorageKey))
	if err != nil {
		return "", err
	}
	defer clear(dek)

	shareNonce := make([]byte, security.GCMNonceSize)
	if _, err := io.ReadFull(rand.Reader, shareNonce); err != nil {
		return "", err
	}
	wrappedForRecip, err := security.SealAESGCM(wrapKey, shareNonce, dek, []byte(info))
	if err != nil {
		return "", err
	}

	// Buat Paket Kunci Berbagi (Share Package) untuk pengiriman manual di luar aplikasi (Email / WA)
	pkg := map[string]any{
		"version":           1,
		"doc_id":            doc.ID,
		"req_id":            sr.ID,
		"cipher_mode":       doc.CipherMode,
		"wrapped_dek_b64":   base64.StdEncoding.EncodeToString(wrappedForRecip),
		"share_nonce_b64":   base64.StdEncoding.EncodeToString(shareNonce),
		"owner_pub_key_b64": base64.StdEncoding.EncodeToString(ownerKP.PublicKey),
		"info":              info,
	}
	pkgBytes, _ := json.Marshal(pkg)
	sharePackageText := base64.StdEncoding.EncodeToString(pkgBytes)
	codeHash := sha256.Sum256([]byte(sharePackageText))
	accessCodeHash := hex.EncodeToString(codeHash[:])

	if err := s.repo.ApproveShareRequest(ctx, sr.ID, doc.ID, ownerID, wrappedForRecip, shareNonce, sharePackageText, accessCodeHash, ip, ua); err != nil {
		return "", err
	}
	return sharePackageText, nil
}

func (s *VaultService) RejectShareRequest(ctx context.Context, reqID, ownerID int64, ip, ua string) error {
	sr, err := s.repo.GetShareRequestByID(ctx, reqID)
	if err != nil {
		return err
	}
	if sr.OwnerID != ownerID {
		return ErrVaultForbidden
	}
	return s.repo.UpdateShareStatus(ctx, sr.ID, sr.DocumentID, ownerID, "pending", "rejected", "share_reject", ip, ua)
}

func (s *VaultService) RevokeShareRequest(ctx context.Context, reqID, ownerID int64, ip, ua string) error {
	sr, err := s.repo.GetShareRequestByID(ctx, reqID)
	if err != nil {
		return err
	}
	if sr.OwnerID != ownerID {
		return ErrVaultForbidden
	}
	return s.repo.UpdateShareStatus(ctx, sr.ID, sr.DocumentID, ownerID, "approved", "revoked", "share_revoke", ip, ua)
}

func (s *VaultService) DownloadSharedDocument(ctx context.Context, reqID, actorID int64, passphrase, ip, ua string) (*model.Document, []byte, error) {
	sr, err := s.repo.GetShareRequestByID(ctx, reqID)
	if err != nil {
		return nil, nil, err
	}
	if sr.RequesterID != actorID || sr.Status != "approved" || len(sr.WrappedDEKForRecipient) == 0 {
		_ = s.repo.RecordAudit(ctx, sr.DocumentID, actorID, "share_denied", nil, ip, ua)
		return nil, nil, ErrVaultForbidden
	}

	doc, err := s.repo.GetDocumentByID(ctx, sr.DocumentID)
	if err != nil {
		return nil, nil, err
	}
	recipKP, err := s.repo.GetUserKeypair(ctx, actorID)
	if err != nil {
		return nil, nil, err
	}
	ownerKP, err := s.repo.GetUserKeypair(ctx, sr.OwnerID)
	if err != nil {
		return nil, nil, err
	}

	info := fmt.Sprintf("pmo-share-doc-%d-req-%d", doc.ID, sr.ID)
	wrapKey, err := security.DeriveShareWrapKey(
		recipKP.EncryptedPrivateKey, recipKP.PrivNonce, recipKP.KDFSalt, passphrase, ownerKP.PublicKey, info,
	)
	if err != nil {
		return nil, nil, err
	}
	defer clear(wrapKey)

	dek, err := security.OpenAESGCM(wrapKey, sr.ShareNonce, sr.WrappedDEKForRecipient, []byte(info))
	if err != nil {
		return nil, nil, security.ErrDecryptionFailed
	}
	defer clear(dek)

	cipherBlob, err := os.ReadFile(filepath.Join(s.vaultDir, filepath.Base(doc.StorageKey)))
	if err != nil {
		return nil, nil, err
	}

	var plaintext []byte
	aad := documentAAD(doc.OwnerID, doc.StorageKey)
	switch doc.CipherMode {
	case "DES-CBC-HMAC":
		plaintext, err = security.DecryptDESCBC(dek, cipherBlob)
	case "RC4-HMAC":
		plaintext, err = security.DecryptRC4(dek, cipherBlob)
	default:
		plaintext, err = security.DecryptBlobWithDEK(cipherBlob, dek, aad)
	}
	if err != nil {
		return nil, nil, err
	}

	sum := sha256.Sum256(plaintext)
	if hex.EncodeToString(sum[:]) != doc.SHA256 {
		return nil, nil, ErrIntegrityMismatch
	}

	_ = s.repo.RecordAudit(ctx, doc.ID, actorID, "share_download", nil, ip, ua)
	return doc, plaintext, nil
}

func documentAAD(ownerID int64, storageKey string) string {
	return fmt.Sprintf("owner:%d:%s", ownerID, storageKey)
}

func isValidCategory(c string) bool {
	switch c {
	case "personal", "identity", "statement_letter", "administrative", "image", "video":
		return true
	default:
		return false
	}
}

func detectAllowedVaultMIME(data []byte) (string, error) {
	mimeType := http.DetectContentType(data)
	switch mimeType {
	case "image/jpeg", "image/png", "application/pdf", "video/mp4", "video/webm":
		return mimeType, nil
	default:
		if len(data) >= 12 && string(data[4:8]) == "ftyp" {
			return "video/mp4", nil
		}
		return "", ErrUnsupportedMedia
	}
}
