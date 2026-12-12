// Package domain holds a2h's entities (roles, contacts, identities,
// scenarios, channels, rules, knobs) and pure logic on them. It imports
// nothing else from a2h.
package domain

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// PolicyFormat is the newest policy pack format this a2h reads. Format 2
// added platform accounts; packs in format 1 are still read, and their
// lark_open_id, lark_union_id and slack_user_id identities become accounts.
// Format 3 added groups, custom attributes, familiarity and the contact
// fields aliases, responsibilities, familiarity and reports_to; formats 1
// and 2 are read unchanged. Format 4 added tag layers (tags, scope
// tag:<name>) and a rule's why. Format 5 added audiences (scope
// audience:dm|group|public), packs (scope pack:<id>), public groups and
// platform limits on channels. Format 6 replaced channels with platforms:
// the layer of any platform name (settings and turned-off rules only;
// rules hang on platform:<name>); a channels list of formats 1 to 5 is read
// as platform layers, and its limits as rules. Format 7 added message
// formats. Format 8 removed scenarios: packs no longer carry them; older
// packs' scenarios are read, the built-in ones dropped and the user's own
// kept without effect. Format 9 records whether a rule's check was set
// explicitly; exports without that field still use format 8.
const PolicyFormat = 9

// Policy is a complete or partial policy: what a YAML pack declares and
// what the database holds.
type Policy struct {
	Version int    `yaml:"version" json:"version"`
	Locale  string `yaml:"locale,omitempty" json:"locale,omitempty"` // default BCP 47 locale, e.g. zh-CN
	Knobs   *Knobs `yaml:"knobs,omitempty" json:"knobs,omitempty"`   // global layer ("anywhere")
	// Audiences holds the layer of each audience kind (dm, group, public),
	// right after global.
	Audiences map[string]*AudienceLayer `yaml:"audiences,omitempty" json:"audiences,omitempty"`
	// Packs are named sets of rules and settings attached to scopes.
	Packs     []Pack                  `yaml:"packs,omitempty" json:"packs,omitempty"`
	Locales   map[string]*LocaleLayer `yaml:"locales,omitempty" json:"locales,omitempty"` // per-locale layer, by BCP 47 tag
	Roles     []Role                  `yaml:"roles,omitempty" json:"roles"`
	Scenarios []Scenario              `yaml:"scenarios,omitempty" json:"scenarios"`
	// Platforms holds the layer of each platform that has settings,
	// turned-off rules or a description; rules hang on a platform with
	// scope platform:<name>, for any name.
	Platforms []PlatformLayer `yaml:"platforms,omitempty" json:"platforms,omitempty"`
	// LegacyChannels is the channels list of policy formats 1 to 5, read
	// only; Normalize turns it into Platforms and rules.
	LegacyChannels []LegacyChannel `yaml:"channels,omitempty" json:"-"`
	Contacts       []Contact       `yaml:"contacts,omitempty" json:"contacts"`
	Groups         []Group         `yaml:"groups,omitempty" json:"groups,omitempty"`
	// Familiarity holds the layer of each familiarity level (stranger, ...).
	Familiarity map[string]*FamiliarityLayer `yaml:"familiarity,omitempty" json:"familiarity,omitempty"`
	Attributes  []AttributeDef               `yaml:"attributes,omitempty" json:"attributes,omitempty"`
	// Sensitivity lists categories of information and the clearance needed
	// to be told about them.
	Sensitivity []Sensitivity `yaml:"sensitivity,omitempty" json:"sensitivity,omitempty"`
	// Tags holds the layer of each tag that has settings, turned-off rules
	// or a description; rules hang on a tag with scope tag:<name>.
	Tags  []TagLayer `yaml:"tags,omitempty" json:"tags,omitempty"`
	Rules []Rule     `yaml:"rules,omitempty" json:"rules"`
	// Formats are message formats (slots and how they look on cards); a
	// layer picks one with format.template. Policy format 7.
	Formats []FormatDef `yaml:"formats,omitempty" json:"formats,omitempty"`
}

// ExportFormat uses format 9 only when a rule needs check provenance.
// Otherwise the pack remains readable by a2h v0.11.
func (p *Policy) ExportFormat() int {
	for _, r := range p.Rules {
		if r.CheckExplicit {
			return PolicyFormat
		}
	}
	return 8
}

// Role is a relationship type ("boss", "peer"); Extends names its parent.
type Role struct {
	ID           string   `yaml:"id" json:"id"`
	Name         string   `yaml:"name" json:"name"`
	Extends      string   `yaml:"extends,omitempty" json:"extends,omitempty"`
	Description  string   `yaml:"description,omitempty" json:"description,omitempty"`
	Knobs        *Knobs   `yaml:"knobs,omitempty" json:"knobs,omitempty"`
	DisableRules []string `yaml:"disable_rules,omitempty" json:"disable_rules,omitempty"`
}

// Scenario is a communication intent with a structure template.
type Scenario struct {
	ID           string   `yaml:"id" json:"id"`
	Name         string   `yaml:"name" json:"name"`
	Description  string   `yaml:"description,omitempty" json:"description,omitempty"`
	Template     []string `yaml:"template,omitempty" json:"template,omitempty"`
	Knobs        *Knobs   `yaml:"knobs,omitempty" json:"knobs,omitempty"`
	DisableRules []string `yaml:"disable_rules,omitempty" json:"disable_rules,omitempty"`
}

// PlatformLayer is the layer of one platform (any name: lark, 推特,
// mastodon): its settings and the wider rules turned off there. Rules on a
// platform carry scope platform:<name> and need no layer entry; there is
// nothing else to configure about a platform.
type PlatformLayer struct {
	Name         string   `yaml:"name" json:"name"`
	Description  string   `yaml:"description,omitempty" json:"description,omitempty"`
	Knobs        *Knobs   `yaml:"knobs,omitempty" json:"knobs,omitempty"`
	DisableRules []string `yaml:"disable_rules,omitempty" json:"disable_rules,omitempty"`
}

// LegacyChannel is a channel of policy formats 1 to 5. Its settings become
// the platform's layer and its body and title limits become rules
// (PlatformLimitRules); its other capabilities are a2h's own defaults now.
type LegacyChannel struct {
	ID           string              `yaml:"id"`
	Name         string              `yaml:"name"`
	Description  string              `yaml:"description,omitempty"`
	Knobs        *Knobs              `yaml:"knobs,omitempty"`
	DisableRules []string            `yaml:"disable_rules,omitempty"`
	Capabilities *LegacyCapabilities `yaml:"capabilities,omitempty"`
}

// LegacyCapabilities are a v0.7 channel's capabilities: the layout ones
// a2h now assumes itself, and the limits that became rules.
type LegacyCapabilities struct {
	Card          bool `yaml:"card,omitempty" json:"card,omitempty"`
	Collapsible   bool `yaml:"collapsible,omitempty" json:"collapsible,omitempty"`
	Footer        bool `yaml:"footer,omitempty" json:"footer,omitempty"`
	Markdown      bool `yaml:"markdown,omitempty" json:"markdown,omitempty"`
	MaxChars      int  `yaml:"max_chars,omitempty" json:"max_chars,omitempty"`
	TitleMaxChars int  `yaml:"title_max_chars,omitempty" json:"title_max_chars,omitempty"`
	Hashtags      bool `yaml:"hashtags,omitempty" json:"hashtags,omitempty"`
	Public        bool `yaml:"public,omitempty" json:"public,omitempty"`
}

// LocaleLayer holds the communication habits of one locale (how directly
// people write, how they address each other, which words read as promises).
// It is a policy layer between global and the role chain, not a translation.
// Rules written under it get scope locale:<tag>.
type LocaleLayer struct {
	Description  string   `yaml:"description,omitempty" json:"description,omitempty"`
	Knobs        *Knobs   `yaml:"knobs,omitempty" json:"knobs,omitempty"`
	Rules        []Rule   `yaml:"rules,omitempty" json:"rules,omitempty"` // moved into Policy.Rules by Normalize
	DisableRules []string `yaml:"disable_rules,omitempty" json:"disable_rules,omitempty"`
	// Acknowledgements replace the default words draft check treats as a
	// bare acknowledgement (好的, 收到, thanks) for this locale.
	Acknowledgements []string `yaml:"acknowledgements,omitempty" json:"acknowledgements,omitempty"`
}

// Contact is a specific person.
type Contact struct {
	ID         string        `yaml:"id" json:"id"`
	Name       string        `yaml:"name" json:"name"`
	Locale     string        `yaml:"locale,omitempty" json:"locale,omitempty"` // BCP 47, e.g. en-US; default: the policy's
	Org        string        `yaml:"org,omitempty" json:"org,omitempty"`
	Title      string        `yaml:"title,omitempty" json:"title,omitempty"`
	Notes      string        `yaml:"notes,omitempty" json:"notes,omitempty"`
	Roles      []ContactRole `yaml:"roles,omitempty" json:"roles,omitempty"`
	Identities []Identity    `yaml:"identities,omitempty" json:"identities,omitempty"` // cross-platform: phone, email
	Accounts   Accounts      `yaml:"accounts,omitempty" json:"accounts,omitempty"`     // per platform
	Tags       []string      `yaml:"tags,omitempty" json:"tags,omitempty"`
	// Aliases are other names people use for the contact (老张, Zhang).
	Aliases []string `yaml:"aliases,omitempty" json:"aliases,omitempty"`
	// Responsibilities are what the contact is in charge of or good at
	// (运维, payments API); contact find --about matches them.
	Responsibilities []string          `yaml:"responsibilities,omitempty" json:"responsibilities,omitempty"`
	Familiarity      string            `yaml:"familiarity,omitempty" json:"familiarity,omitempty"` // stranger | acquaintance | familiar | close
	ReportsTo        string            `yaml:"reports_to,omitempty" json:"reports_to,omitempty"`   // contact id
	Attrs            map[string]string `yaml:"attrs,omitempty" json:"attrs,omitempty"`             // custom attributes by name
	Knobs            *Knobs            `yaml:"knobs,omitempty" json:"knobs,omitempty"`
	DisableRules     []string          `yaml:"disable_rules,omitempty" json:"disable_rules,omitempty"`
}

// ContactRole links a contact to a role.
type ContactRole struct {
	Role    string `yaml:"role" json:"role"`
	Primary bool   `yaml:"primary,omitempty" json:"primary,omitempty"`
}

// PrimaryRole returns the contact's primary role id, or "" if none.
func (c *Contact) PrimaryRole() string {
	for _, r := range c.Roles {
		if r.Primary {
			return r.Role
		}
	}
	return ""
}

// Rule is one communication rule attached to a layer (its Scope).
type Rule struct {
	ID          string         `yaml:"id" json:"id"`
	Scope       string         `yaml:"scope" json:"scope"` // global | <type>:<id>, see ScopeTypes
	Category    string         `yaml:"category" json:"category"`
	Statement   string         `yaml:"statement" json:"statement"`
	Strength    string         `yaml:"strength" json:"strength"`
	Enforcement []string       `yaml:"enforcement" json:"enforcement"`
	Check       map[string]any `yaml:"check,omitempty" json:"check,omitempty"`
	// CheckExplicit preserves a check supplied by a person across text edits
	// that no longer imply a check. Older packs without this flag still work.
	CheckExplicit bool           `yaml:"check_explicit,omitempty" json:"check_explicit,omitempty"`
	Rubric        map[string]any `yaml:"rubric,omitempty" json:"rubric,omitempty"`
	Overridable   *bool          `yaml:"overridable" json:"overridable"`
	Examples      *Examples      `yaml:"examples,omitempty" json:"examples,omitempty"`
	Enabled       *bool          `yaml:"enabled" json:"enabled"`
	Version       int            `yaml:"-" json:"version,omitempty"` // bumped by apply on every change
	// Why is the reason the user gave for the rule (optional).
	Why string `yaml:"why,omitempty" json:"why,omitempty"`
	// When limits the rule to some messages: "as_user" applies it only to
	// ghostwritten ones (identity.mode as_user or as_user_direct); "" always.
	When string `yaml:"when,omitempty" json:"when,omitempty"`
	// ExceptionOf names the wider rule this one is an exception to; that
	// rule is turned off in this rule's layer (its disable_rules).
	ExceptionOf string `yaml:"exception_of,omitempty" json:"exception_of,omitempty"`
}

// Examples are good and bad sample sentences (synthetic or anonymized).
type Examples struct {
	Good []string `yaml:"good,omitempty" json:"good,omitempty"`
	Bad  []string `yaml:"bad,omitempty" json:"bad,omitempty"`
}

// Enum values for rules.
var (
	ScopeTypes       = []string{"global", "audience", "locale", "role", "familiarity", "attr", "group_kind", "tag", "scenario", "platform", "group", "contact", "pack"}
	Categories       = []string{"tone", "structure", "content", "taboo", "timing", "approval", "format"}
	Strengths        = []string{"must", "should", "avoid"}
	EnforcementKinds = []string{"guide", "check", "judge", "approval"}
)

// ScopeType returns the layer type of the rule's scope.
func (r *Rule) ScopeType() string { t, _, _ := strings.Cut(r.Scope, ":"); return t }

// ScopeID returns the object id of the rule's scope ("" for global).
func (r *Rule) ScopeID() string { _, id, _ := strings.Cut(r.Scope, ":"); return id }

// IsOverridable reports whether lower layers may disable the rule: as set,
// else true for should and avoid rules and false for must rules.
func (r *Rule) IsOverridable() bool {
	if r.Overridable == nil {
		return r.Strength != "must"
	}
	return *r.Overridable
}

// IsEnabled reports whether the rule is enabled.
func (r *Rule) IsEnabled() bool { return r.Enabled == nil || *r.Enabled }

// Has reports whether the rule uses the given enforcement kind.
func (r *Rule) Has(enforcement string) bool { return Contains(r.Enforcement, enforcement) }

// Problem is one validation failure at a field path such as "roles[2].extends".
type Problem struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

func (p Problem) Error() string { return p.Path + ": " + p.Message }

var idRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// ValidID reports whether id is a well-formed policy id (c_zhang).
func ValidID(id string) bool { return idRE.MatchString(id) }

// Normalize fills defaults, canonicalizes identities and sorts every list by
// id so that equal policies compare equal. It returns problems for
// identities that cannot be normalized.
func (p *Policy) Normalize() []Problem {
	var ps []Problem
	p.Version = PolicyFormat
	p.Locale = CanonicalLocale(p.Locale)
	if len(p.Locales) > 0 {
		locales := map[string]*LocaleLayer{}
		tags := make([]string, 0, len(p.Locales))
		for tag := range p.Locales {
			tags = append(tags, tag)
		}
		sort.Strings(tags)
		for _, tag := range tags {
			l := p.Locales[tag]
			if l == nil {
				l = &LocaleLayer{}
			}
			ct := CanonicalLocale(tag)
			for _, r := range l.Rules {
				r.Scope = "locale:" + ct
				p.Rules = append(p.Rules, r)
			}
			l.Rules = nil
			l.Acknowledgements = cleanList(l.Acknowledgements)
			locales[ct] = l
		}
		p.Locales = locales
	} else {
		p.Locales = nil
	}
	for i := range p.Contacts {
		p.Contacts[i].Locale = CanonicalLocale(p.Contacts[i].Locale)
	}
	for i := range p.Contacts {
		c := &p.Contacts[i]
		for j, id := range c.Identities {
			n, err := NormalizeIdentity(id.Kind, id.Value)
			if err != nil {
				ps = append(ps, Problem{fmt.Sprintf("contacts[%d].identities[%d]", i, j), err.Error()})
				continue
			}
			c.Identities[j] = n
		}
		sort.SliceStable(c.Identities, func(a, b int) bool { return c.Identities[a].String() < c.Identities[b].String() })
		c.migrateLegacyIdentities()
		for j, a := range c.Accounts {
			n, err := NormalizeAccount(a)
			if err != nil {
				ps = append(ps, Problem{fmt.Sprintf("contacts[%d].accounts[%d]", i, j), err.Error()})
				continue
			}
			c.Accounts[j] = n
		}
		SortAccounts(c.Accounts)
		if len(c.Accounts) == 0 {
			c.Accounts = nil
		}
		if len(c.Identities) == 0 {
			c.Identities = nil
		}
		c.Aliases = cleanList(c.Aliases)
		c.Responsibilities = cleanList(c.Responsibilities)
		c.ReportsTo = strings.TrimSpace(c.ReportsTo)
	}
	for i := range p.Groups {
		ps = append(ps, normalizeGroup(fmt.Sprintf("groups[%d]", i), &p.Groups[i])...)
	}
	for i := range p.Attributes {
		d := &p.Attributes[i]
		if d.AppliesTo == "" {
			d.AppliesTo = "contact"
		}
		for v, l := range d.Layers {
			if l == nil || (l.Knobs.IsZero() && len(l.DisableRules) == 0) {
				delete(d.Layers, v)
			}
		}
		if len(d.Layers) == 0 {
			d.Layers = nil
		}
	}
	for lvl, l := range p.Familiarity {
		if l == nil {
			p.Familiarity[lvl] = &FamiliarityLayer{}
		} else if l.Adjust.IsZero() {
			l.Adjust = nil
		}
	}
	if len(p.Familiarity) == 0 {
		p.Familiarity = nil
	}
	for i := range p.Sensitivity {
		p.Sensitivity[i].Name = strings.TrimSpace(p.Sensitivity[i].Name)
		p.Sensitivity[i].Terms = cleanList(p.Sensitivity[i].Terms)
	}
	if len(p.Sensitivity) == 0 {
		p.Sensitivity = nil
	}
	p.normalizeAttrValues()
	normalizePlatforms(p)
	normalizePacks(p)
	for i := range p.Rules {
		r := &p.Rules[i]
		if name, value, ok := ParseAttrScope(r.ScopeID()); r.ScopeType() == "attr" && ok {
			if d := p.Attribute(name); d != nil {
				if n, err := d.NormalizeValue(value); err == nil {
					r.Scope = "attr:" + name + "=" + n
				}
			}
		}
		if len(r.Enforcement) == 0 {
			r.Enforcement = []string{"guide"}
		}
		if r.Overridable == nil {
			r.Overridable = boolPtr(r.Strength != "must")
		}
		if r.Enabled == nil {
			r.Enabled = boolPtr(true)
		}
		if r.Examples != nil && len(r.Examples.Good) == 0 && len(r.Examples.Bad) == 0 {
			r.Examples = nil
		}
	}
	for _, k := range p.allKnobs() {
		if k.v != nil && (*k.v).IsZero() {
			*k.v = nil
		}
	}
	p.EnsureTags()
	p.Sort()
	return ps
}

// Sort orders every list by id.
func (p *Policy) Sort() {
	sort.SliceStable(p.Roles, func(i, j int) bool { return p.Roles[i].ID < p.Roles[j].ID })
	sort.SliceStable(p.Scenarios, func(i, j int) bool { return p.Scenarios[i].ID < p.Scenarios[j].ID })
	sort.SliceStable(p.Platforms, func(i, j int) bool { return p.Platforms[i].Name < p.Platforms[j].Name })
	sort.SliceStable(p.Contacts, func(i, j int) bool { return p.Contacts[i].ID < p.Contacts[j].ID })
	sort.SliceStable(p.Groups, func(i, j int) bool { return p.Groups[i].ID < p.Groups[j].ID })
	sort.SliceStable(p.Attributes, func(i, j int) bool { return p.Attributes[i].Name < p.Attributes[j].Name })
	sort.SliceStable(p.Sensitivity, func(i, j int) bool { return p.Sensitivity[i].ID < p.Sensitivity[j].ID })
	sort.SliceStable(p.Tags, func(i, j int) bool { return p.Tags[i].Name < p.Tags[j].Name })
	sort.SliceStable(p.Packs, func(i, j int) bool { return p.Packs[i].ID < p.Packs[j].ID })
	for i := range p.Formats {
		f := &p.Formats[i]
		f.Name, f.Description = strings.TrimSpace(f.Name), strings.TrimSpace(f.Description)
		for j := range f.Slots {
			f.Slots[j].Label = strings.TrimSpace(f.Slots[j].Label)
		}
		if len(f.Look) == 0 {
			f.Look = nil
		}
	}
	sort.SliceStable(p.Formats, func(i, j int) bool { return p.Formats[i].ID < p.Formats[j].ID })
	if len(p.Formats) == 0 {
		p.Formats = nil
	}
	sort.SliceStable(p.Rules, func(i, j int) bool { return p.Rules[i].ID < p.Rules[j].ID })
}

type knobsRef struct {
	path string
	v    **Knobs
}

func asUserAllowed(path string) bool {
	for _, prefix := range []string{"roles[", "contacts[", "groups[", "platforms["} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// AsUserLayers lists the layers that turn ghostwriting on, as
// role:<id>, contact:<id>, group:<id> and platform:<name>, sorted.
// AsUserModes maps each layer that ghostwrites to its mode (as_user or
// as_user_direct).
func (p *Policy) AsUserModes() map[string]string {
	out := map[string]string{}
	set := func(layer string, k *Knobs) {
		if k.IsAsUser() {
			out[layer] = *k.Identity.Mode
		}
	}
	for _, r := range p.Roles {
		set("role:"+r.ID, r.Knobs)
	}
	for _, c := range p.Contacts {
		set("contact:"+c.ID, c.Knobs)
	}
	for _, g := range p.Groups {
		set("group:"+g.ID, g.Knobs)
	}
	for _, c := range p.Platforms {
		set("platform:"+c.Name, c.Knobs)
	}
	return out
}

func (p *Policy) AsUserLayers() []string {
	var out []string
	for _, r := range p.Roles {
		if r.Knobs.IsAsUser() {
			out = append(out, "role:"+r.ID)
		}
	}
	for _, c := range p.Contacts {
		if c.Knobs.IsAsUser() {
			out = append(out, "contact:"+c.ID)
		}
	}
	for _, g := range p.Groups {
		if g.Knobs.IsAsUser() {
			out = append(out, "group:"+g.ID)
		}
	}
	for _, c := range p.Platforms {
		if c.Knobs.IsAsUser() {
			out = append(out, "platform:"+c.Name)
		}
	}
	sort.Strings(out)
	return out
}

func (p *Policy) allKnobs() []knobsRef {
	refs := []knobsRef{{"knobs", &p.Knobs}}
	tags := make([]string, 0, len(p.Locales))
	for tag := range p.Locales {
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	for _, tag := range tags {
		if p.Locales[tag] != nil {
			refs = append(refs, knobsRef{"locales." + tag + ".knobs", &p.Locales[tag].Knobs})
		}
	}
	for i := range p.Roles {
		refs = append(refs, knobsRef{fmt.Sprintf("roles[%d].knobs", i), &p.Roles[i].Knobs})
	}
	for i := range p.Scenarios {
		refs = append(refs, knobsRef{fmt.Sprintf("scenarios[%d].knobs", i), &p.Scenarios[i].Knobs})
	}
	for i := range p.Platforms {
		refs = append(refs, knobsRef{fmt.Sprintf("platforms[%d].knobs", i), &p.Platforms[i].Knobs})
	}
	for i := range p.Contacts {
		refs = append(refs, knobsRef{fmt.Sprintf("contacts[%d].knobs", i), &p.Contacts[i].Knobs})
	}
	for i := range p.Groups {
		refs = append(refs, knobsRef{fmt.Sprintf("groups[%d].knobs", i), &p.Groups[i].Knobs})
	}
	for _, k := range sortedKeys(p.Audiences) {
		if p.Audiences[k] != nil {
			refs = append(refs, knobsRef{"audiences." + k + ".knobs", &p.Audiences[k].Knobs})
		}
	}
	for i := range p.Packs {
		refs = append(refs, knobsRef{fmt.Sprintf("packs[%d].knobs", i), &p.Packs[i].Knobs})
	}
	for i := range p.Tags {
		refs = append(refs, knobsRef{fmt.Sprintf("tags[%d].knobs", i), &p.Tags[i].Knobs})
	}
	for i := range p.Attributes {
		for _, v := range sortedKeys(p.Attributes[i].Layers) {
			if l := p.Attributes[i].Layers[v]; l != nil {
				refs = append(refs, knobsRef{fmt.Sprintf("attributes[%d].layers.%s.knobs", i, v), &l.Knobs})
			}
		}
	}
	return refs
}

// Validate checks a policy on its own: field values, enums, ids, duplicate
// ids, check specs and identities. References to objects the policy does not
// contain are checked by ValidateRefs on the merged result. Call it before
// Normalize so paths match the order the author wrote.
func (p *Policy) Validate() []Problem {
	var ps []Problem
	add := func(path, format string, args ...any) { ps = append(ps, Problem{path, fmt.Sprintf(format, args...)}) }
	if p.Version != 0 && (p.Version < 1 || p.Version > PolicyFormat) {
		add("version", "unsupported policy format %d; this a2h reads versions 1 to %d", p.Version, PolicyFormat)
	}
	if p.Version > 0 && p.Version < 9 {
		for i, r := range p.Rules {
			if r.CheckExplicit {
				add(fmt.Sprintf("rules[%d].check_explicit", i), "requires policy format 9")
			}
		}
	}
	checkID := func(path, id string, seen map[string]bool) {
		switch {
		case id == "":
			add(path+".id", "is required")
		case !idRE.MatchString(id):
			add(path+".id", "%q must be lowercase letters, digits and _ and start with a letter", id)
		case seen[id]:
			add(path+".id", "duplicate id %q", id)
		}
		seen[id] = true
	}
	need := func(path, field, v string) {
		if strings.TrimSpace(v) == "" {
			add(path+"."+field, "is required")
		}
	}
	for _, k := range p.allKnobs() {
		if *k.v != nil {
			ps = append(ps, (*k.v).Validate(k.path)...)
			if (*k.v).IsAsUser() && !asUserAllowed(k.path) {
				add(k.path+".identity.mode", "as_user (ghostwriting) can only be set on a role, contact, group or channel, never here")
			}
		}
	}

	for k := range p.Audiences {
		if !Contains(AudienceKinds, k) {
			add("audiences."+k, "must be one of %v", AudienceKinds)
		}
	}
	packIDs := map[string]bool{}
	for i, pk := range p.Packs {
		path := fmt.Sprintf("packs[%d]", i)
		checkID(path, pk.ID, packIDs)
		need(path, "name", pk.Name)
		for j, sc := range pk.Scopes {
			if !AttachableScope(sc) {
				add(fmt.Sprintf("%s.scopes[%d]", path, j), "%q: attach a pack to audience:<dm|group|public>, role:<id>, tag:<name>, group:<id>, contact:<id>, ... (not global or another pack)", sc)
			}
		}
	}
	if p.Locale != "" && !ValidLocale(CanonicalLocale(p.Locale)) {
		add("locale", "%q is not a BCP 47 locale such as zh-CN or en-US", p.Locale)
	}
	for tag, l := range p.Locales {
		if !ValidLocale(CanonicalLocale(tag)) {
			add("locales."+tag, "%q is not a BCP 47 locale such as zh-CN or en-US", tag)
		}
		if l == nil {
			continue
		}
		for j, r := range l.Rules {
			if r.Scope != "" && r.Scope != "locale:"+tag {
				add(fmt.Sprintf("locales.%s.rules[%d].scope", tag, j), "rules under locales.%s get scope locale:%s; leave scope out", tag, tag)
			}
		}
	}
	for i, c := range p.Contacts {
		if c.Locale != "" && !ValidLocale(CanonicalLocale(c.Locale)) {
			add(fmt.Sprintf("contacts[%d].locale", i), "%q is not a BCP 47 locale such as zh-CN or en-US", c.Locale)
		}
	}
	seen := map[string]bool{}
	for i, r := range p.Roles {
		path := fmt.Sprintf("roles[%d]", i)
		checkID(path, r.ID, seen)
		need(path, "name", r.Name)
		if r.Extends == r.ID && r.ID != "" {
			add(path+".extends", "a role cannot extend itself")
		}
	}
	seen = map[string]bool{}
	for i, s := range p.Scenarios {
		path := fmt.Sprintf("scenarios[%d]", i)
		checkID(path, s.ID, seen)
		need(path, "name", s.Name)
		for j, t := range s.Template {
			if strings.TrimSpace(t) == "" {
				add(fmt.Sprintf("%s.template[%d]", path, j), "must not be empty")
			}
		}
	}
	seen = map[string]bool{}
	for i, c := range p.Platforms {
		path := fmt.Sprintf("platforms[%d]", i)
		if err := ValidatePlatformName(c.Name); err != nil {
			add(path+".name", "%s", err.Error())
		} else if seen[c.Name] {
			add(path+".name", "duplicate platform %q", c.Name)
		}
		seen[c.Name] = true
	}
	seen = map[string]bool{}
	identityOwner := map[string]string{}
	for i, c := range p.Contacts {
		path := fmt.Sprintf("contacts[%d]", i)
		checkID(path, c.ID, seen)
		need(path, "name", c.Name)
		primaries, roles := 0, map[string]bool{}
		for j, r := range c.Roles {
			rp := fmt.Sprintf("%s.roles[%d]", path, j)
			need(rp, "role", r.Role)
			if roles[r.Role] {
				add(rp+".role", "role %q listed twice", r.Role)
			}
			roles[r.Role] = true
			if r.Primary {
				primaries++
			}
		}
		if primaries > 1 {
			add(path+".roles", "at most one role can be primary, got %d", primaries)
		}
		if c.Familiarity != "" && !Contains(FamiliarityLevels, c.Familiarity) {
			add(path+".familiarity", "must be one of %v, got %q", FamiliarityLevels, c.Familiarity)
		}
		if c.ReportsTo != "" && c.ReportsTo == c.ID {
			add(path+".reports_to", "a contact cannot report to themselves")
		}
		for j, a := range c.Aliases {
			if strings.TrimSpace(a) == "" {
				add(fmt.Sprintf("%s.aliases[%d]", path, j), "must not be empty")
			}
		}
		for j, t := range c.Tags {
			if err := CheckTag(t); err != nil {
				add(fmt.Sprintf("%s.tags[%d]", path, j), "%s", err.Error())
			}
		}
		for j, r := range c.Responsibilities {
			if strings.TrimSpace(r) == "" {
				add(fmt.Sprintf("%s.responsibilities[%d]", path, j), "must not be empty")
			}
		}
		for j, id := range c.Identities {
			ip := fmt.Sprintf("%s.identities[%d]", path, j)
			n, err := NormalizeIdentity(id.Kind, id.Value)
			if err != nil {
				add(ip, "%s", err.Error())
				continue
			}
			if owner, dup := identityOwner[n.String()]; dup {
				add(ip, "identity %s:%s also belongs to contact %q", n.Kind, MaskValue(n.Kind, n.Value), owner)
			}
			identityOwner[n.String()] = c.ID
			if platform, field, ok := LegacyAccountField(n.Kind); ok {
				identityOwner[AccountRef{platform, field, n.Value}.String()] = c.ID
			}
		}
		keys, primaries := map[string]bool{}, 0
		for j, a := range c.Accounts {
			ap := fmt.Sprintf("%s.accounts[%d]", path, j)
			n, err := NormalizeAccount(a)
			if err != nil {
				add(ap, "%s", err.Error())
				continue
			}
			if keys[n.Key()] {
				if n.Label == "" {
					add(ap, "a second %s account needs a label to tell it apart", n.Platform)
				} else {
					add(ap+".label", "account %s listed twice", n.Key())
				}
			}
			keys[n.Key()] = true
			if n.Primary {
				primaries++
			}
			for _, ref := range n.IDRefs() {
				if owner, dup := identityOwner[ref.String()]; dup && owner != c.ID {
					add(ap+"."+ref.Field, "%s.%s %s also belongs to contact %q", ref.Platform, ref.Field, MaskField(ref.Platform, ref.Field, ref.Value), owner)
				}
				identityOwner[ref.String()] = c.ID
			}
		}
		if primaries > 1 {
			add(path+".accounts", "at most one account can be primary, got %d", primaries)
		}
	}
	contactIDs := map[string]bool{}
	for _, c := range p.Contacts {
		contactIDs[c.ID] = true
	}
	p.validateGroups(add, contactIDs)
	tagSeen := map[string]bool{}
	for i, t := range p.Tags {
		path := fmt.Sprintf("tags[%d].name", i)
		if err := CheckTag(t.Name); err != nil {
			add(path, "%s", err.Error())
		} else if tagSeen[t.Name] {
			add(path, "duplicate tag %q", t.Name)
		}
		tagSeen[t.Name] = true
	}
	p.validateAttributeDefs(add)
	p.validateFamiliarity(add)
	p.validateSensitivity(add)
	formatIDs := map[string]bool{}
	for i, f := range p.Formats {
		path := fmt.Sprintf("formats[%d]", i)
		ps = append(ps, ValidateFormat(path, f)...)
		if formatIDs[f.ID] && f.ID != "" {
			add(path+".id", "duplicate id %q", f.ID)
		}
		formatIDs[f.ID] = true
	}
	p.clearanceOutsideLayers(add)
	seen = map[string]bool{}
	type pathRule struct {
		path string
		r    *Rule
	}
	var all []pathRule
	for i := range p.Rules {
		all = append(all, pathRule{fmt.Sprintf("rules[%d]", i), &p.Rules[i]})
	}
	ltags := make([]string, 0, len(p.Locales))
	for tag := range p.Locales {
		ltags = append(ltags, tag)
	}
	sort.Strings(ltags)
	for _, tag := range ltags {
		if l := p.Locales[tag]; l != nil {
			for j := range l.Rules {
				r := l.Rules[j]
				r.Scope = "locale:" + tag
				all = append(all, pathRule{fmt.Sprintf("locales.%s.rules[%d]", tag, j), &r})
			}
		}
	}
	for _, pr := range all {
		r, path := pr.r, pr.path
		checkID(path, r.ID, seen)
		need(path, "statement", r.Statement)
		if !Contains(ScopeTypes, r.ScopeType()) {
			add(path+".scope", "must be global or <%s>:<id>, got %q", strings.Join(ScopeTypes[1:], "|"), r.Scope)
		} else if (r.ScopeType() == "global") != (r.ScopeID() == "") {
			add(path+".scope", "global takes no id; other scopes need one, e.g. role:boss (got %q)", r.Scope)
		}
		if !Contains(Categories, r.Category) {
			add(path+".category", "must be one of %v, got %q", Categories, r.Category)
		}
		if !Contains(Strengths, r.Strength) {
			add(path+".strength", "must be one of %v, got %q", Strengths, r.Strength)
		}
		for j, e := range r.Enforcement {
			if !Contains(EnforcementKinds, e) {
				add(fmt.Sprintf("%s.enforcement[%d]", path, j), "must be one of %v, got %q", EnforcementKinds, e)
			}
		}
		hasCheck := Contains(r.Enforcement, "check")
		if r.CheckExplicit && r.Check == nil {
			add(path+".check_explicit", "requires a check spec")
		}
		switch {
		case hasCheck && r.Check == nil:
			add(path+".check", "enforcement includes check, so a check spec is required")
		case !hasCheck && r.Check != nil:
			add(path+".enforcement", "has a check spec but enforcement does not include check")
		case r.Check != nil:
			ps = append(ps, ValidateCheckSpec(path+".check", r.Check)...)
		}
		if r.When != "" && r.When != "as_user" {
			add(path+".when", "must be as_user (only ghostwritten messages) or empty, got %q", r.When)
		}
		if r.ScopeType() == "tag" && r.ScopeID() != "" {
			if err := CheckTag(r.ScopeID()); err != nil {
				add(path+".scope", "%s", err.Error())
			}
		}
		if r.Strength == "must" && r.IsOverridable() {
			add(path+".overridable", "must rules cannot be overridable")
		}
	}
	return ps
}

// ValidateRefs checks references between objects: role parents (and cycles),
// contact roles, rule scopes and disable_rules. Run it on the merged policy
// (database plus pack). Paths name objects by id, e.g. "roles[boss].extends".
func (p *Policy) ValidateRefs() []Problem {
	var fps []Problem
	for _, k := range p.allKnobs() {
		if *k.v != nil && (*k.v).Format != nil && (*k.v).Format.Template != nil && p.Format(*(*k.v).Format.Template) == nil {
			fps = append(fps, Problem{k.path + ".format.template", fmt.Sprintf("no format %q; see a2h format list", *(*k.v).Format.Template)})
		}
	}
	var ps []Problem
	add := func(path, format string, args ...any) { ps = append(ps, Problem{path, fmt.Sprintf(format, args...)}) }
	roles := map[string]*Role{}
	for i := range p.Roles {
		roles[p.Roles[i].ID] = &p.Roles[i]
	}
	ids := map[string]map[string]bool{"role": {}, "contact": {}, "group": {}, "familiarity": {}, "group_kind": {}, "audience": {}, "pack": {}}
	for _, k := range AudienceKinds {
		ids["audience"][k] = true
	}
	for _, pk := range p.Packs {
		ids["pack"][pk.ID] = true
	}
	for _, g := range p.Groups {
		ids["group"][g.ID] = true
	}
	for _, l := range FamiliarityLevels {
		ids["familiarity"][l] = true
	}
	for _, k := range GroupKinds {
		ids["group_kind"][k] = true
	}
	for _, r := range p.Roles {
		ids["role"][r.ID] = true
	}
	// Scenario scopes are not checked: scenarios were removed in v0.11 and
	// what still sits on one is kept but no longer applies.
	for _, c := range p.Contacts {
		ids["contact"][c.ID] = true
	}
	rules := map[string]*Rule{}
	for i := range p.Rules {
		rules[p.Rules[i].ID] = &p.Rules[i]
	}
	for _, r := range p.Roles {
		if r.Extends != "" && roles[r.Extends] == nil {
			add("roles["+r.ID+"].extends", "unknown role %q", r.Extends)
		}
		seen := map[string]bool{r.ID: true}
		for cur := roles[r.Extends]; cur != nil; cur = roles[cur.Extends] {
			if seen[cur.ID] {
				add("roles["+r.ID+"].extends", "role inheritance cycle through %q", cur.ID)
				break
			}
			seen[cur.ID] = true
		}
	}
	for _, c := range p.Contacts {
		for _, cr := range c.Roles {
			if roles[cr.Role] == nil {
				add("contacts["+c.ID+"].roles", "unknown role %q", cr.Role)
			}
		}
	}
	ids["tag"] = map[string]bool{}
	for _, t := range p.DeclaredTags() {
		ids["tag"][t] = true
	}
	for _, r := range p.Rules {
		if t := r.ScopeType(); t != "global" && ids[t] != nil && !ids[t][r.ScopeID()] {
			add("rules["+r.ID+"].scope", "unknown %s %q", t, r.ScopeID())
		}
		if r.ScopeType() == "attr" {
			name, value, ok := ParseAttrScope(r.ScopeID())
			d := p.Attribute(name)
			switch {
			case !ok:
				add("rules["+r.ID+"].scope", "an attr scope is attr:<name>=<value>, e.g. attr:customer_tier=A")
			case d == nil:
				add("rules["+r.ID+"].scope", "unknown attribute %q", name)
			default:
				if _, err := d.NormalizeValue(value); err != nil {
					add("rules["+r.ID+"].scope", "%s", err.Error())
				}
			}
		}
	}
	for _, c := range p.Contacts {
		if c.ReportsTo == "" {
			continue
		}
		if !ids["contact"][c.ReportsTo] {
			add("contacts["+c.ID+"].reports_to", "unknown contact %q", c.ReportsTo)
			continue
		}
		seen := map[string]bool{c.ID: true}
		for cur := p.Contact(c.ReportsTo); cur != nil && cur.ReportsTo != ""; cur = p.Contact(cur.ReportsTo) {
			if seen[cur.ID] {
				add("contacts["+c.ID+"].reports_to", "reporting cycle through %q", cur.ID)
				break
			}
			seen[cur.ID] = true
		}
	}
	p.validateGroupRefs(add)
	p.validateAttrValues(add)
	checkDisables := func(path string, list []string) {
		for _, id := range list {
			r := rules[id]
			switch {
			case r == nil:
				add(path, "unknown rule %q", id)
			}
		}
	}
	for i := range p.Rules {
		r := &p.Rules[i]
		if r.ExceptionOf == "" {
			continue
		}
		switch w := rules[r.ExceptionOf]; {
		case w == nil:
			add("rules["+r.ID+"].exception_of", "unknown rule %q", r.ExceptionOf)
		case !p.CanTurnOffIn(w, r.Scope):
			add("rules["+r.ID+"].exception_of", "rule %q (%s) is not wider than %s", w.ID, w.Scope, r.Scope)
		}
	}
	for tag, l := range p.Locales {
		if l != nil {
			checkDisables("locales."+tag+".disable_rules", l.DisableRules)
		}
	}
	for _, r := range p.Roles {
		checkDisables("roles["+r.ID+"].disable_rules", r.DisableRules)
	}
	for _, s := range p.Scenarios {
		checkDisables("scenarios["+s.ID+"].disable_rules", s.DisableRules)
	}
	for _, c := range p.Platforms {
		checkDisables("platforms["+c.Name+"].disable_rules", c.DisableRules)
	}
	for _, c := range p.Contacts {
		checkDisables("contacts["+c.ID+"].disable_rules", c.DisableRules)
	}
	for _, g := range p.Groups {
		checkDisables("groups["+g.ID+"].disable_rules", g.DisableRules)
	}
	for _, t := range p.Tags {
		checkDisables("tags["+t.Name+"].disable_rules", t.DisableRules)
	}
	for _, k := range sortedKeys(p.Audiences) {
		if l := p.Audiences[k]; l != nil {
			checkDisables("audiences."+k+".disable_rules", l.DisableRules)
		}
	}
	for _, pk := range p.Packs {
		for _, s := range pk.Scopes {
			t, id, _ := strings.Cut(s, ":")
			if ids[t] != nil && !ids[t][id] {
				add("packs["+pk.ID+"].scopes", "unknown %s %q", t, id)
			}
		}
	}
	for _, lvl := range sortedKeys(p.Familiarity) {
		if l := p.Familiarity[lvl]; l != nil {
			checkDisables("familiarity."+lvl+".disable_rules", l.DisableRules)
		}
	}
	for _, d := range p.Attributes {
		for _, v := range sortedKeys(d.Layers) {
			if l := d.Layers[v]; l != nil {
				checkDisables("attributes["+d.Name+"].layers."+v+".disable_rules", l.DisableRules)
			}
		}
	}
	return append(ps, fps...)
}

// IdentityConflict reports an identity that two contacts claim.
type IdentityConflict struct {
	Identity Identity `json:"identity"`
	Contacts []string `json:"contacts"`
}

// IdentityConflicts returns identities owned by more than one contact.
func (p *Policy) IdentityConflicts() []IdentityConflict {
	owners := map[string][]string{}
	byKey := map[string]Identity{}
	for _, c := range p.Contacts {
		for _, id := range c.Identities {
			owners[id.String()] = append(owners[id.String()], c.ID)
			byKey[id.String()] = id
		}
		for _, a := range c.Accounts {
			for _, ref := range a.IDRefs() {
				k := ref.String()
				if n := len(owners[k]); n > 0 && owners[k][n-1] == c.ID {
					continue
				}
				owners[k] = append(owners[k], c.ID)
				byKey[k] = Identity{Kind: ref.Platform + "." + ref.Field, Value: ref.Value}
			}
		}
	}
	var out []IdentityConflict
	for k, cs := range owners {
		if len(cs) > 1 {
			sort.Strings(cs)
			out = append(out, IdentityConflict{byKey[k], cs})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Identity.String() < out[j].Identity.String() })
	return out
}

func boolPtr(b bool) *bool { return &b }

// scopeRank orders layer types from wide to narrow, as briefs apply them.
var scopeRank = map[string]int{"global": 0, "audience": 1, "locale": 2, "role": 3, "familiarity": 4, "attr": 5, "group_kind": 5,
	"tag": 6, "scenario": 7, "platform": 8, "group": 9, "contact": 10}

// ScopeWider reports whether scope a is a wider layer than scope b: a
// wider layer type, or, between roles, a role b extends.
func (p *Policy) ScopeWider(a, b string) bool {
	ta, ida, _ := strings.Cut(a, ":")
	tb, idb, _ := strings.Cut(b, ":")
	if ta == tb {
		if ta == "role" && ida != idb {
			return Contains(p.RoleChain(idb), ida)
		}
		return false
	}
	ra, oka := scopeRank[ta]
	rb, okb := scopeRank[tb]
	return oka && okb && ra < rb
}
