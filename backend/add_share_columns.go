package main

import (
    "database/sql"
    "log"
    _ "modernc.org/sqlite"
)

func main() {
    dbPath := "d:/Institut Teknologi Sepuluh Nopember/Project/Keamanan Informasi/PMO-revisi1/backend/data/pmo.db"
    db, err := sql.Open("sqlite", dbPath)
    if err != nil {
        log.Fatalf("open db: %v", err)
    }
    defer db.Close()
    stmts := []string{
        "ALTER TABLE document_share_requests ADD COLUMN share_package_text TEXT DEFAULT ''",
        "ALTER TABLE document_share_requests ADD COLUMN access_code_hash TEXT DEFAULT ''",
    }
    for _, s := range stmts {
        if _, err := db.Exec(s); err != nil {
            log.Printf("exec error: %v", err)
        } else {
            log.Printf("executed: %s", s)
        }
    }
    log.Println("Done")
}
