-- Migrasi Manual: 008_tugas1_ciphers.sql
PRAGMA foreign_keys = ON;

-- Menyimpan pilihan cipher akademik (AES-256-GCM, DES-CBC-HMAC, RC4-HMAC)
ALTER TABLE documents ADD COLUMN cipher_mode TEXT NOT NULL DEFAULT 'AES-256-GCM'
    CHECK (cipher_mode IN ('AES-256-GCM', 'DES-CBC-HMAC', 'RC4-HMAC'));

-- Paket kunci terenkripsi asimetris untuk pengiriman manual via Email / WhatsApp (Tugas 2)
ALTER TABLE document_share_requests ADD COLUMN share_package_text TEXT NOT NULL DEFAULT '';
ALTER TABLE document_share_requests ADD COLUMN access_code_hash TEXT NOT NULL DEFAULT '';
