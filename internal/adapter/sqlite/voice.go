package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
)

const voiceColumns = `seq, contact_id, group_id, message_id, approval_id, scenario, channel, original, text, reason, note, kind, source, via, said, created_at`

func scanVoice(row interface{ Scan(...any) error }) (*domain.VoiceCorrection, error) {
	var v domain.VoiceCorrection
	if err := row.Scan(&v.Seq, &v.Contact, &v.Group, &v.MessageID, &v.ApprovalID, &v.Scenario, &v.Channel, &v.Original, &v.Text,
		&v.Reason, &v.Note, &v.Kind, &v.Source, &v.Via, &v.Said, &v.CreatedAt); err != nil {
		return nil, err
	}
	v.ID = domain.VoiceCorrectionID(v.Seq)
	return &v, nil
}

// AddVoiceCorrection stores a correction and trims its contact or group to
// the newest domain.MaxVoicePerTarget.
func (s *Store) AddVoiceCorrection(ctx context.Context, v domain.VoiceCorrection) (*domain.VoiceCorrection, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	out, err := insertVoiceCorrection(ctx, tx, v)
	if err != nil {
		return nil, err
	}
	return out, tx.Commit()
}

func insertVoiceCorrection(ctx context.Context, tx *sql.Tx, v domain.VoiceCorrection) (*domain.VoiceCorrection, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO voice_corrections(contact_id, group_id, message_id, approval_id, scenario, channel, original, text, reason, note, kind, source, via, said, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		v.Contact, v.Group, v.MessageID, v.ApprovalID, v.Scenario, v.Channel, v.Original, v.Text, v.Reason, v.Note, v.Kind, v.Source, v.Via, v.Said, v.CreatedAt)
	if err != nil {
		return nil, err
	}
	v.Seq, err = res.LastInsertId()
	if err != nil {
		return nil, err
	}
	v.ID = domain.VoiceCorrectionID(v.Seq)
	if _, err := tx.ExecContext(ctx, `DELETE FROM voice_corrections WHERE contact_id = ? AND group_id = ? AND seq NOT IN
		(SELECT seq FROM voice_corrections WHERE contact_id = ? AND group_id = ? ORDER BY seq DESC LIMIT ?)`,
		v.Contact, v.Group, v.Contact, v.Group, domain.MaxVoicePerTarget); err != nil {
		return nil, err
	}
	return &v, nil
}

func voiceWhere(f domain.VoiceFilter, withKind bool) (string, []any) {
	var conds []string
	var args []any
	if f.ID != "" {
		var seq int64
		if _, err := fmt.Sscanf(f.ID, "vc_%d", &seq); err != nil || domain.VoiceCorrectionID(seq) != f.ID {
			seq = -1
		}
		conds, args = append(conds, "seq = ?"), append(args, seq)
	}
	if f.Contact != "" {
		conds, args = append(conds, "contact_id = ?"), append(args, f.Contact)
	}
	if f.Group != "" {
		conds, args = append(conds, "group_id = ?"), append(args, f.Group)
	}
	if withKind && f.Kind != "" {
		conds, args = append(conds, "kind = ?"), append(args, f.Kind)
	}
	if len(conds) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

// ListVoiceCorrections lists corrections, newest first.
func (s *Store) ListVoiceCorrections(ctx context.Context, f domain.VoiceFilter) ([]domain.VoiceCorrection, error) {
	where, args := voiceWhere(f, true)
	q := `SELECT ` + voiceColumns + ` FROM voice_corrections` + where + ` ORDER BY seq DESC`
	if f.Limit > 0 {
		q += fmt.Sprintf(" LIMIT %d", f.Limit)
	}
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.VoiceCorrection{}
	for rows.Next() {
		v, err := scanVoice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, rows.Err()
}

// UpdateVoiceCorrection sets kind and reason.
func (s *Store) UpdateVoiceCorrection(ctx context.Context, id, kind, reason string) (*domain.VoiceCorrection, error) {
	where, args := voiceWhere(domain.VoiceFilter{ID: id}, false)
	if _, err := s.DB.ExecContext(ctx, `UPDATE voice_corrections SET kind = ?, reason = ?`+where, append([]any{kind, reason}, args...)...); err != nil {
		return nil, err
	}
	v, err := scanVoice(s.DB.QueryRowContext(ctx, `SELECT `+voiceColumns+` FROM voice_corrections`+where, args...))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return v, err
}

// RefreshVoiceCorrection updates a correction with a repeat of it.
func (s *Store) RefreshVoiceCorrection(ctx context.Context, id string, v domain.VoiceCorrection) (*domain.VoiceCorrection, error) {
	where, args := voiceWhere(domain.VoiceFilter{ID: id}, false)
	if _, err := s.DB.ExecContext(ctx, `UPDATE voice_corrections SET reason = ?, note = ?, kind = ?, via = ?, said = ?, created_at = ?`+where,
		append([]any{v.Reason, v.Note, v.Kind, v.Via, v.Said, v.CreatedAt}, args...)...); err != nil {
		return nil, err
	}
	out, err := scanVoice(s.DB.QueryRowContext(ctx, `SELECT `+voiceColumns+` FROM voice_corrections`+where, args...))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return out, err
}

// DeleteVoiceCorrections deletes what the filter selects.
func (s *Store) DeleteVoiceCorrections(ctx context.Context, f domain.VoiceFilter) (int, error) {
	where, args := voiceWhere(f, false)
	res, err := s.DB.ExecContext(ctx, `DELETE FROM voice_corrections`+where, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}
