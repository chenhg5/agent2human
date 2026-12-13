package sqlite

import (
	"context"
	"database/sql"

	"github.com/chenhg5/agent2human/internal/domain"
)

const approvalColumns = `id, check_id, created_at, note, text, status, decided_by, decided_at, reason, final_text, COALESCE(final_check_id, 0), decided_via, said`

func scanApproval(row interface{ Scan(...any) error }) (*domain.Approval, error) {
	var a domain.Approval
	var check, final int64
	err := row.Scan(&a.Seq, &check, &a.CreatedAt, &a.Note, &a.Text, &a.Status, &a.DecidedBy, &a.DecidedAt, &a.Reason, &a.FinalText, &final, &a.DecidedVia, &a.Said)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	a.ID, a.CheckID = domain.ApprovalID(a.Seq), domain.CheckID(check)
	if final > 0 {
		a.FinalCheckID = domain.CheckID(final)
	}
	return &a, nil
}

// SaveApproval stores a new pending approval for its check and fills in
// ID and CreatedAt; a check that has one already returns that one.
func (s *Store) SaveApproval(ctx context.Context, a *domain.Approval) (*domain.Approval, error) {
	check, ok := domain.ParseSeq("ck", a.CheckID)
	if !ok {
		return nil, sql.ErrNoRows
	}
	if have, err := scanApproval(s.DB.QueryRowContext(ctx, `SELECT `+approvalColumns+` FROM approvals WHERE check_id = ?`, check)); err != nil || have != nil {
		return have, err
	}
	if a.CreatedAt == "" {
		a.CreatedAt = now()
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO approvals(check_id, created_at, note, text, status) VALUES (?, ?, ?, ?, 'pending')`, check, a.CreatedAt, a.Note, a.Text)
	if err != nil {
		return nil, err
	}
	a.Seq, _ = res.LastInsertId()
	a.ID, a.Status = domain.ApprovalID(a.Seq), "pending"
	return a, nil
}

// GetApproval returns the approval with this id (ap_0001), or nil.
func (s *Store) GetApproval(ctx context.Context, id string) (*domain.Approval, error) {
	seq, ok := domain.ParseSeq("ap", id)
	if !ok {
		return nil, nil
	}
	return scanApproval(s.DB.QueryRowContext(ctx, `SELECT `+approvalColumns+` FROM approvals WHERE id = ?`, seq))
}

// ApprovalForCheck returns the approval of a check (as requested, or as
// the check of an edited text), or nil.
func (s *Store) ApprovalForCheck(ctx context.Context, checkID string) (*domain.Approval, error) {
	seq, ok := domain.ParseSeq("ck", checkID)
	if !ok {
		return nil, nil
	}
	return scanApproval(s.DB.QueryRowContext(ctx, `SELECT `+approvalColumns+` FROM approvals WHERE check_id = ? OR final_check_id = ? ORDER BY id DESC LIMIT 1`, seq, seq))
}

// ListApprovals returns approvals with status ("" for all), newest first.
func (s *Store) ListApprovals(ctx context.Context, status string) ([]domain.Approval, error) {
	out := []domain.Approval{}
	err := each(ctx, s.DB, `SELECT `+approvalColumns+` FROM approvals WHERE ? = '' OR status = ? ORDER BY id DESC`, func(rows *sql.Rows) error {
		a, err := scanApproval(rows)
		if err == nil {
			out = append(out, *a)
		}
		return err
	}, status, status)
	return out, err
}

// DecideApproval records the user's decision on a pending approval; it
// returns false when the approval is not pending (any more).
func (s *Store) DecideApproval(ctx context.Context, a *domain.Approval) (bool, error) {
	return writeApprovalDecision(ctx, s.DB, a)
}

func writeApprovalDecision(ctx context.Context, db relationshipWriter, a *domain.Approval) (bool, error) {
	var final any
	if seq, ok := domain.ParseSeq("ck", a.FinalCheckID); ok {
		final = seq
	}
	res, err := db.ExecContext(ctx, `UPDATE approvals SET status = ?, decided_by = ?, decided_at = ?, reason = ?, final_text = ?, final_check_id = ?, decided_via = ?, said = ?
		WHERE id = ? AND status = 'pending'`, a.Status, a.DecidedBy, a.DecidedAt, a.Reason, a.FinalText, final, a.DecidedVia, a.Said, a.Seq)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}
