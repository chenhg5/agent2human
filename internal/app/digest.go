package app

import (
	"context"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
)

// Digest is a look back over a stretch of time (a week by default) that an
// agent can send the user: what went out in their name, what went wrong,
// what waits for them, and what risky changes they agreed to, and where.
type Digest struct {
	Review *ReviewDigest `json:"review"`
	Since  string        `json:"since"` // RFC 3339
	Until  string        `json:"until"`
	Lang   string        `json:"lang"`
	Sent   struct {
		Total  int `json:"total"`
		Agent  int `json:"agent"`   // signed as the agent
		AsUser int `json:"as_user"` // written as the user (either ghostwriting mode)
	} `json:"sent"`
	// Problems are sent messages with a flag: sent without a check, without
	// a required approval, or changed after the check.
	Problems struct {
		Unchecked       int             `json:"unchecked"`
		ApprovalMissing int             `json:"approval_missing"`
		TextChanged     int             `json:"text_changed_after_check"`
		Messages        []DigestMessage `json:"messages"`
	} `json:"problems"`
	Approvals struct {
		Pending []DigestApproval `json:"pending"` // waiting now, whenever asked
		Decided []DigestApproval `json:"decided"` // decided in the window
	} `json:"approvals"`
	PeopleToConfirm int `json:"people_to_confirm"`
	// IdentityOverrides are sent messages signed differently from the
	// settings because the user asked, for that message only.
	IdentityOverrides []DigestOverride `json:"identity_overrides"`
	// RiskyChanges are policy versions in the window that needed the
	// user's confirmation.
	RiskyChanges []DigestChange `json:"risky_changes"`
	Due          struct {
		Items             []DigestDue     `json:"items"`
		UnansweredInbound []DigestMessage `json:"unanswered_inbound"`
		NoReply           []string        `json:"no_reply"`
	} `json:"due"`
	// Link is a sign-in link that opens To do (a2h ui ensure); the CLI fills
	// it in when it can start the workbench.
	Link string `json:"link,omitempty"`
	// Text is the digest as a few lines to send the user, problems first.
	Text string `json:"text"`
}

type DigestDue struct {
	ID        string `json:"id"`
	ContactID string `json:"contact_id"`
	Text      string `json:"text"`
	Owes      string `json:"owes"`
	DueAt     string `json:"due_at,omitempty"`
	Overdue   bool   `json:"overdue"`
}

// DigestMessage is one sent message with a problem.
type DigestMessage struct {
	ID      string   `json:"id"`
	At      string   `json:"created_at"`
	To      []string `json:"to"`
	Flags   []string `json:"flags"`
	Preview string   `json:"preview,omitempty"`
}

// DigestOverride is a sent message signed as the user asked for it alone.
type DigestOverride struct {
	ID         string   `json:"id"`
	At         string   `json:"created_at"`
	To         []string `json:"to"`
	Mode       string   `json:"mode"`
	Configured string   `json:"configured"`
	Said       string   `json:"said,omitempty"`
	Via        string   `json:"via"`
	// Summary says it in words: "2026-12-11 to 张总: ghostwritten in your
	// name (normally signed by the agent), you said ...".
	Summary string `json:"summary"`
}

// DigestChange is a risky change the user agreed to: the policy version
// with the names of its scope and pack, and a line saying what it did.
type DigestChange struct {
	domain.PolicyVersion
	ScopeName string `json:"scope_name,omitempty"`
	PackName  string `json:"pack_name,omitempty"`
	// Summary says what was done, to what and for whom ("turned off
	// \"No insults\" (for 李工)"); the agreed warning when a2h cannot tell.
	Summary string `json:"summary"`
}

// DigestApproval is one draft that waits for, or was decided by, the user.
type DigestApproval struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	CreatedAt  string `json:"created_at"`
	DecidedAt  string `json:"decided_at,omitempty"`
	DecidedVia string `json:"decided_via,omitempty"`
	Said       string `json:"said,omitempty"`
}

// Digest summarizes the time since (a date, RFC 3339 time or a span such as
// 7d; default 7d). It reads only; a2h never sends it by itself.
func (s *Service) Digest(since string) (*Digest, error) {
	if since == "" {
		since = "7d"
	}
	from, err := parseTimeArgAt("since", since, s.reviewNow())
	if err != nil {
		return nil, err
	}
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	d := &Digest{Since: from, Until: s.reviewNow().Format(time.RFC3339), Lang: policyLang(p), RiskyChanges: []DigestChange{}, IdentityOverrides: []DigestOverride{}}
	d.Problems.Messages = []DigestMessage{}
	d.Approvals.Pending, d.Approvals.Decided = []DigestApproval{}, []DigestApproval{}
	d.Due.Items, d.Due.UnansweredInbound, d.Due.NoReply = []DigestDue{}, []DigestMessage{}, []string{}

	msgs, err := s.ListMessages(domain.MessageFilter{Since: from})
	if err != nil {
		return nil, err
	}
	for _, m := range msgs {
		if m.Status != "sent" {
			continue
		}
		d.Sent.Total++
		if domain.IsGhostwrite(m.Identity) {
			d.Sent.AsUser++
		} else {
			d.Sent.Agent++
		}
		if m.Unchecked {
			d.Problems.Unchecked++
		}
		if m.ApprovalMissing {
			d.Problems.ApprovalMissing++
		}
		if m.TextChangedAfterCheck {
			d.Problems.TextChanged++
		}
		if len(m.Flags()) > 0 {
			d.Problems.Messages = append(d.Problems.Messages, DigestMessage{ID: m.ID, At: m.CreatedAt, To: m.To, Flags: m.Flags(), Preview: m.Preview})
		}
		if o := m.IdentityOverride; o != nil {
			d.IdentityOverrides = append(d.IdentityOverrides, digestOverride(p, m, d.Lang))
		}
	}

	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	mems, err := st.ListMemories(ctx, domain.MemoryFilter{Status: "confirmed"})
	if err != nil {
		return nil, Internal(err, "")
	}
	all, err := st.ListMessages(ctx, domain.MessageFilter{})
	if err != nil {
		return nil, Internal(err, "")
	}
	now := time.Now().In(relationshipLocation(p))
	contactIDs := []string{}
	seenContacts := map[string]bool{}
	for _, m := range mems {
		if !seenContacts[m.ContactID] {
			seenContacts[m.ContactID] = true
			contactIDs = append(contactIDs, m.ContactID)
		}
	}
	rels, err := relationshipData(st, contactIDs, now)
	if err != nil {
		return nil, err
	}
	medians := map[string]*int64{}
	for _, r := range rels {
		medians[r.ContactID] = r.MedianReplySeconds
	}
	unanswered := unansweredInbound(all)
	for _, m := range all {
		if unanswered[m.ID] && len(d.Due.UnansweredInbound) < 20 {
			d.Due.UnansweredInbound = append(d.Due.UnansweredInbound, DigestMessage{ID: m.ID, At: m.CreatedAt, To: []string{m.From}, Flags: []string{}})
		}
	}
	d.Due.Items = digestDueItems(mems, medians, now)
	outs, err := s.ListOutcomes("")
	if err != nil {
		return nil, err
	}
	for _, o := range outs {
		if o.Result == "no_reply" && len(d.Due.NoReply) < 20 {
			d.Due.NoReply = append(d.Due.NoReply, o.MessageID)
		}
	}
	aps, err := st.ListApprovals(ctx, "")
	if err != nil {
		return nil, Internal(err, "")
	}
	for _, a := range aps {
		da := DigestApproval{ID: a.ID, Status: a.Status, CreatedAt: a.CreatedAt, DecidedAt: a.DecidedAt, DecidedVia: a.DecidedVia, Said: a.Said}
		switch {
		case a.Status == "pending":
			d.Approvals.Pending = append(d.Approvals.Pending, da)
		case a.DecidedAt >= from:
			d.Approvals.Decided = append(d.Approvals.Decided, da)
		}
	}
	if v, err := s.GetSetup(); err == nil && !v.Done {
		d.PeopleToConfirm = v.Progress.Guessed + v.Progress.Pending
	}
	vs, err := st.ListPolicyVersions(ctx, from, 0)
	if err != nil {
		return nil, Internal(err, "")
	}
	for _, v := range vs {
		if v.Consent != "" {
			d.RiskyChanges = append(d.RiskyChanges, digestChange(p, v, d.Lang))
		}
	}
	d.Review, err = s.reviewDigest(st, p, msgs, from)
	if err != nil {
		return nil, err
	}
	d.Text = d.render("")
	return d, nil
}

func digestDueItems(mems []domain.Memory, medians map[string]*int64, now time.Time) []DigestDue {
	sortMemoryDeadlines(mems, now.Location())
	items := []DigestDue{}
	for _, m := range mems {
		if len(items) >= 20 {
			break
		}
		due := parseRelationshipDue(m.DueAt)
		overdue := due.overdue(now)
		switch m.Owes {
		case "me":
			if !due.withinWeek(now) {
				continue
			}
		case "them":
			if due.empty() {
				overdue = now.Sub(recordTime(m.CreatedAt)) > outcomeThreshold(medians[m.ContactID])
			}
			if !overdue && (due.dateOnly || !due.at.Equal(now)) {
				continue
			}
		default:
			continue
		}
		items = append(items, DigestDue{ID: m.ID, ContactID: m.ContactID, Text: m.Text, Owes: m.Owes, DueAt: m.DueAt, Overdue: overdue})
	}
	return items
}

// SetLink adds the sign-in link to the digest and its text.
func (d *Digest) SetLink(link string) {
	d.Link = link
	d.Text = d.render(link)
}

// render writes the digest as a few lines for the user: problems first,
// then what waits, then what went out; "all fine" when nothing needs them.
func (d *Digest) render(link string) string {
	t := func(key string, args ...any) string { return i18n.T(d.Lang, key, args...) }
	var lines []string
	pr := d.Problems
	if n := pr.Unchecked + pr.ApprovalMissing + pr.TextChanged; n > 0 {
		var parts []string
		if pr.ApprovalMissing > 0 {
			parts = append(parts, t("digest.approval_missing", pr.ApprovalMissing))
		}
		if pr.Unchecked > 0 {
			parts = append(parts, t("digest.unchecked", pr.Unchecked))
		}
		if pr.TextChanged > 0 {
			parts = append(parts, t("digest.text_changed", pr.TextChanged))
		}
		lines = append(lines, t("digest.problems", len(pr.Messages), strings.Join(parts, t("digest.sep"))))
	}
	if d.Review != nil {
		for _, h := range d.Review.Tightened[:min(5, len(d.Review.Tightened))] {
			lines = append(lines, t("review.tightening_line", h.Scope, h.From, h.To, h.Reason))
		}
		if n := len(d.Review.Tightened); n > 5 {
			lines = append(lines, t("review.tightened", n))
		}
		for _, item := range d.Review.Suggestions[:min(5, len(d.Review.Suggestions))] {
			c := item.Counts
			lines = append(lines, t("review.suggestion_line", item.Scope, item.From, item.To, c.Unchanged, c.Approvals-c.Pending, c.Rejected))
		}
		if n := len(d.Review.Suggestions); n > 5 {
			lines = append(lines, t("review.suggestions", n))
		}
		if n := len(d.Review.AfterSend); n > 0 {
			lines = append(lines, t("review.after", n))
		}
	}
	if n := len(d.Approvals.Pending); n > 0 {
		lines = append(lines, t("digest.pending", n))
	}
	if n := len(d.Due.Items); n > 0 {
		lines = append(lines, t("digest.due", n))
	}
	if n := len(d.Due.UnansweredInbound); n > 0 {
		lines = append(lines, t("digest.unanswered_inbound", n))
	}
	if n := len(d.Due.NoReply); n > 0 {
		lines = append(lines, t("digest.no_reply", n))
	}
	for _, o := range d.IdentityOverrides {
		lines = append(lines, o.Summary)
	}
	if d.PeopleToConfirm > 0 {
		lines = append(lines, t("digest.people", d.PeopleToConfirm))
	}
	for _, v := range d.RiskyChanges {
		line := t("digest.risky", v.CreatedAt[:10], v.Summary, viaName(d.Lang, v.Via))
		if v.Said != "" {
			line += t("digest.said", v.Said)
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		lines = append(lines, t("digest.all_fine"))
	}
	sent := t("digest.sent", d.Sent.Total, d.Sent.Agent, d.Sent.AsUser)
	if n := len(d.Approvals.Decided); n > 0 {
		sent += t("digest.decided", n)
	}
	lines = append(lines, sent)
	if link != "" {
		lines = append(lines, t("digest.link", link))
	}
	return strings.Join(lines, "\n")
}

// digestChange names what a risky change did. Names come from the policy as
// it is now; a rule's text is the one recorded with the change.
func digestChange(p *domain.Policy, v domain.PolicyVersion, lang string) DigestChange {
	c := DigestChange{PolicyVersion: v.Readable()}
	if v.Scope != "" {
		c.ScopeName = sourceOf(p, v.Scope, lang).Name
		if t, id, _ := strings.Cut(v.Scope, ":"); t == "audience" && i18n.Has(lang, "decision.audience."+id) {
			c.ScopeName = i18n.T(lang, "decision.audience."+id) // "all group chats", not "Group chats"
		}
	}
	if v.PackID != "" {
		c.PackName = v.PackID
		if pk := p.Pack(v.PackID); pk != nil {
			c.PackName = pk.Name
		}
	}
	key := "decision." + v.Action
	switch {
	case v.RuleText != "" && i18n.Has(lang, key):
		c.Summary = i18n.T(lang, key, v.RuleText, c.ScopeName)
	case v.PackID != "" && i18n.Has(lang, key):
		c.Summary = i18n.T(lang, key, c.PackName, spaced(lang, c.ScopeName))
	case strings.HasPrefix(v.Action, "identity_") && c.ScopeName != "" && i18n.Has(lang, key):
		c.Summary = i18n.T(lang, key, spaced(lang, c.ScopeName))
	default:
		c.Summary = i18n.T(lang, "decision.agreed", firstLine(c.Consent))
	}
	return c
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	text, _ := domain.SplitConsent(s)
	return text
}

func viaName(lang, via string) string {
	if via == "" {
		via = domain.ViaCLI
	}
	return i18n.T(lang, "via."+via)
}

// digestOverride describes a message signed as asked, in the user's
// language.
func digestOverride(p *domain.Policy, m domain.MessageRecord, lang string) DigestOverride {
	o := m.IdentityOverride
	var names []string
	for _, id := range m.To {
		switch c, g := p.Contact(id), p.Group(id); {
		case c != nil:
			names = append(names, c.Name)
		case g != nil:
			names = append(names, g.Name)
		default:
			names = append(names, id)
		}
	}
	at := m.CreatedAt
	if len(at) >= 10 {
		at = at[:10]
	}
	sum := i18n.T(lang, "digest.identity_override", at, i18n.List(lang, names),
		i18n.T(lang, "identity.name."+o.Mode), i18n.T(lang, "identity.name."+o.Configured))
	switch {
	case o.Said != "":
		sum += i18n.T(lang, "digest.said", o.Said)
	case o.Via == domain.ViaWeb:
		sum += i18n.T(lang, "digest.chosen_web")
	}
	return DigestOverride{ID: m.ID, At: m.CreatedAt, To: m.To, Mode: o.Mode, Configured: o.Configured, Said: o.Said, Via: o.Via, Summary: sum}
}
