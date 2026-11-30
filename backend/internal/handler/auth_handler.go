package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"pmo/backend/internal/middleware"
	"pmo/backend/internal/model"
	"pmo/backend/internal/repository"
	"pmo/backend/internal/service"
)

type AuthHandler struct {
	authSvc      *service.AuthService
	cookieSecure bool
	storageDir   string
}

func NewAuthHandler(authSvc *service.AuthService, cookieSecure bool, storageDir string) *AuthHandler {
	return &AuthHandler{authSvc: authSvc, cookieSecure: cookieSecure, storageDir: storageDir}
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string     `json:"email"`
		Password string     `json:"password"`
		Role     model.Role `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_JSON", "Format JSON tidak valid")
		return
	}

	user, err := h.authSvc.Register(r.Context(), req.Email, req.Password, req.Role)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidInput):
			writeJSONError(w, http.StatusBadRequest, "INVALID_INPUT", "Email, password (min 8 karakter), atau peran tidak valid")
		case errors.Is(err, repository.ErrEmailConflict):
			writeJSONError(w, http.StatusConflict, "EMAIL_EXISTS", "Email sudah terdaftar")
		default:
			writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal mendaftarkan akun")
		}
		return
	}

	writeJSON(w, http.StatusCreated, user)
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_JSON", "Format JSON tidak valid")
		return
	}

	user, rawToken, expiresAt, err := h.authSvc.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, service.ErrInvalidCredentials) {
			writeJSONError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Email atau password salah")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memproses login")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     middleware.SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})

	writeJSON(w, http.StatusOK, user)
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(middleware.SessionCookieName); err == nil {
		_ = h.authSvc.Logout(r.Context(), c.Value)
	}

	http.SetCookie(w, &http.Cookie{
		Name:     middleware.SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})

	writeJSON(w, http.StatusOK, map[string]string{"message": "Logout berhasil"})
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	writeJSON(w, http.StatusOK, user)
}

func (h *AuthHandler) GetProfile(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	profile, err := h.authSvc.GetProfile(r.Context(), user.ID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "PROFILE_NOT_FOUND", "Profil belum diisi")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat profil")
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

func (h *AuthHandler) UpsertProfile(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	var req struct {
		FullName       string `json:"full_name"`
		Phone          string `json:"phone"`
		IdentityNumber string `json:"identity_number"`
		Address        string `json:"address"`
		Institution    string `json:"institution"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_JSON", "Format JSON tidak valid")
		return
	}

	p := &model.Profile{
		UserID:         user.ID,
		FullName:       req.FullName,
		Phone:          req.Phone,
		IdentityNumber: req.IdentityNumber,
		Address:        req.Address,
		Institution:    req.Institution,
	}
	if err := h.authSvc.UpsertProfile(r.Context(), p); err != nil {
		if errors.Is(err, service.ErrInvalidInput) {
			writeJSONError(w, http.StatusBadRequest, "INVALID_INPUT", "Nama lengkap, nomor telepon, dan nomor identitas wajib diisi")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyimpan profil")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":             p.UserID,
		"full_name":           p.FullName,
		"phone":               p.Phone,
		"identity_number":     p.IdentityNumber,
		"address":             p.Address,
		"institution":         p.Institution,
		"is_profile_complete": true,
	})
}

func (h *AuthHandler) UploadProfilePhoto(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, (2<<20)+4096)

	if err := r.ParseMultipartForm(2 << 20); err != nil {
		writeJSONError(w, http.StatusBadRequest, "FILE_TOO_LARGE", "Ukuran foto maksimal 2 MB")
		return
	}

	file, _, err := r.FormFile("photo")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_FILE", "Field foto tidak ditemukan")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, (2<<20)+1))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_FILE", "Gagal membaca berkas foto")
		return
	}

	if err := h.authSvc.UploadProfilePhoto(r.Context(), user.ID, h.storageDir, data); err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidInput):
			writeJSONError(w, http.StatusBadRequest, "INVALID_IMAGE", "Foto harus berformat JPG atau PNG dan maksimal 2 MB")
		case errors.Is(err, repository.ErrNotFound):
			writeJSONError(w, http.StatusBadRequest, "PROFILE_NOT_FOUND", "Simpan data profil terlebih dahulu sebelum mengunggah foto")
		default:
			writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyimpan foto profil")
		}
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"has_photo": true})
}

func (h *AuthHandler) GetProfilePhoto(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	filePath, mimeType, err := h.authSvc.GetProfilePhoto(r.Context(), user.ID, h.storageDir)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "PHOTO_NOT_FOUND", "Foto profil belum diunggah")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat foto profil")
		return
	}

	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeFile(w, r, filePath)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func writeJSONError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}
