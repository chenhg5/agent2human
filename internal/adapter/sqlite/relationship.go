package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
)

const kindColumns = `name, about, default_owes, needs_due, default_repeat, auto_confirm, built_in_starter, status`

func scanKind(row interface{ Scan(...any) error }) (domain.MemoryKind, error) {
	var k domain.MemoryKind
	var due, starter int
	err := row.Scan(&k.Name, &k.About, &k.DefaultOwes, &due, &k.DefaultRepeat, &k.AutoConfirm, &starter, &k.Status)
	k.NeedsDue, k.BuiltInStarter = due != 0, starter != 0
	return k, err
}

func (s *Store) ListMemoryKinds(ctx context.Context) ([]domain.MemoryKind, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+kindColumns+` FROM memory_kinds ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.MemoryKind{}
	for rows.Next() {
		k, err := scanKind(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (s *Store) GetMemoryKind(ctx context.Context, name string) (*domain.MemoryKind, error) {
	k, err := scanKind(s.DB.QueryRowContext(ctx, `SELECT `+kindColumns+` FROM memory_kinds WHERE name=?`, name))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &k, nil
}

type relationshipWriter interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func (s *Store) SaveMemoryKind(ctx context.Context, k domain.MemoryKind) error {
	return writeMemoryKind(ctx, s.DB, k, false)
}

func writeMemoryKind(ctx context.Context, db relationshipWriter, k domain.MemoryKind, createOnly bool) error {
	query := `INSERT INTO memory_kinds(` + kindColumns + `) VALUES (?,?,?,?,?,?,?,?)`
	if !createOnly {
		query += ` ON CONFLICT(name) DO UPDATE SET about=excluded.about, default_owes=excluded.default_owes,
		needs_due=excluded.needs_due, default_repeat=excluded.default_repeat, auto_confirm=excluded.auto_confirm,
		built_in_starter=excluded.built_in_starter, status=excluded.status`
	}
	_, err := db.ExecContext(ctx, query, k.Name, k.About, k.DefaultOwes, k.NeedsDue, k.DefaultRepeat, k.AutoConfirm, k.BuiltInStarter, k.Status)
	return err
}

func (s *Store) DeleteMemoryKind(ctx context.Context, name string) (bool, error) {
	r, err := s.DB.ExecContext(ctx, `DELETE FROM memory_kinds WHERE name=? AND NOT EXISTS (SELECT 1 FROM memories WHERE kind=?)`, name, name)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}

const memoryColumns = `id, contact_id, kind, text, owes, due_at, repeat, status, source, source_note, created_at, updated_at, done_at, via, said, resolved_by`

func scanMemory(row interface{ Scan(...any) error }) (domain.Memory, error) {
	var m domain.Memory
	err := row.Scan(&m.Seq, &m.ContactID, &m.Kind, &m.Text, &m.Owes, &m.DueAt, &m.Repeat,
		&m.Status, &m.Source, &m.SourceNote, &m.CreatedAt, &m.UpdatedAt, &m.DoneAt, &m.Via, &m.Said, &m.ResolvedBy)
	m.ID = domain.MemoryID(m.Seq)
	return m, err
}

func (s *Store) AddMemory(ctx context.Context, m *domain.Memory) error {
	return insertMemory(ctx, s.DB, m)
}

func insertMemory(ctx context.Context, db relationshipWriter, m *domain.Memory) error {
	if m.CreatedAt == "" {
		m.CreatedAt = now()
	}
	m.UpdatedAt = m.CreatedAt
	r, err := db.ExecContext(ctx, `INSERT INTO memories(contact_id, kind, text, owes, due_at, repeat, status, source, source_note, created_at, updated_at, done_at, via, said)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, m.ContactID, m.Kind, m.Text, m.Owes, m.DueAt, m.Repeat,
		m.Status, m.Source, m.SourceNote, m.CreatedAt, m.UpdatedAt, m.DoneAt, m.Via, m.Said)
	if err != nil {
		return err
	}
	m.Seq, _ = r.LastInsertId()
	m.ID = domain.MemoryID(m.Seq)
	return nil
}

func (s *Store) SaveMemory(ctx context.Context, m *domain.Memory) error {
	seq, ok := domain.ParseSeq("mem", m.ID)
	if !ok {
		return sql.ErrNoRows
	}
	m.UpdatedAt = now()
	r, err := s.DB.ExecContext(ctx, `UPDATE memories SET contact_id=?, kind=?, text=?, owes=?, due_at=?, repeat=?, status=?, source=?, source_note=?, updated_at=?, done_at=?, via=?, said=?, resolved_by=? WHERE id=?`,
		m.ContactID, m.Kind, m.Text, m.Owes, m.DueAt, m.Repeat, m.Status, m.Source, m.SourceNote, m.UpdatedAt, m.DoneAt, m.Via, m.Said, m.ResolvedBy, seq)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) GetMemory(ctx context.Context, id string) (*domain.Memory, error) {
	seq, ok := domain.ParseSeq("mem", id)
	if !ok {
		return nil, nil
	}
	m, err := scanMemory(s.DB.QueryRowContext(ctx, `SELECT `+memoryColumns+` FROM memories WHERE id=?`, seq))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *Store) ListMemories(ctx context.Context, f domain.MemoryFilter) ([]domain.Memory, error) {
	var where []string
	var args []any
	for _, field := range []struct{ col, val string }{{"contact_id", f.Contact}, {"status", f.Status}, {"kind", f.Kind}} {
		if field.val != "" {
			where = append(where, field.col+"=?")
			args = append(args, field.val)
		}
	}
	if f.OpenOnly {
		where = append(where, "status IN ('confirmed','proposed')")
	}
	if f.DueBefore != "" {
		where = append(where, "due_at<>'' AND due_at<=?")
		args = append(args, f.DueBefore)
	}
	q := `SELECT ` + memoryColumns + ` FROM memories`
	if len(where) > 0 {
		q += ` WHERE ` + strings.Join(where, " AND ")
	}
	q += ` ORDER BY CASE WHEN due_at='' THEN 1 ELSE 0 END, due_at, updated_at DESC, id DESC`
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Memory{}
	for rows.Next() {
		m, err := scanMemory(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) DeleteMemory(ctx context.Context, id string) (bool, error) {
	seq, ok := domain.ParseSeq("mem", id)
	if !ok {
		return false, nil
	}
	r, err := s.DB.ExecContext(ctx, `DELETE FROM memories WHERE id=?`, seq)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}

const outcomeColumns = `message_id, expects_reply, result, latency_seconds, tone, tags_json, COALESCE(reply_message_id,0), set_by`

func scanOutcome(row interface{ Scan(...any) error }) (domain.Outcome, error) {
	var o domain.Outcome
	var id, reply int64
	var expects int
	var tags string
	err := row.Scan(&id, &expects, &o.Result, &o.LatencySeconds, &o.Tone, &tags, &reply, &o.SetBy)
	if err != nil {
		return o, err
	}
	o.MessageID, o.ExpectsReply = domain.MessageID(id), expects != 0
	if reply > 0 {
		o.ReplyMessageID = domain.MessageID(reply)
	}
	if err := json.Unmarshal([]byte(tags), &o.Tags); err != nil {
		return o, err
	}
	if o.Tags == nil {
		o.Tags = []string{}
	}
	return o, nil
}

func (s *Store) GetOutcome(ctx context.Context, messageID string) (*domain.Outcome, error) {
	seq, ok := domain.ParseSeq("ml", messageID)
	if !ok {
		return nil, nil
	}
	o, err := scanOutcome(s.DB.QueryRowContext(ctx, `SELECT `+outcomeColumns+` FROM outcomes WHERE message_id=?`, seq))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &o, nil
}

func (s *Store) SaveOutcome(ctx context.Context, o *domain.Outcome) error {
	seq, ok := domain.ParseSeq("ml", o.MessageID)
	if !ok {
		return sql.ErrNoRows
	}
	var reply any
	if n, ok := domain.ParseSeq("ml", o.ReplyMessageID); ok {
		reply = n
	}
	tags, err := json.Marshal(o.Tags)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO outcomes(message_id, expects_reply, result, latency_seconds, tone, tags_json, reply_message_id, set_by)
		VALUES (?,?,?,?,?,?,?,?) ON CONFLICT(message_id) DO UPDATE SET expects_reply=excluded.expects_reply, result=excluded.result,
		latency_seconds=excluded.latency_seconds, tone=excluded.tone, tags_json=excluded.tags_json,
		reply_message_id=excluded.reply_message_id, set_by=excluded.set_by`, seq, o.ExpectsReply, o.Result, o.LatencySeconds, o.Tone, string(tags), reply, o.SetBy)
	return err
}

func (s *Store) ListOutcomes(ctx context.Context) ([]domain.Outcome, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+outcomeColumns+` FROM outcomes ORDER BY message_id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Outcome{}
	for rows.Next() {
		o, err := scanOutcome(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Store) RelationshipSetting(ctx context.Context, key string) (string, error) {
	var value string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM relationship_settings WHERE key=?`, key).Scan(&value)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return value, err
}

func (s *Store) SetRelationshipSetting(ctx context.Context, key, value string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO relationship_settings(key,value) VALUES (?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// ApplyMemoryProposal keeps the classification, additions and closures in
// one transaction. A concurrent change that closes an item wins.
func (s *Store) ApplyMemoryProposal(ctx context.Context, kind *domain.MemoryKind, items, resolved []domain.Memory, source *domain.MessageRecord, needsReply *bool) (bool, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if kind != nil {
		if err := writeMemoryKind(ctx, tx, *kind, true); err != nil {
			return false, err
		}
	}
	for i := range items {
		if err := insertMemory(ctx, tx, &items[i]); err != nil {
			return false, err
		}
	}
	if needsReply != nil {
		result, err := tx.ExecContext(ctx, `UPDATE message_log SET needs_reply=? WHERE id=? AND direction='in'`, *needsReply, source.Seq)
		if err != nil {
			return false, err
		}
		if n, err := result.RowsAffected(); err != nil || n == 0 {
			return false, err
		}
	}
	for i := range resolved {
		m := &resolved[i]
		m.UpdatedAt = now()
		result, err := tx.ExecContext(ctx, `UPDATE memories SET status='done', done_at=?, resolved_by=?, updated_at=?
   WHERE id=? AND contact_id=? AND status IN ('confirmed','proposed')
   AND EXISTS (SELECT 1 FROM message_log WHERE id=?)`, m.DoneAt, m.ResolvedBy, m.UpdatedAt, m.Seq, m.ContactID, source.Seq)
		if err != nil {
			return false, err
		}
		if n, err := result.RowsAffected(); err != nil || n == 0 {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
