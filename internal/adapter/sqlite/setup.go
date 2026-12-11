package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/chenhg5/agent2human/internal/domain"
)

// SaveSetup replaces the current setup session and its candidates.
func (s *Store) SaveSetup(ctx context.Context, ss *domain.SetupSession, cands []domain.SetupCandidate) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{`DELETE FROM setup_candidates`, `DELETE FROM setup_sessions`} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	style := ""
	if ss.UserStyle != nil {
		raw, err := json.Marshal(ss.UserStyle)
		if err != nil {
			return err
		}
		style = string(raw)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO setup_sessions(id, status, sources_json, exclude_json, style_json, created_at, updated_at, applied_version, confirmed_at, confirmed_via, confirmed_said)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ss.ID, ss.Status, jsonList(ss.Sources), jsonList(ss.Exclude), style, ss.CreatedAt, ss.UpdatedAt, ss.AppliedVersion, ss.ConfirmedAt, ss.ConfirmedVia, ss.ConfirmedSaid); err != nil {
		return err
	}
	for i, c := range cands {
		raw, err := json.Marshal(c)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO setup_candidates(session_id, id, kind, status, position, contact_id, group_id, data_json) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			ss.ID, c.ID, c.Kind, c.Status, i, c.ContactID, c.GroupID, string(raw)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// LoadSetup returns the current setup session and its candidates.
func (s *Store) LoadSetup(ctx context.Context) (*domain.SetupSession, []domain.SetupCandidate, error) {
	var ss domain.SetupSession
	var sources, exclude, style string
	err := s.DB.QueryRowContext(ctx, `SELECT id, status, sources_json, exclude_json, style_json, created_at, updated_at, applied_version, confirmed_at, confirmed_via, confirmed_said
		FROM setup_sessions ORDER BY created_at DESC LIMIT 1`).
		Scan(&ss.ID, &ss.Status, &sources, &exclude, &style, &ss.CreatedAt, &ss.UpdatedAt, &ss.AppliedVersion, &ss.ConfirmedAt, &ss.ConfirmedVia, &ss.ConfirmedSaid)
	if err == sql.ErrNoRows {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	ss.Sources, ss.Exclude = nonNilList(strList(sources)), nonNilList(strList(exclude))
	if style != "" {
		ss.UserStyle = &domain.UserStyle{}
		if err := json.Unmarshal([]byte(style), ss.UserStyle); err != nil {
			return nil, nil, err
		}
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT data_json FROM setup_candidates WHERE session_id = ? ORDER BY position`, ss.ID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var cands []domain.SetupCandidate
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, nil, err
		}
		var c domain.SetupCandidate
		if err := json.Unmarshal([]byte(raw), &c); err != nil {
			return nil, nil, err
		}
		cands = append(cands, c)
	}
	err = rows.Err()
	return &ss, cands, err
}

// ResetSetup deletes every setup session and candidate.
func (s *Store) ResetSetup(ctx context.Context) error {
	for _, q := range []string{`DELETE FROM setup_candidates`, `DELETE FROM setup_sessions`} {
		if _, err := s.DB.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

func nonNilList(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l
}

// SaveGuessMarks replaces the marks of the contacts and groups given.
func (s *Store) SaveGuessMarks(ctx context.Context, marks []domain.GuessMark) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, m := range marks {
		if _, err := tx.ExecContext(ctx, `DELETE FROM guess_marks WHERE kind = ? AND id = ?`, m.Kind, m.ID); err != nil {
			return err
		}
		if len(m.Fields) == 0 {
			continue
		}
		fields, err := json.Marshal(m.Fields)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO guess_marks(kind, id, fields_json, evidence_json, candidate) VALUES (?, ?, ?, ?, ?)`,
			m.Kind, m.ID, string(fields), jsonList(m.Evidence), m.Candidate); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// GuessMarks returns every mark, by kind and id.
func (s *Store) GuessMarks(ctx context.Context) ([]domain.GuessMark, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT kind, id, fields_json, evidence_json, candidate FROM guess_marks ORDER BY kind, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.GuessMark
	for rows.Next() {
		var m domain.GuessMark
		var fields, evidence string
		if err := rows.Scan(&m.Kind, &m.ID, &fields, &evidence, &m.Candidate); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(fields), &m.Fields); err != nil {
			return nil, err
		}
		m.Evidence = nonNilList(strList(evidence))
		out = append(out, m)
	}
	return out, rows.Err()
}

// SaveStyleObserved stores style statistics for scope; nil deletes them.
func (s *Store) SaveStyleObserved(ctx context.Context, scope string, st *domain.UserStyle, at string) error {
	if st == nil {
		_, err := s.DB.ExecContext(ctx, `DELETE FROM style_observed WHERE scope = ?`, scope)
		return err
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO style_observed(scope, data_json, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(scope) DO UPDATE SET data_json = excluded.data_json, updated_at = excluded.updated_at`, scope, string(raw), at)
	return err
}

// StyleObserved returns the statistics for scope, or nil.
func (s *Store) StyleObserved(ctx context.Context, scope string) (*domain.UserStyle, error) {
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT data_json FROM style_observed WHERE scope = ?`, scope).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var st domain.UserStyle
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		return nil, err
	}
	return &st, nil
}

// AddStyleExample stores an example sentence with the next se_NNNN id.
func (s *Store) AddStyleExample(ctx context.Context, e domain.StyleExample) (*domain.StyleExample, error) {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(CAST(substr(id, 4) AS INTEGER)), 0) FROM style_examples`).Scan(&n); err != nil {
		return nil, err
	}
	e.ID = fmt.Sprintf("se_%04d", n+1)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO style_examples(id, contact_id, text, created_at) VALUES (?, ?, ?, ?)`, e.ID, e.Contact, e.Text, e.CreatedAt); err != nil {
		return nil, err
	}
	return &e, nil
}

// RemoveStyleExample deletes one example.
func (s *Store) RemoveStyleExample(ctx context.Context, id string) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM style_examples WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// StyleExamples lists every example, oldest first.
func (s *Store) StyleExamples(ctx context.Context) ([]domain.StyleExample, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, contact_id, text, created_at FROM style_examples ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.StyleExample{}
	for rows.Next() {
		var e domain.StyleExample
		if err := rows.Scan(&e.ID, &e.Contact, &e.Text, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
