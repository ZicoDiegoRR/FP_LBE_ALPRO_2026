-- Migrasi Manual: 006_private_sharing.sql
PRAGMA foreign_keys = ON;

-- Pasangan kunci asimetris X25519 per pengguna (private key terenkripsi, tidak pernah plaintext)
CREATE TABLE IF NOT EXISTS user_keypairs (
    user_id INTEGER PRIMARY KEY,
    public_key BLOB NOT NULL,
    encrypted_private_key BLOB NOT NULL,
    priv_nonce BLOB NOT NULL,
    kdf_salt BLOB NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

-- Permintaan & persetujuan berbagi dokumen antar pengguna
CREATE TABLE IF NOT EXISTS document_share_requests (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    document_id INTEGER NOT NULL,
    owner_id INTEGER NOT NULL,
    requester_id INTEGER NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'revoked')),
    note TEXT NOT NULL DEFAULT '',
    wrapped_dek_for_recipient BLOB,
    share_nonce BLOB,
    reviewed_at TEXT,
    revoked_at TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    FOREIGN KEY (document_id) REFERENCES documents(id) ON DELETE CASCADE,
    FOREIGN KEY (owner_id) REFERENCES users(id) ON DELETE CASCADE,
    FOREIGN KEY (requester_id) REFERENCES users(id) ON DELETE CASCADE,
    CHECK (owner_id != requester_id)
);

CREATE INDEX IF NOT EXISTS idx_share_req_owner_status ON document_share_requests(owner_id, status);
CREATE INDEX IF NOT EXISTS idx_share_req_requester_status ON document_share_requests(requester_id, status);
CREATE UNIQUE INDEX IF NOT EXISTS uq_share_active_or_pending
    ON document_share_requests(document_id, requester_id)
    WHERE status IN ('pending', 'approved');