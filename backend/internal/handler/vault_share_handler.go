package handler

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"pmo-backend/internal/config"
	"pmo-backend/internal/crypto"
	"pmo-backend/internal/model"
	"pmo-backend/internal/repository"
)

// VaultShareHandler menangani manajemen kunci pengguna, penyimpanan data privat
// (TEXT/IMAGE/DOCUMENT), dan alur Out-of-Band Sharing (Assignment 2 Tahap 1-6).
type VaultShareHandler struct {
	vaultRepo *repository.VaultRepository
	orgRepo   *repository.OrgRepository
	cfg       *config.Config
}

func NewVaultShareHandler(vaultRepo *repository.VaultRepository, orgRepo *repository.OrgRepository, cfg *config.Config) *VaultShareHandler {
	if err := os.MkdirAll(cfg.StoragePath, 0755); err != nil {
		fmt.Printf("[WARN] Gagal membuat direktori storage vault: %v\n", err)
	}
	return &VaultShareHandler{
		vaultRepo: vaultRepo,
		orgRepo:   orgRepo,
		cfg:       cfg,
	}
}

func (h *VaultShareHandler) getApprovedRoomIDs(userID uint) (map[uint]bool, error) {
	rooms := make(map[uint]bool)
	if h.orgRepo == nil {
		return rooms, nil
	}

	org, err := h.orgRepo.GetOrgByOwnerID(userID)
	if err != nil {
		return nil, err
	}
	if org != nil {
		rooms[org.ID] = true
	}

	member, err := h.orgRepo.GetMembershipByUser(userID)
	if err != nil {
		return nil, err
	}
	if member != nil && member.Status == "APPROVED" {
		rooms[member.OrganizationID] = true
	}

	return rooms, nil
}

func (h *VaultShareHandler) ensureSameApprovedRoom(ownerID, requesterID uint) (bool, error) {
	if h.orgRepo == nil {
		return true, nil
	}

	ownerRooms, err := h.getApprovedRoomIDs(ownerID)
	if err != nil {
		return false, err
	}
	if len(ownerRooms) == 0 {
		return false, nil
	}

	reqRooms, err := h.getApprovedRoomIDs(requesterID)
	if err != nil {
		return false, err
	}

	for orgID := range reqRooms {
		if ownerRooms[orgID] {
			return true, nil
		}
	}
	return false, nil
}

func (h *VaultShareHandler) masterKeyBytes() []byte {
	return []byte(strings.TrimSpace(h.cfg.CryptoMasterKey))
}

func (h *VaultShareHandler) unwrapPrivateKey(stored string) (string, error) {
	plain, err := crypto.UnwrapKey(stored, h.masterKeyBytes())
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func (h *VaultShareHandler) unwrapFileKey(stored string) ([]byte, error) {
	if crypto.IsWrappedKey(stored) {
		return crypto.UnwrapKey(stored, h.masterKeyBytes())
	}
	return hex.DecodeString(stored)
}

func generateVaultAccessCode() (string, error) {
	b := make([]byte, 3)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return fmt.Sprintf("VLT-%s", strings.ToUpper(hex.EncodeToString(b))), nil
}

func inferDataAndMimeType(requestedType, filename string, data []byte) (string, string) {
	dt := strings.ToUpper(strings.TrimSpace(requestedType))
	ext := strings.ToLower(filepath.Ext(filename))
	detectedMime := http.DetectContentType(data)

	switch dt {
	case "TEXT", "PROFILE":
		return "TEXT", "text/plain; charset=utf-8"
	case "IMAGE":
		if strings.HasPrefix(detectedMime, "image/") {
			return "IMAGE", detectedMime
		}
		return "IMAGE", "application/octet-stream"
	case "DOCUMENT":
		if ext == ".pdf" || detectedMime == "application/pdf" {
			return "DOCUMENT", "application/pdf"
		}
		return "DOCUMENT", detectedMime
	}

	if strings.HasPrefix(detectedMime, "image/") || ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".webp" {
		return "IMAGE", detectedMime
	}
	if ext == ".pdf" || detectedMime == "application/pdf" {
		return "DOCUMENT", "application/pdf"
	}
	return "DOCUMENT", detectedMime
}

// --- 1. MANAJEMEN KUNCI PENGGUNA ---

// GetMyKeyStatus mengecek apakah user saat ini sudah memiliki RSA key pair + mengembalikan public key.
func (h *VaultShareHandler) GetMyKeyStatus(c *gin.Context) {
	userID := c.MustGet("user_id").(uint)

	keyPair, err := h.vaultRepo.GetKeyPairByUserID(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal memeriksa status kunci RSA"})
		return
	}
	if keyPair == nil {
		c.JSON(http.StatusOK, gin.H{
			"user_id":    userID,
			"has_key":    false,
			"public_key": "",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"user_id":    userID,
		"has_key":    true,
		"public_key": keyPair.PublicKeyPEM,
	})
}

// GetUserPublicKey mengambil Public Key PEM milik user lain berdasarkan userId.
func (h *VaultShareHandler) GetUserPublicKey(c *gin.Context) {
	targetID, err := strconv.ParseUint(c.Param("userId"), 10, 32)
	if err != nil || targetID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID pengguna tidak valid"})
		return
	}

	keyPair, err := h.vaultRepo.GetPublicKeyInfoByUserID(uint(targetID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal mengambil kunci publik pengguna"})
		return
	}
	if keyPair == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Pengguna belum memiliki pasangan kunci RSA"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"user_id":    keyPair.UserID,
		"username":   keyPair.User.Username,
		"public_key": keyPair.PublicKeyPEM,
	})
}

// --- 2. PENYIMPANAN & UNDUH DATA PRIVAT (TEXT, IMAGE, DOCUMENT) ---

// UploadPrivateData menyimpan data privat (profil/teks, gambar, atau dokumen) terenkripsi AES-256-GCM.
func (h *VaultShareHandler) UploadPrivateData(c *gin.Context) {
	userID := c.MustGet("user_id").(uint)

	var plainBytes []byte
	var filename, dataType, mimeType string

	contentType := c.ContentType()
	if strings.Contains(contentType, "application/json") {
		var input struct {
			DataType string `json:"data_type"`
			Filename string `json:"filename"`
			Title    string `json:"title"`
			Content  string `json:"content" binding:"required"`
		}
		if err := c.ShouldBindJSON(&input); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Konten data privat wajib diisi"})
			return
		}
		plainBytes = []byte(input.Content)
		filename = strings.TrimSpace(input.Filename)
		if filename == "" {
			filename = strings.TrimSpace(input.Title)
		}
		if filename == "" {
			filename = fmt.Sprintf("profil_privat_%d.txt", time.Now().Unix())
		}
		dataType, mimeType = inferDataAndMimeType("TEXT", filename, plainBytes)
	} else {
		requestedType := c.PostForm("data_type")
		fileHeader, err := c.FormFile("document")
		if err == nil && fileHeader != nil {
			f, openErr := fileHeader.Open()
			if openErr != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membaca file"})
				return
			}
			defer f.Close()

			plainBytes, err = io.ReadAll(f)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal memproses byte file"})
				return
			}
			filename = filepath.Base(fileHeader.Filename)
			dataType, mimeType = inferDataAndMimeType(requestedType, filename, plainBytes)
		} else {
			textContent := c.PostForm("content")
			if textContent == "" {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Wajib mengunggah file 'document' atau mengisi 'content' teks"})
				return
			}
			plainBytes = []byte(textContent)
			filename = strings.TrimSpace(c.PostForm("filename"))
			if filename == "" {
				filename = fmt.Sprintf("profil_privat_%d.txt", time.Now().Unix())
			}
			dataType, mimeType = inferDataAndMimeType("TEXT", filename, plainBytes)
		}
	}

	if len(plainBytes) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Data privat tidak boleh kosong"})
		return
	}

	hashArray := sha256.Sum256(plainBytes)
	fileHashHex := hex.EncodeToString(hashArray[:])

	perFileKey := make([]byte, 32)
	if _, err := rand.Read(perFileKey); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membuat kunci simetris acak"})
		return
	}

	wrappedFileKey, err := crypto.WrapKey(perFileKey, h.masterKeyBytes())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membungkus kunci file dengan KEK: " + err.Error()})
		return
	}

	encryptedBytes, err := crypto.EncryptAES(plainBytes, perFileKey)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Enkripsi data privat gagal: " + err.Error()})
		return
	}

	accessCode, err := generateVaultAccessCode()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membuat kode akses"})
		return
	}

	safeFilename := fmt.Sprintf("vault_%d_%s.enc", time.Now().UnixNano(), filepath.Base(filename))
	destinationPath := filepath.Join(h.cfg.StoragePath, safeFilename)
	if err := os.WriteFile(destinationPath, encryptedBytes, 0600); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal menyimpan data terenkripsi ke disk"})
		return
	}

	vaultFile := model.VaultFile{
		OwnerID:         userID,
		Filename:        filename,
		DataType:        dataType,
		MimeType:        mimeType,
		EncryptedPath:   destinationPath,
		CryptoAlgorithm: "AES",
		EncryptedKeyHex: wrappedFileKey,
		FileHash:        fileHashHex,
		AccessCode:      accessCode,
	}

	if err := h.vaultRepo.SaveFile(&vaultFile); err != nil {
		os.Remove(destinationPath)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal mencatat metadata data privat"})
		return
	}

	_ = h.vaultRepo.LogActivity(userID, "UPLOAD", fmt.Sprintf("Menyimpan data privat %s (%s) dengan kode %s", filename, dataType, accessCode))

	c.JSON(http.StatusCreated, gin.H{
		"message":     "Data privat berhasil diamankan di Brankas!",
		"file":        vaultFile,
		"access_code": accessCode,
		"file_hash":   fileHashHex,
	})
}

// DownloadOwnVaultFile mengunduh atau menampilkan pratinjau file vault milik sendiri (terdekripsi).
func (h *VaultShareHandler) DownloadOwnVaultFile(c *gin.Context) {
	userID := c.MustGet("user_id").(uint)
	fileID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || fileID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID berkas tidak valid"})
		return
	}

	file, err := h.vaultRepo.GetFileByID(uint(fileID))
	if err != nil || file == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Berkas tidak ditemukan"})
		return
	}
	if file.OwnerID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "Akses ditolak: Anda bukan pemilik berkas ini"})
		return
	}

	encryptedBytes, err := os.ReadFile(file.EncryptedPath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membaca file terenkripsi dari disk"})
		return
	}

	keyBytes, err := h.unwrapFileKey(file.EncryptedKeyHex)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membuka kunci dekripsi berkas"})
		return
	}

	plainBytes, err := crypto.DecryptAES(encryptedBytes, keyBytes)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Dekripsi gagal: integritas berkas rusak"})
		return
	}

	mimeType := file.MimeType
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}

	c.Header("Content-Disposition", fmt.Sprintf("inline; filename=%q", filepath.Base(file.Filename)))
	c.Data(http.StatusOK, mimeType, plainBytes)
}

// --- 3. ALUR OUT-OF-BAND SHARING (TAHAP 1 - 6) ---

// RequestAccess (Tahap 1): Pemohon meminta akses berkas berdasarkan file_id ATAU access_code.
func (h *VaultShareHandler) RequestAccess(c *gin.Context) {
	requesterID := c.MustGet("user_id").(uint)

	var input struct {
		FileID     uint   `json:"file_id"`
		AccessCode string `json:"access_code"`
		Reason     string `json:"reason" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Alasan permohonan dan file_id atau access_code wajib diisi"})
		return
	}

	var file *model.VaultFile
	var err error
	code := strings.TrimSpace(strings.ToUpper(input.AccessCode))
	if input.FileID > 0 {
		file, err = h.vaultRepo.GetFileByID(input.FileID)
	} else if code != "" {
		file, err = h.vaultRepo.GetFileByAccessCode(code)
	} else {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Harus menyertakan file_id atau access_code"})
		return
	}

	if err != nil || file == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Data privat tidak ditemukan"})
		return
	}
	if file.OwnerID == requesterID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Anda adalah pemilik data privat ini"})
		return
	}

	sameRoom, err := h.ensureSameApprovedRoom(file.OwnerID, requesterID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal memverifikasi keanggotaan room"})
		return
	}
	if !sameRoom {
		c.JSON(http.StatusForbidden, gin.H{"error": "Akses ditolak: berbagi berkas hanya diizinkan untuk sesama anggota APPROVED dalam 1 room/organisasi"})
		return
	}

	exists, err := h.vaultRepo.HasActiveShareRequest(file.ID, requesterID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal memeriksa status permohonan"})
		return
	}
	if exists {
		c.JSON(http.StatusConflict, gin.H{"error": "Anda sudah memiliki permohonan aktif atau akses yang disetujui untuk berkas ini"})
		return
	}

	req := model.FileShareRequest{
		FileID:      file.ID,
		RequesterID: requesterID,
		OwnerID:     file.OwnerID,
		Reason:      input.Reason,
		Status:      "PENDING",
	}

	if err := h.vaultRepo.CreateShareRequest(&req); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal mengajukan permohonan akses"})
		return
	}

	_ = h.vaultRepo.LogActivity(requesterID, "SHARE_REQUEST", fmt.Sprintf("Mengajukan akses ke berkas ID %d", file.ID))

	c.JSON(http.StatusCreated, gin.H{
		"message": "Permohonan akses berhasil dikirim ke pemilik!",
		"request": req,
	})
}

type shareRequestResponse struct {
	ID                 uint            `json:"id"`
	FileID             uint            `json:"file_id"`
	File               model.VaultFile `json:"file"`
	RequesterID        uint            `json:"requester_id"`
	Requester          model.User      `json:"requester"`
	OwnerID            uint            `json:"owner_id"`
	Owner              model.User      `json:"owner"`
	Status             string          `json:"status"`
	Reason             string          `json:"reason"`
	EncryptedKeyForReq string          `json:"encrypted_key_for_req,omitempty"`
	RevokedAt          *time.Time      `json:"revoked_at,omitempty"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

func toShareRequestResponse(req model.FileShareRequest, includeEncryptedKey bool) shareRequestResponse {
	resp := shareRequestResponse{
		ID:          req.ID,
		FileID:      req.FileID,
		File:        req.File,
		RequesterID: req.RequesterID,
		Requester:   req.Requester,
		OwnerID:     req.OwnerID,
		Owner:       req.Owner,
		Status:      req.Status,
		Reason:      req.Reason,
		RevokedAt:   req.RevokedAt,
		CreatedAt:   req.CreatedAt,
		UpdatedAt:   req.UpdatedAt,
	}
	if includeEncryptedKey && req.Status == "APPROVED" {
		resp.EncryptedKeyForReq = req.EncryptedKeyForReq
	}
	return resp
}

// GetIncomingRequests mengembalikan daftar permintaan masuk ke Owner beserta encrypted_key_for_req jika APPROVED.
func (h *VaultShareHandler) GetIncomingRequests(c *gin.Context) {
	ownerID := c.MustGet("user_id").(uint)
	requests, err := h.vaultRepo.GetIncomingRequests(ownerID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal mengambil daftar permintaan masuk"})
		return
	}

	result := make([]shareRequestResponse, 0, len(requests))
	for _, r := range requests {
		result = append(result, toShareRequestResponse(r, true))
	}

	c.JSON(http.StatusOK, gin.H{"requests": result})
}

// GetOutgoingRequests mengembalikan daftar permintaan keluar milik Requester.
func (h *VaultShareHandler) GetOutgoingRequests(c *gin.Context) {
	requesterID := c.MustGet("user_id").(uint)
	requests, err := h.vaultRepo.GetOutgoingRequests(requesterID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal mengambil daftar permintaan keluar"})
		return
	}

	result := make([]shareRequestResponse, 0, len(requests))
	for _, r := range requests {
		result = append(result, toShareRequestResponse(r, false))
	}

	c.JSON(http.StatusOK, gin.H{"requests": result})
}

// ApproveShareRequest (Tahap 2-5): Owner menyetujui -> enkripsi per-file AES key dengan Public Key Requester.
func (h *VaultShareHandler) ApproveShareRequest(c *gin.Context) {
	ownerID := c.MustGet("user_id").(uint)
	reqID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || reqID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID permohonan tidak valid"})
		return
	}

	req, err := h.vaultRepo.GetShareRequestByID(uint(reqID))
	if err != nil || req == nil || req.OwnerID != ownerID {
		c.JSON(http.StatusNotFound, gin.H{"error": "Permohonan tidak ditemukan atau bukan milik Anda"})
		return
	}
	if req.Status != "PENDING" {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Hanya permohonan PENDING yang dapat disetujui (status saat ini: %s)", req.Status)})
		return
	}

	sameRoom, err := h.ensureSameApprovedRoom(req.OwnerID, req.RequesterID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal memverifikasi keanggotaan room"})
		return
	}
	if !sameRoom {
		c.JSON(http.StatusForbidden, gin.H{"error": "Akses ditolak: pemohon tidak berada dalam room/organisasi APPROVED yang sama dengan Anda"})
		return
	}

	requesterPubKeyPEM, err := h.vaultRepo.GetPublicKeyByUserID(req.RequesterID)
	if err != nil || requesterPubKeyPEM == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Pemohon belum menghasilkan kunci publik RSA"})
		return
	}

	fileKeyBytes, err := h.unwrapFileKey(req.File.EncryptedKeyHex)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membuka kunci simetris berkas"})
		return
	}

	encryptedKeyForReq, err := crypto.EncryptRSAOAEP(fileKeyBytes, requesterPubKeyPEM)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal mendistribusikan kunci: " + err.Error()})
		return
	}

	encKeyHex := hex.EncodeToString(encryptedKeyForReq)
	if err := h.vaultRepo.ApproveShareRequest(req.ID, encKeyHex); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal menyetujui permohonan"})
		return
	}

	_ = h.vaultRepo.LogActivity(ownerID, "SHARE_APPROVE", fmt.Sprintf("Menyetujui akses berkas ID %d untuk user ID %d", req.FileID, req.RequesterID))

	c.JSON(http.StatusOK, gin.H{
		"message":               "Akses disetujui! Salin encrypted_key_for_req dan kirim ke penerima melalui WhatsApp/Email.",
		"encrypted_key_for_req": encKeyHex,
		"request_id":            req.ID,
		"file_id":               req.FileID,
	})
}

// RejectShareRequest: Owner menolak permohonan akses berstatus PENDING.
func (h *VaultShareHandler) RejectShareRequest(c *gin.Context) {
	ownerID := c.MustGet("user_id").(uint)
	reqID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || reqID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID permohonan tidak valid"})
		return
	}

	req, err := h.vaultRepo.GetShareRequestByID(uint(reqID))
	if err != nil || req == nil || req.OwnerID != ownerID {
		c.JSON(http.StatusNotFound, gin.H{"error": "Permohonan tidak ditemukan atau bukan milik Anda"})
		return
	}
	if req.Status != "PENDING" {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Hanya permohonan PENDING yang dapat ditolak (status saat ini: %s)", req.Status)})
		return
	}

	if err := h.vaultRepo.RejectShareRequest(req.ID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal menolak permohonan"})
		return
	}

	_ = h.vaultRepo.LogActivity(ownerID, "SHARE_REJECT", fmt.Sprintf("Menolak akses berkas ID %d untuk user ID %d", req.FileID, req.RequesterID))
	c.JSON(http.StatusOK, gin.H{"message": "Permohonan akses berhasil ditolak."})
}

// RevokeShareAccess: Owner mencabut izin akses berkas yang sebelumnya APPROVED.
func (h *VaultShareHandler) RevokeShareAccess(c *gin.Context) {
	ownerID := c.MustGet("user_id").(uint)
	reqID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || reqID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID permohonan tidak valid"})
		return
	}

	req, err := h.vaultRepo.GetShareRequestByID(uint(reqID))
	if err != nil || req == nil || req.OwnerID != ownerID {
		c.JSON(http.StatusNotFound, gin.H{"error": "Data izin berbagi tidak ditemukan"})
		return
	}
	if req.Status != "APPROVED" {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Hanya akses berstatus APPROVED yang dapat dicabut (status saat ini: %s)", req.Status)})
		return
	}

	if err := h.vaultRepo.RevokeShareRequest(req.ID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal mencabut izin akses"})
		return
	}

	_ = h.vaultRepo.LogActivity(ownerID, "REVOKE", fmt.Sprintf("Mencabut akses berkas ID %d untuk user ID %d", req.FileID, req.RequesterID))
	c.JSON(http.StatusOK, gin.H{"message": "Hak akses berkas berhasil dicabut!"})
}

// DecryptSharedKey (Tahap 6A): Requester mendekripsi Encrypted Symmetric Key dari WA/Email dengan Private Key miliknya.
func (h *VaultShareHandler) DecryptSharedKey(c *gin.Context) {
	requesterID := c.MustGet("user_id").(uint)

	var input struct {
		EncryptedKeyHex string `json:"encrypted_key_hex" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "encrypted_key_hex wajib diisi"})
		return
	}

	keyPair, err := h.vaultRepo.GetKeyPairByUserID(requesterID)
	if err != nil || keyPair == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Anda belum memiliki pasangan kunci RSA"})
		return
	}

	privPEM, err := h.unwrapPrivateKey(keyPair.EncryptedPrivateKey)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membuka private key RSA Anda"})
		return
	}

	cipherBytes, err := hex.DecodeString(strings.TrimSpace(input.EncryptedKeyHex))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Format encrypted_key_hex tidak valid (harus hex)"})
		return
	}

	symKeyBytes, err := crypto.DecryptRSAOAEP(cipherBytes, privPEM)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dekripsi kunci gagal: pastikan kunci terenkripsi memang ditujukan untuk Public Key Anda"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":           "Kunci simetris berhasil didekripsi dengan Private Key Anda!",
		"symmetric_key_hex": hex.EncodeToString(symKeyBytes),
	})
}

// AccessSharedData (Tahap 6B): Requester membuka data privat dengan file_id + symmetric_key_hex.
func (h *VaultShareHandler) AccessSharedData(c *gin.Context) {
	requesterID := c.MustGet("user_id").(uint)

	var input struct {
		FileID          uint   `json:"file_id"`
		AccessCode      string `json:"access_code"`
		SymmetricKeyHex string `json:"symmetric_key_hex" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "symmetric_key_hex dan file_id/access_code wajib diisi"})
		return
	}

	var file *model.VaultFile
	var err error
	code := strings.TrimSpace(strings.ToUpper(input.AccessCode))
	if input.FileID > 0 {
		file, err = h.vaultRepo.GetFileByID(input.FileID)
	} else if code != "" {
		file, err = h.vaultRepo.GetFileByAccessCode(code)
	} else {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Harus menyertakan file_id atau access_code"})
		return
	}

	if err != nil || file == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Data privat tidak ditemukan"})
		return
	}

	sameRoom, err := h.ensureSameApprovedRoom(file.OwnerID, requesterID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal memverifikasi keanggotaan room"})
		return
	}
	if !sameRoom {
		c.JSON(http.StatusForbidden, gin.H{"error": "Akses ditolak: Anda dan pemilik berkas tidak berada dalam room/organisasi APPROVED yang sama"})
		return
	}

	approvedReq, err := h.vaultRepo.GetApprovedShareRequest(file.ID, requesterID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal memverifikasi izin akses"})
		return
	}
	if approvedReq == nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "Akses ditolak: Anda tidak memiliki izin APPROVED yang aktif (belum disetujui atau sudah dicabut)"})
		return
	}

	symKeyBytes, err := hex.DecodeString(strings.TrimSpace(input.SymmetricKeyHex))
	if err != nil || len(symKeyBytes) != 32 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "symmetric_key_hex harus berupa 64 karakter hex (32 byte AES-256)"})
		return
	}

	encryptedBytes, err := os.ReadFile(file.EncryptedPath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membaca file terenkripsi dari server"})
		return
	}

	plainBytes, err := crypto.DecryptAES(encryptedBytes, symKeyBytes)
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "Dekripsi gagal: symmetric_key_hex salah atau data telah dimanipulasi"})
		return
	}

	_ = h.vaultRepo.LogActivity(requesterID, "DOWNLOAD", fmt.Sprintf("Membuka data privat bersama ID %d (%s)", file.ID, file.Filename))

	if strings.EqualFold(file.DataType, "TEXT") {
		c.JSON(http.StatusOK, gin.H{
			"file_id":   file.ID,
			"filename":  file.Filename,
			"data_type": "TEXT",
			"mime_type": "text/plain; charset=utf-8",
			"content":   string(plainBytes),
		})
		return
	}

	mimeType := file.MimeType
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	c.Header("Content-Disposition", fmt.Sprintf("inline; filename=%q", filepath.Base(file.Filename)))
	c.Data(http.StatusOK, mimeType, plainBytes)
}
