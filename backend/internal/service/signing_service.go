package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"pmo/backend/internal/model"
	"pmo/backend/internal/repository"
	"pmo/backend/internal/security"
)

var (
	ErrNotAPDF = errors.New("berkas harus berformat PDF yang valid (dimulai dengan %PDF-)")
)

type SigningService struct {
	signingRepo *repository.SigningRepository
	authRepo    *repository.AuthRepository
}

func NewSigningService(signingRepo *repository.SigningRepository, authRepo *repository.AuthRepository) *SigningService {
	return &SigningService{
		signingRepo: signingRepo,
		authRepo:    authRepo,
	}
}

func (s *SigningService) InitSigningKey(ctx context.Context, userID int64, passphrase string) error {
	pubKeyPEM, encPriv, privNonce, kdfSalt, err := security.GenerateSigningKeypair(passphrase)
	if err != nil {
		return err
	}

	key := &model.SigningKey{
		UserID:              userID,
		Algorithm:           "ECDSA-P256-SHA256",
		PublicKeyPEM:        pubKeyPEM,
		EncryptedPrivateKey: encPriv,
		PrivNonce:           privNonce,
		KDFSalt:             kdfSalt,
	}
	return s.signingRepo.UpsertSigningKey(ctx, key)
}

func (s *SigningService) GetSigningStatus(ctx context.Context, userID int64) (map[string]any, error) {
	key, err := s.signingRepo.GetSigningKey(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return map[string]any{"has_key": false}, nil
		}
		return nil, err
	}

	sigs, _ := s.signingRepo.ListSignaturesBySigner(ctx, userID)
	return map[string]any{
		"has_key":        true,
		"algorithm":      key.Algorithm,
		"public_key_pem": key.PublicKeyPEM,
		"created_at":     key.CreatedAt,
		"history":        sigs,
	}, nil
}

func (s *SigningService) SignPDF(
	ctx context.Context,
	userID int64,
	passphrase string,
	origFilename string,
	pdfBytes []byte,
	signerEmail string,
) ([]byte, *model.PDFSignatureRecord, error) {
	if len(pdfBytes) < 5 || !strings.HasPrefix(string(pdfBytes[:10]), "%PDF-") {
		return nil, nil, ErrNotAPDF
	}

	key, err := s.signingRepo.GetSigningKey(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, nil, errors.New("pasangan kunci tanda tangan belum dibuat. Silakan inisialisasi kunci terlebih dahulu.")
		}
		return nil, nil, err
	}

	signedPDF, sigHex, docHash, err := security.SignPDF(
		pdfBytes,
		key.EncryptedPrivateKey,
		key.PrivNonce,
		key.KDFSalt,
		passphrase,
		signerEmail,
	)
	if err != nil {
		return nil, nil, err
	}

	record := &model.PDFSignatureRecord{
		SignerID:     userID,
		OriginalName: origFilename,
		DocSHA256:    docHash,
		SignatureHex: sigHex,
	}
	id, err := s.signingRepo.RecordSignature(ctx, record)
	if err == nil {
		record.ID = id
	}

	return signedPDF, record, nil
}

func (s *SigningService) VerifyPDF(ctx context.Context, pdfBytes []byte) (*security.SignatureVerificationResult, error) {
	if len(pdfBytes) < 5 || !strings.HasPrefix(string(pdfBytes[:10]), "%PDF-") {
		return nil, ErrNotAPDF
	}

	// 1. Cek keberadaan blok tanda tangan
	contentStr := string(pdfBytes)
	if !strings.Contains(contentStr, security.SigStartMarker) {
		return &security.SignatureVerificationResult{
			HasSignature:  false,
			IsValid:       false,
			StatusMessage: "Dokumen PDF ini tidak memiliki tanda tangan digital PMO.",
		}, nil
	}

	// 2. Ekstrak email signer untuk mencari public key
	var signerEmail string
	lines := strings.Split(contentStr[strings.LastIndex(contentStr, security.SigStartMarker):], "\n")
	for _, l := range lines {
		trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "%"))
		if strings.HasPrefix(trimmed, "Signer:") {
			signerEmail = strings.TrimSpace(strings.TrimPrefix(trimmed, "Signer:"))
			break
		}
	}

	if signerEmail == "" {
		return &security.SignatureVerificationResult{
			HasSignature:  true,
			IsValid:       false,
			StatusMessage: "Identitas penandatangan tidak ditemukan di dalam blok metadata tanda tangan.",
		}, nil
	}

	// 3. Ambil user & public key penandatangan
	signerUser, err := s.authRepo.FindUserByEmail(ctx, signerEmail)
	if err != nil {
		return &security.SignatureVerificationResult{
			HasSignature:  true,
			IsValid:       false,
			SignerEmail:   signerEmail,
			StatusMessage: fmt.Sprintf("Akun penandatangan (%s) tidak terdaftar di sistem PMO.", signerEmail),
		}, nil
	}

	key, err := s.signingRepo.GetSigningKey(ctx, signerUser.ID)
	if err != nil {
		return &security.SignatureVerificationResult{
			HasSignature:  true,
			IsValid:       false,
			SignerEmail:   signerEmail,
			StatusMessage: fmt.Sprintf("Kunci publik penandatangan (%s) tidak ditemukan di sistem PMO.", signerEmail),
		}, nil
	}

	// 4. Verifikasi kriptografis dan cek modifikasi/tampering
	return security.VerifySignedPDF(pdfBytes, key.PublicKeyPEM)
}
