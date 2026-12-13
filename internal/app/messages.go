package app

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
)

func (s *Service) saveCheck(c *domain.CheckRecord) error {
	st, err := s.open()
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.SaveCheck(context.Background(), c); err != nil {
		return Internal(err, "")
	}
	return nil
}

// MessageInput is the input of LogMessage.
type MessageInput struct {
	Layout      string
	Identity    string
	Direction   string
	SentAt      string
	From        string
	Summary     string
	Actor       string
	To          []string
	Platform    string
	Account     string // platform.field=value: which account it went to
	Scenario    string
	Channel     string
	Text        string
	NoText      bool // keep only the hash
	CheckID     string
	ApprovedBy  string
	ApprovedAt  string
	Method      string
	Status      string
	Error       string
	ExternalRef string
	InReplyTo   string
	Notes       string
}

// MessageResult is the outcome of LogMessage.
type MessageResult struct {
	Message       *domain.MessageRecord `json:"message"`
	Flags         []string              `json:"flags"`
	Warnings      []string              `json:"warnings"`
	MemoryPrompt  string                `json:"memory_prompt"`
	OutcomePrompt string                `json:"outcome_prompt,omitempty"`
	DryRun        bool                  `json:"dry_run,omitempty"`
}

// LogMessage records a message the agent sent (or tried to) by its own
// means. The entry is always written; flags and warnings say when the text
// differs from the checked text, when there was no check, and when a
// required approval is missing.
func (s *Service) LogMessage(in MessageInput, dryRun bool) (*MessageResult, error) {
	if in.Direction == "" {
		in.Direction = "out"
	}
	if in.Direction != "out" && in.Direction != "in" {
		return nil, Invalid("invalid_direction", "use --direction out or in", "unknown message direction")
	}
	if in.Direction == "in" {
		return s.logInbound(in, dryRun)
	}
	if !domain.Contains(domain.MessageMethods, in.Method) {
		return nil, Invalid("invalid_method", "use --method "+strings.Join(domain.MessageMethods, "|"), "unknown method %q", in.Method)
	}
	if !domain.Contains(domain.MessageStatuses, in.Status) {
		return nil, Invalid("invalid_status", "use --status "+strings.Join(domain.MessageStatuses, "|"), "unknown status %q", in.Status)
	}
	if in.Status == "received" || in.From != "" || in.Summary != "" {
		return nil, Invalid("invalid_outbound_flags", "use --direction in for received messages and --direction out for sent messages", "incoming-only fields were given for an outgoing message")
	}
	if len(in.To) == 0 {
		return nil, Invalid("missing_recipient", "pass --to <contact id>[,<contact id>]", "message log add needs --to")
	}
	if strings.TrimSpace(in.Text) == "" {
		return nil, Invalid("missing_text", "pass the final text with --text-file <file> (or --text); add --no-text to keep only its hash", "message log add needs the text that was sent")
	}
	if in.Layout != "" && !domain.Contains([]string{"plain", "layered"}, in.Layout) {
		return nil, Invalid("invalid_layout", "use --layout plain or layered", "unknown message layout")
	}
	if in.Identity != "" && !domain.Contains(domain.IdentityModes, in.Identity) {
		return nil, Invalid("invalid_identity", "use --identity agent or as_user (ghostwritten in the user's voice)", "unknown message identity")
	}
	now := time.Now()
	at, err := messageTimestamp(in.SentAt, now)
	if err != nil {
		return nil, err
	}
	m := &domain.MessageRecord{CreatedAt: at, Direction: "out", Layout: in.Layout, Identity: in.Identity, Actor: in.Actor, To: in.To, Platform: domain.CanonicalPlatform(in.Platform), Channel: in.Channel,
		TextSHA256: domain.TextHash(in.Text), ApprovedBy: strings.TrimSpace(in.ApprovedBy), ApprovedAt: in.ApprovedAt, Method: in.Method, Status: in.Status,
		Error: in.Error, ExternalRef: in.ExternalRef, InReplyTo: in.InReplyTo, Notes: in.Notes}
	if !in.NoText {
		t := in.Text
		m.Text = &t
	}
	if m.ApprovedBy != "" && m.ApprovedAt == "" {
		m.ApprovedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if in.ApprovedAt != "" {
		if _, err := time.Parse(time.RFC3339, in.ApprovedAt); err != nil {
			return nil, Invalid("invalid_time", "write --approved-at as RFC 3339, e.g. 2026-05-01T09:30:00+08:00", "--approved-at is not an RFC 3339 time")
		}
	}
	var warnings []string
	if strings.TrimSpace(in.Scenario) != "" {
		warnings = append(warnings, ScenarioIgnored)
	}
	if in.Account != "" {
		ref, err := domain.ParseAccountRef(in.Account)
		if err != nil {
			return nil, Invalid("invalid_account", "write --account platform.field=value, e.g. wechat.wxid=wxid_xxx (from a2h contact reach)", "%s", err.Error())
		}
		m.Account = &ref
		if m.Platform == "" {
			m.Platform = ref.Platform
		} else if m.Platform != ref.Platform {
			return nil, Invalid("platform_mismatch", "--account must be on --platform", "--account is on %s, --platform is %s", ref.Platform, m.Platform)
		}
	}
	if m.Status == "failed" && strings.TrimSpace(m.Error) == "" {
		warnings = append(warnings, "status failed without --error: say what went wrong so the human can follow up")
	}

	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	p, err := st.LoadPolicy(ctx)
	if err != nil {
		return nil, Internal(err, "")
	}
	for _, id := range in.To {
		if err := checkRecipient(p, id); err != nil {
			return nil, err
		}
	}
	if m.Account != nil {
		owner, err := st.ContactByAccount(ctx, *m.Account)
		if err != nil {
			return nil, Internal(err, "")
		}
		if owner == "" {
			owner = p.GroupAccountOwner(*m.Account)
		}
		if owner == "" || !domain.Contains(in.To, owner) {
			warnings = append(warnings, "the --account value does not belong to any --to contact; check it with a2h contact reach")
		}
	}
	var ck *domain.CheckRecord
	if in.CheckID != "" {
		ck, err = st.GetCheck(ctx, in.CheckID)
		if err != nil {
			return nil, Internal(err, "")
		}
		if ck == nil {
			return nil, NotFound("check_not_found", "pass the check_id printed by a2h draft check, or leave --check-id out (the entry is then marked unchecked)", "no check %q", in.CheckID)
		}
		m.CheckID, m.Verdict, m.PolicyVersion = ck.ID, ck.Verdict, ck.PolicyVersion
		if m.Channel == "" {
			m.Channel = ck.Channel
		}
		if strings.Join(sortedCopy(ck.To), ",") != strings.Join(sortedCopy(in.To), ",") {
			warnings = append(warnings, "the check was for "+strings.Join(ck.To, ",")+", the message went to "+strings.Join(in.To, ","))
		}
		if ck.Verdict != "ok" && m.Status == "sent" {
			warnings = append(warnings, "the check's verdict was "+ck.Verdict+", but the message was sent")
		}
	}
	if ck != nil {
		ap, err := st.ApprovalForCheck(ctx, ck.ID)
		if err != nil {
			return nil, Internal(err, "")
		}
		if ap != nil {
			m.ApprovalID = ap.ID
			switch {
			case ap.Status == "approved":
				if strings.TrimSpace(m.ApprovedBy) == "" {
					m.ApprovedBy, m.ApprovedAt = ap.DecidedBy, ap.DecidedAt
				}
				if ap.FinalCheckID != "" && ap.FinalCheckID != ck.ID && m.Status == "sent" {
					warnings = append(warnings, "approval "+ap.ID+" approved an edited text ("+ap.FinalCheckID+"), but this entry cites the original check "+ck.ID)
				}
			case m.Status == "sent":
				warnings = append(warnings, "approval "+ap.ID+" is "+ap.Status+", but the message was sent")
			}
		}
	}
	m.SetFlags(ck)
	if ck != nil {
		// A signature asked for that message goes with it into the log.
		m.IdentityOverride = ck.IdentityOverride
		if ck.Render != nil && ck.Render.Identity != "" && m.Identity != "" && m.Identity != ck.Render.Identity {
			warnings = append(warnings, "identity_differs_from_check: the message is logged as "+m.Identity+" but "+ck.ID+" was checked as "+ck.Render.Identity+"; check the draft again with the signature it is sent with")
		}
	}
	if ck != nil && ck.Render != nil {
		if m.Layout == "" {
			m.Layout = ck.Render.Layout
		}
		if m.Identity == "" {
			m.Identity = ck.Render.Identity
		}
		if ck.HardVerdict == "ok" && m.TextSHA256 == domain.TextHash(renderText(*ck.Render)) {
			m.TextChangedAfterCheck = false
		}
	}
	if m.TextChangedAfterCheck {
		warnings = append(warnings, "text_changed_after_check: the text differs from the text checked in "+ck.ID+"; check the final text with a2h draft check before sending next time")
	}
	if m.Unchecked {
		warnings = append(warnings, "unchecked: no --check-id; run a2h draft check before sending")
	}
	if m.ApprovalMissing {
		warnings = append(warnings, "approval_missing: the brief requires approval and --approved-by is empty; tell your human")
	}
	if warnings == nil {
		warnings = []string{}
	}
	kinds, err := st.ListMemoryKinds(ctx)
	if err != nil {
		return nil, Internal(err, "")
	}
	info, err := relationshipContext(ctx, st, p, m, now)
	if err != nil {
		return nil, Internal(err, "")
	}
	res := &MessageResult{Message: m, Flags: m.Flags(), Warnings: warnings, DryRun: dryRun}
	if res.Flags == nil {
		res.Flags = []string{}
	}
	if !dryRun {
		if err := st.AddMessage(ctx, m); err != nil {
			return nil, Internal(err, "")
		}
	}
	res.MemoryPrompt = relationshipMemoryPrompt(policyLang(p), in.Text, kinds, m.ID, info)
	return res, nil
}

func sortedCopy(in []string) []string {
	out := append([]string{}, in...)
	sort.Strings(out)
	return out
}

// parseTimeArg accepts RFC 3339 or a date (YYYY-MM-DD, midnight UTC) and
// returns RFC 3339 in UTC.
func parseTimeArg(flag, v string) (string, error) {
	return parseTimeArgAt(flag, v, time.Now())
}

func parseTimeArgAt(flag, v string, now time.Time) (string, error) {
	// A span back from now: 7d, 36h, 90m.
	if n := len(v); n > 1 && strings.ContainsAny(v[n-1:], "dhm") {
		if k, err := strconv.Atoi(v[:n-1]); err == nil && k >= 0 {
			unit := map[byte]time.Duration{'d': 24 * time.Hour, 'h': time.Hour, 'm': time.Minute}[v[n-1]]
			return now.UTC().Add(-time.Duration(k) * unit).Format(time.RFC3339), nil
		}
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.UTC().Format(time.RFC3339), nil
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return t.UTC().Format(time.RFC3339), nil
	}
	return "", Invalid("invalid_time", "write --"+flag+" as a date (2026-05-01), an RFC 3339 time (2026-05-01T09:30:00+08:00) or a span back from now (7d, 36h)", "--%s is not a date or time", flag)
}

// ListMessages returns message log entries, newest first.
func (s *Service) ListMessages(f domain.MessageFilter) ([]domain.MessageRecord, error) {
	switch f.Flag {
	case "", "text_changed_after_check", "unchecked", "approval_missing":
	case "text_changed":
		f.Flag = "text_changed_after_check"
	default:
		return nil, Invalid("invalid_flag", "use --flag text_changed|unchecked|approval_missing", "unknown flag %q", f.Flag)
	}
	if f.Identity != "" && f.Identity != domain.Ghostwritten && !domain.Contains(domain.IdentityModes, f.Identity) {
		return nil, Invalid("invalid_identity", "use --identity agent, as_user, as_user_direct or ghostwritten (either of the last two)", "unknown identity %q", f.Identity)
	}
	if f.Status != "" && !domain.Contains(domain.MessageStatuses, f.Status) {
		return nil, Invalid("invalid_status", "use --status "+strings.Join(domain.MessageStatuses, "|"), "unknown status %q", f.Status)
	}
	if f.Since != "" {
		t, err := parseTimeArg("since", f.Since)
		if err != nil {
			return nil, err
		}
		f.Since = t
	}
	f.Platform = domain.CanonicalPlatform(f.Platform)
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	limit := f.Limit
	if f.Text != "" {
		f.Limit = 0 // the text filter runs here, so the limit applies after it
	}
	out, err := st.ListMessages(context.Background(), f)
	if err != nil {
		return nil, Internal(err, "")
	}
	if f.Text != "" {
		out = matchText(out, f.Text, limit)
	}
	for i := range out {
		out[i].Preview = domain.MessagePreview(out[i].Text)
	}
	return out, nil
}

// matchText keeps entries whose text contains query, ignoring case, up to limit (0: all).
func matchText(records []domain.MessageRecord, query string, limit int) []domain.MessageRecord {
	query = strings.ToLower(strings.TrimSpace(query))
	var kept []domain.MessageRecord
	for _, r := range records {
		if r.Text != nil && strings.Contains(strings.ToLower(*r.Text), query) {
			kept = append(kept, r)
			if limit > 0 && len(kept) == limit {
				break
			}
		}
	}
	return kept
}

// GetMessage returns one message log entry.
func (s *Service) GetMessage(id string) (*domain.MessageRecord, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	m, err := st.GetMessage(context.Background(), id)
	if err != nil {
		return nil, Internal(err, "")
	}
	if m == nil {
		return nil, NotFound("message_not_found", "list entries with a2h message log list", "no message log entry %q", id)
	}
	if m.ApprovalID != "" {
		if a, err := st.GetApproval(context.Background(), m.ApprovalID); err == nil && a != nil {
			m.ApprovalVia, m.ApprovalSaid = a.DecidedVia, a.Said
		}
	}
	return m, nil
}

// PruneResult is the outcome of PruneMessages.
type PruneResult struct {
	Before  string `json:"before"`
	Deleted int    `json:"deleted"`
	DryRun  bool   `json:"dry_run,omitempty"`
}

// PruneMessages deletes message log entries created before a date.
func (s *Service) PruneMessages(before string, dryRun bool) (*PruneResult, error) {
	t, err := parseTimeArg("before", before)
	if err != nil {
		return nil, err
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	if dryRun {
		old, err := st.ListMessages(ctx, domain.MessageFilter{Before: t})
		if err != nil {
			return nil, Internal(err, "")
		}
		return &PruneResult{Before: t, Deleted: len(old), DryRun: true}, nil
	}
	n, err := st.PruneMessages(ctx, t)
	if err != nil {
		return nil, Internal(err, "")
	}
	return &PruneResult{Before: t, Deleted: n}, nil
}

// MessageJudgedBy says who judged tone for the check a logged message links
// to: model:<id>, decision:<id>, command:<name>, subagent, agent_self or
// none; "" when the message has no check or the check is gone.
func (s *Service) MessageJudgedBy(m *domain.MessageRecord) string {
	if m == nil || m.CheckID == "" {
		return ""
	}
	st, err := s.open()
	if err != nil {
		return ""
	}
	defer st.Close()
	c, err := st.GetCheck(context.Background(), m.CheckID)
	if err != nil || c == nil {
		return ""
	}
	return c.JudgedBy
}
