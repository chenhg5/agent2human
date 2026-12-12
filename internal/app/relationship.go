package app

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
)

var kindNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

type MemoryItem struct {
	Kind       string `json:"kind"`
	Text       string `json:"text"`
	Owes       string `json:"owes,omitempty"`
	DueAt      string `json:"due_at,omitempty"`
	Repeat     string `json:"repeat,omitempty"`
	SourceNote string `json:"source_note,omitempty"`
}

type MemoryProposal struct {
	Source     string             `json:"source"`
	Resolves   []string           `json:"resolves,omitempty"`
	NeedsReply *bool              `json:"needs_reply,omitempty"`
	Items      []MemoryItem       `json:"items"`
	NewKind    *domain.MemoryKind `json:"new_kind,omitempty"`
}

type MemoryProposeResult struct {
	Resolved   []domain.Memory    `json:"resolved,omitempty"`
	NeedsReply *bool              `json:"needs_reply,omitempty"`
	Items      []domain.Memory    `json:"items"`
	NewKind    *domain.MemoryKind `json:"new_kind,omitempty"`
	DryRun     bool               `json:"dry_run,omitempty"`
}

func validateKind(k domain.MemoryKind) error {
	if !kindNamePattern.MatchString(k.Name) || len(k.Name) > 64 {
		return Invalid("invalid_kind", "use a stable lowercase name with letters, digits and underscores", "invalid memory kind name")
	}
	if strings.TrimSpace(k.About) == "" {
		return Invalid("invalid_kind", "describe in --about what the model should extract", "memory kind needs an about sentence")
	}
	if !domain.Contains(domain.MemoryOwes, k.DefaultOwes) || !domain.Contains(domain.MemoryRepeats, k.DefaultRepeat) || !domain.Contains(domain.AutoConfirmModes, k.AutoConfirm) {
		return Invalid("invalid_kind", "use owes me|them|empty, repeat yearly|monthly|weekly|empty, auto-confirm none|own_outbound|always", "invalid memory kind defaults")
	}
	return nil
}

func (s *Service) MemoryKinds() ([]domain.MemoryKind, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	k, err := st.ListMemoryKinds(context.Background())
	if err != nil {
		return nil, Internal(err, "")
	}
	p, err := st.LoadPolicy(context.Background())
	if err != nil {
		return nil, Internal(err, "")
	}
	lang := policyLang(p)
	for i := range k {
		key := "memory.kind." + k[i].Name + ".name"
		if i18n.Has(lang, key) {
			k[i].DisplayName = i18n.T(lang, key)
		}
		if strings.HasPrefix(k[i].About, "memory.kind.") {
			k[i].DisplayAbout = i18n.T(lang, k[i].About)
		}
	}
	return k, nil
}

// SaveMemoryKind stores a user-defined kind, or edits one already present.
func (s *Service) SaveMemoryKind(k domain.MemoryKind, create, dryRun bool) (*domain.MemoryKind, error) {
	if err := validateKind(k); err != nil {
		return nil, err
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	old, err := st.GetMemoryKind(ctx, k.Name)
	if err != nil {
		return nil, Internal(err, "")
	}
	if create && old != nil {
		return nil, Conflict("kind_exists", "choose another name or use memory kind update", "memory kind already exists")
	}
	if !create && old == nil {
		return nil, NotFound("kind_not_found", "list kinds with a2h memory kind list", "memory kind not found")
	}
	if old != nil {
		k.BuiltInStarter = old.BuiltInStarter
	}
	if k.Status == "" {
		k.Status = "confirmed"
	}
	if k.Status != "confirmed" && k.Status != "proposed" {
		return nil, Invalid("invalid_kind", "use confirmed or proposed", "invalid kind status")
	}
	if !dryRun {
		if err := st.SaveMemoryKind(ctx, k); err != nil {
			return nil, Internal(err, "")
		}
	}
	return &k, nil
}

func (s *Service) RemoveMemoryKind(name string, dryRun bool) (map[string]any, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	k, err := st.GetMemoryKind(ctx, name)
	if err != nil {
		return nil, Internal(err, "")
	}
	if k == nil {
		return nil, NotFound("kind_not_found", "list kinds with a2h memory kind list", "memory kind not found")
	}
	mems, err := st.ListMemories(ctx, domain.MemoryFilter{Kind: name})
	if err != nil {
		return nil, Internal(err, "")
	}
	if len(mems) > 0 {
		return nil, Conflict("kind_in_use", "move or remove its memories before deleting the kind", "memory kind has entries")
	}
	if !dryRun {
		if _, err := st.DeleteMemoryKind(ctx, name); err != nil {
			return nil, Internal(err, "")
		}
	}
	return map[string]any{"removed": name, "dry_run": dryRun}, nil
}

func normalizeDue(v string) (string, error) {
	if v == "" {
		return "", nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.UTC().Format(time.RFC3339), nil
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return t.UTC().Format(time.RFC3339), nil
	}
	return "", Invalid("invalid_due", "use YYYY-MM-DD or RFC 3339", "due_at is not a date or time")
}

func memoryFromItem(contact, source string, item MemoryItem, k domain.MemoryKind) (domain.Memory, error) {
	m := domain.Memory{ContactID: contact, Kind: item.Kind, Text: strings.TrimSpace(item.Text), Owes: item.Owes, DueAt: item.DueAt,
		Repeat: item.Repeat, Source: source, SourceNote: item.SourceNote, Status: "proposed"}
	if m.Text == "" {
		return m, Invalid("invalid_memory", "give each memory a short text", "memory text is empty")
	}
	if m.Owes == "" {
		m.Owes = k.DefaultOwes
	}
	if m.Repeat == "" {
		m.Repeat = k.DefaultRepeat
	}
	if !domain.Contains(domain.MemoryOwes, m.Owes) || !domain.Contains(domain.MemoryRepeats, m.Repeat) {
		return m, Invalid("invalid_memory", "use owes me|them|empty and repeat yearly|monthly|weekly|empty", "invalid memory attribute")
	}
	due, err := normalizeDue(m.DueAt)
	if err != nil {
		return m, err
	}
	m.DueAt = due
	if k.NeedsDue && due == "" {
		return m, Invalid("missing_due", "give this kind a due_at date", "memory kind requires a due date")
	}
	return m, nil
}

// ProposeMemories accepts model-produced structure; only the kind's setting
// may auto-confirm, and only after the cited source has been checked.
func (s *Service) ProposeMemories(contact string, p MemoryProposal, dryRun bool) (*MemoryProposeResult, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	policy, err := st.LoadPolicy(ctx)
	if err != nil {
		return nil, Internal(err, "")
	}
	if err := checkRecipient(policy, contact); err != nil {
		return nil, err
	}
	if p.Source == "" {
		return nil, Invalid("missing_source", "set source to ml_..., ck_... or manual", "memory proposal needs a source")
	}
	ownOutbound := false
	var source *domain.MessageRecord
	switch {
	case p.Source == "manual":
	case strings.HasPrefix(p.Source, "ml_"):
		m, e := st.GetMessage(ctx, p.Source)
		if e != nil {
			return nil, Internal(e, "")
		}
		if m == nil {
			return nil, NotFound("message_not_found", "use a message id from message log add", "source message not found")
		}
		source = m
		if m.Direction == "out" {
			if !domain.Contains(m.To, contact) {
				return nil, Invalid("invalid_source", "use a message involving this contact", "source does not involve contact")
			}
			ownOutbound = m.Status == "sent"
		} else if m.From != contact {
			return nil, Invalid("invalid_source", "use a message from this contact", "source does not involve contact")
		}
	case strings.HasPrefix(p.Source, "ck_"):
		c, e := st.GetCheck(ctx, p.Source)
		if e != nil {
			return nil, Internal(e, "")
		}
		if c == nil {
			return nil, NotFound("check_not_found", "use a check id from draft check", "source check not found")
		}
		if !domain.Contains(c.To, contact) {
			return nil, Invalid("invalid_source", "use a check for this contact", "source does not involve contact")
		}
	default:
		return nil, Invalid("invalid_source", "use source ml_..., ck_... or manual", "invalid source")
	}
	if p.NeedsReply != nil && (source == nil || source.Direction != "in") {
		return nil, Invalid("invalid_source", "use an incoming message as the source for needs_reply", "needs_reply requires an incoming message")
	}
	if len(p.Resolves) > 0 && (source == nil || source.Direction == "out" && !ownOutbound) {
		return nil, Invalid("invalid_source", "use a sent or received message as the source for resolves", "resolves requires a sent or received message")
	}
	res := &MemoryProposeResult{Items: []domain.Memory{}, NeedsReply: p.NeedsReply, DryRun: dryRun}
	seen := map[string]bool{}
	for _, id := range p.Resolves {
		if seen[id] {
			continue
		}
		seen[id] = true
		m, err := st.GetMemory(ctx, id)
		if err != nil {
			return nil, Internal(err, "")
		}
		if m == nil || m.ContactID != contact || m.Status != "confirmed" && m.Status != "proposed" {
			return nil, Invalid("invalid_resolution", "use open memory ids for this contact", "resolves contains a memory that is missing, closed or belongs to another contact")
		}
		m.Status, m.DoneAt, m.ResolvedBy = "done", source.CreatedAt, source.ID
		res.Resolved = append(res.Resolved, *m)
	}
	if p.NewKind != nil {
		k := *p.NewKind
		k.Status = "proposed"
		k.AutoConfirm = "none"
		k.BuiltInStarter = false
		if err := validateKind(k); err != nil {
			return nil, err
		}
		old, e := st.GetMemoryKind(ctx, k.Name)
		if e != nil {
			return nil, Internal(e, "")
		}
		if old != nil {
			return nil, Conflict("kind_exists", "use an existing kind or choose another name", "proposed kind exists")
		}
		res.NewKind = &k
	}
	for _, item := range p.Items {
		var k *domain.MemoryKind
		if res.NewKind != nil && item.Kind == res.NewKind.Name {
			k = res.NewKind
		} else {
			k, err = st.GetMemoryKind(ctx, item.Kind)
			if err != nil {
				return nil, Internal(err, "")
			}
		}
		if k == nil {
			return nil, Invalid("invalid_kind", "list memory kinds or propose new_kind", "unknown memory kind")
		}
		defaults := *k
		// Model output may leave an ambiguous date empty rather than invent it.
		if source != nil {
			defaults.NeedsDue = false
		}
		m, e := memoryFromItem(contact, p.Source, item, defaults)
		if e != nil {
			return nil, e
		}
		if k.Status == "confirmed" && (k.AutoConfirm == "always" || k.AutoConfirm == "own_outbound" && ownOutbound) {
			m.Status = "confirmed"
		}
		res.Items = append(res.Items, m)
	}
	if dryRun {
		return res, nil
	}
	if res.NewKind != nil || len(res.Items) > 0 || len(res.Resolved) > 0 || res.NeedsReply != nil {
		applied, err := st.ApplyMemoryProposal(ctx, res.NewKind, res.Items, res.Resolved, source, res.NeedsReply)
		if err != nil {
			return nil, Internal(err, "")
		}
		if !applied {
			return nil, Conflict("proposal_changed", "refresh the message and open memories, then retry", "the source or an open memory changed")
		}
	}
	return res, nil
}

func (s *Service) ListMemories(f domain.MemoryFilter) ([]domain.Memory, error) {
	if f.Status != "" && !domain.Contains(domain.MemoryStatuses, f.Status) {
		return nil, Invalid("invalid_status", "use proposed|confirmed|done|dismissed", "unknown memory status")
	}
	if f.DueBefore != "" {
		t, e := normalizeDue(f.DueBefore)
		if e != nil {
			return nil, e
		}
		f.DueBefore = t
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	m, e := st.ListMemories(context.Background(), f)
	if e != nil {
		return nil, Internal(e, "")
	}
	return m, nil
}

func (s *Service) AddMemoryManual(contact string, item MemoryItem, dryRun bool) (*domain.Memory, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	p, e := st.LoadPolicy(ctx)
	if e != nil {
		return nil, Internal(e, "")
	}
	if e := checkRecipient(p, contact); e != nil {
		return nil, e
	}
	k, e := st.GetMemoryKind(ctx, item.Kind)
	if e != nil {
		return nil, Internal(e, "")
	}
	if k == nil || k.Status != "confirmed" {
		return nil, Invalid("invalid_kind", "use a confirmed kind from memory kind list", "memory kind unavailable")
	}
	m, e := memoryFromItem(contact, "manual", item, *k)
	if e != nil {
		return nil, e
	}
	m.Status = "confirmed"
	if !dryRun {
		if e := st.AddMemory(ctx, &m); e != nil {
			return nil, Internal(e, "")
		}
	}
	return &m, nil
}

type MemoryChanges struct{ Text, Kind, Owes, DueAt, Repeat *string }

func (s *Service) ChangeMemory(id, action string, changes MemoryChanges, via, said string, dryRun bool) (*domain.Memory, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	m, e := st.GetMemory(ctx, id)
	if e != nil {
		return nil, Internal(e, "")
	}
	if m == nil {
		return nil, NotFound("memory_not_found", "list entries with a2h memory list", "memory not found")
	}
	if changes.Kind != nil {
		m.Kind = *changes.Kind
	}
	if changes.Text != nil {
		m.Text = *changes.Text
	}
	if changes.Owes != nil {
		m.Owes = *changes.Owes
	}
	if changes.DueAt != nil {
		m.DueAt = *changes.DueAt
	}
	if changes.Repeat != nil {
		m.Repeat = *changes.Repeat
	}
	if action != "" {
		m.Status = action
		if action == "confirm" {
			m.Status = "confirmed"
		}
		if action == "done" {
			m.DoneAt = time.Now().UTC().Format(time.RFC3339)
		} else {
			m.DoneAt = ""
		}
		m.ResolvedBy = ""
	}
	k, e := st.GetMemoryKind(ctx, m.Kind)
	if e != nil {
		return nil, Internal(e, "")
	}
	if k == nil || k.Status != "confirmed" && action == "confirm" {
		return nil, Invalid("invalid_kind", "use a confirmed kind", "memory kind unavailable")
	}
	defaults := *k
	if m.DueAt == "" && changes.Kind == nil && changes.DueAt == nil {
		defaults.NeedsDue = false
	}
	validated, e := memoryFromItem(m.ContactID, m.Source, MemoryItem{Kind: m.Kind, Text: m.Text, Owes: m.Owes, DueAt: m.DueAt, Repeat: m.Repeat}, defaults)
	if e != nil {
		return nil, e
	}
	m.DueAt = validated.DueAt
	if via != "" {
		m.Via = via
	}
	if said != "" {
		m.Said = said
	}
	if !dryRun {
		if e := st.SaveMemory(ctx, m); e != nil {
			return nil, Internal(e, "")
		}
	}
	return m, nil
}

func (s *Service) RemoveMemory(id string, dryRun bool) (map[string]any, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	m, e := st.GetMemory(ctx, id)
	if e != nil {
		return nil, Internal(e, "")
	}
	if m == nil {
		return nil, NotFound("memory_not_found", "list entries with a2h memory list", "memory not found")
	}
	if !dryRun {
		if _, e := st.DeleteMemory(ctx, id); e != nil {
			return nil, Internal(e, "")
		}
	}
	return map[string]any{"removed": id, "dry_run": dryRun}, nil
}

type OutcomeChanges struct {
	ExpectsReply *bool
	Result, Tone *string
	Tags         []string
	HasTags      bool
	SetBy        string
}

func (s *Service) SetOutcome(id string, ch OutcomeChanges, dryRun bool) (*domain.Outcome, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	m, e := st.GetMessage(ctx, id)
	if e != nil {
		return nil, Internal(e, "")
	}
	if m == nil {
		return nil, NotFound("message_not_found", "use an outgoing id from message log list", "message not found")
	}
	if m.Direction != "out" {
		return nil, Invalid("invalid_outcome", "use an outgoing message id", "outcomes belong to outgoing messages")
	}
	o, e := st.GetOutcome(ctx, id)
	if e != nil {
		return nil, Internal(e, "")
	}
	if o == nil {
		o = &domain.Outcome{MessageID: id, Tags: []string{}}
	}
	if ch.ExpectsReply != nil {
		o.ExpectsReply = *ch.ExpectsReply
	}
	if ch.Result != nil {
		o.Result = *ch.Result
	}
	if ch.Tone != nil {
		o.Tone = *ch.Tone
	}
	if ch.HasTags {
		o.Tags = ch.Tags
	}
	if ch.SetBy != "" {
		o.SetBy = ch.SetBy
	} else {
		o.SetBy = "model"
	}
	if !domain.Contains(domain.OutcomeResults, o.Result) || !domain.Contains(domain.OutcomeTones, o.Tone) || !domain.Contains([]string{"model", "user", "auto"}, o.SetBy) {
		return nil, Invalid("invalid_outcome", "use result answered|agreed|declined|partial|no_reply and tone warmer|same|colder", "invalid outcome value")
	}
	if o.ReplyMessageID != "" && o.Result == "no_reply" {
		return nil, Invalid("invalid_outcome", "a recorded reply cannot have result no_reply", "reply already recorded")
	}
	if !dryRun {
		if e := st.SaveOutcome(ctx, o); e != nil {
			return nil, Internal(e, "")
		}
	}
	return o, nil
}

func (s *Service) InboundText(mode string, dryRun bool) (map[string]any, error) {
	if mode != "" && !domain.Contains(domain.InboundTextModes, mode) {
		return nil, Invalid("invalid_inbound_text", "use none|summary|text", "invalid inbound text setting")
	}
	st, e := s.open()
	if e != nil {
		return nil, e
	}
	defer st.Close()
	ctx := context.Background()
	if mode != "" && !dryRun {
		if e := st.SetRelationshipSetting(ctx, "inbound_text", mode); e != nil {
			return nil, Internal(e, "")
		}
	}
	if mode == "" {
		mode, e = st.RelationshipSetting(ctx, "inbound_text")
		if e != nil {
			return nil, Internal(e, "")
		}
	}
	return map[string]any{"inbound_text": mode, "dry_run": dryRun}, nil
}
