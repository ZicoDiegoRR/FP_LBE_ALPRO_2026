package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"pmo-backend/internal/config"
	"pmo-backend/internal/crypto"
	"pmo-backend/internal/model"
	"pmo-backend/internal/repository"
)

func setupVaultShareTestEnv(t *testing.T) (*gin.Engine, *VaultHandler, *VaultShareHandler, *repository.VaultRepository, *gorm.DB) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("gagal membuka sqlite in-memory: %v", err)
	}

	if err := db.AutoMigrate(
		&model.User{},
		&model.Organization{},
		&model.OrganizationMember{},
		&model.UserKeyPair{},
		&model.VaultFile{},
		&model.FileShareRequest{},
		&model.ActivityLog{},
	); err != nil {
		t.Fatalf("gagal automigrate tabel test: %v", err)
	}

	cfg := &config.Config{
		CryptoKeyAES:    "12345678901234567890123456789012",
		CryptoMasterKey: "master_kek_32_byte_untuk_testing",
		StoragePath:     t.TempDir(),
	}

	vaultRepo := repository.NewVaultRepository(db)
	orgRepo := repository.NewOrgRepository(db)
	cryptoService := crypto.NewCryptoService()
	vaultHandler := NewVaultHandler(vaultRepo, cryptoService, cfg)
	shareHandler := NewVaultShareHandler(vaultRepo, orgRepo, cfg)

	r := gin.New()
	return r, vaultHandler, shareHandler, vaultRepo, db
}

func seedTestUser(t *testing.T, db *gorm.DB, username string) model.User {
	t.Helper()
	u := model.User{
		Username: username,
		Password: "hashed-password",
		Role:     "user",
	}
	if err := db.Create(&u).Error; err != nil {
		t.Fatalf("gagal membuat user test %s: %v", username, err)
	}
	return u
}

func seedTestRoom(t *testing.T, db *gorm.DB, ownerID uint, redeemCode string, approvedMemberIDs ...uint) model.Organization {
	t.Helper()
	org := model.Organization{
		Name:       "Room " + redeemCode,
		RedeemCode: redeemCode,
		OwnerID:    ownerID,
	}
	if err := db.Create(&org).Error; err != nil {
		t.Fatalf("gagal membuat room test: %v", err)
	}
	for _, memberID := range approvedMemberIDs {
		m := model.OrganizationMember{
			UserID:         memberID,
			OrganizationID: org.ID,
			Fullname:       "Member Test",
			Status:         "APPROVED",
		}
		if err := db.Create(&m).Error; err != nil {
			t.Fatalf("gagal menambahkan member test: %v", err)
		}
	}
	return org
}

func withAuthUser(userID uint, h gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Set("role", "user")
		h(c)
	}
}

func TestVaultShare_KeyManagement(t *testing.T) {
	r, vaultHandler, shareHandler, _, db := setupVaultShareTestEnv(t)
	userA := seedTestUser(t, db, "alice")
	userB := seedTestUser(t, db, "bob")

	r.POST("/keys/generate", withAuthUser(userA.ID, vaultHandler.GenerateKeyPair))
	r.GET("/keys/my", withAuthUser(userA.ID, shareHandler.GetMyKeyStatus))
	r.GET("/keys/:userId", withAuthUser(userB.ID, shareHandler.GetUserPublicKey))

	// 1. Sebelum generate, has_key harus false
	req := httptest.NewRequest(http.MethodGet, "/keys/my", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var statusBefore struct {
		HasKey bool `json:"has_key"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &statusBefore)
	if statusBefore.HasKey {
		t.Fatalf("expected has_key=false sebelum generate")
	}

	// 2. Generate kunci RSA
	req = httptest.NewRequest(http.MethodPost, "/keys/generate", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	// 3. Cek GET /keys/my setelah generate
	req = httptest.NewRequest(http.MethodGet, "/keys/my", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var statusAfter struct {
		HasKey    bool   `json:"has_key"`
		PublicKey string `json:"public_key"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &statusAfter)
	if !statusAfter.HasKey || !strings.Contains(statusAfter.PublicKey, "BEGIN PUBLIC KEY") {
		t.Fatalf("expected has_key=true dan public_key PEM valid, dapat: %+v", statusAfter)
	}

	// 4. Bob mengambil Public Key Alice
	req = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/keys/%d", userA.ID), nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var pubResp struct {
		Username  string `json:"username"`
		PublicKey string `json:"public_key"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &pubResp)
	if pubResp.Username != "alice" || pubResp.PublicKey != statusAfter.PublicKey {
		t.Fatalf("public key user tidak cocok: %+v", pubResp)
	}

	// 5. User yang belum punya kunci -> 404
	req = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/keys/%d", userB.ID), nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 untuk user tanpa kunci, got %d", w.Code)
	}
}

func TestVaultShare_UploadAndDownloadOwnData(t *testing.T) {
	r, _, shareHandler, repo, db := setupVaultShareTestEnv(t)
	owner := seedTestUser(t, db, "owner_img")
	other := seedTestUser(t, db, "intruder")

	r.POST("/private-data", withAuthUser(owner.ID, shareHandler.UploadPrivateData))
	r.GET("/files/:id/download", withAuthUser(owner.ID, shareHandler.DownloadOwnVaultFile))
	r.GET("/files/:id/download-intruder", withAuthUser(other.ID, shareHandler.DownloadOwnVaultFile))

	// Upload gambar PNG minimal via multipart
	pngPayload := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDRfake-png-body")
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("data_type", "IMAGE")
	part, err := writer.CreateFormFile("document", "ktp_rahasia.png")
	if err != nil {
		t.Fatalf("gagal membuat form file: %v", err)
	}
	_, _ = part.Write(pngPayload)
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/private-data", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var uploadResp struct {
		AccessCode string          `json:"access_code"`
		File       model.VaultFile `json:"file"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &uploadResp)
	if !strings.HasPrefix(uploadResp.AccessCode, "VLT-") {
		t.Fatalf("expected access_code VLT-..., got %q", uploadResp.AccessCode)
	}
	if uploadResp.File.DataType != "IMAGE" || uploadResp.File.MimeType != "image/png" {
		t.Fatalf("expected IMAGE & image/png, got %s & %s", uploadResp.File.DataType, uploadResp.File.MimeType)
	}

	// Pastikan key di DB terbungkus KEK (v1:)
	storedFile, err := repo.GetFileByID(uploadResp.File.ID)
	if err != nil || !crypto.IsWrappedKey(storedFile.EncryptedKeyHex) {
		t.Fatalf("expected EncryptedKeyHex terbungkus KEK (v1:), got %q", storedFile.EncryptedKeyHex)
	}

	// Owner download berhasil dan byte identik
	req = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/files/%d/download", uploadResp.File.ID), nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), pngPayload) {
		t.Fatalf("download owner gagal atau isi tidak cocok: code=%d", w.Code)
	}

	// User lain ditolak 403
	req = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/files/%d/download-intruder", uploadResp.File.ID), nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 untuk non-owner, got %d", w.Code)
	}
}

func TestVaultShare_EndToEndOutOfBandFlow(t *testing.T) {
	r, vaultHandler, shareHandler, repo, db := setupVaultShareTestEnv(t)
	owner := seedTestUser(t, db, "budi_owner@its.ac.id")
	requester := seedTestUser(t, db, "andi_req@its.ac.id")
	seedTestRoom(t, db, owner.ID, "ROOM1111", requester.ID)

	r.POST("/owner/keys", withAuthUser(owner.ID, vaultHandler.GenerateKeyPair))
	r.POST("/req/keys", withAuthUser(requester.ID, vaultHandler.GenerateKeyPair))
	r.POST("/owner/private-data", withAuthUser(owner.ID, shareHandler.UploadPrivateData))
	r.POST("/req/share/request", withAuthUser(requester.ID, shareHandler.RequestAccess))
	r.GET("/owner/share/incoming", withAuthUser(owner.ID, shareHandler.GetIncomingRequests))
	r.GET("/req/share/outgoing", withAuthUser(requester.ID, shareHandler.GetOutgoingRequests))
	r.POST("/owner/share/requests/:id/approve", withAuthUser(owner.ID, shareHandler.ApproveShareRequest))
	r.POST("/owner/share/requests/:id/revoke", withAuthUser(owner.ID, shareHandler.RevokeShareAccess))
	r.POST("/req/share/decrypt-key", withAuthUser(requester.ID, shareHandler.DecryptSharedKey))
	r.POST("/req/share/access", withAuthUser(requester.ID, shareHandler.AccessSharedData))

	// 1. Kedua user generate RSA key pair
	for _, path := range []string{"/owner/keys", "/req/keys"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, nil))
		if w.Code != http.StatusCreated {
			t.Fatalf("keygen %s gagal: %d %s", path, w.Code, w.Body.String())
		}
	}

	// 2. Budi upload data teks/profil privat
	secretText := "NIK: 3578012345678901 | Alamat: Surabaya"
	uploadBody, _ := json.Marshal(map[string]string{
		"data_type": "TEXT",
		"title":     "Biodata Rahasia",
		"content":   secretText,
	})
	req := httptest.NewRequest(http.MethodPost, "/owner/private-data", bytes.NewReader(uploadBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("upload TEXT gagal: %d %s", w.Code, w.Body.String())
	}
	var upResp struct {
		AccessCode string          `json:"access_code"`
		File       model.VaultFile `json:"file"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &upResp)

	// 3. Tahap 1: Andi request akses memakai access_code
	reqBody, _ := json.Marshal(map[string]string{
		"access_code": upResp.AccessCode,
		"reason":      "Verifikasi berkas magang",
	})
	req = httptest.NewRequest(http.MethodPost, "/req/share/request", bytes.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("request access gagal: %d %s", w.Code, w.Body.String())
	}
	var shareReqResp struct {
		Request model.FileShareRequest `json:"request"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &shareReqResp)

	// Duplikat request harus ditolak 409
	req = httptest.NewRequest(http.MethodPost, "/req/share/request", bytes.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409 untuk duplikat request, got %d", w.Code)
	}

	// 4. Tahap 2-4: Budi menyetujui request
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, fmt.Sprintf("/owner/share/requests/%d/approve", shareReqResp.Request.ID), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("approve gagal: %d %s", w.Code, w.Body.String())
	}
	var approveResp struct {
		EncryptedKeyForReq string `json:"encrypted_key_for_req"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &approveResp)
	if approveResp.EncryptedKeyForReq == "" {
		t.Fatalf("expected encrypted_key_for_req dikembalikan ke Owner")
	}

	// Cek outgoing tidak membocorkan encrypted_key_for_req, incoming menyertakannya
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/req/share/outgoing", nil))
	if strings.Contains(w.Body.String(), approveResp.EncryptedKeyForReq) {
		t.Fatalf("outgoing requester tidak boleh membocorkan encrypted_key_for_req")
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/owner/share/incoming", nil))
	if !strings.Contains(w.Body.String(), approveResp.EncryptedKeyForReq) {
		t.Fatalf("incoming owner harus menyertakan encrypted_key_for_req untuk disalin ke WA/Email")
	}

	// 5. Tahap 6A: Andi mendekripsi kunci dengan Private Key-nya
	decBody, _ := json.Marshal(map[string]string{
		"encrypted_key_hex": approveResp.EncryptedKeyForReq,
	})
	req = httptest.NewRequest(http.MethodPost, "/req/share/decrypt-key", bytes.NewReader(decBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("decrypt-key gagal: %d %s", w.Code, w.Body.String())
	}
	var decResp struct {
		SymmetricKeyHex string `json:"symmetric_key_hex"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &decResp)
	if len(decResp.SymmetricKeyHex) != 64 {
		t.Fatalf("expected 64 char hex symmetric key, got %d", len(decResp.SymmetricKeyHex))
	}

	// 6. Tahap 6B (Negative): Kunci salah harus ditolak 403
	wrongAccessBody, _ := json.Marshal(map[string]interface{}{
		"file_id":           upResp.File.ID,
		"symmetric_key_hex": strings.Repeat("aa", 32),
	})
	req = httptest.NewRequest(http.MethodPost, "/req/share/access", bytes.NewReader(wrongAccessBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 untuk symmetric key salah, got %d", w.Code)
	}

	// 7. Tahap 6B (Positive): Kunci benar mengembalikan isi teks asli
	accessBody, _ := json.Marshal(map[string]interface{}{
		"file_id":           upResp.File.ID,
		"symmetric_key_hex": decResp.SymmetricKeyHex,
	})
	req = httptest.NewRequest(http.MethodPost, "/req/share/access", bytes.NewReader(accessBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("access shared data gagal: %d %s", w.Code, w.Body.String())
	}
	var accessResp struct {
		DataType string `json:"data_type"`
		Content  string `json:"content"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &accessResp)
	if accessResp.DataType != "TEXT" || accessResp.Content != secretText {
		t.Fatalf("konten teks tidak cocok: %+v", accessResp)
	}

	// 8. Revoke: Setelah dicabut, akses ditolak 403 & encrypted_key_for_req dikosongkan
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, fmt.Sprintf("/owner/share/requests/%d/revoke", shareReqResp.Request.ID), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("revoke gagal: %d %s", w.Code, w.Body.String())
	}

	revokedReq, _ := repo.GetShareRequestByID(shareReqResp.Request.ID)
	if revokedReq.Status != "REVOKED" || revokedReq.EncryptedKeyForReq != "" {
		t.Fatalf("expected status REVOKED dan encrypted_key_for_req kosong, got %s / %q", revokedReq.Status, revokedReq.EncryptedKeyForReq)
	}

	req = httptest.NewRequest(http.MethodPost, "/req/share/access", bytes.NewReader(accessBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 setelah akses dicabut, got %d", w.Code)
	}
}

func TestVaultShare_RejectFlow(t *testing.T) {
	r, _, shareHandler, _, db := setupVaultShareTestEnv(t)
	owner := seedTestUser(t, db, "owner_rej@its.ac.id")
	requester := seedTestUser(t, db, "req_rej@its.ac.id")
	seedTestRoom(t, db, owner.ID, "ROOM2222", requester.ID)

	r.POST("/owner/private-data", withAuthUser(owner.ID, shareHandler.UploadPrivateData))
	r.POST("/req/share/request", withAuthUser(requester.ID, shareHandler.RequestAccess))
	r.POST("/owner/share/requests/:id/reject", withAuthUser(owner.ID, shareHandler.RejectShareRequest))
	r.POST("/owner/share/requests/:id/approve", withAuthUser(owner.ID, shareHandler.ApproveShareRequest))

	uploadBody, _ := json.Marshal(map[string]string{"content": "rahasia"})
	req := httptest.NewRequest(http.MethodPost, "/owner/private-data", bytes.NewReader(uploadBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var upResp struct {
		AccessCode string `json:"access_code"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &upResp)

	reqBody, _ := json.Marshal(map[string]string{
		"access_code": upResp.AccessCode,
		"reason":      "butuh file",
	})
	req = httptest.NewRequest(http.MethodPost, "/req/share/request", bytes.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var shareReqResp struct {
		Request model.FileShareRequest `json:"request"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &shareReqResp)

	// Reject request
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, fmt.Sprintf("/owner/share/requests/%d/reject", shareReqResp.Request.ID), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("reject gagal: %d %s", w.Code, w.Body.String())
	}

	// Request yang sudah REJECTED tidak boleh bisa di-approve
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, fmt.Sprintf("/owner/share/requests/%d/approve", shareReqResp.Request.ID), nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 saat mencoba approve request REJECTED, got %d", w.Code)
	}
}

func TestVaultShare_CrossRoomRejected(t *testing.T) {
	r, _, shareHandler, _, db := setupVaultShareTestEnv(t)
	owner := seedTestUser(t, db, "owner_roomA@its.ac.id")
	outsider := seedTestUser(t, db, "outsider@its.ac.id")
	pendingUser := seedTestUser(t, db, "pending@its.ac.id")
	otherRoomUser := seedTestUser(t, db, "roomB_member@its.ac.id")

	roomA := seedTestRoom(t, db, owner.ID, "ROOMAAAA")
	// pendingUser masih PENDING di roomA
	_ = db.Create(&model.OrganizationMember{
		UserID:         pendingUser.ID,
		OrganizationID: roomA.ID,
		Fullname:       "Pending User",
		Status:         "PENDING",
	}).Error
	// otherRoomUser APPROVED di roomB
	seedTestRoom(t, db, otherRoomUser.ID, "ROOMBBBB")

	r.POST("/owner/private-data", withAuthUser(owner.ID, shareHandler.UploadPrivateData))
	r.POST("/outsider/request", withAuthUser(outsider.ID, shareHandler.RequestAccess))
	r.POST("/pending/request", withAuthUser(pendingUser.ID, shareHandler.RequestAccess))
	r.POST("/other/request", withAuthUser(otherRoomUser.ID, shareHandler.RequestAccess))

	uploadBody, _ := json.Marshal(map[string]string{"content": "data khusus room A"})
	req := httptest.NewRequest(http.MethodPost, "/owner/private-data", bytes.NewReader(uploadBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("upload gagal: %d %s", w.Code, w.Body.String())
	}
	var upResp struct {
		AccessCode string `json:"access_code"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &upResp)

	reqBody, _ := json.Marshal(map[string]string{
		"access_code": upResp.AccessCode,
		"reason":      "coba akses lintas room",
	})

	for _, path := range []string{"/outsider/request", "/pending/request", "/other/request"} {
		rReq := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(reqBody))
		rReq.Header.Set("Content-Type", "application/json")
		rw := httptest.NewRecorder()
		r.ServeHTTP(rw, rReq)
		if rw.Code != http.StatusForbidden {
			t.Fatalf("expected 403 untuk %s, got %d: %s", path, rw.Code, rw.Body.String())
		}
	}
}
