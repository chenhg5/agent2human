package domain

import "fmt"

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
