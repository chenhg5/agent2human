package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// CheckRecord is what a2h keeps of one draft check, so a later message log
// entry can show whether the text sent is the text checked.
type CheckRecord struct {
	Review     *ReviewDecision `json:"review,omitempty"`
	Render     *RenderPlan     `json:"-"`
	Seq        int64           `json:"-"`
	ID         string          `json:"id"` // ck_0001
	CreatedAt  string          `json:"created_at"`
	To         []string        `json:"to"`
	Scenario   string          `json:"scenario"`
	Channel    string          `json:"channel,omitempty"`
	TextSHA256 string          `json:"text_sha256"`
	Verdict    string          `json:"verdict"` // ok | revise | blocked | unjudged
	// HardVerdict is the programmatic checks' verdict: ok | revise | blocked.
	HardVerdict   string `json:"hard_verdict"`
	Approval      string `json:"approval"` // required | none
	PolicyVersion string `json:"policy_version,omitempty"`
	// JudgedBy says who judged the semantic items: model:<id>,
	// decision:<id>, command:<name>, subagent, agent_self, user (the user
	// approved a text they edited) or none.
	JudgedBy string        `json:"judged_by"`
	Judge    []JudgeRecord `json:"judge"`
	// IdentityOverride is the signature given for this message only, or
	// nil when the configured one applied.
	IdentityOverride *IdentityOverride `json:"identity_override,omitempty"`
	// GateReasons are why the draft needs the user's look, as the check
	// found them (nil for checks recorded before v0.11).
	GateReasons []GateReason `json:"gate_reasons,omitempty"`
}

// GateReason is one reason a draft needs the user's look.
type GateReason struct {
	RuleID string `json:"rule_id"`
	Text   string `json:"text"`
	From   string `json:"from"`
}

// IdentityOverride is a signature the user asked for, for one message:
// agent, or as_user (ghostwritten, important ones shown to the user
// first). Configured is what the contact's settings would have given.
type IdentityOverride struct {
	Mode           string `json:"mode"`
	Configured     string `json:"configured"`
	ConfiguredFrom string `json:"configured_from"`
	Said           string `json:"said,omitempty"` // the user's words, required when it turns ghostwriting on
	Via            string `json:"via"`            // cli | web | chat
}

// IdentityOverrideModes are the signatures a request may ask for; never
// as_user_direct, which skips the user's look and needs the contact's own
// setting.
var IdentityOverrideModes = []string{"agent", "as_user"}

// JudgedByValues are the fixed values of CheckRecord.JudgedBy (besides
// model:<id>, decision:<id> and command:<name>).
var JudgedByValues = []string{"subagent", "agent_self", "user", "none"}

// JudgeRecord is one semantic item of a check and its answer (OK nil: not
// judged, or the judge could not tell).
type JudgeRecord struct {
	RuleID   string `json:"rule_id"`
	Question string `json:"question"`
	Strength string `json:"strength"`
	OK       *bool  `json:"ok"`
	Quote    string `json:"quote,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// CheckID formats a check sequence number as ck_0001.
func CheckID(seq int64) string { return fmt.Sprintf("ck_%04d", seq) }

// MessageID formats a message log sequence number as ml_0001.
func MessageID(seq int64) string { return fmt.Sprintf("ml_%04d", seq) }

// ParseSeq reads the sequence number of an id with prefix ("ck", "ml");
// ok is false when id is not in that form.
func ParseSeq(prefix, id string) (int64, bool) {
	var n int64
	if _, err := fmt.Sscanf(id, prefix+"_%d", &n); err != nil || n <= 0 || fmt.Sprintf("%s_%04d", prefix, n) != id {
		return 0, false
	}
	return n, true
}

// Message log enums.
var (
	MessageMethods  = []string{"cli", "api", "computer_use", "human", "other"}
	MessageStatuses = []string{"sent", "failed", "cancelled", "scheduled", "received"}
	MessageFlags    = []string{"text_changed_after_check", "unchecked", "approval_missing"}
)

// MessageRecord is one entry of the message log: what was said to whom,
// on which platform account, how, and how it relates to the check before
// it. a2h records it; the agent sent it by its own means.
type MessageRecord struct {
	NeedsReply *bool  `json:"needs_reply,omitempty"`
	Layout     string `json:"layout,omitempty"`
	Identity   string `json:"identity,omitempty"`
	// IdentityOverride comes from the check: the signature was given for
	// this message.
	IdentityOverride *IdentityOverride `json:"identity_override,omitempty"`
	Seq              int64             `json:"-"`
	ID               string            `json:"id"`             // ml_0001
	Direction        string            `json:"direction"`      // out | in
	From             string            `json:"from,omitempty"` // sender for incoming records
	CreatedAt        string            `json:"created_at"`
	Actor            string            `json:"actor,omitempty"`
	To               []string          `json:"to"`
	Platform         string            `json:"platform,omitempty"`
	Account          *AccountRef       `json:"account,omitempty"`
	Scenario         string            `json:"scenario,omitempty"`
	Channel          string            `json:"channel,omitempty"`
	Text             *string           `json:"text"` // nil when recorded with --no-text
	TextSHA256       string            `json:"text_sha256"`
	CheckID          string            `json:"check_id,omitempty"`
	Verdict          string            `json:"verdict,omitempty"`
	PolicyVersion    string            `json:"policy_version,omitempty"`
	Approval         string            `json:"approval"` // required | none
	ApprovedBy       string            `json:"approved_by,omitempty"`
	ApprovedAt       string            `json:"approved_at,omitempty"`
	ApprovalID       string            `json:"approval_id,omitempty"` // the approval the user decided (ap_0001)
	Method           string            `json:"method"`
	Status           string            `json:"status"`
	Error            string            `json:"error,omitempty"`
	ExternalRef      string            `json:"external_ref,omitempty"`
	InReplyTo        string            `json:"in_reply_to,omitempty"`
	Notes            string            `json:"notes,omitempty"`

	TextChangedAfterCheck bool `json:"text_changed_after_check"`
	Unchecked             bool `json:"unchecked"`
	ApprovalMissing       bool `json:"approval_missing"`

	// ApprovalVia and ApprovalSaid tell where the linked approval was
	// decided and what the user said (from the approval; not stored here).
	ApprovalVia  string `json:"approval_via,omitempty"`
	ApprovalSaid string `json:"approval_said,omitempty"`

	// Preview is the start of the text, set on list results only (not stored).
	Preview string `json:"preview,omitempty"`
}

// PreviewRunes is how much of a message text a list shows.
const PreviewRunes = 140

// MessagePreview is the start of a message text for lists: whitespace
// collapsed, at most PreviewRunes runes and an ellipsis; empty without text.
func MessagePreview(text *string) string {
	if text == nil {
		return ""
	}
	runes := []rune(strings.Join(strings.Fields(*text), " "))
	if len(runes) <= PreviewRunes {
		return string(runes)
	}
	return string(runes[:PreviewRunes]) + "…"
}

// Flags returns the names of the flags set on the record.
func (m *MessageRecord) Flags() []string {
	var out []string
	if m.TextChangedAfterCheck {
		out = append(out, "text_changed_after_check")
	}
	if m.Unchecked {
		out = append(out, "unchecked")
	}
	if m.ApprovalMissing {
		out = append(out, "approval_missing")
	}
	return out
}

// SetFlags derives the three flags from the record and the check it cites
// (nil when there was none): the text differs from the checked text, there
// was no check, or the check required approval and nobody approved.
func (m *MessageRecord) SetFlags(ck *CheckRecord) {
	m.Unchecked = ck == nil
	m.TextChangedAfterCheck = ck != nil && ck.TextSHA256 != m.TextSHA256
	approval := m.Approval
	if ck != nil && ck.Approval == "required" {
		approval = "required"
	}
	if approval == "" {
		approval = "none"
	}
	m.Approval = approval
	m.ApprovalMissing = approval == "required" && strings.TrimSpace(m.ApprovedBy) == ""
}

// MessageFilter selects message log entries; zero fields match everything.
// Ghostwritten filters messages for either ghostwriting mode.
const Ghostwritten = "ghostwritten"

type MessageFilter struct {
	To        string // contact id
	From      string // sender contact id for incoming records
	Direction string // out | in; empty means both
	Platform  string
	Status    string
	Flag      string // one of MessageFlags
	Identity  string // agent (also records without one) | as_user | as_user_direct | ghostwritten (either)
	Since     string // RFC 3339; created_at >= Since
	Before    string // RFC 3339; created_at < Before
	Text      string // case-insensitive substring of the message text; entries kept with --no-text never match
	Limit     int
}

// NormalizeText is the form of a message text that is hashed: line endings
// as \n, trailing spaces of each line and surrounding blank lines removed.
// Small whitespace differences between the checked draft and the text
// pasted into a chat window do not count as a change.
func NormalizeText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

// TextHash is the hex SHA-256 of NormalizeText(s).
func TextHash(s string) string {
	sum := sha256.Sum256([]byte(NormalizeText(s)))
	return hex.EncodeToString(sum[:])
}
