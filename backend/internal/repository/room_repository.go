package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"pmo/backend/internal/database"
	"pmo/backend/internal/model"
)

var (
	ErrRoomExists       = errors.New("provider sudah memiliki ruang")
	ErrRoomFull         = errors.New("kapasitas anggota ruang sudah penuh")
	ErrMaxRoomsReached  = errors.New("borrower maksimal memiliki 3 ruang (termasuk pengajuan pending)")
	ErrActiveLoansExist = errors.New("tidak dapat keluar ruang karena masih memiliki pinjaman aktif")
	ErrAlreadyMember    = errors.New("sudah menjadi anggota atau memiliki pengajuan pending di ruang ini")
)

type RoomRepository struct {
	db *sql.DB
}

func NewRoomRepository(db *sql.DB) *RoomRepository {
	return &RoomRepository{db: db}
}

func (r *RoomRepository) CreateRoom(ctx context.Context, room *model.Room, schemaJSON string) (int64, error) {
	var roomID int64
	err := database.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		allowLeave := 1
		if room.LeaveMode == "disabled" {
			allowLeave = 0
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO rooms (
				owner_id, name, description, code, max_members,
				max_active_loans_per_member, allow_member_leave, leave_mode,
				membership_form_schema, photo_key, photo_mime
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			room.OwnerID, room.Name, room.Description, room.Code, room.MaxMembers,
			room.MaxActiveLoansPerMember, allowLeave, room.LeaveMode,
			schemaJSON, room.PhotoKey, room.PhotoMime,
		)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "unique") {
				return ErrRoomExists
			}
			return err
		}
		roomID, err = res.LastInsertId()
		if err != nil {
			return err
		}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO room_form_versions (room_id, version, schema_json, is_active)
			VALUES (?, 1, ?, 1)`, roomID, schemaJSON)
		return err
	})
	return roomID, err
}

func (r *RoomRepository) GetRoomByOwner(ctx context.Context, ownerID int64) (*model.Room, error) {
	return r.scanRoom(ctx, `WHERE r.owner_id = ?`, ownerID)
}

func (r *RoomRepository) GetRoomByID(ctx context.Context, roomID int64) (*model.Room, error) {
	return r.scanRoom(ctx, `WHERE r.id = ?`, roomID)
}

func (r *RoomRepository) GetRoomByCode(ctx context.Context, code string) (*model.Room, error) {
	return r.scanRoom(ctx, `WHERE r.code = ?`, code)
}

func (r *RoomRepository) scanRoom(ctx context.Context, where string, arg any) (*model.Room, error) {
	q := `
		SELECT r.id, r.owner_id, r.name, r.description, r.code, r.max_members,
		       r.max_active_loans_per_member, r.leave_mode, r.photo_key, r.photo_mime,
		       r.membership_form_schema, r.created_at,
		       COALESCE((SELECT id FROM room_form_versions WHERE room_id = r.id AND is_active = 1 LIMIT 1), 0),
		       (SELECT COUNT(*) FROM memberships WHERE room_id = r.id AND status = 'active')
		FROM rooms r ` + where

	var rm model.Room
	var schemaStr string
	err := r.db.QueryRowContext(ctx, q, arg).Scan(
		&rm.ID, &rm.OwnerID, &rm.Name, &rm.Description, &rm.Code, &rm.MaxMembers,
		&rm.MaxActiveLoansPerMember, &rm.LeaveMode, &rm.PhotoKey, &rm.PhotoMime,
		&schemaStr, &rm.CreatedAt, &rm.ActiveFormVersionID, &rm.ActiveMemberCount,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rm.HasPhoto = rm.PhotoKey != ""
	_ = json.Unmarshal([]byte(schemaStr), &rm.FormSchema)
	return &rm, nil
}

func (r *RoomRepository) UpdateRoomSettings(ctx context.Context, ownerID int64, name, desc string, maxMembers, maxLoans int, leaveMode string) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE rooms
		SET name = ?, description = ?, max_members = ?, max_active_loans_per_member = ?,
		    leave_mode = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE owner_id = ?`,
		name, desc, maxMembers, maxLoans, leaveMode, ownerID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *RoomRepository) UpdateRoomPhoto(ctx context.Context, roomID int64, photoKey, photoMime string) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE rooms
		SET photo_key = ?, photo_mime = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?`,
		photoKey, photoMime, roomID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *RoomRepository) PublishFormVersion(ctx context.Context, ownerID int64, schemaJSON string) error {
	return database.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		var roomID int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM rooms WHERE owner_id = ?`, ownerID).Scan(&roomID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}

		var nextVer int
		_ = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) + 1 FROM room_form_versions WHERE room_id = ?`, roomID).Scan(&nextVer)

		if _, err := tx.ExecContext(ctx, `UPDATE room_form_versions SET is_active = 0 WHERE room_id = ? AND is_active = 1`, roomID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO room_form_versions (room_id, version, schema_json, is_active)
			VALUES (?, ?, ?, 1)`, roomID, nextVer, schemaJSON); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `
			UPDATE rooms SET membership_form_schema = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
			WHERE id = ?`, schemaJSON, roomID)
		return err
	})
}

func (r *RoomRepository) SaveStoredFile(ctx context.Context, uploaderID, roomID int64, origName, storageKey, mimeType string, size int64) (int64, error) {
	res, err := r.db.ExecContext(ctx, `
		INSERT INTO stored_files (uploader_id, room_id, original_name, storage_key, mime_type, size_bytes)
		VALUES (?, ?, ?, ?, ?, ?)`,
		uploaderID, roomID, origName, storageKey, mimeType, size,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (r *RoomRepository) GetStoredFileForAuth(ctx context.Context, fileID int64) (uploaderID, roomOwnerID int64, origName, storageKey, mimeType string, err error) {
	err = r.db.QueryRowContext(ctx, `
		SELECT sf.uploader_id, r.owner_id, sf.original_name, sf.storage_key, sf.mime_type
		FROM stored_files sf
		JOIN rooms r ON r.id = sf.room_id
		WHERE sf.id = ?`, fileID).Scan(&uploaderID, &roomOwnerID, &origName, &storageKey, &mimeType)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return
}

func (r *RoomRepository) ApplyToRoom(ctx context.Context, roomID, borrowerID, formVersionID int64, answersJSON string) (int64, error) {
	var appID int64
	err := database.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		var activeCount, pendingCount int
		_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE borrower_id = ? AND status = 'active'`, borrowerID).Scan(&activeCount)
		_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM membership_applications WHERE borrower_id = ? AND status = 'pending'`, borrowerID).Scan(&pendingCount)
		if activeCount+pendingCount >= 3 {
			return ErrMaxRoomsReached
		}

		var exists int
		_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE room_id = ? AND borrower_id = ? AND status = 'active'`, roomID, borrowerID).Scan(&exists)
		if exists > 0 {
			return ErrAlreadyMember
		}

		res, err := tx.ExecContext(ctx, `
			INSERT INTO membership_applications (room_id, borrower_id, status, answers_json, form_version_id)
			VALUES (?, ?, 'pending', ?, ?)`,
			roomID, borrowerID, answersJSON, formVersionID,
		)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "unique") {
				return ErrAlreadyMember
			}
			return err
		}
		appID, err = res.LastInsertId()
		return err
	})
	return appID, err
}

func (r *RoomRepository) ListApplicationsByRoom(ctx context.Context, roomID int64) ([]model.MembershipApplication, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT ma.id, ma.room_id, ma.borrower_id, u.email, COALESCE(p.full_name, ''),
		       ma.status, ma.answers_json, ma.review_note, ma.created_at
		FROM membership_applications ma
		JOIN users u ON u.id = ma.borrower_id
		LEFT JOIN profiles p ON p.user_id = ma.borrower_id
		WHERE ma.room_id = ?
		ORDER BY ma.id DESC`, roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.MembershipApplication
	for rows.Next() {
		var a model.MembershipApplication
		if err := rows.Scan(&a.ID, &a.RoomID, &a.BorrowerID, &a.BorrowerEmail, &a.BorrowerName, &a.Status, &a.AnswersJSON, &a.ReviewNote, &a.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

func (r *RoomRepository) ApproveApplication(ctx context.Context, appID, providerID int64) error {
	return database.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		var roomID, ownerID, borrowerID int64
		var status string
		var maxMembers int
		err := tx.QueryRowContext(ctx, `
			SELECT ma.room_id, r.owner_id, ma.borrower_id, ma.status, r.max_members
			FROM membership_applications ma
			JOIN rooms r ON r.id = ma.room_id
			WHERE ma.id = ?`, appID).Scan(&roomID, &ownerID, &borrowerID, &status, &maxMembers)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if ownerID != providerID {
			return errors.New("forbidden")
		}
		if status != "pending" {
			return errors.New("pengajuan tidak berstatus pending")
		}

		var currentMembers int
		_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE room_id = ? AND status = 'active'`, roomID).Scan(&currentMembers)
		if currentMembers >= maxMembers {
			return ErrRoomFull
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE membership_applications
			SET status = 'approved', reviewed_by = ?, reviewed_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now'),
			    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
			WHERE id = ?`, providerID, appID); err != nil {
			return err
		}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO memberships (room_id, borrower_id, application_id, status)
			VALUES (?, ?, ?, 'active')`, roomID, borrowerID, appID)
		return err
	})
}

func (r *RoomRepository) RejectApplication(ctx context.Context, appID, providerID int64, note string) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE membership_applications
		SET status = 'rejected', reviewed_by = ?, reviewed_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now'),
		    review_note = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ? AND status = 'pending'
		  AND room_id IN (SELECT id FROM rooms WHERE owner_id = ?)`,
		providerID, note, appID, providerID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *RoomRepository) ListActiveMembersByRoom(ctx context.Context, roomID int64) ([]model.Membership, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT m.id, m.room_id, m.borrower_id, u.email, COALESCE(p.full_name, ''), m.status, m.joined_at
		FROM memberships m
		JOIN users u ON u.id = m.borrower_id
		LEFT JOIN profiles p ON p.user_id = m.borrower_id
		WHERE m.room_id = ? AND m.status = 'active'
		ORDER BY m.id DESC`, roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.Membership
	for rows.Next() {
		var m model.Membership
		if err := rows.Scan(&m.ID, &m.RoomID, &m.BorrowerID, &m.BorrowerEmail, &m.BorrowerName, &m.Status, &m.JoinedAt); err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

func (r *RoomRepository) GetBorrowerDashboard(ctx context.Context, borrowerID int64) (*model.BorrowerDashboard, error) {
	dash := &model.BorrowerDashboard{}

	// 1. Ruang aktif
	mRows, err := r.db.QueryContext(ctx, `
		SELECT m.id, m.room_id, r.name, r.code, r.leave_mode, m.borrower_id, m.status, m.joined_at
		FROM memberships m
		JOIN rooms r ON r.id = m.room_id
		WHERE m.borrower_id = ? AND m.status = 'active'
		ORDER BY m.id DESC`, borrowerID)
	if err != nil {
		return nil, err
	}
	for mRows.Next() {
		var m model.Membership
		if err := mRows.Scan(&m.ID, &m.RoomID, &m.RoomName, &m.RoomCode, &m.LeaveMode, &m.BorrowerID, &m.Status, &m.JoinedAt); err != nil {
			mRows.Close()
			return nil, err
		}
		dash.ActiveMemberships = append(dash.ActiveMemberships, m)
	}
	mRows.Close()

	// 2. Pengajuan gabung HANYA yang masih pending (ditolak tidak ditampilkan di dashboard Borrower)
	aRows, err := r.db.QueryContext(ctx, `
		SELECT ma.id, ma.room_id, r.name, r.code, ma.borrower_id, ma.status, ma.answers_json, ma.created_at
		FROM membership_applications ma
		JOIN rooms r ON r.id = ma.room_id
		WHERE ma.borrower_id = ? AND ma.status = 'pending'
		ORDER BY ma.id DESC`, borrowerID)
	if err != nil {
		return nil, err
	}
	for aRows.Next() {
		var a model.MembershipApplication
		if err := aRows.Scan(&a.ID, &a.RoomID, &a.RoomName, &a.RoomCode, &a.BorrowerID, &a.Status, &a.AnswersJSON, &a.CreatedAt); err != nil {
			aRows.Close()
			return nil, err
		}
		dash.PendingApplications = append(dash.PendingApplications, a)
	}
	aRows.Close()

	// 3. Permintaan keluar yang masih pending
	lRows, err := r.db.QueryContext(ctx, `
		SELECT lr.id, lr.membership_id, lr.room_id, r.name, lr.borrower_id, lr.reason, lr.status, lr.created_at
		FROM leave_requests lr
		JOIN rooms r ON r.id = lr.room_id
		WHERE lr.borrower_id = ? AND lr.status = 'pending'
		ORDER BY lr.id DESC`, borrowerID)
	if err != nil {
		return nil, err
	}
	for lRows.Next() {
		var l model.LeaveRequest
		if err := lRows.Scan(&l.ID, &l.MembershipID, &l.RoomID, &l.RoomName, &l.BorrowerID, &l.Reason, &l.Status, &l.CreatedAt); err != nil {
			lRows.Close()
			return nil, err
		}
		dash.PendingLeaves = append(dash.PendingLeaves, l)
	}
	lRows.Close()

	return dash, nil
}

func (r *RoomRepository) LeaveOrRequestLeave(ctx context.Context, roomID, borrowerID int64, reason string) (status string, err error) {
	err = database.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		var membershipID int64
		var leaveMode string
		err := tx.QueryRowContext(ctx, `
			SELECT m.id, r.leave_mode
			FROM memberships m
			JOIN rooms r ON r.id = m.room_id
			WHERE m.room_id = ? AND m.borrower_id = ? AND m.status = 'active'`,
			roomID, borrowerID,
		).Scan(&membershipID, &leaveMode)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}

		var activeLoans int
		_ = tx.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM loans
			WHERE room_id = ? AND borrower_id = ? AND status IN ('pending', 'approved', 'handed_over')`,
			roomID, borrowerID,
		).Scan(&activeLoans)
		if activeLoans > 0 {
			return ErrActiveLoansExist
		}

		if leaveMode == "approval" {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO leave_requests (membership_id, room_id, borrower_id, reason, status)
				VALUES (?, ?, ?, ?, 'pending')`,
				membershipID, roomID, borrowerID, reason,
			)
			if err != nil {
				if strings.Contains(strings.ToLower(err.Error()), "unique") {
					return errors.New("permintaan keluar sudah diajukan dan menunggu persetujuan")
				}
				return err
			}
			status = "pending"
			return nil
		}

		_, err = tx.ExecContext(ctx, `
			UPDATE memberships
			SET status = 'left', left_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now'),
			    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
			WHERE id = ?`, membershipID)
		status = "left"
		return err
	})
	return status, err
}

func (r *RoomRepository) ListLeaveRequestsByRoom(ctx context.Context, roomID int64) ([]model.LeaveRequest, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT lr.id, lr.membership_id, lr.room_id, lr.borrower_id, u.email, lr.reason, lr.status, lr.created_at
		FROM leave_requests lr
		JOIN users u ON u.id = lr.borrower_id
		WHERE lr.room_id = ? AND lr.status = 'pending'
		ORDER BY lr.id DESC`, roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.LeaveRequest
	for rows.Next() {
		var l model.LeaveRequest
		if err := rows.Scan(&l.ID, &l.MembershipID, &l.RoomID, &l.BorrowerID, &l.BorrowerEmail, &l.Reason, &l.Status, &l.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, l)
	}
	return list, rows.Err()
}

func (r *RoomRepository) ReviewLeaveRequest(ctx context.Context, reqID, providerID int64, approve bool) error {
	return database.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		var membershipID, roomID, ownerID, borrowerID int64
		var status string
		err := tx.QueryRowContext(ctx, `
			SELECT lr.membership_id, lr.room_id, r.owner_id, lr.borrower_id, lr.status
			FROM leave_requests lr
			JOIN rooms r ON r.id = lr.room_id
			WHERE lr.id = ?`, reqID).Scan(&membershipID, &roomID, &ownerID, &borrowerID, &status)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if ownerID != providerID {
			return errors.New("forbidden")
		}
		if status != "pending" {
			return errors.New("permintaan keluar tidak berstatus pending")
		}

		newStatus := "rejected"
		if approve {
			var activeLoans int
			_ = tx.QueryRowContext(ctx, `
				SELECT COUNT(*) FROM loans
				WHERE room_id = ? AND borrower_id = ? AND status IN ('pending', 'approved', 'handed_over')`,
				roomID, borrowerID,
			).Scan(&activeLoans)
			if activeLoans > 0 {
				return ErrActiveLoansExist
			}
			newStatus = "approved"
			if _, err := tx.ExecContext(ctx, `
				UPDATE memberships
				SET status = 'left', left_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now'),
				    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
				WHERE id = ?`, membershipID); err != nil {
				return err
			}
		}

		_, err = tx.ExecContext(ctx, `
			UPDATE leave_requests
			SET status = ?, reviewed_by = ?, reviewed_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
			WHERE id = ?`, newStatus, providerID, reqID)
		return err
	})
}

func (r *RoomRepository) CreateItemWithUnits(ctx context.Context, roomID int64, name, code, desc string, unitCount int) (int64, error) {
	var itemID int64
	err := database.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO items (room_id, name, code, description, status)
			VALUES (?, ?, ?, ?, 'active')`, roomID, name, code, desc)
		if err != nil {
			return err
		}
		itemID, err = res.LastInsertId()
		if err != nil {
			return err
		}
		for i := 1; i <= unitCount; i++ {
			uCode := fmt.Sprintf("%s-%02d", code, i)
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO item_units (item_id, unit_code, condition_status, availability_status)
				VALUES (?, ?, 'good', 'available')`, itemID, uCode); err != nil {
				return err
			}
		}
		return nil
	})
	return itemID, err
}

func (r *RoomRepository) ListItemsByRoom(ctx context.Context, roomID int64) ([]model.Item, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT i.id, i.room_id, i.name, i.code, i.description, i.status,
		       (SELECT COUNT(*) FROM item_units u WHERE u.item_id = i.id),
		       (SELECT COUNT(*) FROM item_units u WHERE u.item_id = i.id AND u.availability_status = 'available')
		FROM items i
		WHERE i.room_id = ? AND i.status = 'active'
		ORDER BY i.id DESC`, roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.Item
	for rows.Next() {
		var it model.Item
		if err := rows.Scan(&it.ID, &it.RoomID, &it.Name, &it.Code, &it.Description, &it.Status, &it.TotalUnits, &it.AvailableUnits); err != nil {
			return nil, err
		}
		list = append(list, it)
	}
	return list, rows.Err()
}

func (r *RoomRepository) CreateLoanForItem(ctx context.Context, roomID, borrowerID, itemID int64, purpose, startAt, dueAt string) (int64, error) {
	var loanID int64
	err := database.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		var activeMem int
		_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE room_id = ? AND borrower_id = ? AND status = 'active'`, roomID, borrowerID).Scan(&activeMem)
		if activeMem == 0 {
			return errors.New("hanya anggota aktif ruang yang dapat mengajukan peminjaman")
		}

		var maxLoans int
		_ = tx.QueryRowContext(ctx, `SELECT max_active_loans_per_member FROM rooms WHERE id = ?`, roomID).Scan(&maxLoans)
		var activeLoans int
		_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM loans WHERE room_id = ? AND borrower_id = ? AND status IN ('pending','approved','handed_over')`, roomID, borrowerID).Scan(&activeLoans)
		if activeLoans >= maxLoans {
			return ErrLoanQuotaReached
		}

		var unitID int64
		err := tx.QueryRowContext(ctx, `
			SELECT id FROM item_units
			WHERE item_id = ? AND availability_status = 'available'
			ORDER BY id ASC LIMIT 1`, itemID).Scan(&unitID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrUnitNotAvailable
		}
		if err != nil {
			return err
		}

		res, err := tx.ExecContext(ctx, `
			INSERT INTO loans (room_id, borrower_id, status, purpose, requested_start_at, requested_due_at)
			VALUES (?, ?, 'pending', ?, ?, ?)`,
			roomID, borrowerID, purpose, startAt, dueAt,
		)
		if err != nil {
			return err
		}
		loanID, err = res.LastInsertId()
		if err != nil {
			return err
		}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO loan_items (loan_id, item_id, item_unit_id, quantity)
			VALUES (?, ?, ?, 1)`, loanID, itemID, unitID)
		return err
	})
	return loanID, err
}

func (r *RoomRepository) ListLoansByRoom(ctx context.Context, roomID int64) ([]model.Loan, error) {
	return r.queryLoans(ctx, `WHERE l.room_id = ?`, roomID)
}

func (r *RoomRepository) ListLoansByBorrower(ctx context.Context, borrowerID int64) ([]model.Loan, error) {
	return r.queryLoans(ctx, `WHERE l.borrower_id = ?`, borrowerID)
}

func (r *RoomRepository) queryLoans(ctx context.Context, where string, arg any) ([]model.Loan, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT l.id, l.room_id, r.name, l.borrower_id, u.email,
		       COALESCE(i.name, ''), COALESCE(iu.unit_code, ''),
		       l.status, l.purpose, l.requested_start_at, l.requested_due_at, l.created_at
		FROM loans l
		JOIN rooms r ON r.id = l.room_id
		JOIN users u ON u.id = l.borrower_id
		LEFT JOIN loan_items li ON li.loan_id = l.id
		LEFT JOIN items i ON i.id = li.item_id
		LEFT JOIN item_units iu ON iu.id = li.item_unit_id
		`+where+` ORDER BY l.id DESC`, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.Loan
	for rows.Next() {
		var ln model.Loan
		if err := rows.Scan(
			&ln.ID, &ln.RoomID, &ln.RoomName, &ln.BorrowerID, &ln.BorrowerEmail,
			&ln.ItemName, &ln.UnitCode, &ln.Status, &ln.Purpose,
			&ln.RequestedStartAt, &ln.RequestedDueAt, &ln.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, ln)
	}
	return list, rows.Err()
}

func (r *RoomRepository) TransitionLoan(ctx context.Context, loanID, providerID int64, action string) error {
	return database.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		var ownerID int64
		var status string
		var unitID sql.NullInt64
		err := tx.QueryRowContext(ctx, `
			SELECT r.owner_id, l.status, li.item_unit_id
			FROM loans l
			JOIN rooms r ON r.id = l.room_id
			LEFT JOIN loan_items li ON li.loan_id = l.id
			WHERE l.id = ? LIMIT 1`, loanID).Scan(&ownerID, &status, &unitID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if ownerID != providerID {
			return errors.New("forbidden")
		}

		switch action {
		case "reject":
			if status != "pending" {
				return errors.New("hanya pengajuan pending yang dapat ditolak")
			}
			_, err = tx.ExecContext(ctx, `UPDATE loans SET status = 'rejected', reviewed_by = ?, reviewed_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`, providerID, loanID)
			return err
		case "handover":
			if status != "approved" {
				return errors.New("hanya peminjaman approved yang dapat diserahkan")
			}
			if unitID.Valid {
				if _, err := tx.ExecContext(ctx, `UPDATE item_units SET availability_status = 'borrowed' WHERE id = ? AND availability_status = 'reserved'`, unitID.Int64); err != nil {
					return err
				}
			}
			_, err = tx.ExecContext(ctx, `UPDATE loans SET status = 'handed_over', handed_over_by = ?, handed_over_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`, providerID, loanID)
			return err
		case "return":
			if status != "handed_over" {
				return errors.New("hanya peminjaman handed_over yang dapat dikembalikan")
			}
			if unitID.Valid {
				if _, err := tx.ExecContext(ctx, `UPDATE item_units SET availability_status = 'available' WHERE id = ?`, unitID.Int64); err != nil {
					return err
				}
			}
			_, err = tx.ExecContext(ctx, `UPDATE loans SET status = 'returned', returned_by = ?, returned_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`, providerID, loanID)
			return err
		default:
			return errors.New("aksi peminjaman tidak dikenal")
		}
	})
}
