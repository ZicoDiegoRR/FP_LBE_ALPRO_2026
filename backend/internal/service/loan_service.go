package service

import (
	"context"
	"database/sql"
	"errors"
	"pmo/backend/internal/repository"
)

var (
	ErrForbidden          = errors.New("tidak memiliki izin akses")
	ErrHasActiveLoans     = errors.New("tidak dapat keluar ruang saat masih memiliki peminjaman aktif")
	ErrLeaveDisabled      = errors.New("penyedia ruang menonaktifkan fitur keluar mandiri")
	ErrLeavePDFRequired   = errors.New("pengajuan keluar ruang mewajibkan unggahan berkas PDF")
	ErrRoomQuotaExceeded  = errors.New("maksimal 3 ruang tercapai untuk peminjam")
)

type LoanService struct {
	db       *sql.DB
	loanRepo *repository.LoanRepo
}

func NewLoanService(db *sql.DB, loanRepo *repository.LoanRepo) *LoanService {
	return &LoanService{db: db, loanRepo: loanRepo}
}

// ApproveLoan menyetujui peminjaman dan mereservasi seluruh unit secara atomik dalam satu transaksi.
func (s *LoanService) ApproveLoan(ctx context.Context, providerID, loanID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var roomID, ownerID, borrowerID int64
	var status string
	var maxActiveLoans int
	err = tx.QueryRowContext(ctx, `
		SELECT l.room_id, r.owner_id, l.borrower_id, l.status, r.max_active_loans_per_member
		FROM loans l
		JOIN rooms r ON r.id = l.room_id
		WHERE l.id = ?`, loanID).Scan(&roomID, &ownerID, &borrowerID, &status, &maxActiveLoans)
	if err != nil {
		return err
	}
	if ownerID != providerID {
		return ErrForbidden
	}
	if status != "pending" {
		return errors.New("hanya peminjaman berstatus pending yang dapat disetujui")
	}

	// Validasi batas peminjaman aktif (tidak termasuk dirinya sendiri jika status sudah pending, gunakan > max)
	activeCount, err := s.loanRepo.CountActiveLoansByBorrower(ctx, tx, roomID, borrowerID)
	if err != nil {
		return err
	}
	if activeCount > maxActiveLoans {
		return repository.ErrLoanQuotaReached
	}

	// Ambil semua unit pada loan_items
	rows, err := tx.QueryContext(ctx, `SELECT item_unit_id FROM loan_items WHERE loan_id = ?`, loanID)
	if err != nil {
		return err
	}
	var unitIDs []int64
	for rows.Next() {
		var uid sql.NullInt64
		if err := rows.Scan(&uid); err != nil {
			rows.Close()
			return err
		}
		if uid.Valid {
			unitIDs = append(unitIDs, uid.Int64)
		}
	}
	rows.Close()

	// Reservasi setiap unit secara atomik (cegah peminjaman ganda)
	for _, unitID := range unitIDs {
		if err := s.loanRepo.TransitionUnitStatus(
			ctx, tx, unitID, "available", "reserved", providerID, &loanID, "Reservasi persetujuan peminjaman",
		); err != nil {
			return err
		}
	}

	_, err = tx.ExecContext(ctx, `
		UPDATE loans
		SET status = 'approved', reviewed_by = ?, reviewed_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now'),
		    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?`, providerID, loanID)
	if err != nil {
		return err
	}

	return tx.Commit()
}