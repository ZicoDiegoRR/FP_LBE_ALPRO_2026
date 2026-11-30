-- Migrasi Manual: 002_tahap_1_4_features.sql
-- Menambahkan dukungan versi formulir, riwayat status unit, dan pengajuan keluar dengan PDF.
PRAGMA foreign_keys = ON;

ALTER TABLE rooms ADD COLUMN leave_mode TEXT NOT NULL DEFAULT 'free'
    CHECK (leave_mode IN ('free', 'approval', 'disabled'));
ALTER TABLE rooms ADD COLUMN leave_requires_pdf INTEGER NOT NULL DEFAULT 0
    CHECK (leave_requires_pdf IN (0, 1));

CREATE TABLE IF NOT EXISTS room_form_versions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    room_id INTEGER NOT NULL,
    version INTEGER NOT NULL,
    schema_json TEXT NOT NULL DEFAULT '[]',
    is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    FOREIGN KEY (room_id) REFERENCES rooms(id) ON DELETE CASCADE,
    UNIQUE (room_id, version)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_room_form_active
    ON room_form_versions(room_id)
    WHERE is_active = 1;

ALTER TABLE membership_applications ADD COLUMN form_version_id INTEGER
    REFERENCES room_form_versions(id) ON DELETE RESTRICT;

CREATE TABLE IF NOT EXISTS item_unit_status_logs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    item_unit_id INTEGER NOT NULL,
    old_status TEXT NOT NULL,
    new_status TEXT NOT NULL CHECK (new_status IN ('available', 'reserved', 'borrowed', 'maintenance', 'retired')),
    changed_by INTEGER NOT NULL,
    loan_id INTEGER,
    reason TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    FOREIGN KEY (item_unit_id) REFERENCES item_units(id) ON DELETE CASCADE,
    FOREIGN KEY (changed_by) REFERENCES users(id) ON DELETE RESTRICT,
    FOREIGN KEY (loan_id) REFERENCES loans(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_unit_logs_unit_id ON item_unit_status_logs(item_unit_id, created_at);

CREATE TABLE IF NOT EXISTS leave_requests (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    membership_id INTEGER NOT NULL,
    room_id INTEGER NOT NULL,
    borrower_id INTEGER NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    pdf_file_id INTEGER,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    reviewed_by INTEGER,
    reviewed_at TEXT,
    review_note TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    FOREIGN KEY (membership_id) REFERENCES memberships(id) ON DELETE CASCADE,
    FOREIGN KEY (room_id) REFERENCES rooms(id) ON DELETE CASCADE,
    FOREIGN KEY (borrower_id) REFERENCES users(id) ON DELETE CASCADE,
    FOREIGN KEY (pdf_file_id) REFERENCES stored_files(id) ON DELETE RESTRICT,
    FOREIGN KEY (reviewed_by) REFERENCES users(id) ON DELETE SET NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_leave_requests_pending
    ON leave_requests(membership_id)
    WHERE status = 'pending';
