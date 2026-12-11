package policy

import (
	"encoding/json"
	"sort"

	"github.com/chenhg5/agent2human/internal/domain"
)

// Change is one entry of an apply diff.
type Change struct {
	Op     string   `json:"op"`   // create | update | delete
	Kind   string   `json:"kind"` // knobs | settings | locale | audience | pack | role | scenario | channel | contact | group | familiarity | attribute | sensitivity | tag | rule
	Target string   `json:"target"`
	Fields []string `json:"fields,omitempty"` // for update: top-level fields that changed
}

// Merge returns the policy that results from applying pack to current.
// Objects are matched by id and replaced whole. Objects absent from the pack
// are kept unless prune is set. Global knobs change only when the pack sets
// them (or with prune). Rule versions are carried over and bumped on change.
func Merge(current, pack *domain.Policy, prune bool) *domain.Policy {
	cur := Clone(current)
	next := Clone(pack)
	out := &domain.Policy{Version: domain.PolicyFormat, Knobs: cur.Knobs, Locale: cur.Locale}
	if next.Knobs != nil || prune {
		out.Knobs = next.Knobs
	}
	if next.Locale != "" || prune {
		out.Locale = next.Locale
	}
	out.Locales = map[string]*domain.LocaleLayer{}
	if !prune {
		for tag, l := range cur.Locales {
			out.Locales[tag] = l
		}
	}
	for tag, l := range next.Locales {
		out.Locales[tag] = l
	}
	if len(out.Locales) == 0 {
		out.Locales = nil
	}
	out.Roles = mergeList(cur.Roles, next.Roles, prune, func(r domain.Role) string { return r.ID })
	// Scenarios (removed in v0.11) are never pruned: exports leave them
	// out, and what a user kept stays as it was.
	out.Scenarios = mergeList(cur.Scenarios, next.Scenarios, false, func(s domain.Scenario) string { return s.ID })
	out.Platforms = mergeList(cur.Platforms, next.Platforms, prune, func(c domain.PlatformLayer) string { return c.Name })
	out.Contacts = mergeList(cur.Contacts, next.Contacts, prune, func(c domain.Contact) string { return c.ID })
	out.Groups = mergeList(cur.Groups, next.Groups, prune, func(g domain.Group) string { return g.ID })
	out.Attributes = mergeList(cur.Attributes, next.Attributes, prune, func(a domain.AttributeDef) string { return a.Name })
	out.Sensitivity = mergeList(cur.Sensitivity, next.Sensitivity, prune, func(c domain.Sensitivity) string { return c.ID })
	out.Tags = mergeList(cur.Tags, next.Tags, prune, func(t domain.TagLayer) string { return t.Name })
	out.Packs = mergeList(cur.Packs, next.Packs, prune, func(pk domain.Pack) string { return pk.ID })
	out.Formats = mergeList(cur.Formats, next.Formats, prune, func(f domain.FormatDef) string { return f.ID })
	if len(out.Formats) == 0 {
		out.Formats = nil
	}
	out.Audiences = map[string]*domain.AudienceLayer{}
	if !prune {
		for k, l := range cur.Audiences {
			out.Audiences[k] = l
		}
	}
	for k, l := range next.Audiences {
		out.Audiences[k] = l
	}
	if len(out.Audiences) == 0 {
		out.Audiences = nil
	}
	if len(out.Packs) == 0 {
		out.Packs = nil
	}
	out.Familiarity = map[string]*domain.FamiliarityLayer{}
	if !prune {
		for lvl, l := range cur.Familiarity {
			out.Familiarity[lvl] = l
		}
	}
	for lvl, l := range next.Familiarity {
		out.Familiarity[lvl] = l
	}
	if len(out.Familiarity) == 0 {
		out.Familiarity = nil
	}
	out.Rules = mergeList(cur.Rules, next.Rules, prune, func(r domain.Rule) string { return r.ID })

	old := map[string]domain.Rule{}
	for _, r := range cur.Rules {
		old[r.ID] = r
	}
	for i := range out.Rules {
		r := &out.Rules[i]
		prev, existed := old[r.ID]
		switch {
		case !existed:
			r.Version = 1
		case equalRule(prev, *r):
			r.Version = prev.Version
		default:
			r.Version = prev.Version + 1
		}
	}
	out.Sort()
	return out
}

func mergeList[T any](cur, next []T, prune bool, id func(T) string) []T {
	byID := map[string]T{}
	var order []string
	if !prune {
		for _, v := range cur {
			byID[id(v)] = v
			order = append(order, id(v))
		}
	}
	for _, v := range next {
		if _, ok := byID[id(v)]; !ok {
			order = append(order, id(v))
		}
		byID[id(v)] = v
	}
	out := make([]T, 0, len(order))
	for _, k := range order {
		out = append(out, byID[k])
	}
	return out
}

func equalRule(a, b domain.Rule) bool {
	a.Version, b.Version = 0, 0
	return canon(a) == canon(b)
}

// Diff lists what changes from current to next, sorted by kind then target.
func Diff(current, next *domain.Policy) []Change {
	var changes []Change
	if canon(current.Knobs) != canon(next.Knobs) {
		op := "update"
		switch {
		case current.Knobs == nil:
			op = "create"
		case next.Knobs == nil:
			op = "delete"
		}
		changes = append(changes, Change{Op: op, Kind: "knobs", Target: "global", Fields: changedFields(current.Knobs, next.Knobs)})
	}
	if current.Locale != next.Locale {
		changes = append(changes, Change{Op: "update", Kind: "settings", Target: "locale"})
	}
	changes = append(changes, diffList("locale", localeList(current), localeList(next), func(l taggedLocale) string { return l.Tag })...)
	changes = append(changes, diffList("role", current.Roles, next.Roles, func(r domain.Role) string { return r.ID })...)
	changes = append(changes, diffList("scenario", current.Scenarios, next.Scenarios, func(s domain.Scenario) string { return s.ID })...)
	changes = append(changes, diffList("platform", current.Platforms, next.Platforms, func(c domain.PlatformLayer) string { return c.Name })...)
	changes = append(changes, diffList("contact", current.Contacts, next.Contacts, func(c domain.Contact) string { return c.ID })...)
	changes = append(changes, diffList("group", current.Groups, next.Groups, func(g domain.Group) string { return g.ID })...)
	changes = append(changes, diffList("familiarity", familiarityList(current), familiarityList(next), func(l taggedFamiliarity) string { return l.Level })...)
	changes = append(changes, diffList("attribute", current.Attributes, next.Attributes, func(a domain.AttributeDef) string { return a.Name })...)
	changes = append(changes, diffList("sensitivity", current.Sensitivity, next.Sensitivity, func(c domain.Sensitivity) string { return c.ID })...)
	changes = append(changes, diffList("tag", current.Tags, next.Tags, func(t domain.TagLayer) string { return t.Name })...)
	changes = append(changes, diffList("audience", audienceList(current), audienceList(next), func(l taggedAudience) string { return l.Kind })...)
	changes = append(changes, diffList("pack", current.Packs, next.Packs, func(pk domain.Pack) string { return pk.ID })...)
	changes = append(changes, diffList("format", current.Formats, next.Formats, func(f domain.FormatDef) string { return f.ID })...)
	strip := func(rs []domain.Rule) []domain.Rule {
		out := make([]domain.Rule, len(rs))
		for i, r := range rs {
			r.Version = 0
			out[i] = r
		}
		return out
	}
	changes = append(changes, diffList("rule", strip(current.Rules), strip(next.Rules), func(r domain.Rule) string { return r.ID })...)
	return changes
}

func diffList[T any](kind string, cur, next []T, id func(T) string) []Change {
	old := map[string]T{}
	for _, v := range cur {
		old[id(v)] = v
	}
	seen := map[string]bool{}
	var out []Change
	for _, v := range next {
		k := id(v)
		seen[k] = true
		prev, ok := old[k]
		switch {
		case !ok:
			out = append(out, Change{Op: "create", Kind: kind, Target: k})
		case canon(prev) != canon(v):
			out = append(out, Change{Op: "update", Kind: kind, Target: k, Fields: changedFields(prev, v)})
		}
	}
	for _, v := range cur {
		if !seen[id(v)] {
			out = append(out, Change{Op: "delete", Kind: kind, Target: id(v)})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Target < out[j].Target })
	return out
}

func canon(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

func changedFields(a, b any) []string {
	var ma, mb map[string]json.RawMessage
	json.Unmarshal([]byte(canon(a)), &ma)
	json.Unmarshal([]byte(canon(b)), &mb)
	keys := map[string]bool{}
	for k := range ma {
		keys[k] = true
	}
	for k := range mb {
		keys[k] = true
	}
	var out []string
	for k := range keys {
		if string(ma[k]) != string(mb[k]) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// taggedLocale is a locale layer with its tag, for diffing.
type taggedLocale struct {
	Tag string `json:"tag"`
	domain.LocaleLayer
}

func localeList(p *domain.Policy) []taggedLocale {
	var out []taggedLocale
	for tag, l := range p.Locales {
		if l != nil {
			out = append(out, taggedLocale{tag, *l})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Tag < out[j].Tag })
	return out
}

// taggedFamiliarity is a familiarity layer with its level, for diffing.
type taggedFamiliarity struct {
	Level string `json:"level"`
	domain.FamiliarityLayer
}

func familiarityList(p *domain.Policy) []taggedFamiliarity {
	var out []taggedFamiliarity
	for lvl, l := range p.Familiarity {
		if l != nil {
			out = append(out, taggedFamiliarity{lvl, *l})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Level < out[j].Level })
	return out
}

// taggedAudience is an audience layer with its kind, for diffing.
type taggedAudience struct {
	Kind string `json:"kind"`
	domain.AudienceLayer
}

func audienceList(p *domain.Policy) []taggedAudience {
	var out []taggedAudience
	for k, l := range p.Audiences {
		if l != nil {
			out = append(out, taggedAudience{k, *l})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out
}
