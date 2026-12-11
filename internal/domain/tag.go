package domain

import (
	"errors"
	"sort"
	"strings"
	"unicode/utf8"
)

// TagLayer is the policy layer of a tag: people with the tag share its
// knobs and its rules (scope tag:<name>). A tag exists while a contact has
// it, a rule hangs on it or it has a layer.
type TagLayer struct {
	Name         string   `yaml:"name" json:"name"`
	Description  string   `yaml:"description,omitempty" json:"description,omitempty"`
	Knobs        *Knobs   `yaml:"knobs,omitempty" json:"knobs,omitempty"`
	DisableRules []string `yaml:"disable_rules,omitempty" json:"disable_rules,omitempty"`
}

// MaxTagLen is the longest tag name, in characters.
const MaxTagLen = 40

// CheckTag reports why name cannot be a tag: empty, padded, too long, or
// containing ':', ',' or a control character.
func CheckTag(name string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return errors.New("a tag must not be empty")
	case strings.TrimSpace(name) != name:
		return errors.New("a tag must not start or end with spaces")
	case utf8.RuneCountInString(name) > MaxTagLen:
		return errors.New("a tag has at most 40 characters")
	case strings.ContainsAny(name, ":,"):
		return errors.New("a tag must not contain ':' or ','")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return errors.New("a tag must not contain control characters")
		}
	}
	return nil
}

// Tag returns the layer of tag name, or nil.
func (p *Policy) Tag(name string) *TagLayer {
	for i := range p.Tags {
		if p.Tags[i].Name == name {
			return &p.Tags[i]
		}
	}
	return nil
}

// AllTags lists every tag the policy knows (on contacts, as layers or as
// rule scopes), sorted.
func (p *Policy) AllTags() []string { return p.tags(true) }

// DeclaredTags lists the tags on contacts or with a layer, sorted; a rule
// can hang only on one of these.
func (p *Policy) DeclaredTags() []string { return p.tags(false) }

func (p *Policy) tags(withRules bool) []string {
	seen := map[string]bool{}
	for _, c := range p.Contacts {
		for _, t := range c.Tags {
			seen[t] = true
		}
	}
	for _, t := range p.Tags {
		seen[t.Name] = true
	}
	for _, r := range p.Rules {
		if withRules && r.ScopeType() == "tag" {
			seen[r.ScopeID()] = true
		}
	}
	out := make([]string, 0, len(seen))
	for t := range seen {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// EnsureTags gives every tag a contact carries or a rule hangs on a layer
// entry, so a tag lives until it is removed (tag remove), not until its
// last member loses it.
func (p *Policy) EnsureTags() {
	for _, t := range p.AllTags() {
		if p.Tag(t) == nil && CheckTag(t) == nil {
			p.Tags = append(p.Tags, TagLayer{Name: t})
		}
	}
}
