package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"pmo/backend/internal/middleware"
	"pmo/backend/internal/repository"
	"pmo/backend/internal/security"
	"pmo/backend/internal/service"
)

type VaultHandler struct {
	vaultSvc *service.VaultService
}

func NewVaultHandler(vaultSvc *service.VaultService) *VaultHandler {
	return &VaultHandler{vaultSvc: vaultSvc}
}

func (h *VaultHandler) Upload(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	const maxUpload = 50 << 20 // 50 MB (mendukung video & dokumen)
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+4096)

	if err := r.ParseMultipartForm(16 << 20); err != nil {
		writeJSONError(w, http.StatusBadRequest, "FILE_TOO_LARGE", "Ukuran berkas maksimal 50 MB")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_FILE", "Berkas wajib diunggah")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxUpload+1))
	if err != nil || int64(len(data)) > maxUpload {
		writeJSONError(w, http.StatusBadRequest, "FILE_TOO_LARGE", "Ukuran berkas melebihi 50 MB")
		return
	}

	doc, err := h.vaultSvc.UploadDocument(
		r.Context(),
		user.ID,
		r.FormValue("category"),
		r.FormValue("title"),
		r.FormValue("description"),
		header.Filename,
		r.FormValue("cipher_mode"),
		data,
		r.RemoteAddr,
		r.UserAgent(),
	)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidInput):
			writeJSONError(w, http.StatusBadRequest, "INVALID_INPUT", "Kategori atau judul tidak valid")
		case errors.Is(err, service.ErrUnsupportedMedia):
			writeJSONError(w, http.StatusBadRequest, "UNSUPPORTED_MEDIA", err.Error())
		default:
			writeJSONError(w, http.StatusInternalServerError, "UPLOAD_FAILED", "Gagal menyimpan dokumen terenkripsi")
		}
		return
	}

	writeJSON(w, http.StatusCreated, doc)
}

func (h *VaultHandler) ListMy(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	category := r.URL.Query().Get("category")
	docs, err := h.vaultSvc.ListMyDocuments(r.Context(), user.ID, category)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "LIST_FAILED", "Gagal memuat daftar dokumen")
		return
	}
	writeJSON(w, http.StatusOK, docs)
}

func (h *VaultHandler) DownloadOwn(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	docID, err := strconv.ParseInt(r.PathValue("docId"), 10, 64)
	if err != nil || docID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "INVALID_ID", "ID dokumen tidak valid")
		return
	}

	doc, plaintext, err := h.vaultSvc.DownloadOwnDocument(r.Context(), docID, user.ID, r.RemoteAddr, r.UserAgent())
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			writeJSONError(w, http.StatusNotFound, "NOT_FOUND", "Dokumen tidak ditemukan")
		case errors.Is(err, service.ErrVaultForbidden):
			writeJSONError(w, http.StatusForbidden, "FORBIDDEN", err.Error())
		case errors.Is(err, security.ErrDecryptionFailed), errors.Is(err, service.ErrIntegrityMismatch):
			writeJSONError(w, http.StatusInternalServerError, "DECRYPT_FAILED", "Verifikasi atau dekripsi berkas gagal")
		default:
			writeJSONError(w, http.StatusInternalServerError, "DOWNLOAD_FAILED", "Gagal mengunduh dokumen")
		}
		return
	}

	w.Header().Set("Content-Type", doc.MimeType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, doc.OriginalName))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(plaintext)
}

func (h *VaultHandler) DeleteOwn(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	docID, err := strconv.ParseInt(r.PathValue("docId"), 10, 64)
	if err != nil || docID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "INVALID_ID", "ID dokumen tidak valid")
		return
	}

	if err := h.vaultSvc.DeleteOwnDocument(r.Context(), docID, user.ID, r.RemoteAddr, r.UserAgent()); err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			writeJSONError(w, http.StatusNotFound, "NOT_FOUND", "Dokumen tidak ditemukan")
		case errors.Is(err, service.ErrVaultForbidden):
			writeJSONError(w, http.StatusForbidden, "FORBIDDEN", err.Error())
		default:
			writeJSONError(w, http.StatusInternalServerError, "DELETE_FAILED", "Gagal menghapus dokumen")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Dokumen dihapus"})
}

func (h *VaultHandler) ListAudit(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	docID, err := strconv.ParseInt(r.PathValue("docId"), 10, 64)
	if err != nil || docID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "INVALID_ID", "ID dokumen tidak valid")
		return
	}

	logs, err := h.vaultSvc.ListDocumentAudit(r.Context(), docID, user.ID)
	if err != nil {
		if errors.Is(err, service.ErrVaultForbidden) {
			writeJSONError(w, http.StatusForbidden, "FORBIDDEN", err.Error())
			return
		}
		writeJSONError(w, http.StatusNotFound, "NOT_FOUND", "Dokumen tidak ditemukan")
		return
	}
	writeJSON(w, http.StatusOK, logs)
}

// --- Berbagi Dokumen Privat (Tahap 2.4) ---

func (h *VaultHandler) KeyStatus(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	writeJSON(w, http.StatusOK, map[string]bool{"has_keypair": h.vaultSvc.HasUserKeypair(r.Context(), user.ID)})
}

func (h *VaultHandler) InitKeypair(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	var req struct {
		Passphrase string `json:"passphrase"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_JSON", "Format JSON tidak valid")
		return
	}
	if err := h.vaultSvc.InitUserKeypair(r.Context(), user.ID, req.Passphrase); err != nil {
		writeJSONError(w, http.StatusBadRequest, "KEY_INIT_FAILED", "Passphrase minimal 8 karakter")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"has_keypair": true})
}

func (h *VaultHandler) RequestShare(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	docID, err := strconv.ParseInt(r.PathValue("docId"), 10, 64)
	if err != nil || docID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "INVALID_ID", "ID dokumen tidak valid")
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	reqID, err := h.vaultSvc.RequestDocumentShare(r.Context(), docID, user.ID, req.Note, r.RemoteAddr, r.UserAgent())
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			writeJSONError(w, http.StatusNotFound, "NOT_FOUND", "Dokumen tidak ditemukan")
		case errors.Is(err, repository.ErrShareConflict):
			writeJSONError(w, http.StatusConflict, "SHARE_CONFLICT", err.Error())
		default:
			writeJSONError(w, http.StatusBadRequest, "SHARE_REQUEST_FAILED", err.Error())
		}
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int64{"id": reqID})
}

func (h *VaultHandler) ListIncomingShares(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	list, err := h.vaultSvc.ListShareRequests(r.Context(), user.ID, true)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "LIST_FAILED", "Gagal memuat permintaan masuk")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *VaultHandler) ListOutgoingShares(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	list, err := h.vaultSvc.ListShareRequests(r.Context(), user.ID, false)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "LIST_FAILED", "Gagal memuat daftar berbagi keluar")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *VaultHandler) ApproveShare(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	reqID, err := strconv.ParseInt(r.PathValue("reqId"), 10, 64)
	if err != nil || reqID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "INVALID_ID", "ID permintaan tidak valid")
		return
	}
	var req struct {
		Passphrase string `json:"passphrase"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_JSON", "Format JSON tidak valid")
		return
	}

	sharePkg, err := h.vaultSvc.ApproveShareRequest(r.Context(), reqID, user.ID, req.Passphrase, r.RemoteAddr, r.UserAgent())
	if err != nil {
		switch {
		case errors.Is(err, service.ErrVaultForbidden):
			writeJSONError(w, http.StatusForbidden, "FORBIDDEN", err.Error())
		case errors.Is(err, security.ErrShareCrypto):
			writeJSONError(w, http.StatusUnauthorized, "INVALID_PASSPHRASE", "Passphrase kunci tidak valid")
		default:
			writeJSONError(w, http.StatusBadRequest, "APPROVE_FAILED", err.Error())
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status":             "approved",
		"share_package_text": sharePkg,
		"message":            "Permintaan berbagi berhasil disetujui. Paket kunci siap dikirim secara manual via WhatsApp/Email.",
	})
}

func (h *VaultHandler) RejectShare(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	reqID, err := strconv.ParseInt(r.PathValue("reqId"), 10, 64)
	if err != nil || reqID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "INVALID_ID", "ID permintaan tidak valid")
		return
	}
	if err := h.vaultSvc.RejectShareRequest(r.Context(), reqID, user.ID, r.RemoteAddr, r.UserAgent()); err != nil {
		writeJSONError(w, http.StatusBadRequest, "REJECT_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "rejected"})
}

func (h *VaultHandler) RevokeShare(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	reqID, err := strconv.ParseInt(r.PathValue("reqId"), 10, 64)
	if err != nil || reqID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "INVALID_ID", "ID permintaan tidak valid")
		return
	}
	if err := h.vaultSvc.RevokeShareRequest(r.Context(), reqID, user.ID, r.RemoteAddr, r.UserAgent()); err != nil {
		writeJSONError(w, http.StatusBadRequest, "REVOKE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

func (h *VaultHandler) DownloadShared(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	reqID, err := strconv.ParseInt(r.PathValue("reqId"), 10, 64)
	if err != nil || reqID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "INVALID_ID", "ID permintaan tidak valid")
		return
	}
	var req struct {
		Passphrase string `json:"passphrase"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_JSON", "Format JSON tidak valid")
		return
	}

	doc, plaintext, err := h.vaultSvc.DownloadSharedDocument(r.Context(), reqID, user.ID, req.Passphrase, r.RemoteAddr, r.UserAgent())
	if err != nil {
		switch {
		case errors.Is(err, service.ErrVaultForbidden):
			writeJSONError(w, http.StatusForbidden, "FORBIDDEN", err.Error())
		case errors.Is(err, security.ErrShareCrypto):
			writeJSONError(w, http.StatusUnauthorized, "INVALID_PASSPHRASE", "Passphrase kunci tidak valid")
		default:
			writeJSONError(w, http.StatusInternalServerError, "DOWNLOAD_FAILED", "Gagal mengunduh dokumen berbagi")
		}
		return
	}

	w.Header().Set("Content-Type", doc.MimeType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, doc.OriginalName))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(plaintext)
}
