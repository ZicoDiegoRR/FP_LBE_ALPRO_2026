package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"pmo/backend/internal/middleware"
	"pmo/backend/internal/model"
	"pmo/backend/internal/repository"
	"pmo/backend/internal/service"
)

type RoomHandler struct {
	roomSvc *service.RoomService
}

func NewRoomHandler(roomSvc *service.RoomService) *RoomHandler {
	return &RoomHandler{roomSvc: roomSvc}
}

// ==================== PROVIDER ENDPOINTS ====================

func (h *RoomHandler) CreateRoom(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_FORM", "Form data tidak valid")
		return
	}

	name := r.FormValue("name")
	desc := r.FormValue("description")
	maxMembers, _ := strconv.Atoi(r.FormValue("max_members"))
	maxLoans, _ := strconv.Atoi(r.FormValue("max_active_loans_per_member"))
	leaveMode := r.FormValue("leave_mode")
	schemaRaw := r.FormValue("form_schema_json")

	var schema []model.FormField
	if schemaRaw != "" {
		_ = json.Unmarshal([]byte(schemaRaw), &schema)
	}

	file, header, err := r.FormFile("photo")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "PHOTO_REQUIRED", "Foto profil ruang wajib diunggah")
		return
	}
	defer file.Close()

	photoBytes, err := io.ReadAll(file)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "READ_ERROR", "Gagal membaca foto")
		return
	}

	room, err := h.roomSvc.CreateRoom(r.Context(), user.ID, name, desc, maxMembers, maxLoans, leaveMode, schema, photoBytes, header.Header.Get("Content-Type"))
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrRoomExists):
			writeJSONError(w, http.StatusConflict, "ROOM_EXISTS", "Anda sudah memiliki ruang. Setiap akun penyedia hanya dapat membuat satu ruang.")
		case errors.Is(err, service.ErrInvalidPhoto):
			writeJSONError(w, http.StatusBadRequest, "INVALID_PHOTO", "Format foto harus JPEG atau PNG")
		case errors.Is(err, service.ErrPhotoTooLarge):
			writeJSONError(w, http.StatusBadRequest, "PHOTO_TOO_LARGE", "Ukuran foto maksimal 2MB")
		default:
			writeJSONError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		}
		return
	}

	writeJSON(w, http.StatusCreated, room)
}

func (h *RoomHandler) GetMyRoom(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	room, err := h.roomSvc.GetMyRoom(r.Context(), user.ID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeJSON(w, http.StatusOK, nil)
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat ruang")
		return
	}
	writeJSON(w, http.StatusOK, room)
}

func (h *RoomHandler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	var req struct {
		Name                    string `json:"name"`
		Description             string `json:"description"`
		MaxMembers              int    `json:"max_members"`
		MaxActiveLoansPerMember int    `json:"max_active_loans_per_member"`
		LeaveMode               string `json:"leave_mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_JSON", "Format JSON tidak valid")
		return
	}

	err := h.roomSvc.UpdateRoomSettings(r.Context(), user.ID, req.Name, req.Description, req.MaxMembers, req.MaxActiveLoansPerMember, req.LeaveMode)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "UPDATE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Pengaturan ruang berhasil diperbarui"})
}

func (h *RoomHandler) UpdatePhoto(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	if err := r.ParseMultipartForm(5 << 20); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_FILE", "Berkas tidak valid")
		return
	}
	file, header, err := r.FormFile("photo")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "FILE_MISSING", "Foto wajib disertakan")
		return
	}
	defer file.Close()

	photoBytes, err := io.ReadAll(file)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "READ_ERROR", "Gagal membaca foto")
		return
	}

	if err := h.roomSvc.UpdateRoomPhoto(r.Context(), user.ID, photoBytes, header.Header.Get("Content-Type")); err != nil {
		writeJSONError(w, http.StatusBadRequest, "UPDATE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Foto ruang berhasil diperbarui"})
}

func (h *RoomHandler) GetRoomPhoto(w http.ResponseWriter, r *http.Request) {
	roomIDStr := r.PathValue("roomId")
	roomID, _ := strconv.ParseInt(roomIDStr, 10, 64)
	if roomID == 0 {
		// fallback to my room
		user := middleware.UserFromContext(r.Context())
		if user != nil {
			rm, _ := h.roomSvc.GetMyRoom(r.Context(), user.ID)
			if rm != nil {
				roomID = rm.ID
			}
		}
	}

	data, mime, err := h.roomSvc.GetRoomPhoto(r.Context(), roomID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "PHOTO_NOT_FOUND", "Foto tidak ditemukan")
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(data)
}

func (h *RoomHandler) PublishForm(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	var req struct {
		Schema []model.FormField `json:"schema"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_JSON", "Format JSON tidak valid")
		return
	}

	if err := h.roomSvc.PublishFormSchema(r.Context(), user.ID, req.Schema); err != nil {
		writeJSONError(w, http.StatusBadRequest, "PUBLISH_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Formulir keanggotaan berhasil diterbitkan"})
}

func (h *RoomHandler) ListApplications(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	list, err := h.roomSvc.ListApplications(r.Context(), user.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat daftar pengajuan")
		return
	}
	if list == nil {
		list = []model.MembershipApplication{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *RoomHandler) ApproveApplication(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	appID, _ := strconv.ParseInt(r.PathValue("appId"), 10, 64)
	if appID == 0 {
		writeJSONError(w, http.StatusBadRequest, "INVALID_ID", "ID pengajuan tidak valid")
		return
	}

	if err := h.roomSvc.ApproveApplication(r.Context(), appID, user.ID); err != nil {
		switch {
		case errors.Is(err, repository.ErrRoomFull):
			writeJSONError(w, http.StatusBadRequest, "ROOM_FULL", "Kapasitas maksimum anggota ruang telah tercapai")
		default:
			writeJSONError(w, http.StatusBadRequest, "APPROVE_FAILED", err.Error())
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Pengajuan keanggotaan berhasil disetujui"})
}

func (h *RoomHandler) RejectApplication(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	appID, _ := strconv.ParseInt(r.PathValue("appId"), 10, 64)
	var req struct {
		Note string `json:"note"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	if err := h.roomSvc.RejectApplication(r.Context(), appID, user.ID, req.Note); err != nil {
		writeJSONError(w, http.StatusBadRequest, "REJECT_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Pengajuan keanggotaan telah ditolak"})
}

func (h *RoomHandler) ListMembers(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	members, err := h.roomSvc.ListMembers(r.Context(), user.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat anggota")
		return
	}
	if members == nil {
		members = []model.Membership{}
	}
	writeJSON(w, http.StatusOK, members)
}

func (h *RoomHandler) ListLeaveRequests(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	list, err := h.roomSvc.ListLeaveRequests(r.Context(), user.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat permintaan keluar")
		return
	}
	if list == nil {
		list = []model.LeaveRequest{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *RoomHandler) ApproveLeave(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	reqID, _ := strconv.ParseInt(r.PathValue("reqId"), 10, 64)
	if err := h.roomSvc.ReviewLeaveRequest(r.Context(), reqID, user.ID, true); err != nil {
		writeJSONError(w, http.StatusBadRequest, "ACTION_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Permintaan keluar disetujui"})
}

func (h *RoomHandler) RejectLeave(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	reqID, _ := strconv.ParseInt(r.PathValue("reqId"), 10, 64)
	if err := h.roomSvc.ReviewLeaveRequest(r.Context(), reqID, user.ID, false); err != nil {
		writeJSONError(w, http.StatusBadRequest, "ACTION_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Permintaan keluar ditolak"})
}

func (h *RoomHandler) CreateItem(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	var req struct {
		Name        string `json:"name"`
		Code        string `json:"code"`
		Description string `json:"description"`
		UnitCount   int    `json:"unit_count"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_JSON", "Format JSON tidak valid")
		return
	}

	itemID, err := h.roomSvc.CreateItem(r.Context(), user.ID, req.Name, req.Code, req.Description, req.UnitCount)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "CREATE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"item_id": itemID, "message": "Barang berhasil ditambahkan"})
}

func (h *RoomHandler) ListItems(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	items, err := h.roomSvc.ListItemsByOwner(r.Context(), user.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat barang")
		return
	}
	if items == nil {
		items = []model.Item{}
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *RoomHandler) ListLoans(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	loans, err := h.roomSvc.ListLoansByOwner(r.Context(), user.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat peminjaman")
		return
	}
	if loans == nil {
		loans = []model.Loan{}
	}
	writeJSON(w, http.StatusOK, loans)
}

func (h *RoomHandler) TransitionLoan(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	loanID, _ := strconv.ParseInt(r.PathValue("loanId"), 10, 64)
	var req struct {
		Action string `json:"action"` // reject, handover, return
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_JSON", "Format JSON tidak valid")
		return
	}

	if err := h.roomSvc.TransitionLoan(r.Context(), loanID, user.ID, req.Action); err != nil {
		writeJSONError(w, http.StatusBadRequest, "ACTION_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": fmt.Sprintf("Aksi %s berhasil dilakukan", req.Action)})
}

// ==================== BORROWER ENDPOINTS ====================

func (h *RoomHandler) LookupRoom(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	room, err := h.roomSvc.LookupRoomByCode(r.Context(), code)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) || errors.Is(err, service.ErrInvalidRoomCode) {
			writeJSONError(w, http.StatusNotFound, "ROOM_NOT_FOUND", "Ruang dengan kode tersebut tidak ditemukan")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal mencari ruang")
		return
	}

	// Sembunyikan ID internal owner untuk privasi
	res := map[string]any{
		"id":                          room.ID,
		"name":                        room.Name,
		"description":                 room.Description,
		"code":                        room.Code,
		"max_members":                 room.MaxMembers,
		"active_members":              room.ActiveMemberCount,
		"leave_mode":                  room.LeaveMode,
		"has_photo":                   room.HasPhoto,
		"active_form_version_id":      room.ActiveFormVersionID,
		"form_schema":                 room.FormSchema,
		"max_active_loans_per_member": room.MaxActiveLoansPerMember,
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *RoomHandler) GetBorrowerDashboard(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	dash, err := h.roomSvc.GetBorrowerDashboard(r.Context(), user.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat dashboard")
		return
	}
	if dash.ActiveMemberships == nil {
		dash.ActiveMemberships = []model.Membership{}
	}
	if dash.PendingApplications == nil {
		dash.PendingApplications = []model.MembershipApplication{}
	}
	if dash.PendingLeaves == nil {
		dash.PendingLeaves = []model.LeaveRequest{}
	}
	writeJSON(w, http.StatusOK, dash)
}

func (h *RoomHandler) ApplyToRoom(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	roomID, _ := strconv.ParseInt(r.PathValue("roomId"), 10, 64)
	if roomID == 0 {
		writeJSONError(w, http.StatusBadRequest, "INVALID_ROOM", "ID ruang tidak valid")
		return
	}

	if err := r.ParseMultipartForm(15 << 20); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_FORM", "Form data tidak valid")
		return
	}

	answersRaw := r.FormValue("answers_json")
	var answers map[string]any
	if answersRaw != "" {
		_ = json.Unmarshal([]byte(answersRaw), &answers)
	} else {
		answers = make(map[string]any)
	}

	formVerID, _ := strconv.ParseInt(r.FormValue("form_version_id"), 10, 64)

	// Simpan file unggahan form ke stored_files
	for key, fileHeaders := range r.MultipartForm.File {
		if strings.HasPrefix(key, "file_") && len(fileHeaders) > 0 {
			fh := fileHeaders[0]
			fieldKey := strings.TrimPrefix(key, "file_")
			f, err := fh.Open()
			if err == nil {
				data, err := io.ReadAll(f)
				f.Close()
				if err == nil {
					mime := fh.Header.Get("Content-Type")
					if mime == "" {
						mime = "application/octet-stream"
					}
					fileID, err := h.roomSvc.SaveUploadedFormFile(r.Context(), user.ID, roomID, fh.Filename, data, mime)
					if err == nil {
						answers[fieldKey] = map[string]any{
							"file_id":       fileID,
							"original_name": fh.Filename,
							"size":          len(data),
						}
					}
				}
			}
		}
	}

	finalAnswersJSON, _ := json.Marshal(answers)

	appID, err := h.roomSvc.ApplyToRoom(r.Context(), roomID, user.ID, formVerID, string(finalAnswersJSON))
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrMaxRoomsReached):
			writeJSONError(w, http.StatusBadRequest, "MAX_ROOMS_REACHED", "Batas maksimal 3 ruang tercapai (termasuk pengajuan pending)")
		case errors.Is(err, repository.ErrAlreadyMember):
			writeJSONError(w, http.StatusConflict, "ALREADY_MEMBER", "Anda sudah menjadi anggota atau memiliki pengajuan pending di ruang ini")
		default:
			writeJSONError(w, http.StatusBadRequest, "APPLY_FAILED", err.Error())
		}
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"application_id": appID,
		"message":        "Pengajuan keanggotaan berhasil dikirim dan berstatus pending",
	})
}

func (h *RoomHandler) LeaveRoom(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	roomID, _ := strconv.ParseInt(r.PathValue("roomId"), 10, 64)

	var req struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	status, err := h.roomSvc.LeaveOrRequestLeave(r.Context(), roomID, user.ID, req.Reason)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrActiveLoansExist):
			writeJSONError(w, http.StatusBadRequest, "ACTIVE_LOANS_EXIST", "Tidak dapat keluar ruang karena masih memiliki pinjaman aktif")
		default:
			writeJSONError(w, http.StatusBadRequest, "LEAVE_FAILED", err.Error())
		}
		return
	}

	if status == "pending" {
		writeJSON(w, http.StatusOK, map[string]string{
			"status":  "pending",
			"message": "Permintaan keluar ruang berhasil diajukan dan menunggu persetujuan penyedia",
		})
	} else {
		writeJSON(w, http.StatusOK, map[string]string{
			"status":  "left",
			"message": "Anda berhasil keluar dari ruang",
		})
	}
}

func (h *RoomHandler) ListItemsForBorrower(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	roomID, _ := strconv.ParseInt(r.PathValue("roomId"), 10, 64)
	items, err := h.roomSvc.ListItemsForMember(r.Context(), roomID, user.ID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "LOAD_ITEMS_FAILED", err.Error())
		return
	}
	if items == nil {
		items = []model.Item{}
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *RoomHandler) CreateLoan(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	roomID, _ := strconv.ParseInt(r.PathValue("roomId"), 10, 64)
	var req struct {
		ItemID           int64  `json:"item_id"`
		Purpose          string `json:"purpose"`
		RequestedStartAt string `json:"requested_start_at"`
		RequestedDueAt   string `json:"requested_due_at"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_JSON", "Format JSON tidak valid")
		return
	}

	loanID, err := h.roomSvc.CreateLoanRequest(r.Context(), roomID, user.ID, req.ItemID, req.Purpose, req.RequestedStartAt, req.RequestedDueAt)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrLoanQuotaReached):
			writeJSONError(w, http.StatusBadRequest, "LOAN_QUOTA_REACHED", "Batas maksimum peminjaman aktif Anda di ruang ini telah tercapai")
		case errors.Is(err, repository.ErrUnitNotAvailable):
			writeJSONError(w, http.StatusBadRequest, "UNIT_UNAVAILABLE", "Unit barang saat ini tidak tersedia")
		default:
			writeJSONError(w, http.StatusBadRequest, "LOAN_FAILED", err.Error())
		}
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"loan_id": loanID,
		"message": "Pengajuan peminjaman berhasil dibuat dan menunggu persetujuan",
	})
}

func (h *RoomHandler) ListMyLoans(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	loans, err := h.roomSvc.ListMyLoans(r.Context(), user.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat peminjaman")
		return
	}
	if loans == nil {
		loans = []model.Loan{}
	}
	writeJSON(w, http.StatusOK, loans)
}

// ==================== SHARED / FILE DOWNLOAD ====================

func (h *RoomHandler) DownloadStoredFile(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	fileID, _ := strconv.ParseInt(r.PathValue("fileId"), 10, 64)
	if fileID == 0 {
		writeJSONError(w, http.StatusBadRequest, "INVALID_ID", "ID berkas tidak valid")
		return
	}

	data, origName, mime, err := h.roomSvc.GetStoredFile(r.Context(), fileID, user.ID)
	if err != nil {
		writeJSONError(w, http.StatusForbidden, "ACCESS_DENIED", err.Error())
		return
	}

	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, origName))
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(data)
}
