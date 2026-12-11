package domain

import (
	"fmt"
	"regexp"
)

// Knobs are the style settings that can sit on the global layer, a role, a
// scenario, a channel or a contact. Unset fields are nil; when layers merge
// (T4) the most specific layer that sets a field wins, and numeric limits
// only tighten.
type Knobs struct {
	Format     *Format         `yaml:"format,omitempty" json:"format,omitempty"`
	Identity   *IdentityFormat `yaml:"identity,omitempty" json:"identity,omitempty"`
	Formality  *int            `yaml:"formality,omitempty" json:"formality,omitempty"`   // 1-5
	Length     *Length         `yaml:"length,omitempty" json:"length,omitempty"`         // size limits
	Structure  *string         `yaml:"structure,omitempty" json:"structure,omitempty"`   // conclusion_first | context_first | bullets
	Directness *int            `yaml:"directness,omitempty" json:"directness,omitempty"` // 1-5
	Warmth     *int            `yaml:"warmth,omitempty" json:"warmth,omitempty"`         // 1-5
	Language   *string         `yaml:"language,omitempty" json:"language,omitempty"`     // zh | en | mixed
	Honorific  *string         `yaml:"honorific,omitempty" json:"honorific,omitempty"`   // free text, e.g. "张总"
	Emoji      *string         `yaml:"emoji,omitempty" json:"emoji,omitempty"`           // none | few | free
	AskStyle   *string         `yaml:"ask_style,omitempty" json:"ask_style,omitempty"`   // options | open
	Timing     *Timing         `yaml:"timing,omitempty" json:"timing,omitempty"`
	// Clearance is the highest sensitivity level the recipient may be
	// told about: public | internal | confidential | restricted.
	Clearance *string `yaml:"clearance,omitempty" json:"clearance,omitempty"`
}

// Length bounds the size of a message.
type Length struct {
	Level    *string `yaml:"level,omitempty" json:"level,omitempty"` // very_short | short | medium | long
	MaxChars *int    `yaml:"max_chars,omitempty" json:"max_chars,omitempty"`
	MaxLines *int    `yaml:"max_lines,omitempty" json:"max_lines,omitempty"`
}

// Timing describes when a person may be contacted.
type Timing struct {
	Timezone        *string `yaml:"timezone,omitempty" json:"timezone,omitempty"`       // IANA name, e.g. Asia/Shanghai
	QuietHours      *string `yaml:"quiet_hours,omitempty" json:"quiet_hours,omitempty"` // "22:00-09:30"
	CooldownMinutes *int    `yaml:"cooldown_minutes,omitempty" json:"cooldown_minutes,omitempty"`
}

// Allowed enum values for knobs.
var (
	StructureValues = []string{"conclusion_first", "context_first", "bullets"}
	LanguageValues  = []string{"zh", "en", "mixed"}
	EmojiValues     = []string{"none", "few", "free"}
	AskStyleValues  = []string{"options", "open"}
	LengthLevels    = []string{"very_short", "short", "medium", "long"}
)

var quietHoursRE = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d-([01]\d|2[0-3]):[0-5]\d$`)

// IdentityModes: agent writes as the user's agent (with a footer); as_user
// ghostwrites in the user's voice. as_user may be set on a role, contact,
// group or channel, never globally.
var IdentityModes = []string{"agent", "as_user", "as_user_direct"}

// IsGhostwrite reports whether an identity mode writes in the user's
// voice: as_user (important messages wait for the user) or as_user_direct
// (sent without the user's review).
func IsGhostwrite(mode any) bool { return mode == "as_user" || mode == "as_user_direct" }

// IsAsUser reports whether k sets identity.mode as_user.
func (k *Knobs) IsAsUser() bool {
	return k != nil && k.Identity != nil && k.Identity.Mode != nil && IsGhostwrite(*k.Identity.Mode)
}

// IsZero reports whether no knob is set.
func (k *Knobs) IsZero() bool { return k == nil || *k == (Knobs{}) }

// Validate checks every set knob. path is the field path of the knobs block.
func (k *Knobs) Validate(path string) []Problem {
	if k == nil {
		return nil
	}
	var ps []Problem
	scale := func(name string, v *int) {
		if v != nil && (*v < 1 || *v > 5) {
			ps = append(ps, Problem{path + "." + name, fmt.Sprintf("must be 1-5, got %d", *v)})
		}
	}
	enum := func(name string, v *string, allowed []string) {
		if v != nil && !Contains(allowed, *v) {
			ps = append(ps, Problem{path + "." + name, fmt.Sprintf("must be one of %v, got %q", allowed, *v)})
		}
	}
	positive := func(name string, v *int) {
		if v != nil && *v <= 0 {
			ps = append(ps, Problem{path + "." + name, fmt.Sprintf("must be > 0, got %d", *v)})
		}
	}
	scale("formality", k.Formality)
	scale("directness", k.Directness)
	scale("warmth", k.Warmth)
	enum("structure", k.Structure, StructureValues)
	enum("language", k.Language, LanguageValues)
	enum("emoji", k.Emoji, EmojiValues)
	enum("ask_style", k.AskStyle, AskStyleValues)
	enum("clearance", k.Clearance, ClearanceLevels)
	if k.Honorific != nil && *k.Honorific == "" {
		ps = append(ps, Problem{path + ".honorific", "must not be empty; omit it instead"})
	}
	if l := k.Length; l != nil {
		enum("length.level", l.Level, LengthLevels)
		positive("length.max_chars", l.MaxChars)
		positive("length.max_lines", l.MaxLines)
	}
	if f := k.Format; f != nil {
		enum("format.layout", f.Layout, []string{"plain", "layered"})
		positive("format.details_max_lines", f.DetailsMaxLines)
		if f.Template != nil && !idRE.MatchString(*f.Template) {
			ps = append(ps, Problem{path + ".format.template", fmt.Sprintf("%q is not a format id", *f.Template)})
		}
	}
	if id := k.Identity; id != nil && id.Mode != nil {
		enum("identity.mode", id.Mode, IdentityModes)
	}
	if t := k.Timing; t != nil {
		if t.Timezone != nil && *t.Timezone == "" {
			ps = append(ps, Problem{path + ".timing.timezone", "must not be empty"})
		}
		if t.QuietHours != nil && !quietHoursRE.MatchString(*t.QuietHours) {
			ps = append(ps, Problem{path + ".timing.quiet_hours", fmt.Sprintf("must look like 22:00-09:30, got %q", *t.QuietHours)})
		}
		if t.CooldownMinutes != nil && *t.CooldownMinutes < 0 {
			ps = append(ps, Problem{path + ".timing.cooldown_minutes", "must be >= 0"})
		}
	}
	return ps
}

// Contains reports whether list contains s.
func Contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
