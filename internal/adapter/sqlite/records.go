package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
)

func now() string { return time.Now().UTC().Format(time.RFC3339) }

// SaveCheck records a draft check and fills in its ID and CreatedAt.
func (s *Store) SaveCheck(ctx context.Context, c *domain.CheckRecord) error {
	if c.CreatedAt == "" {
		c.CreatedAt = now()
	}
	judgedBy := c.JudgedBy
	if judgedBy == "" {
		judgedBy = "none"
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO checks(created_at, to_json, scenario, channel, text_sha256, verdict, outcome, judged_by, judge_json, approval, policy_version, render_json, identity_override, gate_reasons_json, review_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, c.CreatedAt, jsonList(c.To), c.Scenario, c.Channel, c.TextSHA256, hardColumn(c.HardVerdict), c.Verdict, judgedBy, judgeJSON(c.Judge), c.Approval, c.PolicyVersion, jsonStr(c.Render), overrideColumn(c.IdentityOverride), reasonsColumn(c.GateReasons), jsonStr(c.Review))
	if err != nil {
		return err
	}
	c.Seq, _ = res.LastInsertId()
	c.ID = domain.CheckID(c.Seq)
	return nil
}

// GetCheck returns the check with this id (ck_0001), or nil.
func (s *Store) GetCheck(ctx context.Context, id string) (*domain.CheckRecord, error) {
	seq, ok := domain.ParseSeq("ck", id)
	if !ok {
		return nil, nil
	}
	var c domain.CheckRecord
	var to, render, hard, judge, override, reasons string
	var review sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT id, created_at, to_json, scenario, channel, text_sha256, verdict, outcome, judged_by, judge_json, approval, policy_version, render_json, identity_override, gate_reasons_json, review_json FROM checks WHERE id = ?`, seq).
		Scan(&c.Seq, &c.CreatedAt, &to, &c.Scenario, &c.Channel, &c.TextSHA256, &hard, &c.Verdict, &c.JudgedBy, &judge, &c.Approval, &c.PolicyVersion, &render, &override, &reasons, &review)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(render), &c.Render); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(judge), &c.Judge); err != nil {
		return nil, err
	}
	c.IdentityOverride = parseOverride(override)
	if reasons != "" {
		json.Unmarshal([]byte(reasons), &c.GateReasons)
	}
	if review.Valid {
		if err := json.Unmarshal([]byte(review.String), &c.Review); err != nil {
			return nil, err
		}
	}
	c.HardVerdict = hard
	if hard == "pass" {
		c.HardVerdict = "ok"
	}
	c.ID, c.To = domain.CheckID(c.Seq), strList(to)
	return &c, nil
}

// SaveJudgment stores the judgment of a check: its verdict, who judged
// and the answers.
func (s *Store) SaveJudgment(ctx context.Context, id, verdict, judgedBy string, items []domain.JudgeRecord, review ...*domain.CheckRecord) error {
	seq, ok := domain.ParseSeq("ck", id)
	if !ok {
		return sql.ErrNoRows
	}
	query := `UPDATE checks SET outcome = ?, judged_by = ?, judge_json = ?`
	args := []any{verdict, judgedBy, judgeJSON(items)}
	if len(review) > 0 {
		ck := review[0]
		query += ", approval = ?, gate_reasons_json = ?, review_json = ?"
		args = append(args, ck.Approval, reasonsColumn(ck.GateReasons), jsonStr(ck.Review))
	}
	res, err := s.DB.ExecContext(ctx, query+" WHERE id = ?", append(args, seq)...)

	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// JudgeCache returns the answers saved under key, or nil.
func (s *Store) JudgeCache(ctx context.Context, key string) (string, []domain.JudgeRecord, error) {
	var by, answers string
	err := s.DB.QueryRowContext(ctx, `SELECT judged_by, answers FROM judge_cache WHERE key = ?`, key).Scan(&by, &answers)
	if err == sql.ErrNoRows {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	var out []domain.JudgeRecord
	if err := json.Unmarshal([]byte(answers), &out); err != nil {
		return "", nil, err
	}
	return by, out, nil
}

// SaveJudgeCache keeps a judge's answers under key.
func (s *Store) SaveJudgeCache(ctx context.Context, key, judgedBy string, items []domain.JudgeRecord, review ...*domain.CheckRecord) error {
	_, err := s.DB.ExecContext(ctx, `INSERT OR REPLACE INTO judge_cache(key, created_at, judged_by, answers) VALUES (?, ?, ?, ?)`, key, now(), judgedBy, judgeJSON(items))
	return err
}

// hardColumn stores the programmatic verdict in the checks.verdict column,
// which predates ok and says pass.
func hardColumn(v string) string {
	if v == "" || v == "ok" {
		return "pass"
	}
	return v
}

func judgeJSON(items []domain.JudgeRecord) string {
	if items == nil {
		return "[]"
	}
	return jsonStr(items)
}

// AddMessage records a message log entry and fills in its ID and CreatedAt.
func (s *Store) AddMessage(ctx context.Context, m *domain.MessageRecord) error {
	if m.CreatedAt == "" {
		m.CreatedAt = now()
	}
	if m.Direction == "" {
		m.Direction = "out"
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var account, text, check, approval any
	if m.Account != nil {
		account = jsonStr(m.Account)
	}
	if m.Text != nil {
		text = *m.Text
	}
	if seq, ok := domain.ParseSeq("ck", m.CheckID); ok {
		check = seq
	}
	if seq, ok := domain.ParseSeq("ap", m.ApprovalID); ok {
		approval = seq
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO message_log(created_at, actor, to_json, platform, account_json, scenario, channel, text, text_sha256,
		check_id, verdict, policy_version, approval, approved_by, approved_at, method, status, error, external_ref, in_reply_to, notes,
		text_changed_after_check, unchecked, approval_missing, layout, identity, approval_id, identity_override, direction, from_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.CreatedAt, m.Actor, jsonList(m.To), m.Platform, account, m.Scenario, m.Channel, text, m.TextSHA256,
		check, m.Verdict, m.PolicyVersion, m.Approval, m.ApprovedBy, m.ApprovedAt, m.Method, m.Status, m.Error, m.ExternalRef, m.InReplyTo, m.Notes,
		m.TextChangedAfterCheck, m.Unchecked, m.ApprovalMissing, m.Layout, m.Identity, approval, overrideColumn(m.IdentityOverride), m.Direction, m.From)
	if err != nil {
		return err
	}
	m.Seq, _ = res.LastInsertId()
	m.ID = domain.MessageID(m.Seq)
	for _, c := range m.To {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO message_to(message_id, contact_id) VALUES (?, ?)`, m.Seq, c); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const messageColumns = `m.id, m.created_at, m.actor, m.to_json, m.platform, COALESCE(m.account_json, ''), m.scenario, m.channel, m.text, m.text_sha256,
	COALESCE(m.check_id, 0), m.verdict, m.policy_version, m.approval, m.approved_by, m.approved_at, m.method, m.status, m.error, m.external_ref,
	m.in_reply_to, m.notes, m.text_changed_after_check, m.unchecked, m.approval_missing, m.layout, m.identity, COALESCE(m.approval_id, 0), m.identity_override, m.direction, m.from_id, m.needs_reply`

func scanMessage(rows interface{ Scan(...any) error }) (domain.MessageRecord, error) {
	var m domain.MessageRecord
	var to, account, override string
	var text sql.NullString
	var needsReply sql.NullBool
	var check, approval int64
	err := rows.Scan(&m.Seq, &m.CreatedAt, &m.Actor, &to, &m.Platform, &account, &m.Scenario, &m.Channel, &text, &m.TextSHA256,
		&check, &m.Verdict, &m.PolicyVersion, &m.Approval, &m.ApprovedBy, &m.ApprovedAt, &m.Method, &m.Status, &m.Error, &m.ExternalRef,
		&m.InReplyTo, &m.Notes, &m.TextChangedAfterCheck, &m.Unchecked, &m.ApprovalMissing, &m.Layout, &m.Identity, &approval, &override, &m.Direction, &m.From, &needsReply)
	if err != nil {
		return m, err
	}
	if needsReply.Valid {
		m.NeedsReply = &needsReply.Bool
	}
	m.IdentityOverride = parseOverride(override)
	m.ID, m.To = domain.MessageID(m.Seq), strList(to)
	if m.To == nil {
		m.To = []string{}
	}
	if account != "" {
		m.Account = &domain.AccountRef{}
		json.Unmarshal([]byte(account), m.Account)
	}
	if text.Valid {
		m.Text = &text.String
	}
	if check > 0 {
		m.CheckID = domain.CheckID(check)
	}
	if approval > 0 {
		m.ApprovalID = domain.ApprovalID(approval)
	}
	return m, nil
}

// GetMessage returns the message log entry with this id (ml_0001), or nil.
func (s *Store) GetMessage(ctx context.Context, id string) (*domain.MessageRecord, error) {
	seq, ok := domain.ParseSeq("ml", id)
	if !ok {
		return nil, nil
	}
	m, err := scanMessage(s.DB.QueryRowContext(ctx, `SELECT `+messageColumns+` FROM message_log m WHERE m.id = ?`, seq))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// ListMessages returns matching entries, newest first.
func (s *Store) ListMessages(ctx context.Context, f domain.MessageFilter) ([]domain.MessageRecord, error) {
	var where []string
	var args []any
	if f.To != "" {
		where = append(where, `EXISTS (SELECT 1 FROM message_to t WHERE t.message_id = m.id AND t.contact_id = ?)`)
		args = append(args, f.To)
	}
	if f.Direction != "" {
		where = append(where, "m.direction = ?")
		args = append(args, f.Direction)
	}
	if f.From != "" {
		where = append(where, "m.from_id = ?")
		args = append(args, f.From)
	}
	for col, v := range map[string]string{"m.platform": f.Platform, "m.status": f.Status} {
		if v != "" {
			where = append(where, col+" = ?")
			args = append(args, v)
		}
	}
	if f.Since != "" {
		where = append(where, "m.created_at >= ?")
		args = append(args, f.Since)
	}
	if f.Before != "" {
		where = append(where, "m.created_at < ?")
		args = append(args, f.Before)
	}
	if domain.Contains(domain.MessageFlags, f.Flag) {
		where = append(where, "m."+f.Flag+" = 1")
	}
	switch f.Identity {
	case "agent": // records from before identity was kept count as agent
		where = append(where, "(m.identity = 'agent' OR m.identity = '')")
	case domain.Ghostwritten: // either ghostwriting mode
		where = append(where, "(m.identity = 'as_user' OR m.identity = 'as_user_direct')")
	case "":
	default:
		where = append(where, "m.identity = ?")
		args = append(args, f.Identity)
	}
	q := `SELECT ` + messageColumns + ` FROM message_log m`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY m.created_at DESC, m.id DESC"
	if f.Limit > 0 {
		q += " LIMIT ?"
		args = append(args, f.Limit)
	}
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.MessageRecord{}
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// PruneMessages deletes entries created before `before` (RFC 3339), and
// checks from before then that no remaining entry cites. It returns the
// number of entries deleted.
func (s *Store) PruneMessages(ctx context.Context, before string) (int, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM message_log WHERE created_at < ?`, before)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	// Old approvals no remaining entry refers to go too, then the checks
	// nothing refers to.
	if _, err := tx.ExecContext(ctx, `DELETE FROM approvals WHERE created_at < ? AND id NOT IN (SELECT approval_id FROM message_log WHERE approval_id IS NOT NULL)`, before); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM checks WHERE created_at < ?
		AND id NOT IN (SELECT check_id FROM message_log WHERE check_id IS NOT NULL)
		AND id NOT IN (SELECT check_id FROM approvals)
		AND id NOT IN (SELECT final_check_id FROM approvals WHERE final_check_id IS NOT NULL)`, before); err != nil {
		return 0, err
	}
	return int(n), tx.Commit()
}

// SaveBriefSnapshot keeps a brief under its etag (first one wins).
func (s *Store) SaveBriefSnapshot(ctx context.Context, etag string, brief []byte) error {
	_, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO brief_snapshots(etag, created_at, brief_json) VALUES (?, ?, ?)`,
		etag, time.Now().UTC().Format(time.RFC3339), string(brief))
	return err
}

// BriefSnapshot returns the brief saved under etag, or nil.
func (s *Store) BriefSnapshot(ctx context.Context, etag string) ([]byte, error) {
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT brief_json FROM brief_snapshots WHERE etag = ?`, etag).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return []byte(raw), nil
}

// overrideColumn is an identity override as stored: JSON, or "".
func overrideColumn(o *domain.IdentityOverride) string {
	if o == nil {
		return ""
	}
	return jsonStr(o)
}

func parseOverride(s string) *domain.IdentityOverride {
	if s == "" {
		return nil
	}
	var o domain.IdentityOverride
	if json.Unmarshal([]byte(s), &o) != nil {
		return nil
	}
	return &o
}

// reasonsColumn is a check's gate reasons as stored: JSON, or "" when the
// check recorded none (nil).
func reasonsColumn(r []domain.GateReason) string {
	if r == nil {
		return ""
	}
	return jsonStr(r)
}
