package database

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// WithImmediateTx menjalankan fungsi dalam transaksi BEGIN IMMEDIATE
// dan melakukan retry ringan bila terjadi SQLITE_BUSY.
func WithImmediateTx(ctx context.Context, db *sql.DB, fn func(tx *sql.Tx) error) error {
	const maxRetries = 3
	var err error

	for attempt := 0; attempt < maxRetries; attempt++ {
		err = runImmediateTx(ctx, db, fn)
		if err == nil {
			return nil
		}
		if !isSQLiteBusy(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 50 * time.Millisecond):
		}
	}
	return err
}

func runImmediateTx(ctx context.Context, db *sql.DB, fn func(tx *sql.Tx) error) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}

	tx, err := conn.BeginTx(ctx, nil)
	// Catatan: pada sebagian driver SQLite, BEGIN IMMEDIATE dilakukan langsung via conn.
	// Jika driver tidak mendukung nested BeginTx setelah BEGIN IMMEDIATE,
	// gunakan conn secara langsung atau tx wrapper.
	if err != nil {
		_, _ = conn.ExecContext(ctx, "ROLLBACK")
		return err
	}

	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func isSQLiteBusy(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "sqlite_busy") || strings.Contains(msg, "database is locked")
}