package domain

import (
	"sort"
	"strings"
)

// Audience kinds: who a text is for.
const (
	AudienceDM     = "dm"     // one person (several contacts in one draft too)
	AudienceGroup  = "group"  // a chat whose members are roughly known
	AudiencePublic = "public" // a public place: readers are not known in advance
)

// AudienceKinds lists the audience kinds.
var AudienceKinds = []string{AudienceDM, AudienceGroup, AudiencePublic}

// AudienceLayer holds the settings and turned-off rules of one audience
// kind; rules hang on it with scope audience:<kind>. It sits right after
// global.
type AudienceLayer struct {
	Description  string   `yaml:"description,omitempty" json:"description,omitempty"`
	Knobs        *Knobs   `yaml:"knobs,omitempty" json:"knobs,omitempty"`
	DisableRules []string `yaml:"disable_rules,omitempty" json:"disable_rules,omitempty"`
}

// Pack is a named set of rules and settings attached to scopes (work
// habits, public posting, a customer's house rules). Its rules have scope
// pack:<id>; they and its knobs apply at each attached scope's layer.
type Pack struct {
	ID          string   `yaml:"id" json:"id"`
	Name        string   `yaml:"name" json:"name"`
	Description string   `yaml:"description,omitempty" json:"description,omitempty"`
	Knobs       *Knobs   `yaml:"knobs,omitempty" json:"knobs,omitempty"`
	Scopes      []string `yaml:"scopes,omitempty" json:"scopes"` // where it is attached: audience:dm, tag:客户, ...
	Off         bool     `yaml:"off,omitempty" json:"off"`
}

// Pack returns the pack with id, or nil.
func (p *Policy) Pack(id string) *Pack {
	for i := range p.Packs {
		if p.Packs[i].ID == id {
			return &p.Packs[i]
		}
	}
	return nil
}

// PackScopes lists the scopes pack id is attached to, or nil when it is
// off or missing.
func (p *Policy) PackScopes(id string) []string {
	if pk := p.Pack(id); pk != nil && !pk.Off {
		return pk.Scopes
	}
	return nil
}

// PacksAt lists the packs (on) attached to scope, by id.
func (p *Policy) PacksAt(scope string) []*Pack {
	var out []*Pack
	for i := range p.Packs {
		if !p.Packs[i].Off && Contains(p.Packs[i].Scopes, scope) {
			out = append(out, &p.Packs[i])
		}
	}
	return out
}

// RuleScopes are the layers a rule hangs on: its scope, or for a pack's
// rule (scope pack:<id>) the scopes the pack is attached to.
func (p *Policy) RuleScopes(r *Rule) []string {
	if r.ScopeType() == "pack" {
		return p.PackScopes(r.ScopeID())
	}
	return []string{r.Scope}
}

// RuleWider reports whether rule r hangs on a layer wider than scope.
func (p *Policy) RuleWider(r *Rule, scope string) bool {
	for _, s := range p.RuleScopes(r) {
		if p.ScopeWider(s, scope) {
			return true
		}
	}
	return false
}

// CanTurnOffIn reports whether rule r can be turned off in layer scope: it
// hangs on a wider layer, or it is a pack's rule and the pack is attached
// to that layer (turning it off there takes it off where the pack applies).
func (p *Policy) CanTurnOffIn(r *Rule, scope string) bool {
	if p.RuleWider(r, scope) {
		return true
	}
	return r.ScopeType() == "pack" && Contains(p.PackScopes(r.ScopeID()), scope)
}

// AttachableScope reports whether a pack can be attached to scope: any
// rule scope except global and another pack.
func AttachableScope(scope string) bool {
	t, id, _ := strings.Cut(scope, ":")
	return Contains(ScopeTypes, t) && t != "global" && t != "pack" && id != ""
}

func normalizePacks(p *Policy) {
	for i := range p.Packs {
		pk := &p.Packs[i]
		pk.Name = strings.TrimSpace(pk.Name)
		pk.Scopes = cleanList(pk.Scopes)
		sort.Strings(pk.Scopes)
	}
	sort.SliceStable(p.Packs, func(a, b int) bool { return p.Packs[a].ID < p.Packs[b].ID })
	if len(p.Packs) == 0 {
		p.Packs = nil
	}
	for k, l := range p.Audiences {
		if l == nil {
			p.Audiences[k] = &AudienceLayer{}
		}
	}
	if len(p.Audiences) == 0 {
		p.Audiences = nil
	}
}
