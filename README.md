# PMO: Peminjaman Menjadi Online

Aplikasi web manajemen peminjaman barang berbasis ruang dengan peran **Penyedia** dan **Peminjam**.

## Stack
- **Backend**: Go (`net/http`, `database/sql`)
- **Database**: SQLite 3 (`modernc.org/sqlite`, WAL mode, `PRAGMA foreign_keys = ON`)
- **Frontend**: React JS (JavaScript + Vite)
- **Penyimpanan Berkas**: Private storage di `backend/storage/uploads/`
