-- Migrasi Manual: 005_vault_encryption.sql
PRAGMA foreign_keys = ON;

ALTER TABLE documents ADD COLUMN encryption_alg TEXT NOT NULL DEFAULT 'AES-256-GCM'
    CHECK (encryption_alg IN ('AES-256-GCM'));
ALTER TABLE documents ADD COLUMN format_version INTEGER NOT NULL DEFAULT 1;
ALTER TABLE documents ADD COLUMN key_version TEXT NOT NULL DEFAULT 'v1';
ALTER TABLE documents ADD COLUMN wrapped_dek BLOB;
ALTER TABLE documents ADD COLUMN dek_nonce BLOB;
ALTER TABLE documents ADD COLUMN file_nonce BLOB;
