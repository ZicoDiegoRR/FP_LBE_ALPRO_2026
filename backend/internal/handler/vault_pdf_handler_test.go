package handler

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"pmo-backend/internal/config"
	"pmo-backend/internal/crypto"
	"pmo-backend/internal/model"
)

type mockVaultPDFStore struct {
	users    map[uint]*model.User
	keyPairs map[uint]*model.UserKeyPair
	files    map[uint]*model.VaultFile
	logs     []model.ActivityLog
}

func newMockVaultPDFStore() *mockVaultPDFStore {
	return &mockVaultPDFStore{
		users:    make(map[uint]*model.User),
		keyPairs: make(map[uint]*model.UserKeyPair),
		files:    make(map[uint]*model.VaultFile),
	}
}

func (m *mockVaultPDFStore) GetFileByID(fileID uint) (*model.VaultFile, error) {
	f, ok := m.files[fileID]
	if !ok {
		return nil, errors.New("record not found")
	}
	copyFile := *f
	if owner, exists := m.users[f.OwnerID]; exists {
		copyFile.Owner = *owner
	}
	return &copyFile, nil
}

func (m *mockVaultPDFStore) GetKeyPairByUserID(userID uint) (*model.UserKeyPair, error) {
	kp, ok := m.keyPairs[userID]
	if !ok {
		return nil, nil
	}
	copyKP := *kp
	return &copyKP, nil
}

func (m *mockVaultPDFStore) SaveKeyPair(keyPair *model.UserKeyPair) error {
	cp := *keyPair
	cp.ID = uint(len(m.keyPairs) + 1)
	m.keyPairs[keyPair.UserID] = &cp
	return nil
}

func (m *mockVaultPDFStore) GetPublicKeyByUserID(userID uint) (string, error) {
	kp, ok := m.keyPairs[userID]
	if !ok {
		return "", errors.New("keypair not found")
	}
	return kp.PublicKeyPEM, nil
}

func (m *mockVaultPDFStore) UpdateSignedPDF(fileID uint, signatureHex string, signedEncryptedPath string) error {
	f, ok := m.files[fileID]
	if !ok {
		return errors.New("file not found")
	}
	now := time.Now()
	f.IsSigned = true
	f.SignatureHex = signatureHex
	f.SignedAt = &now
	f.SignedEncryptedPath = signedEncryptedPath
	return nil
}

func (m *mockVaultPDFStore) GetUserByUsername(username string) (*model.User, error) {
	for _, u := range m.users {
		if u.Username == username {
			cp := *u
			return &cp, nil
		}
	}
	return nil, nil
}

func (m *mockVaultPDFStore) LogActivity(userID uint, action, details string) error {
	m.logs = append(m.logs, model.ActivityLog{
		UserID:  userID,
		Action:  action,
		Details: details,
	})
	return nil
}

func buildTestPDF(text string) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	off1 := buf.Len()
	buf.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	off2 := buf.Len()
	buf.WriteString("2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")
	off3 := buf.Len()
	buf.WriteString("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R >>\nendobj\n")
	stream := fmt.Sprintf("BT (%s) Tj ET\n", text)
	off4 := buf.Len()
	buf.WriteString(fmt.Sprintf("4 0 obj\n<< /Length %d >>\nstream\n%sendstream\nendobj\n", len(stream), stream))
	xrefOff := buf.Len()
	buf.WriteString(fmt.Sprintf(
		"xref\n0 5\n0000000000 65535 f \n%010d 00000 n \n%010d 00000 n \n%010d 00000 n \n%010d 00000 n \ntrailer\n<< /Size 5 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		off1, off2, off3, off4, xrefOff,
	))
	return buf.Bytes()
}

func setupVaultPDFTestRouter(store *mockVaultPDFStore, storageDir string, activeUserID uint, activeUsername string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", activeUserID)
		c.Set("username", activeUsername)
		c.Next()
	})

	cfg := &config.Config{
		StoragePath:     storageDir,
		CryptoMasterKey: "12345678901234567890123456789012",
	}
	cs := crypto.NewCryptoService()
	h := NewVaultPDFHandler(store, cs, cfg)

	r.POST("/api/v1/vault/files/:id/sign", h.SignDocument)
	r.GET("/api/v1/vault/files/:id/verify", h.VerifySignature)
	r.GET("/api/v1/vault/files/:id/download-signed", h.DownloadSignedPDF)
	r.POST("/api/v1/vault/verify-pdf", h.VerifyExternalPDF)
	return r
}

func seedEncryptedVaultFile(t *testing.T, store *mockVaultPDFStore, storageDir string, fileID, ownerID uint, filename string, plainBytes []byte) {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	encBytes, err := crypto.EncryptAES(plainBytes, key)
	if err != nil {
		t.Fatal(err)
	}
	encPath := filepath.Join(storageDir, fmt.Sprintf("seed_%d_%s.enc", fileID, filename))
	if err := os.WriteFile(encPath, encBytes, 0600); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(plainBytes)
	store.files[fileID] = &model.VaultFile{
		ID:              fileID,
		OwnerID:         ownerID,
		Filename:        filename,
		EncryptedPath:   encPath,
		CryptoAlgorithm: "AES",
		EncryptedKeyHex: hex.EncodeToString(key),
		FileHash:        hex.EncodeToString(h[:]),
	}
}

func TestVaultPDFHandler_FullWorkflowAndTampering(t *testing.T) {
	tmpDir := t.TempDir()
	store := newMockVaultPDFStore()
	store.users[1] = &model.User{ID: 1, Username: "alice", Role: "user"}
	store.users[2] = &model.User{ID: 2, Username: "bob", Role: "user"}

	pdfBytes := buildTestPDF("Surat Peminjaman Proyektor Lab Alpro")
	seedEncryptedVaultFile(t, store, tmpDir, 10, 1, "surat_izin.pdf", pdfBytes)
	seedEncryptedVaultFile(t, store, tmpDir, 11, 1, "catatan.txt", []byte("bukan pdf"))

	routerAlice := setupVaultPDFTestRouter(store, tmpDir, 1, "alice")

	// 1. Tolak file non-PDF
	reqNonPDF := httptest.NewRequest(http.MethodPost, "/api/v1/vault/files/11/sign", nil)
	wNonPDF := httptest.NewRecorder()
	routerAlice.ServeHTTP(wNonPDF, reqNonPDF)
	if wNonPDF.Code != http.StatusBadRequest {
		t.Fatalf("File non-PDF harus ditolak dengan 400, didapat %d: %s", wNonPDF.Code, wNonPDF.Body.String())
	}

	// 2. Sign PDF tanpa keypair sebelumnya -> wajib auto-generate RSA-2048 & sematkan signature ke PDF
	reqSign := httptest.NewRequest(http.MethodPost, "/api/v1/vault/files/10/sign", nil)
	wSign := httptest.NewRecorder()
	routerAlice.ServeHTTP(wSign, reqSign)
	if wSign.Code != http.StatusOK {
		t.Fatalf("SignDocument gagal (%d): %s", wSign.Code, wSign.Body.String())
	}
	var signResp map[string]interface{}
	if err := json.Unmarshal(wSign.Body.Bytes(), &signResp); err != nil {
		t.Fatal(err)
	}
	if signResp["embedded"] != true || signResp["key_auto_generated"] != true {
		t.Fatalf("Respons SignDocument tidak sesuai: %+v", signResp)
	}
	if kp, ok := store.keyPairs[1]; !ok || !crypto.IsWrappedKey(kp.EncryptedPrivateKey) {
		t.Fatalf("Private key RSA hasil auto-generate wajib terenkripsi KEK (prefix v1:)")
	}

	// 3. Download signed PDF
	reqDL := httptest.NewRequest(http.MethodGet, "/api/v1/vault/files/10/download-signed", nil)
	wDL := httptest.NewRecorder()
	routerAlice.ServeHTTP(wDL, reqDL)
	if wDL.Code != http.StatusOK {
		t.Fatalf("DownloadSignedPDF gagal (%d): %s", wDL.Code, wDL.Body.String())
	}
	if ct := wDL.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Fatalf("Content-Type harus application/pdf, didapat %s", ct)
	}
	signedPDF := wDL.Body.Bytes()
	if !bytes.HasPrefix(signedPDF, []byte("%PDF-")) {
		t.Fatal("File unduhan bukan PDF valid")
	}

	// User lain (Bob) dilarang mengunduh signed PDF milik Alice
	routerBob := setupVaultPDFTestRouter(store, tmpDir, 2, "bob")
	reqDLBob := httptest.NewRequest(http.MethodGet, "/api/v1/vault/files/10/download-signed", nil)
	wDLBob := httptest.NewRecorder()
	routerBob.ServeHTTP(wDLBob, reqDLBob)
	if wDLBob.Code != http.StatusForbidden {
		t.Fatalf("User lain seharusnya ditolak (403) saat download signed PDF, didapat %d", wDLBob.Code)
	}

	// 4. VerifySignature internal (GET /files/10/verify)
	reqVerify := httptest.NewRequest(http.MethodGet, "/api/v1/vault/files/10/verify", nil)
	wVerify := httptest.NewRecorder()
	routerAlice.ServeHTTP(wVerify, reqVerify)
	if wVerify.Code != http.StatusOK {
		t.Fatalf("VerifySignature gagal (%d): %s", wVerify.Code, wVerify.Body.String())
	}
	var vResp map[string]interface{}
	if err := json.Unmarshal(wVerify.Body.Bytes(), &vResp); err != nil {
		t.Fatal(err)
	}
	if vResp["valid"] != true || vResp["status"] != "VALID" || vResp["embedded_verified"] != true {
		t.Fatalf("VerifySignature seharusnya VALID, didapat: %+v", vResp)
	}

	// 5. VerifyExternalPDF (POST /verify-pdf) untuk PDF asli -> VALID & key_trusted=true
	wExtValid := postMultipartPDF(t, routerBob, "/api/v1/vault/verify-pdf", "signed_surat_izin.pdf", signedPDF)
	if wExtValid.Code != http.StatusOK {
		t.Fatalf("VerifyExternalPDF gagal (%d): %s", wExtValid.Code, wExtValid.Body.String())
	}
	var extValidResp map[string]interface{}
	_ = json.Unmarshal(wExtValid.Body.Bytes(), &extValidResp)
	if extValidResp["valid"] != true || extValidResp["status"] != "VALID" || extValidResp["key_trusted"] != true {
		t.Fatalf("VerifyExternalPDF seharusnya VALID dan key_trusted=true, didapat: %+v", extValidResp)
	}

	// 6. VerifyExternalPDF setelah 1 byte dimodifikasi -> INVALID
	tamperedPDF := append([]byte{}, signedPDF...)
	idx := bytes.Index(tamperedPDF, []byte("Proyektor"))
	tamperedPDF[idx] = 'p'
	wExtTampered := postMultipartPDF(t, routerBob, "/api/v1/vault/verify-pdf", "tampered.pdf", tamperedPDF)
	var extTamperedResp map[string]interface{}
	_ = json.Unmarshal(wExtTampered.Body.Bytes(), &extTamperedResp)
	if extTamperedResp["valid"] != false || extTamperedResp["status"] != "INVALID" {
		t.Fatalf("VerifyExternalPDF seharusnya INVALID untuk PDF termodifikasi, didapat: %+v", extTamperedResp)
	}

	// 7. VerifyExternalPDF impersonation: Bob membuat sertifikat self-signed mengatasnamakan 'alice'
	_, roguePriv, _ := crypto.GenerateRSAKeyPair()
	forgedPDF, _, err := crypto.SignPDF(pdfBytes, roguePriv, "alice", "Forged")
	if err != nil {
		t.Fatal(err)
	}
	wExtForged := postMultipartPDF(t, routerBob, "/api/v1/vault/verify-pdf", "forged.pdf", forgedPDF)
	var extForgedResp map[string]interface{}
	_ = json.Unmarshal(wExtForged.Body.Bytes(), &extForgedResp)
	if extForgedResp["valid"] != false || extForgedResp["status"] != "INVALID" {
		t.Fatalf("VerifyExternalPDF seharusnya menolak sertifikat palsu yang mengatasnamakan alice, didapat: %+v", extForgedResp)
	}
}

func postMultipartPDF(t *testing.T, router *gin.Engine, url, filename string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("document", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, url, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}
