package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"pmo/backend/internal/model"
	"pmo/backend/internal/repository"
)

var (
	ErrInvalidRoomCode  = errors.New("kode ruang tidak valid")
	ErrRoomNotFound     = errors.New("ruang tidak ditemukan")
	ErrInvalidPhoto     = errors.New("format foto harus JPEG atau PNG")
	ErrPhotoTooLarge    = errors.New("ukuran foto maksimal 2MB")
	ErrActiveLoanExists = errors.New("tidak dapat keluar ruang saat masih memiliki pinjaman aktif")
)

type RoomService struct {
	roomRepo   *repository.RoomRepository
	loanRepo   *repository.LoanRepo
	storageDir string
}

func NewRoomService(roomRepo *repository.RoomRepository, loanRepo *repository.LoanRepo, storageDir string) *RoomService {
	return &RoomService{
		roomRepo:   roomRepo,
		loanRepo:   loanRepo,
		storageDir: storageDir,
	}
}

// GenerateRoomCode membuat 8-karakter alfanumerik acak unik untuk kode ruang
func GenerateRoomCode() string {
	const charset = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = charset[int(b[i])%len(charset)]
	}
	return string(b)
}

func (s *RoomService) CreateRoom(ctx context.Context, ownerID int64, name, desc string, maxMembers, maxLoans int, leaveMode string, schema []model.FormField, photoData []byte, photoMime string) (*model.Room, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("nama ruang wajib diisi")
	}
	if len(photoData) == 0 {
		return nil, errors.New("foto ruang wajib diunggah")
	}
	if maxMembers <= 0 {
		maxMembers = 50
	}
	if maxLoans <= 0 {
		maxLoans = 2
	}
	if leaveMode != "approval" && leaveMode != "free" {
		leaveMode = "approval"
	}

	photoKey, mime, err := s.savePhoto(photoData, photoMime)
	if err != nil {
		return nil, err
	}

	if len(schema) == 0 {
		schema = []model.FormField{
			{Key: "full_name", Label: "Nama Lengkap Sesuai Identitas", Type: "text", Required: true},
			{Key: "id_number", Label: "Nomor Identitas (KTP/KTM/Paspor)", Type: "text", Required: true},
			{Key: "id_scan", Label: "Unggah Pindaian Identitas (PDF/JPG/PNG)", Type: "file", Required: true},
			{Key: "phone", Label: "Nomor Telepon / WhatsApp", Type: "text", Required: true},
			{Key: "purpose", Label: "Tujuan Bergabung dan Peminjaman", Type: "text", Required: true},
		}
	}
	schemaBytes, _ := json.Marshal(schema)

	room := &model.Room{
		OwnerID:                 ownerID,
		Name:                    strings.TrimSpace(name),
		Description:             strings.TrimSpace(desc),
		Code:                    GenerateRoomCode(),
		MaxMembers:              maxMembers,
		MaxActiveLoansPerMember: maxLoans,
		LeaveMode:               leaveMode,
		PhotoKey:                photoKey,
		PhotoMime:               mime,
		FormSchema:              schema,
	}

	roomID, err := s.roomRepo.CreateRoom(ctx, room, string(schemaBytes))
	if err != nil {
		return nil, err
	}
	room.ID = roomID
	room.HasPhoto = true
	return room, nil
}

func (s *RoomService) savePhoto(data []byte, declaredMime string) (string, string, error) {
	if len(data) > 2*1024*1024 {
		return "", "", ErrPhotoTooLarge
	}
	_, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", "", ErrInvalidPhoto
	}
	var mime string
	switch format {
	case "jpeg":
		mime = "image/jpeg"
	case "png":
		mime = "image/png"
	default:
		return "", "", ErrInvalidPhoto
	}

	roomDir := filepath.Join(s.storageDir, "rooms")
	if err := os.MkdirAll(roomDir, 0o750); err != nil {
		return "", "", err
	}

	key := fmt.Sprintf("room_%s.%s", uuid.NewString(), format)
	fullPath := filepath.Join(roomDir, key)
	if err := os.WriteFile(fullPath, data, 0o600); err != nil {
		return "", "", err
	}
	return key, mime, nil
}

func (s *RoomService) GetRoomPhoto(ctx context.Context, roomID int64) ([]byte, string, error) {
	room, err := s.roomRepo.GetRoomByID(ctx, roomID)
	if err != nil {
		return nil, "", err
	}
	if room.PhotoKey == "" {
		return nil, "", errors.New("foto ruang tidak tersedia")
	}
	fullPath := filepath.Join(s.storageDir, "rooms", room.PhotoKey)
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return nil, "", err
	}
	return data, room.PhotoMime, nil
}

func (s *RoomService) GetMyRoom(ctx context.Context, ownerID int64) (*model.Room, error) {
	return s.roomRepo.GetRoomByOwner(ctx, ownerID)
}

func (s *RoomService) UpdateRoomSettings(ctx context.Context, ownerID int64, name, desc string, maxMembers, maxLoans int, leaveMode string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("nama ruang tidak boleh kosong")
	}
	if maxMembers <= 0 {
		return errors.New("batas maksimum anggota harus lebih besar dari 0")
	}
	if maxLoans <= 0 {
		return errors.New("batas maksimum pinjaman harus lebih besar dari 0")
	}
	if leaveMode != "approval" && leaveMode != "free" {
		leaveMode = "approval"
	}
	return s.roomRepo.UpdateRoomSettings(ctx, ownerID, strings.TrimSpace(name), strings.TrimSpace(desc), maxMembers, maxLoans, leaveMode)
}

func (s *RoomService) UpdateRoomPhoto(ctx context.Context, ownerID int64, data []byte, declaredMime string) error {
	room, err := s.roomRepo.GetRoomByOwner(ctx, ownerID)
	if err != nil {
		return err
	}
	photoKey, mime, err := s.savePhoto(data, declaredMime)
	if err != nil {
		return err
	}
	return s.roomRepo.UpdateRoomPhoto(ctx, room.ID, photoKey, mime)
}

func (s *RoomService) PublishFormSchema(ctx context.Context, ownerID int64, schema []model.FormField) error {
	if len(schema) == 0 {
		return errors.New("formulir harus memiliki minimal 1 field")
	}
	schemaBytes, err := json.Marshal(schema)
	if err != nil {
		return err
	}
	return s.roomRepo.PublishFormVersion(ctx, ownerID, string(schemaBytes))
}

func (s *RoomService) ListApplications(ctx context.Context, ownerID int64) ([]model.MembershipApplication, error) {
	room, err := s.roomRepo.GetRoomByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	return s.roomRepo.ListApplicationsByRoom(ctx, room.ID)
}

func (s *RoomService) ApproveApplication(ctx context.Context, appID, providerID int64) error {
	return s.roomRepo.ApproveApplication(ctx, appID, providerID)
}

func (s *RoomService) RejectApplication(ctx context.Context, appID, providerID int64, note string) error {
	return s.roomRepo.RejectApplication(ctx, appID, providerID, note)
}

func (s *RoomService) ListMembers(ctx context.Context, ownerID int64) ([]model.Membership, error) {
	room, err := s.roomRepo.GetRoomByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	return s.roomRepo.ListActiveMembersByRoom(ctx, room.ID)
}

func (s *RoomService) ListLeaveRequests(ctx context.Context, ownerID int64) ([]model.LeaveRequest, error) {
	room, err := s.roomRepo.GetRoomByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	return s.roomRepo.ListLeaveRequestsByRoom(ctx, room.ID)
}

func (s *RoomService) ReviewLeaveRequest(ctx context.Context, reqID, providerID int64, approve bool) error {
	return s.roomRepo.ReviewLeaveRequest(ctx, reqID, providerID, approve)
}

func (s *RoomService) CreateItem(ctx context.Context, ownerID int64, name, code, desc string, unitCount int) (int64, error) {
	room, err := s.roomRepo.GetRoomByOwner(ctx, ownerID)
	if err != nil {
		return 0, err
	}
	if strings.TrimSpace(name) == "" || strings.TrimSpace(code) == "" {
		return 0, errors.New("nama dan kode barang wajib diisi")
	}
	if unitCount <= 0 {
		unitCount = 1
	}
	return s.roomRepo.CreateItemWithUnits(ctx, room.ID, strings.TrimSpace(name), strings.TrimSpace(code), strings.TrimSpace(desc), unitCount)
}

func (s *RoomService) ListItemsByOwner(ctx context.Context, ownerID int64) ([]model.Item, error) {
	room, err := s.roomRepo.GetRoomByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	return s.roomRepo.ListItemsByRoom(ctx, room.ID)
}

func (s *RoomService) ListLoansByOwner(ctx context.Context, ownerID int64) ([]model.Loan, error) {
	room, err := s.roomRepo.GetRoomByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	return s.roomRepo.ListLoansByRoom(ctx, room.ID)
}

func (s *RoomService) TransitionLoan(ctx context.Context, loanID, providerID int64, action string) error {
	return s.roomRepo.TransitionLoan(ctx, loanID, providerID, action)
}

// Borrower methods

func (s *RoomService) LookupRoomByCode(ctx context.Context, code string) (*model.Room, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, ErrInvalidRoomCode
	}
	return s.roomRepo.GetRoomByCode(ctx, code)
}

func (s *RoomService) GetBorrowerDashboard(ctx context.Context, borrowerID int64) (*model.BorrowerDashboard, error) {
	return s.roomRepo.GetBorrowerDashboard(ctx, borrowerID)
}

func (s *RoomService) SaveUploadedFormFile(ctx context.Context, uploaderID, roomID int64, origName string, data []byte, mimeType string) (int64, error) {
	filesDir := filepath.Join(s.storageDir, "files")
	if err := os.MkdirAll(filesDir, 0o750); err != nil {
		return 0, err
	}
	ext := filepath.Ext(origName)
	if ext == "" {
		ext = ".bin"
	}
	storageKey := fmt.Sprintf("file_%s%s", uuid.NewString(), ext)
	fullPath := filepath.Join(filesDir, storageKey)
	if err := os.WriteFile(fullPath, data, 0o600); err != nil {
		return 0, err
	}
	return s.roomRepo.SaveStoredFile(ctx, uploaderID, roomID, origName, storageKey, mimeType, int64(len(data)))
}

func (s *RoomService) ApplyToRoom(ctx context.Context, roomID, borrowerID int64, formVersionID int64, answersJSON string) (int64, error) {
	return s.roomRepo.ApplyToRoom(ctx, roomID, borrowerID, formVersionID, answersJSON)
}

func (s *RoomService) LeaveOrRequestLeave(ctx context.Context, roomID, borrowerID int64, reason string) (string, error) {
	return s.roomRepo.LeaveOrRequestLeave(ctx, roomID, borrowerID, reason)
}

func (s *RoomService) ListItemsForMember(ctx context.Context, roomID, borrowerID int64) ([]model.Item, error) {
	// Memastikan borrower adalah member aktif
	dash, err := s.roomRepo.GetBorrowerDashboard(ctx, borrowerID)
	if err != nil {
		return nil, err
	}
	isMember := false
	for _, m := range dash.ActiveMemberships {
		if m.RoomID == roomID {
			isMember = true
			break
		}
	}
	if !isMember {
		return nil, errors.New("hanya anggota aktif yang dapat melihat daftar barang")
	}
	return s.roomRepo.ListItemsByRoom(ctx, roomID)
}

func (s *RoomService) CreateLoanRequest(ctx context.Context, roomID, borrowerID, itemID int64, purpose, startAt, dueAt string) (int64, error) {
	if strings.TrimSpace(purpose) == "" {
		return 0, errors.New("tujuan peminjaman wajib diisi")
	}
	return s.roomRepo.CreateLoanForItem(ctx, roomID, borrowerID, itemID, strings.TrimSpace(purpose), startAt, dueAt)
}

func (s *RoomService) ListMyLoans(ctx context.Context, borrowerID int64) ([]model.Loan, error) {
	return s.roomRepo.ListLoansByBorrower(ctx, borrowerID)
}

func (s *RoomService) GetStoredFile(ctx context.Context, fileID, userID int64) ([]byte, string, string, error) {
	uploaderID, roomOwnerID, origName, storageKey, mimeType, err := s.roomRepo.GetStoredFileForAuth(ctx, fileID)
	if err != nil {
		return nil, "", "", err
	}
	// Otorisasi: hanya uploader atau owner ruang yang boleh mengunduh
	if userID != uploaderID && userID != roomOwnerID {
		return nil, "", "", errors.New("tidak memiliki izin untuk mengakses berkas ini")
	}

	fullPath := filepath.Join(s.storageDir, "files", storageKey)
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return nil, "", "", err
	}
	return data, origName, mimeType, nil
}
