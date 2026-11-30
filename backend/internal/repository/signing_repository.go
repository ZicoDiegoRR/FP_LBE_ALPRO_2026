package repository

import (
	"context"
	"database/sql"
	"errors"

	"pmo/backend/internal/model"
)

type SigningRepository struct {
	db *sql.DB
}

func NewSigningRepository(db *sql.DB) *SigningRepository {
	return &SigningRepository{db: db}
}

func (r *SigningRepository) UpsertSigningKey(ctx context.Context, k *model.SigningKey) error {
	const q = `
		INSERT INTO user_signing_keys (user_id, algorithm, public_key_pem, encrypted_private_key, priv_nonce, kdf_salt)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET
			algorithm = excluded.algorithm,
			public_key_pem = excluded.public_key_pem,
			encrypted_private_key = excluded.encrypted_private_key,
			priv_nonce = excluded.priv_nonce,
			kdf_salt = excluded.kdf_salt,
			created_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')`
	_, err := r.db.ExecContext(ctx, q, k.UserID, k.Algorithm, k.PublicKeyPEM, k.EncryptedPrivateKey, k.PrivNonce, k.KDFSalt)
	return err
}

func (r *SigningRepository) GetSigningKey(ctx context.Context, userID int64) (*model.SigningKey, error) {
	const q = `
		SELECT user_id, algorithm, public_key_pem, encrypted_private_key, priv_nonce, kdf_salt, created_at
		FROM user_signing_keys
		WHERE user_id = ?`
	var k model.SigningKey
	err := r.db.QueryRowContext(ctx, q, userID).Scan(
		&k.UserID, &k.Algorithm, &k.PublicKeyPEM, &k.EncryptedPrivateKey, &k.PrivNonce, &k.KDFSalt, &k.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &k, nil
}

func (r *SigningRepository) RecordSignature(ctx context.Context, sig *model.PDFSignatureRecord) (int64, error) {
	const q = `
		INSERT INTO pdf_signatures (signer_id, original_name, doc_sha256, signature_hex)
		VALUES (?, ?, ?, ?)`
	res, err := r.db.ExecContext(ctx, q, sig.SignerID, sig.OriginalName, sig.DocSHA256, sig.SignatureHex)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (r *SigningRepository) ListSignaturesBySigner(ctx context.Context, signerID int64) ([]model.PDFSignatureRecord, error) {
	const q = `
		SELECT id, signer_id, original_name, doc_sha256, signature_hex, signed_at
		FROM pdf_signatures
		WHERE signer_id = ?
		ORDER BY id DESC`
	rows, err := r.db.QueryContext(ctx, q, signerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.PDFSignatureRecord
	for rows.Next() {
		var s model.PDFSignatureRecord
		if err := rows.Scan(&s.ID, &s.SignerID, &s.OriginalName, &s.DocSHA256, &s.SignatureHex, &s.SignedAt); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}
