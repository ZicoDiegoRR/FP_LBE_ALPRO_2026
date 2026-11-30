package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"pmo/backend/internal/database"
	"pmo/backend/internal/model"
)

var (
	ErrNotFound      = errors.New("data tidak ditemukan")
	ErrEmailConflict = errors.New("email sudah terdaftar")
)

type AuthRepository struct {
	db *sql.DB
}

func NewAuthRepository(db *sql.DB) *AuthRepository {
	return &AuthRepository{db: db}
}

func (r *AuthRepository) CreateUser(ctx context.Context, email, passwordHash string, role model.Role) (*model.User, error) {
	const q = `
		INSERT INTO users (email, password_hash, role)
		VALUES (?, ?, ?)
		RETURNING id, email, role, is_profile_complete, created_at, updated_at`

	var u model.User
	var completeInt int
	err := r.db.QueryRowContext(ctx, q, email, passwordHash, string(role)).Scan(
		&u.ID, &u.Email, &u.Role, &completeInt, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, ErrEmailConflict
		}
		return nil, err
	}
	u.IsProfileComplete = completeInt == 1
	return &u, nil
}

func (r *AuthRepository) FindUserByEmail(ctx context.Context, email string) (*model.User, error) {
	const q = `
		SELECT id, email, password_hash, role, is_profile_complete, created_at, updated_at
		FROM users
		WHERE email = ?`

	var u model.User
	var completeInt int
	err := r.db.QueryRowContext(ctx, q, email).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Role, &completeInt, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.IsProfileComplete = completeInt == 1
	return &u, nil
}

func (r *AuthRepository) CreateSession(ctx context.Context, s *model.Session) error {
	const q = `
		INSERT INTO sessions (id, user_id, token_hash, expires_at)
		VALUES (?, ?, ?, ?)`
	_, err := r.db.ExecContext(ctx, q, s.ID, s.UserID, s.TokenHash, s.ExpiresAt)
	return err
}

func (r *AuthRepository) FindSessionAndUserByTokenHash(ctx context.Context, tokenHash string) (*model.Session, *model.User, error) {
	const q = `
		SELECT s.id, s.user_id, s.token_hash, s.expires_at, s.created_at,
		       u.id, u.email, u.role, u.is_profile_complete, u.created_at, u.updated_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ?
		  AND s.expires_at > strftime('%Y-%m-%dT%H:%M:%SZ', 'now')`

	var s model.Session
	var u model.User
	var completeInt int
	err := r.db.QueryRowContext(ctx, q, tokenHash).Scan(
		&s.ID, &s.UserID, &s.TokenHash, &s.ExpiresAt, &s.CreatedAt,
		&u.ID, &u.Email, &u.Role, &completeInt, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	u.IsProfileComplete = completeInt == 1
	return &s, &u, nil
}

func (r *AuthRepository) DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return err
}

func (r *AuthRepository) GetProfileByUserID(ctx context.Context, userID int64) (*model.Profile, error) {
	const q = `
		SELECT user_id, full_name, phone, identity_number, address, institution, photo_key, photo_mime, created_at, updated_at
		FROM profiles
		WHERE user_id = ?`

	var p model.Profile
	err := r.db.QueryRowContext(ctx, q, userID).Scan(
		&p.UserID, &p.FullName, &p.Phone, &p.IdentityNumber, &p.Address, &p.Institution, &p.PhotoKey, &p.PhotoMime, &p.CreatedAt, &p.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.HasPhoto = p.PhotoKey != ""
	return &p, nil
}

func (r *AuthRepository) UpdateProfilePhoto(ctx context.Context, userID int64, photoKey, photoMime string) (string, error) {
	var oldKey, fullName string
	err := database.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT photo_key, full_name FROM profiles WHERE user_id = ?`, userID).Scan(&oldKey, &fullName)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}

		const updateQ = `
			UPDATE profiles
			SET photo_key = ?, photo_mime = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
			WHERE user_id = ?`
		if _, err = tx.ExecContext(ctx, updateQ, photoKey, photoMime, userID); err != nil {
			return err
		}

		if strings.TrimSpace(fullName) != "" && photoKey != "" {
			_, err = tx.ExecContext(ctx, `
				UPDATE users
				SET is_profile_complete = 1, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
				WHERE id = ?`, userID)
			return err
		}
		return nil
	})
	return oldKey, err
}

func (r *AuthRepository) UpsertProfileAndMarkComplete(ctx context.Context, p *model.Profile) error {
	return database.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		const upsertQ = `
			INSERT INTO profiles (user_id, full_name, phone, identity_number, address, institution)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(user_id) DO UPDATE SET
				full_name = excluded.full_name,
				phone = excluded.phone,
				identity_number = excluded.identity_number,
				address = excluded.address,
				institution = excluded.institution,
				updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')`
		if _, err := tx.ExecContext(ctx, upsertQ,
			p.UserID, p.FullName, p.Phone, p.IdentityNumber, p.Address, p.Institution,
		); err != nil {
			return err
		}

		var photoKey string
		_ = tx.QueryRowContext(ctx, `SELECT photo_key FROM profiles WHERE user_id = ?`, p.UserID).Scan(&photoKey)
		completeVal := 0
		if strings.TrimSpace(p.FullName) != "" && photoKey != "" {
			completeVal = 1
		}

		const updateUserQ = `
			UPDATE users
			SET is_profile_complete = ?,
			    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
			WHERE id = ?`
		_, err := tx.ExecContext(ctx, updateUserQ, completeVal, p.UserID)
		return err
	})
}
