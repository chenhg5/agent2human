package app

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
	"github.com/chenhg5/agent2human/internal/port"
)

// maxVoiceRunes caps each side of a correction.
const maxVoiceRunes = 2000

// VoiceCorrectInput records how the user would have said something.
type VoiceCorrectInput struct {
	Message  string // ml_...: a sent message; its text is the original
	To       string // a contact or group, when there is no message
	Original string // what the agent wrote, when there is no message
	Text     string // the user's version
	Reason   string
	Note     string
	Kind     string // voice | content; from the reason when empty
	Scenario string
	Channel  string
}

// VoiceResult is the outcome of recording, changing or removing
// corrections.
type VoiceResult struct {
	Changed    bool                    `json:"changed"`
	Changes    []Change                `json:"changes"`
	Correction *domain.VoiceCorrection `json:"correction,omitempty"`
	Removed    int                     `json:"removed,omitempty"`
	// Merged: the same original and text were already recorded for this
	// person; that correction was updated instead of adding another.
	Merged   bool     `json:"merged,omitempty"`
	Warnings []string `json:"warnings,omitempty"` // scenario_ignored
	DryRun   bool     `json:"dry_run,omitempty"`
}

func voiceNotFound(id string) *Error {
	return NotFound("correction_not_found", "list them with a2h voice list", "no voice correction %q", id)
}

func checkReasonKind(reason, kind string) *Error {
	if reason != "" && !domain.Contains(domain.VoiceReasons, reason) {
		return Invalid("invalid_reason", "use one of "+strings.Join(domain.VoiceReasons, ", "), "unknown reason %q", reason)
	}
	if kind != "" && !domain.Contains(domain.VoiceKinds, kind) {
		return Invalid("invalid_kind", "use voice or content", "unknown kind %q", kind)
	}
	return nil
}

// CorrectVoice records a correction: after a message was sent (Message:
// its text is the original) or from the conversation (To and Original).
func (s *Service) CorrectVoice(in VoiceCorrectInput, dryRun bool) (*VoiceResult, error) {
	in.Text = strings.TrimSpace(in.Text)
	if in.Text == "" {
		return nil, Invalid("missing_text", `pass --text "how the user would say it"`, "a correction needs the user's version")
	}
	if err := checkReasonKind(in.Reason, in.Kind); err != nil {
		return nil, err
	}
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	v := domain.VoiceCorrection{Channel: in.Channel, Reason: in.Reason, Note: strings.TrimSpace(in.Note), Text: in.Text,
		Kind: in.Kind, Via: s.via(), Said: s.said(), CreatedAt: time.Now().UTC().Format(time.RFC3339)}
	if v.Kind == "" {
		v.Kind = domain.VoiceKindFor(in.Reason)
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	switch {
	case in.Message != "":
		m, err := st.GetMessage(ctx, in.Message)
		if err != nil {
			return nil, Internal(err, "")
		}
		if m == nil {
			return nil, NotFound("message_not_found", "find it with a2h message log list", "no message %q", in.Message)
		}
		if m.Text == nil {
			return nil, Conflict("message_has_no_text", `record it from the conversation instead: a2h voice correct --to <id> --original "..." --text "..."`, "message %s was logged without its text", in.Message)
		}
		if len(m.To) != 1 {
			return nil, Invalid("several_recipients", "record it for one person: a2h voice correct --to <id> --original ...", "message %s went to %d recipients", in.Message, len(m.To))
		}
		v.Original, v.MessageID, v.ApprovalID, v.Source = *m.Text, m.ID, m.ApprovalID, "after_send"
		if v.Channel == "" {
			v.Channel = m.Channel
		}
		in.To = m.To[0]
	case in.To != "":
		v.Original, v.Source = strings.TrimSpace(in.Original), "chat"
		if v.Original == "" {
			return nil, Invalid("missing_original", `pass --original "what you wrote", or --message ml_... for a sent message`, "a correction needs the original")
		}
	default:
		return nil, Invalid("missing_target", "pass --message ml_... (a sent message) or --to <contact or group> with --original", "say which message or whom it is about")
	}
	switch {
	case p.Contact(in.To) != nil:
		v.Contact = in.To
	case p.Group(in.To) != nil:
		v.Group = in.To
	default:
		return nil, contactNotFound(in.To)
	}
	for _, side := range []string{v.Original, v.Text} {
		if n := utf8.RuneCountInString(side); n > maxVoiceRunes {
			return nil, Invalid("text_too_long", "record the sentence that changed, not the whole thread", "each side is at most %d characters, got %d", maxVoiceRunes, n)
		}
	}
	res := &VoiceResult{Changed: true, DryRun: dryRun, Changes: []Change{{Op: "create", Kind: "voice_correction", Target: v.Target(), Detail: v.Kind + "; kept on this machine only"}}}
	if strings.TrimSpace(in.Scenario) != "" {
		res.Warnings = []string{ScenarioIgnored}
	}
	same, err := sameCorrection(ctx, st, v)
	if err != nil {
		return nil, Internal(err, "")
	}
	if same != nil {
		res.Merged = true
		res.Changes[0] = Change{Op: "update", Kind: "voice_correction", Target: same.ID, Detail: "the same rewrite again", Fields: []string{"reason", "note", "via", "said", "created_at"}}
	}
	if dryRun {
		return res, nil
	}
	if res.Correction, err = saveCorrection(ctx, st, v, same); err != nil {
		return nil, Internal(err, "")
	}
	return res, nil
}

// sameCorrection finds a correction for the same contact or group with the
// same original and text (spaces at the ends aside), or nil.
func sameCorrection(ctx context.Context, st port.Store, v domain.VoiceCorrection) (*domain.VoiceCorrection, error) {
	l, err := st.ListVoiceCorrections(ctx, domain.VoiceFilter{Contact: v.Contact, Group: v.Group})
	if err != nil {
		return nil, err
	}
	for _, c := range l {
		if c.Contact == v.Contact && c.Group == v.Group && strings.TrimSpace(c.Original) == strings.TrimSpace(v.Original) && strings.TrimSpace(c.Text) == strings.TrimSpace(v.Text) {
			return &c, nil
		}
	}
	return nil, nil
}

// saveCorrection adds v, or refreshes same with it: the newer reason,
// note, where and what the user said, and the time (an empty reason or
// note keeps the old one).
func saveCorrection(ctx context.Context, st port.Store, v domain.VoiceCorrection, same *domain.VoiceCorrection) (*domain.VoiceCorrection, error) {
	if same == nil {
		return st.AddVoiceCorrection(ctx, v)
	}
	if v.Reason == "" {
		v.Reason, v.Kind = same.Reason, same.Kind
	}
	if v.Note == "" {
		v.Note = same.Note
	}
	return st.RefreshVoiceCorrection(ctx, same.ID, v)
}

// recordApprovalEdit keeps the user's edit of a ghostwritten draft as a
// voice correction. Failures are ignored: the approval stands.
func (s *Service) recordApprovalEdit(a *domain.Approval, ck *domain.CheckRecord) {
	if ck == nil || ck.Render == nil || !domain.IsGhostwrite(ck.Render.Identity) || len(ck.To) != 1 || a.FinalText == "" {
		return
	}
	p, err := s.load()
	if err != nil {
		return
	}
	v := domain.VoiceCorrection{ApprovalID: a.ID, Channel: ck.Channel, Original: a.Text, Text: a.FinalText,
		Kind: "voice", Source: "approval_edit", Via: a.DecidedVia, Said: a.Said, CreatedAt: a.DecidedAt}
	switch id := ck.To[0]; {
	case p.Contact(id) != nil:
		v.Contact = id
	case p.Group(id) != nil:
		v.Group = id
	default:
		return
	}
	st, err := s.open()
	if err != nil {
		return
	}
	defer st.Close()
	ctx := context.Background()
	same, err := sameCorrection(ctx, st, v)
	if err != nil {
		return
	}
	saveCorrection(ctx, st, v, same)
}

// ListVoice lists corrections, newest first: of a contact or group (to),
// of a kind.
func (s *Service) ListVoice(to, kind string, limit int) ([]domain.VoiceCorrection, error) {
	if err := checkReasonKind("", kind); err != nil {
		return nil, err
	}
	f := domain.VoiceFilter{Kind: kind, Limit: limit}
	if to != "" {
		p, err := s.load()
		if err != nil {
			return nil, err
		}
		switch {
		case p.Contact(to) != nil:
			f.Contact = to
		case p.Group(to) != nil:
			f.Group = to
		default:
			return nil, contactNotFound(to)
		}
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	l, err := st.ListVoiceCorrections(context.Background(), f)
	if err != nil {
		return nil, Internal(err, "")
	}
	return l, nil
}

// UpdateVoice changes a correction's kind or reason (a reason implies its
// kind unless kind is given).
func (s *Service) UpdateVoice(id string, kind, reason *string, dryRun bool) (*VoiceResult, error) {
	if kind == nil && reason == nil {
		return nil, Invalid("nothing_to_update", "pass --kind or --reason", "no change given")
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	l, err := st.ListVoiceCorrections(ctx, domain.VoiceFilter{ID: id})
	if err != nil {
		return nil, Internal(err, "")
	}
	if len(l) == 0 {
		return nil, voiceNotFound(id)
	}
	k, r := l[0].Kind, l[0].Reason
	if reason != nil {
		r = *reason
		if kind == nil {
			k = domain.VoiceKindFor(r)
		}
	}
	if kind != nil {
		k = *kind
	}
	if err := checkReasonKind(r, k); err != nil {
		return nil, err
	}
	res := &VoiceResult{Changed: k != l[0].Kind || r != l[0].Reason, DryRun: dryRun, Changes: []Change{}}
	if res.Changed {
		res.Changes = append(res.Changes, Change{Op: "update", Kind: "voice_correction", Target: id, Fields: []string{"kind", "reason"}})
	}
	if dryRun || !res.Changed {
		res.Correction = &l[0]
		return res, nil
	}
	if res.Correction, err = st.UpdateVoiceCorrection(ctx, id, k, r); err != nil {
		return nil, Internal(err, "")
	}
	return res, nil
}

// RemoveVoice deletes one correction (id), all of a contact or group (to),
// or all of them (all). Removing more than one needs confirm.
func (s *Service) RemoveVoice(id, to string, all, confirm, dryRun bool) (*VoiceResult, error) {
	f := domain.VoiceFilter{ID: id}
	target := id
	switch {
	case id != "":
	case to != "" && all:
		p, err := s.load()
		if err != nil {
			return nil, err
		}
		switch {
		case p.Contact(to) != nil:
			f.Contact = to
		case p.Group(to) != nil:
			f.Group = to
		default:
			return nil, contactNotFound(to)
		}
		target = to
	case all:
		target = "all"
	default:
		return nil, Invalid("missing_target", "pass --id vc_..., --contact <c> --all, or --all", "say which corrections to remove")
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	l, err := st.ListVoiceCorrections(ctx, f)
	if err != nil {
		return nil, Internal(err, "")
	}
	if id != "" && len(l) == 0 {
		return nil, voiceNotFound(id)
	}
	res := &VoiceResult{Changed: len(l) > 0, Removed: len(l), DryRun: dryRun, Changes: []Change{}}
	if len(l) > 0 {
		res.Changes = append(res.Changes, Change{Op: "delete", Kind: "voice_correction", Target: target})
	}
	if id == "" && !confirm && !dryRun && len(l) > 0 {
		e := Invalid("confirmation_required", "ask the user, then pass --yes", "this removes %d corrections", len(l))
		e.Details = map[string]any{"count": len(l)}
		return nil, e
	}
	if dryRun {
		return res, nil
	}
	if res.Removed, err = st.DeleteVoiceCorrections(ctx, f); err != nil {
		return nil, Internal(err, "")
	}
	return res, nil
}

// VoiceSuggestion proposes a rule from a habit the user's corrections show
// at least three times. a2h only proposes: the agent asks the user and
// adds it with a2h rule add --via chat --said.
type VoiceSuggestion struct {
	Text     string               `json:"text"`
	Kind     string               `json:"kind"`  // should
	Scope    string               `json:"scope"` // contact:<id> | group:<id>
	Evidence []string             `json:"evidence"`
	Count    int                  `json:"count"`
	Pattern  *domain.VoicePattern `json:"pattern"`
}

// minSuggest is how often a habit must show before a2h proposes a rule.
const minSuggest = 3

// SuggestVoice proposes rules from the voice corrections of one contact
// or group, or of everyone.
func (s *Service) SuggestVoice(to string) ([]VoiceSuggestion, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	if to != "" && p.Contact(to) == nil && p.Group(to) == nil {
		return nil, contactNotFound(to)
	}
	all, err := s.ListVoice("", "voice", 0)
	if err != nil {
		return nil, err
	}
	byTarget := map[string][]domain.VoiceCorrection{}
	var order []string
	for _, c := range all {
		t := c.Target()
		if to != "" && t != "contact:"+to && t != "group:"+to {
			continue
		}
		if byTarget[t] == nil {
			order = append(order, t)
		}
		byTarget[t] = append(byTarget[t], c)
	}
	lang := policyLang(p)
	out := []VoiceSuggestion{}
	for _, t := range order {
		name := sourceOf(p, t, lang).Name
		for _, pt := range domain.VoicePatterns(byTarget[t]) {
			if pt.Count < minSuggest {
				continue
			}
			var text string
			switch pt.Kind {
			case "address":
				text = i18n.T(lang, "voice.rule_address", name, pt.To, pt.From)
			case "drop_opening":
				text = i18n.T(lang, "voice.rule_drop_opening", name, pt.From)
			case "drop_closing":
				text = i18n.T(lang, "voice.rule_drop_closing", name, pt.From)
			case "shorter":
				text = i18n.T(lang, "voice.rule_shorter", name, pt.UserAvg)
			default:
				continue
			}
			ptc := pt
			out = append(out, VoiceSuggestion{Text: text, Kind: "should", Scope: t, Evidence: pt.Evidence, Count: pt.Count, Pattern: &ptc})
		}
	}
	return out, nil
}
