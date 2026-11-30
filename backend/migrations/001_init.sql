-- Migrasi Manual: 001_init.sql
-- Database: SQLite 3
-- Catatan: Pastikan PRAGMA foreign_keys = ON aktif pada setiap koneksi.

PRAGMA foreign_keys = ON;

-- 1. USERS
CREATE TABLE IF NOT EXISTS users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    email TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('provider', 'borrower')),
    is_profile_complete INTEGER NOT NULL DEFAULT 0 CHECK (is_profile_complete IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

-- 2. PROFILES (1:1 dengan users)
CREATE TABLE IF NOT EXISTS profiles (
    user_id INTEGER PRIMARY KEY,
    full_name TEXT NOT NULL,
    phone TEXT NOT NULL,
    identity_number TEXT NOT NULL,
    address TEXT NOT NULL DEFAULT '',
    institution TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

-- Tabel Pendukung Autentikasi: SESSIONS (Cookie HttpOnly)
CREATE TABLE IF NOT EXISTS sessions (
    id TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at);

-- 3. ROOMS (1 Penyedia maksimal 1 ruang via UNIQUE owner_id)
CREATE TABLE IF NOT EXISTS rooms (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id INTEGER NOT NULL UNIQUE,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    code TEXT NOT NULL UNIQUE,
    max_members INTEGER NOT NULL DEFAULT 50 CHECK (max_members >= 1),
    max_active_loans_per_member INTEGER NOT NULL DEFAULT 3 CHECK (max_active_loans_per_member >= 1),
    allow_member_leave INTEGER NOT NULL DEFAULT 1 CHECK (allow_member_leave IN (0, 1)),
    membership_form_schema TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    FOREIGN KEY (owner_id) REFERENCES users(id) ON DELETE RESTRICT
);

CREATE INDEX IF NOT EXISTS idx_rooms_code ON rooms(code);

-- Tabel Pendukung Private Storage: STORED_FILES
CREATE TABLE IF NOT EXISTS stored_files (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    uploader_id INTEGER NOT NULL,
    room_id INTEGER NOT NULL,
    original_name TEXT NOT NULL,
    storage_key TEXT NOT NULL UNIQUE,
    mime_type TEXT NOT NULL CHECK (mime_type IN ('image/jpeg', 'image/png', 'application/pdf')),
    size_bytes INTEGER NOT NULL CHECK (size_bytes > 0),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    FOREIGN KEY (uploader_id) REFERENCES users(id) ON DELETE CASCADE,
    FOREIGN KEY (room_id) REFERENCES rooms(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_stored_files_room_uploader ON stored_files(room_id, uploader_id);

-- 4. MEMBERSHIP_APPLICATIONS (Pengajuan keanggotaan manual)
CREATE TABLE IF NOT EXISTS membership_applications (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    room_id INTEGER NOT NULL,
    borrower_id INTEGER NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
    answers_json TEXT NOT NULL DEFAULT '{}',
    reviewed_by INTEGER,
    reviewed_at TEXT,
    review_note TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    FOREIGN KEY (room_id) REFERENCES rooms(id) ON DELETE CASCADE,
    FOREIGN KEY (borrower_id) REFERENCES users(id) ON DELETE CASCADE,
    FOREIGN KEY (reviewed_by) REFERENCES users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_membership_apps_room_status ON membership_applications(room_id, status);
CREATE INDEX IF NOT EXISTS idx_membership_apps_borrower_status ON membership_applications(borrower_id, status);
CREATE UNIQUE INDEX IF NOT EXISTS uq_membership_apps_pending
    ON membership_applications(room_id, borrower_id)
    WHERE status = 'pending';

-- 5. MEMBERSHIPS (Keanggotaan aktif / riwayat keluar)
CREATE TABLE IF NOT EXISTS memberships (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    room_id INTEGER NOT NULL,
    borrower_id INTEGER NOT NULL,
    application_id INTEGER NOT NULL UNIQUE,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'left', 'kicked')),
    joined_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    left_at TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    FOREIGN KEY (room_id) REFERENCES rooms(id) ON DELETE CASCADE,
    FOREIGN KEY (borrower_id) REFERENCES users(id) ON DELETE CASCADE,
    FOREIGN KEY (application_id) REFERENCES membership_applications(id) ON DELETE RESTRICT
);

CREATE INDEX IF NOT EXISTS idx_memberships_room_status ON memberships(room_id, status);
CREATE INDEX IF NOT EXISTS idx_memberships_borrower_status ON memberships(borrower_id, status);
CREATE UNIQUE INDEX IF NOT EXISTS uq_memberships_active
    ON memberships(room_id, borrower_id)
    WHERE status = 'active';

-- 6. ITEMS (Katalog barang per ruang)
CREATE TABLE IF NOT EXISTS items (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    room_id INTEGER NOT NULL,
    name TEXT NOT NULL,
    code TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive', 'archived')),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    FOREIGN KEY (room_id) REFERENCES rooms(id) ON DELETE CASCADE,
    UNIQUE (room_id, code)
);

CREATE INDEX IF NOT EXISTS idx_items_room_status ON items(room_id, status);

-- 7. ITEM_UNITS (Unit fisik dari barang)
CREATE TABLE IF NOT EXISTS item_units (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    item_id INTEGER NOT NULL,
    unit_code TEXT NOT NULL,
    condition_status TEXT NOT NULL DEFAULT 'good' CHECK (condition_status IN ('good', 'fair', 'damaged', 'lost')),
    availability_status TEXT NOT NULL DEFAULT 'available' CHECK (availability_status IN ('available', 'reserved', 'borrowed', 'maintenance', 'retired')),
    notes TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    FOREIGN KEY (item_id) REFERENCES items(id) ON DELETE CASCADE,
    UNIQUE (item_id, unit_code)
);

CREATE INDEX IF NOT EXISTS idx_item_units_item_avail ON item_units(item_id, availability_status);

-- 8. LOANS (Transaksi peminjaman)
CREATE TABLE IF NOT EXISTS loans (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    room_id INTEGER NOT NULL,
    borrower_id INTEGER NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'handed_over', 'returned', 'cancelled')),
    purpose TEXT NOT NULL,
    requested_start_at TEXT NOT NULL,
    requested_due_at TEXT NOT NULL,
    reviewed_by INTEGER,
    reviewed_at TEXT,
    rejection_reason TEXT NOT NULL DEFAULT '',
    handed_over_by INTEGER,
    handed_over_at TEXT,
    handover_note TEXT NOT NULL DEFAULT '',
    returned_by INTEGER,
    returned_at TEXT,
    return_note TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    FOREIGN KEY (room_id) REFERENCES rooms(id) ON DELETE CASCADE,
    FOREIGN KEY (borrower_id) REFERENCES users(id) ON DELETE CASCADE,
    FOREIGN KEY (reviewed_by) REFERENCES users(id) ON DELETE SET NULL,
    FOREIGN KEY (handed_over_by) REFERENCES users(id) ON DELETE SET NULL,
    FOREIGN KEY (returned_by) REFERENCES users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_loans_room_status ON loans(room_id, status);
CREATE INDEX IF NOT EXISTS idx_loans_borrower_status ON loans(borrower_id, status);

-- 9. LOAN_ITEMS (Detail barang dan unit pada peminjaman)
CREATE TABLE IF NOT EXISTS loan_items (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    loan_id INTEGER NOT NULL,
    item_id INTEGER NOT NULL,
    item_unit_id INTEGER,
    quantity INTEGER NOT NULL DEFAULT 1 CHECK (quantity >= 1),
    condition_on_handover TEXT NOT NULL DEFAULT '',
    condition_on_return TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    FOREIGN KEY (loan_id) REFERENCES loans(id) ON DELETE CASCADE,
    FOREIGN KEY (item_id) REFERENCES items(id) ON DELETE RESTRICT,
    FOREIGN KEY (item_unit_id) REFERENCES item_units(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_loan_items_loan_id ON loan_items(loan_id);
CREATE INDEX IF NOT EXISTS idx_loan_items_item_unit ON loan_items(item_unit_id);
