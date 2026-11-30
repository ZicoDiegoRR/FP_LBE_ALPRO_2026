package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"pmo/backend/internal/middleware"
	"pmo/backend/internal/service"
)

type SigningHandler struct {
	signingSvc *service.SigningService
}

func NewSigningHandler(signingSvc *service.SigningService) *SigningHandler {
	return &SigningHandler{signingSvc: signingSvc}
}

func (h *SigningHandler) GetStatus(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	status, err := h.signingSvc.GetSigningStatus(r.Context(), user.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat status tanda tangan")
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (h *SigningHandler) InitKey(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	var req struct {
		Passphrase string `json:"passphrase"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_JSON", "Format JSON tidak valid")
		return
	}

	if len(req.Passphrase) < 8 {
		writeJSONError(w, http.StatusBadRequest, "INVALID_PASSPHRASE", "Passphrase kunci minimal 8 karakter")
		return
	}

	if err := h.signingSvc.InitSigningKey(r.Context(), user.ID, req.Passphrase); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "INIT_FAILED", "Gagal membangkitkan pasangan kunci")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Pasangan kunci ECDSA-P256 berhasil dibangkitkan dan dilindungi"})
}

func (h *SigningHandler) SignPDF(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	if err := r.ParseMultipartForm(20 << 20); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_FORM", "Ukuran form melebihi batas 20MB")
		return
	}

	passphrase := r.FormValue("passphrase")
	if passphrase == "" {
		writeJSONError(w, http.StatusBadRequest, "PASSPHRASE_REQUIRED", "Passphrase kunci wajib disertakan")
		return
	}

	file, header, err := r.FormFile("pdf_file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "FILE_REQUIRED", "Berkas PDF wajib diunggah")
		return
	}
	defer file.Close()

	pdfBytes, err := io.ReadAll(file)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "READ_ERROR", "Gagal membaca berkas PDF")
		return
	}

	signedPDF, rec, err := h.signingSvc.SignPDF(
		r.Context(),
		user.ID,
		passphrase,
		header.Filename,
		pdfBytes,
		user.Email,
	)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "SIGN_FAILED", err.Error())
		return
	}

	outFilename := fmt.Sprintf("signed_%s", filepath.Base(header.Filename))
	if !strings.HasSuffix(strings.ToLower(outFilename), ".pdf") {
		outFilename += ".pdf"
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, outFilename))
	w.Header().Set("X-Doc-SHA256", rec.DocSHA256)
	w.Header().Set("X-Signature-Hex", rec.SignatureHex)
	_, _ = w.Write(signedPDF)
}

func (h *SigningHandler) VerifyPDF(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(20 << 20); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_FORM", "Ukuran form melebihi batas 20MB")
		return
	}

	file, _, err := r.FormFile("pdf_file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "FILE_REQUIRED", "Berkas PDF wajib diunggah")
		return
	}
	defer file.Close()

	pdfBytes, err := io.ReadAll(file)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "READ_ERROR", "Gagal membaca berkas PDF")
		return
	}

	result, err := h.signingSvc.VerifyPDF(r.Context(), pdfBytes)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "VERIFY_FAILED", err.Error())
		return
	}

	writeJSON(w, http.StatusOK, result)
}
