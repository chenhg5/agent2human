package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
	"github.com/chenhg5/agent2human/internal/port"
)

type promptContact struct {
	ID   string         `json:"id"`
	Name string         `json:"name"`
	Open []promptMemory `json:"open_memories,omitempty"`
}

type promptMemory struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Text  string `json:"text"`
	Owes  string `json:"owes,omitempty"`
	DueAt string `json:"due_at,omitempty"`
}

type relationshipPromptContext struct {
	Now       string          `json:"now"`
	Timezone  string          `json:"timezone"`
	Direction string          `json:"direction"`
	MessageAt string          `json:"message_at"`
	Contacts  []promptContact `json:"contacts"`
}

func promptJSON(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

func relationshipContext(ctx context.Context, st port.Store, p *domain.Policy, m *domain.MessageRecord, now time.Time) (relationshipPromptContext, error) {
	loc := time.Local
	if p.Knobs != nil && p.Knobs.Timing != nil && p.Knobs.Timing.Timezone != nil {
		if configured, err := time.LoadLocation(*p.Knobs.Timing.Timezone); err == nil {
			loc = configured
		}
	}
	result := relationshipPromptContext{
		Now: now.In(loc).Format(time.RFC3339), Timezone: loc.String(),
		Direction: m.Direction, MessageAt: recordTime(m.CreatedAt).In(loc).Format(time.RFC3339),
	}
	ids := m.To
	if m.Direction == "in" {
		ids = []string{m.From}
	}
	for _, id := range ids {
		c := promptContact{ID: id}
		if contact := p.Contact(id); contact != nil {
			c.Name = contact.Name
		} else if group := p.Group(id); group != nil {
			c.Name = group.Name
		}
		memories, err := st.ListMemories(ctx, domain.MemoryFilter{Contact: id, OpenOnly: true})
		if err != nil {
			return result, err
		}
		for _, m := range memories {
			c.Open = append(c.Open, promptMemory{m.ID, m.Kind, m.Text, m.Owes, m.DueAt})
		}
		result.Contacts = append(result.Contacts, c)
	}
	return result, nil
}

func relationshipMemoryPrompt(lang, text string, kinds []domain.MemoryKind, source string, info relationshipPromptContext) string {
	type promptKind struct {
		Name     string `json:"name"`
		About    string `json:"about"`
		Owes     string `json:"default_owes,omitempty"`
		NeedsDue bool   `json:"needs_due,omitempty"`
		Repeat   string `json:"default_repeat,omitempty"`
	}
	ks := make([]promptKind, 0, len(kinds))
	for _, k := range kinds {
		about := k.About
		if strings.HasPrefix(about, "memory.kind.") {
			about = i18n.T(lang, about)
		}
		ks = append(ks, promptKind{k.Name, about, k.DefaultOwes, k.NeedsDue, k.DefaultRepeat})
	}
	common := i18n.T(lang, "relationship.memory.context", promptJSON(info), promptJSON(ks), source, promptJSON(text))
	if info.Direction == "out" {
		return common + i18n.T(lang, "relationship.memory.out", source, source)
	}
	return common + i18n.T(lang, "relationship.memory.in", source)
}

func relationshipOutcomePrompt(lang, incoming string, outgoing *domain.MessageRecord, info relationshipPromptContext) string {
	original := ""
	if outgoing.Text != nil {
		original = *outgoing.Text
	}
	info.Contacts = slices.Clone(info.Contacts)
	for i := range info.Contacts {
		info.Contacts[i].Open = nil
	}
	return i18n.T(lang, "relationship.outcome", outgoing.ID, promptJSON(info), outgoing.CreatedAt, promptJSON(original), promptJSON(incoming), outgoing.ID)
}

func messageTimestamp(value string, now time.Time) (string, error) {
	if value == "" {
		return now.UTC().Format(time.RFC3339), nil
	}
	at, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return "", Invalid("invalid_time", "pass --sent-at as RFC 3339 with a timezone offset", "invalid message timestamp")
	}
	return at.UTC().Format(time.RFC3339), nil
}

func replyLatency(out, in string) int64 {
	a, e1 := time.Parse(time.RFC3339, out)
	b, e2 := time.Parse(time.RFC3339, in)
	if e1 != nil || e2 != nil || b.Before(a) {
		return 0
	}
	return int64(b.Sub(a).Seconds())
}
