package domain

import (
	"fmt"
	"time"
)

// Familiarity levels: how well you know a contact, independent of their
// role. Recorded as a fact; the policy turns it into relative tone changes.
var FamiliarityLevels = []string{"stranger", "acquaintance", "familiar", "close"}

// FamiliarityLayer is the policy layer of one familiarity level. It does
// not set tone knobs outright; Adjust shifts the values the earlier layers
// produced, so a close peer stays less formal than a close boss.
type FamiliarityLayer struct {
	Description  string   `yaml:"description,omitempty" json:"description,omitempty"`
	Adjust       *Adjust  `yaml:"adjust,omitempty" json:"adjust,omitempty"`
	DisableRules []string `yaml:"disable_rules,omitempty" json:"disable_rules,omitempty"`
}

// Adjust is a relative change to the 1-5 tone knobs; results are clamped
// to 1-5.
type Adjust struct {
	Formality  *int `yaml:"formality,omitempty" json:"formality,omitempty"`
	Warmth     *int `yaml:"warmth,omitempty" json:"warmth,omitempty"`
	Directness *int `yaml:"directness,omitempty" json:"directness,omitempty"`
}

// IsZero reports whether the adjustment changes nothing.
func (a *Adjust) IsZero() bool {
	return a == nil || (val(a.Formality) == 0 && val(a.Warmth) == 0 && val(a.Directness) == 0)
}

// Fields returns the adjustment by knob name, non-zero entries only.
func (a *Adjust) Fields() map[string]int {
	out := map[string]int{}
	if a == nil {
		return out
	}
	for name, v := range map[string]*int{"formality": a.Formality, "warmth": a.Warmth, "directness": a.Directness} {
		if val(v) != 0 {
			out[name] = *v
		}
	}
	return out
}

func val(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func (p *Policy) validateFamiliarity(add func(path, format string, args ...any)) {
	for _, level := range sortedKeys(p.Familiarity) {
		path := "familiarity." + level
		if !Contains(FamiliarityLevels, level) {
			add(path, "unknown familiarity level %q; use one of %v", level, FamiliarityLevels)
		}
		l := p.Familiarity[level]
		if l == nil || l.Adjust == nil {
			continue
		}
		for name, v := range l.Adjust.Fields() {
			if v < -4 || v > 4 {
				add(fmt.Sprintf("%s.adjust.%s", path, name), "must be between -4 and +4, got %d", v)
			}
		}
	}
}

// FamiliaritySuggestion is a proposed familiarity level and why. a2h only
// knows the messages agents logged, so it suggests small steps up and
// never "close": that is for the user to say.
type FamiliaritySuggestion struct {
	Current    string   `json:"current"`
	Suggestion string   `json:"suggestion"` // "" when the history says nothing
	Change     bool     `json:"change"`
	Reasons    []string `json:"reasons"`
	Sent       int      `json:"sent"`
	FirstSent  string   `json:"first_sent_at,omitempty"`
	LastSent   string   `json:"last_sent_at,omitempty"`
}

// SuggestFamiliarity proposes a level from the times (RFC 3339, any
// order) of messages sent to a contact, as of now (RFC 3339).
func SuggestFamiliarity(current string, sent []string, now string) FamiliaritySuggestion {
	s := FamiliaritySuggestion{Current: current, Suggestion: current, Reasons: []string{}, Sent: len(sent)}
	if len(sent) == 0 {
		s.Reasons = append(s.Reasons, "no sent messages are logged for this contact; a2h cannot tell, ask the user")
		return s
	}
	ts := append([]string{}, sent...)
	sortStrings(ts)
	s.FirstSent, s.LastSent = ts[0], ts[len(ts)-1]
	days := func(a, b string) int {
		ta, err1 := parseRFC3339(a)
		tb, err2 := parseRFC3339(b)
		if err1 != nil || err2 != nil {
			return 0
		}
		return int(tb.Sub(ta).Hours() / 24)
	}
	span, idle := days(s.FirstSent, s.LastSent), days(s.LastSent, now)
	rank := map[string]int{"": 0, "stranger": 1, "acquaintance": 2, "familiar": 3, "close": 4}
	switch {
	case len(sent) >= 10 && span >= 30 && idle <= 60 && rank[current] < rank["familiar"]:
		s.Suggestion = "familiar"
		s.Reasons = append(s.Reasons, fmt.Sprintf("%d messages sent over %d days, the last %d days ago", len(sent), span, idle))
	case rank[current] < rank["acquaintance"]:
		s.Suggestion = "acquaintance"
		s.Reasons = append(s.Reasons, fmt.Sprintf("%d messages sent since %s: no longer a first contact", len(sent), s.FirstSent[:10]))
	default:
		s.Reasons = append(s.Reasons, fmt.Sprintf("%d messages sent over %d days fit %s", len(sent), span, current))
	}
	if rank[current] >= rank["familiar"] && idle > 180 {
		s.Reasons = append(s.Reasons, fmt.Sprintf("no message in %d days; ask the user whether %s still holds", idle, current))
	}
	if s.Suggestion != "close" {
		s.Reasons = append(s.Reasons, "a2h never suggests close; only the user can say that")
	}
	s.Change = s.Suggestion != current
	return s
}

func parseRFC3339(s string) (time.Time, error) { return time.Parse(time.RFC3339, s) }
