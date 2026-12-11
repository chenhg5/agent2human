package domain

import (
	"fmt"
	"strings"
)

// Clearance levels, lowest first: what a recipient may be told.
var ClearanceLevels = []string{"public", "internal", "confidential", "restricted"}

// DefaultClearance applies when no layer sets one.
const DefaultClearance = "public"

// ClearanceRank orders clearance levels (public 0 ... restricted 3); an
// unknown level ranks lowest.
func ClearanceRank(level string) int {
	for i, l := range ClearanceLevels {
		if l == level {
			return i
		}
	}
	return 0
}

// Sensitivity is a category of information with the clearance a
// recipient needs to be told about it (compensation: confidential). Terms
// are the words that show a text touches it.
type Sensitivity struct {
	ID          string   `yaml:"id" json:"id"`
	Name        string   `yaml:"name" json:"name"`
	Level       string   `yaml:"level" json:"level"`
	Terms       []string `yaml:"terms" json:"terms"`
	Description string   `yaml:"description,omitempty" json:"description,omitempty"`
}

// Withheld lists the categories above clearance, in policy order.
func (p *Policy) Withheld(clearance string) []Sensitivity {
	var out []Sensitivity
	for _, s := range p.Sensitivity {
		if ClearanceRank(s.Level) > ClearanceRank(clearance) {
			out = append(out, s)
		}
	}
	return out
}

// SensitivityCategory returns the category with id, or nil.
func (p *Policy) SensitivityCategory(id string) *Sensitivity {
	for i := range p.Sensitivity {
		if p.Sensitivity[i].ID == id {
			return &p.Sensitivity[i]
		}
	}
	return nil
}

func (p *Policy) validateSensitivity(add func(path, format string, args ...any)) {
	seen := map[string]bool{}
	for i, s := range p.Sensitivity {
		path := fmt.Sprintf("sensitivity[%d]", i)
		switch {
		case s.ID == "":
			add(path+".id", "is required")
		case !idRE.MatchString(s.ID):
			add(path+".id", "%q must be lowercase letters, digits and _ and start with a letter", s.ID)
		case seen[s.ID]:
			add(path+".id", "duplicate id %q", s.ID)
		}
		seen[s.ID] = true
		if strings.TrimSpace(s.Name) == "" {
			add(path+".name", "is required")
		}
		if !Contains(ClearanceLevels[1:], s.Level) {
			add(path+".level", "must be one of %v, got %q", ClearanceLevels[1:], s.Level)
		}
		if len(cleanList(s.Terms)) == 0 {
			add(path+".terms", "needs at least one term, e.g. [薪资, salary]")
		}
	}
}

// clearanceOutsideLayers reports clearance set on layers that cannot carry
// it: only global, roles, contacts and groups grant clearance; familiarity,
// attributes, locales, scenarios and channels are not authorization.
func (p *Policy) clearanceOutsideLayers(add func(path, format string, args ...any)) {
	msg := "clearance can only be set globally, on a role, a contact or a group; familiarity, attributes, locales, scenarios and channels do not grant it"
	for tag, l := range p.Locales {
		if l != nil && l.Knobs != nil && l.Knobs.Clearance != nil {
			add("locales."+tag+".knobs.clearance", msg)
		}
	}
	for i, s := range p.Scenarios {
		if s.Knobs != nil && s.Knobs.Clearance != nil {
			add(fmt.Sprintf("scenarios[%d].knobs.clearance", i), msg)
		}
	}
	for i, c := range p.Platforms {
		if c.Knobs != nil && c.Knobs.Clearance != nil {
			add(fmt.Sprintf("platforms[%d].knobs.clearance", i), msg)
		}
	}
	for i, d := range p.Attributes {
		for _, v := range sortedKeys(d.Layers) {
			if l := d.Layers[v]; l != nil && l.Knobs != nil && l.Knobs.Clearance != nil {
				add(fmt.Sprintf("attributes[%d].layers.%s.knobs.clearance", i, v), msg)
			}
		}
	}
}

// defaultRoleClearance is what the default packs give their roles; policy
// packs in format 1 and 2, and databases migrated from them, get it for
// roles with these ids that set none.
var defaultRoleClearance = map[string]string{
	"customer": "public", "user": "public", "partner": "public", "intern": "public",
	"peer": "internal", "cross_team": "internal", "report": "internal",
	"manager": "confidential", "boss": "restricted",
}

// ApplyDefaultRoleClearance gives the default packs' roles their default
// clearance when they set none. Used when reading format 1 and 2 packs.
func (p *Policy) ApplyDefaultRoleClearance() {
	for i := range p.Roles {
		r := &p.Roles[i]
		level, ok := defaultRoleClearance[r.ID]
		if !ok || (r.Knobs != nil && r.Knobs.Clearance != nil) {
			continue
		}
		if r.Knobs == nil {
			r.Knobs = &Knobs{}
		}
		l := level
		r.Knobs.Clearance = &l
	}
}
