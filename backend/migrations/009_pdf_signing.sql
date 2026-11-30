-- Migrasi Manual: 009_pdf_signing.sql
PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS user_signing_keys (
    user_id INTEGER PRIMARY KEY,
    algorithm TEXT NOT NULL DEFAULT 'ECDSA-P256-SHA256',
    public_key_pem TEXT NOT NULL,
    encrypted_private_key BLOB NOT NULL,
    priv_nonce BLOB NOT NULL,
    kdf_salt BLOB NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS pdf_signatures (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    signer_id INTEGER NOT NULL,
    original_name TEXT NOT NULL,
    doc_sha256 TEXT NOT NULL,
    signature_hex TEXT NOT NULL,
    signed_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    FOREIGN KEY (signer_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_pdf_sig_signer ON pdf_signatures(signer_id, signed_at);
