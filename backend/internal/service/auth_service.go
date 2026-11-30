package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"pmo/backend/internal/model"
	"pmo/backend/internal/repository"
)

var (
	ErrInvalidInput       = errors.New("input tidak valid")
	ErrInvalidCredentials = errors.New("email atau password salah")
)

type AuthService struct {
	repo       *repository.AuthRepository
	sessionTTL time.Duration
}

func NewAuthService(repo *repository.AuthRepository, sessionTTL time.Duration) *AuthService {
	return &AuthService{repo: repo, sessionTTL: sessionTTL}
}

func (s *AuthService) Register(ctx context.Context, email, password string, role model.Role) (*model.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if _, err := mail.ParseAddress(email); err != nil {
		return nil, ErrInvalidInput
	}
	if len(password) < 8 || len(password) > 72 {
		return nil, ErrInvalidInput
	}
	if role != model.RoleProvider && role != model.RoleBorrower {
		return nil, ErrInvalidInput
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	return s.repo.CreateUser(ctx, email, string(hash), role)
}

func (s *AuthService) Login(ctx context.Context, email, password string) (*model.User, string, time.Time, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	user, err := s.repo.FindUserByEmail(ctx, email)
	if err != nil {
		return nil, "", time.Time{}, ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, "", time.Time{}, ErrInvalidCredentials
	}

	rawToken, tokenHash, err := generateSessionToken()
	if err != nil {
		return nil, "", time.Time{}, err
	}

	expiresAt := time.Now().UTC().Add(s.sessionTTL)
	sess := &model.Session{
		ID:        uuid.NewString(),
		UserID:    user.ID,
		TokenHash: tokenHash,
		ExpiresAt: expiresAt.Format(time.RFC3339),
	}
	if err := s.repo.CreateSession(ctx, sess); err != nil {
		return nil, "", time.Time{}, err
	}

	return user, rawToken, expiresAt, nil
}

func (s *AuthService) Authenticate(ctx context.Context, rawToken string) (*model.User, error) {
	if rawToken == "" {
		return nil, repository.ErrNotFound
	}
	_, user, err := s.repo.FindSessionAndUserByTokenHash(ctx, HashToken(rawToken))
	return user, err
}

func (s *AuthService) Logout(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	return s.repo.DeleteSessionByTokenHash(ctx, HashToken(rawToken))
}

func (s *AuthService) GetProfile(ctx context.Context, userID int64) (*model.Profile, error) {
	return s.repo.GetProfileByUserID(ctx, userID)
}

func (s *AuthService) UpsertProfile(ctx context.Context, p *model.Profile) error {
	p.FullName = strings.TrimSpace(p.FullName)
	p.Phone = strings.TrimSpace(p.Phone)
	p.IdentityNumber = strings.TrimSpace(p.IdentityNumber)
	p.Address = strings.TrimSpace(p.Address)
	p.Institution = strings.TrimSpace(p.Institution)

	if p.FullName == "" || p.Phone == "" || p.IdentityNumber == "" {
		return ErrInvalidInput
	}
	return s.repo.UpsertProfileAndMarkComplete(ctx, p)
}

func (s *AuthService) UploadProfilePhoto(ctx context.Context, userID int64, storageDir string, data []byte) error {
	const maxPhotoBytes = 2 << 20 // 2 MB
	if len(data) == 0 || len(data) > maxPhotoBytes {
		return ErrInvalidInput
	}

	mimeType := http.DetectContentType(data)
	var ext string
	switch mimeType {
	case "image/jpeg":
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	default:
		return ErrInvalidInput
	}

	photoKey := "profile_" + uuid.NewString() + ext
	destPath := filepath.Join(storageDir, photoKey)
	if err := os.WriteFile(destPath, data, 0o640); err != nil {
		return err
	}

	oldKey, err := s.repo.UpdateProfilePhoto(ctx, userID, photoKey, mimeType)
	if err != nil {
		_ = os.Remove(destPath)
		return err
	}

	if oldKey != "" {
		_ = os.Remove(filepath.Join(storageDir, filepath.Base(oldKey)))
	}
	return nil
}

func (s *AuthService) GetProfilePhoto(ctx context.Context, userID int64, storageDir string) (string, string, error) {
	p, err := s.repo.GetProfileByUserID(ctx, userID)
	if err != nil {
		return "", "", err
	}
	if p.PhotoKey == "" {
		return "", "", repository.ErrNotFound
	}
	safePath := filepath.Join(storageDir, filepath.Base(p.PhotoKey))
	return safePath, p.PhotoMime, nil
}

func generateSessionToken() (rawToken string, tokenHash string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", err
	}
	rawToken = base64.RawURLEncoding.EncodeToString(buf)
	return rawToken, HashToken(rawToken), nil
}

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
