package repository

import (
	"context"
	"database/sql"
	"errors"
)

var (
	ErrUnitNotAvailable = errors.New("unit tidak tersedia untuk dipinjam")
	ErrLoanQuotaReached = errors.New("batas peminjaman aktif anggota tercapai")
)

type LoanRepo struct {
	db *sql.DB
}

func NewLoanRepo(db *sql.DB) *LoanRepo {
	return &LoanRepo{db: db}
}

// CountActiveLoansByBorrower menghitung peminjaman aktif (pending, approved, handed_over) di suatu ruang.
func (r *LoanRepo) CountActiveLoansByBorrower(ctx context.Context, tx *sql.Tx, roomID, borrowerID int64) (int, error) {
	const q = `
		SELECT COUNT(*)
		FROM loans
		WHERE room_id = ? AND borrower_id = ?
		  AND status IN ('pending', 'approved', 'handed_over')`
	var count int
	err := tx.QueryRowContext(ctx, q, roomID, borrowerID).Scan(&count)
	return count, err
}

// TransitionUnitStatus mengubah status unit secara atomik dan mencatat riwayat status.
func (r *LoanRepo) TransitionUnitStatus(
	ctx context.Context,
	tx *sql.Tx,
	unitID int64,
	expectedOldStatus string,
	newStatus string,
	changedBy int64,
	loanID *int64,
	reason string,
) error {
	const updateQ = `
		UPDATE item_units
		SET availability_status = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ? AND availability_status = ?`
	res, err := tx.ExecContext(ctx, updateQ, newStatus, unitID, expectedOldStatus)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrUnitNotAvailable
	}

	const logQ = `
		INSERT INTO item_unit_status_logs (item_unit_id, old_status, new_status, changed_by, loan_id, reason)
		VALUES (?, ?, ?, ?, ?, ?)`
	_, err = tx.ExecContext(ctx, logQ, unitID, expectedOldStatus, newStatus, changedBy, loanID, reason)
	return err
}