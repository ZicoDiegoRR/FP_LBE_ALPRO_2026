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
	ErrShareConflict = errors.New("permintaan berbagi sudah ada atau sedang aktif")
)

type VaultRepository struct {
	db *sql.DB
}

func NewVaultRepository(db *sql.DB) *VaultRepository {
	return &VaultRepository{db: db}
}

func (r *VaultRepository) CreateDocumentWithAudit(ctx context.Context, doc *model.Document, ip, ua string) (int64, error) {
	var docID int64
	err := database.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		const insQ = `
			INSERT INTO documents (
				owner_id, category, title, description, original_name, storage_key,
				mime_type, size_bytes, sha256, encryption_alg, cipher_mode, format_version, key_version,
				wrapped_dek, dek_nonce, file_nonce
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
		res, err := tx.ExecContext(ctx, insQ,
			doc.OwnerID, doc.Category, doc.Title, doc.Description, doc.OriginalName, doc.StorageKey,
			doc.MimeType, doc.SizeBytes, doc.SHA256, doc.EncryptionAlg, doc.CipherMode, doc.FormatVersion, doc.KeyVersion,
			doc.WrappedDEK, doc.DEKNonce, doc.FileNonce,
		)
		if err != nil {
			return err
		}
		docID, err = res.LastInsertId()
		if err != nil {
			return err
		}

		return insertAuditTx(ctx, tx, docID, doc.OwnerID, "upload", nil, ip, ua)
	})
	return docID, err
}

func (r *VaultRepository) ListDocumentsByOwner(ctx context.Context, ownerID int64, category string) ([]model.Document, error) {
	q := `
		SELECT id, owner_id, category, title, description, original_name, mime_type,
		       size_bytes, sha256, encryption_alg, COALESCE(cipher_mode, 'AES-256-GCM'), format_version, key_version, created_at
		FROM documents
		WHERE owner_id = ? AND deleted_at IS NULL`
	args := []any{ownerID}
	if category != "" {
		q += ` AND category = ?`
		args = append(args, category)
	}
	q += ` ORDER BY id DESC`

	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.Document
	for rows.Next() {
		var d model.Document
		if err := rows.Scan(
			&d.ID, &d.OwnerID, &d.Category, &d.Title, &d.Description, &d.OriginalName, &d.MimeType,
			&d.SizeBytes, &d.SHA256, &d.EncryptionAlg, &d.CipherMode, &d.FormatVersion, &d.KeyVersion, &d.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

func (r *VaultRepository) GetDocumentByID(ctx context.Context, docID int64) (*model.Document, error) {
	const q = `
		SELECT id, owner_id, category, title, description, original_name, storage_key,
		       mime_type, size_bytes, sha256, encryption_alg, COALESCE(cipher_mode, 'AES-256-GCM'), format_version, key_version,
		       wrapped_dek, dek_nonce, file_nonce, created_at
		FROM documents
		WHERE id = ? AND deleted_at IS NULL`
	var d model.Document
	err := r.db.QueryRowContext(ctx, q, docID).Scan(
		&d.ID, &d.OwnerID, &d.Category, &d.Title, &d.Description, &d.OriginalName, &d.StorageKey,
		&d.MimeType, &d.SizeBytes, &d.SHA256, &d.EncryptionAlg, &d.CipherMode, &d.FormatVersion, &d.KeyVersion,
		&d.WrappedDEK, &d.DEKNonce, &d.FileNonce, &d.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *VaultRepository) SoftDeleteDocument(ctx context.Context, docID, actorID int64, ip, ua string) (string, error) {
	var storageKey string
	err := database.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		var ownerID int64
		err := tx.QueryRowContext(ctx, `SELECT owner_id, storage_key FROM documents WHERE id = ? AND deleted_at IS NULL`, docID).
			Scan(&ownerID, &storageKey)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if ownerID != actorID {
			return errors.New("forbidden")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE documents SET deleted_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`, docID); err != nil {
			return err
		}
		return insertAuditTx(ctx, tx, docID, actorID, "delete", nil, ip, ua)
	})
	return storageKey, err
}

func (r *VaultRepository) RecordAudit(ctx context.Context, docID, actorID int64, action string, roomID *int64, ip, ua string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO document_audit_logs (document_id, actor_id, action, target_room_id, ip_address, user_agent)
		VALUES (?, ?, ?, ?, ?, ?)`,
		docID, actorID, action, roomID, ip, ua,
	)
	return err
}

func (r *VaultRepository) ListAuditByDocument(ctx context.Context, docID int64) ([]model.DocumentAuditLog, error) {
	const q = `
		SELECT a.id, a.document_id, a.actor_id, u.email, a.action, a.target_room_id, a.ip_address, a.created_at
		FROM document_audit_logs a
		JOIN users u ON u.id = a.actor_id
		WHERE a.document_id = ?
		ORDER BY a.id DESC`
	rows, err := r.db.QueryContext(ctx, q, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var logs []model.DocumentAuditLog
	for rows.Next() {
		var l model.DocumentAuditLog
		var roomID sql.NullInt64
		if err := rows.Scan(&l.ID, &l.DocumentID, &l.ActorID, &l.ActorEmail, &l.Action, &roomID, &l.IPAddress, &l.CreatedAt); err != nil {
			return nil, err
		}
		if roomID.Valid {
			v := roomID.Int64
			l.TargetRoomID = &v
		}
		logs = append(logs, l)
	}
	return logs, rows.Err()
}

func (r *VaultRepository) UpsertUserKeypair(ctx context.Context, kp *model.UserKeypair) error {
	const q = `
		INSERT INTO user_keypairs (user_id, public_key, encrypted_private_key, priv_nonce, kdf_salt)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET
			public_key = excluded.public_key,
			encrypted_private_key = excluded.encrypted_private_key,
			priv_nonce = excluded.priv_nonce,
			kdf_salt = excluded.kdf_salt`
	_, err := r.db.ExecContext(ctx, q, kp.UserID, kp.PublicKey, kp.EncryptedPrivateKey, kp.PrivNonce, kp.KDFSalt)
	return err
}

func (r *VaultRepository) GetUserKeypair(ctx context.Context, userID int64) (*model.UserKeypair, error) {
	const q = `
		SELECT user_id, public_key, encrypted_private_key, priv_nonce, kdf_salt, created_at
		FROM user_keypairs WHERE user_id = ?`
	var kp model.UserKeypair
	err := r.db.QueryRowContext(ctx, q, userID).Scan(
		&kp.UserID, &kp.PublicKey, &kp.EncryptedPrivateKey, &kp.PrivNonce, &kp.KDFSalt, &kp.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &kp, err
}

func (r *VaultRepository) CreateShareRequest(ctx context.Context, docID, ownerID, requesterID int64, note, ip, ua string) (int64, error) {
	var reqID int64
	err := database.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO document_share_requests (document_id, owner_id, requester_id, status, note)
			VALUES (?, ?, ?, 'pending', ?)`, docID, ownerID, requesterID, note)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "unique") {
				return ErrShareConflict
			}
			return err
		}
		reqID, err = res.LastInsertId()
		if err != nil {
			return err
		}
		return insertAuditTx(ctx, tx, docID, requesterID, "share_request", nil, ip, ua)
	})
	return reqID, err
}

func (r *VaultRepository) GetShareRequestByID(ctx context.Context, reqID int64) (*model.ShareRequest, error) {
	const q = `
		SELECT sr.id, sr.document_id, d.title, d.mime_type, sr.owner_id, sr.requester_id,
		       sr.status, sr.note, sr.wrapped_dek_for_recipient, sr.share_nonce,
		       sr.share_package_text, sr.access_code_hash,
		       COALESCE(sr.reviewed_at, ''), COALESCE(sr.revoked_at, ''), sr.created_at
		FROM document_share_requests sr
		JOIN documents d ON d.id = sr.document_id
		WHERE sr.id = ? AND d.deleted_at IS NULL`
	var sr model.ShareRequest
	err := r.db.QueryRowContext(ctx, q, reqID).Scan(
		&sr.ID, &sr.DocumentID, &sr.DocumentTitle, &sr.DocumentMime, &sr.OwnerID, &sr.RequesterID,
		&sr.Status, &sr.Note, &sr.WrappedDEKForRecipient, &sr.ShareNonce,
		&sr.SharePackageText, &sr.AccessCodeHash,
		&sr.ReviewedAt, &sr.RevokedAt, &sr.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &sr, err
}

func (r *VaultRepository) ApproveShareRequest(ctx context.Context, reqID, docID, ownerID int64, wrappedDEK, shareNonce []byte, sharePackageText, accessCodeHash, ip, ua string) error {
	return database.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE document_share_requests
			SET status = 'approved', wrapped_dek_for_recipient = ?, share_nonce = ?,
			    share_package_text = ?, access_code_hash = ?,
			    reviewed_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
			WHERE id = ? AND owner_id = ? AND status = 'pending'`,
			wrappedDEK, shareNonce, sharePackageText, accessCodeHash, reqID, ownerID,
		)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return insertAuditTx(ctx, tx, docID, ownerID, "share_approve", nil, ip, ua)
	})
}

func (r *VaultRepository) UpdateShareStatus(ctx context.Context, reqID, docID, ownerID int64, fromStatus, toStatus, auditAction, ip, ua string) error {
	return database.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		var q string
		if toStatus == "revoked" {
			q = `UPDATE document_share_requests
				 SET status = 'revoked', wrapped_dek_for_recipient = NULL, share_nonce = NULL,
				     revoked_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
				 WHERE id = ? AND owner_id = ? AND status = ?`
		} else {
			q = `UPDATE document_share_requests
				 SET status = ?, reviewed_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
				 WHERE id = ? AND owner_id = ? AND status = ?`
		}

		var res sql.Result
		var err error
		if toStatus == "revoked" {
			res, err = tx.ExecContext(ctx, q, reqID, ownerID, fromStatus)
		} else {
			res, err = tx.ExecContext(ctx, q, toStatus, reqID, ownerID, fromStatus)
		}
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return insertAuditTx(ctx, tx, docID, ownerID, auditAction, nil, ip, ua)
	})
}

func (r *VaultRepository) ListShareRequests(ctx context.Context, userID int64, incoming bool) ([]model.ShareRequest, error) {
	col := "sr.requester_id"
	if incoming {
		col = "sr.owner_id"
	}
	q := `
		SELECT sr.id, sr.document_id, d.title, d.mime_type, sr.owner_id, uo.email,
		       sr.requester_id, ur.email, sr.status, sr.note,
		       COALESCE(sr.share_package_text, ''),
		       COALESCE(sr.reviewed_at, ''), COALESCE(sr.revoked_at, ''), sr.created_at
		FROM document_share_requests sr
		JOIN documents d ON d.id = sr.document_id
		JOIN users uo ON uo.id = sr.owner_id
		JOIN users ur ON ur.id = sr.requester_id
		WHERE ` + col + ` = ? AND d.deleted_at IS NULL
		ORDER BY sr.id DESC`

	rows, err := r.db.QueryContext(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.ShareRequest
	for rows.Next() {
		var sr model.ShareRequest
		if err := rows.Scan(
			&sr.ID, &sr.DocumentID, &sr.DocumentTitle, &sr.DocumentMime,
			&sr.OwnerID, &sr.OwnerEmail, &sr.RequesterID, &sr.RequesterEmail,
			&sr.Status, &sr.Note, &sr.SharePackageText, &sr.ReviewedAt, &sr.RevokedAt, &sr.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, sr)
	}
	return list, rows.Err()
}

func insertAuditTx(ctx context.Context, tx *sql.Tx, docID, actorID int64, action string, roomID *int64, ip, ua string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO document_audit_logs (document_id, actor_id, action, target_room_id, ip_address, user_agent)
		VALUES (?, ?, ?, ?, ?, ?)`,
		docID, actorID, action, roomID, ip, ua,
	)
	return err
}
