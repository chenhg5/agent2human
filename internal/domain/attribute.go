package domain

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Attribute value types.
var AttributeTypes = []string{"text", "enum", "number", "date"}

// Where an attribute can be set.
var AttributeTargets = []string{"contact", "group", "both"}

// MaxAttributes is how many attribute definitions a policy may hold.
const MaxAttributes = 50

// ReservedAttributeNames are built-in contact and group fields; a custom
// attribute cannot take their name.
var ReservedAttributeNames = []string{
	"id", "name", "locale", "org", "title", "notes", "roles", "identities", "accounts", "tags",
	"knobs", "disable_rules", "aliases", "responsibilities", "familiarity", "reports_to", "attrs",
	"kind", "purpose", "members", "links", "role", "key", "group", "contact",
}

// AttributeDef defines a custom attribute contacts or groups can carry
// (customer_tier: A/B/C). Every definition has a description, so an agent
// reading `attribute list` knows what it means and how to fill it in. Enum
// values may carry a policy layer (knobs, disable_rules) applied to anyone
// with that value; rules reach them with scope attr:<name>=<value>.
type AttributeDef struct {
	Name        string                     `yaml:"name" json:"name"`
	Type        string                     `yaml:"type" json:"type"`
	Values      []string                   `yaml:"values,omitempty" json:"values,omitempty"` // enum only
	Description string                     `yaml:"description" json:"description"`
	AppliesTo   string                     `yaml:"applies_to,omitempty" json:"applies_to,omitempty"` // contact (default) | group | both
	Searchable  bool                       `yaml:"searchable,omitempty" json:"searchable,omitempty"`
	Layers      map[string]*AttributeLayer `yaml:"layers,omitempty" json:"layers,omitempty"` // by enum value
}

// AttributeLayer is the policy layer of one enum value.
type AttributeLayer struct {
	Knobs        *Knobs   `yaml:"knobs,omitempty" json:"knobs,omitempty"`
	DisableRules []string `yaml:"disable_rules,omitempty" json:"disable_rules,omitempty"`
}

// AppliesToContacts reports whether contacts can carry the attribute.
func (d *AttributeDef) AppliesToContacts() bool { return d.AppliesTo != "group" }

// AppliesToGroups reports whether groups can carry the attribute.
func (d *AttributeDef) AppliesToGroups() bool { return d.AppliesTo == "group" || d.AppliesTo == "both" }

// Attribute returns the attribute definition with name, or nil.
func (p *Policy) Attribute(name string) *AttributeDef {
	for i := range p.Attributes {
		if p.Attributes[i].Name == name {
			return &p.Attributes[i]
		}
	}
	return nil
}

// AttributeNames lists the defined attribute names.
func (p *Policy) AttributeNames() []string {
	out := make([]string, len(p.Attributes))
	for i, a := range p.Attributes {
		out[i] = a.Name
	}
	return out
}

// NormalizeValue checks v against the definition and returns its canonical
// form: trimmed text, an enum value as defined, a number without trailing
// zeros, a date as YYYY-MM-DD.
func (d *AttributeDef) NormalizeValue(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", fmt.Errorf("value of %s must not be empty", d.Name)
	}
	switch d.Type {
	case "enum":
		for _, allowed := range d.Values {
			if strings.EqualFold(allowed, v) {
				return allowed, nil
			}
		}
		return "", fmt.Errorf("%s must be one of %s, got %q", d.Name, strings.Join(d.Values, ", "), v)
	case "number":
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return "", fmt.Errorf("%s must be a number, got %q", d.Name, v)
		}
		return strconv.FormatFloat(f, 'f', -1, 64), nil
	case "date":
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			return "", fmt.Errorf("%s must be a date like 2026-12-31, got %q", d.Name, v)
		}
		return t.Format("2006-01-02"), nil
	}
	return v, nil
}

// SimilarNames returns the candidates close to name (case and _ ignored,
// then edit distance), closest first: customerTier → customer_tier.
func SimilarNames(name string, candidates []string) []string {
	key := func(s string) string { return strings.ReplaceAll(strings.ToLower(s), "_", "") }
	type scored struct {
		s string
		d int
	}
	var hits []scored
	for _, c := range candidates {
		d := editDistance(key(name), key(c))
		limit := len([]rune(key(c))) / 3
		if limit < 2 {
			limit = 2
		}
		if d <= limit || strings.Contains(key(c), key(name)) || strings.Contains(key(name), key(c)) {
			hits = append(hits, scored{c, d})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].d < hits[j].d })
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.s
	}
	return out
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

// ParseAttrScope splits an attr scope id "customer_tier=A".
func ParseAttrScope(id string) (name, value string, ok bool) {
	name, value, ok = strings.Cut(id, "=")
	return name, value, ok && name != "" && value != ""
}

func (p *Policy) validateAttributeDefs(add func(path, format string, args ...any)) {
	if len(p.Attributes) > MaxAttributes {
		add("attributes", "at most %d attributes can be defined, got %d; reuse or remove one", MaxAttributes, len(p.Attributes))
	}
	seen := map[string]bool{}
	for i, d := range p.Attributes {
		path := fmt.Sprintf("attributes[%d]", i)
		switch {
		case d.Name == "":
			add(path+".name", "is required")
		case !idRE.MatchString(d.Name):
			add(path+".name", "%q must be lowercase letters, digits and _ and start with a letter, e.g. customer_tier", d.Name)
		case Contains(ReservedAttributeNames, d.Name):
			add(path+".name", "%q is a built-in field; choose another name", d.Name)
		case seen[d.Name]:
			add(path+".name", "duplicate attribute %q", d.Name)
		}
		seen[d.Name] = true
		if !Contains(AttributeTypes, d.Type) {
			add(path+".type", "must be one of %v, got %q", AttributeTypes, d.Type)
		}
		if strings.TrimSpace(d.Description) == "" {
			add(path+".description", "is required: say what the attribute means and how to fill it in")
		}
		if d.AppliesTo != "" && !Contains(AttributeTargets, d.AppliesTo) {
			add(path+".applies_to", "must be one of %v, got %q", AttributeTargets, d.AppliesTo)
		}
		switch {
		case d.Type == "enum" && len(d.Values) == 0:
			add(path+".values", "an enum needs values, e.g. [A, B, C]")
		case d.Type != "enum" && len(d.Values) > 0:
			add(path+".values", "only an enum has values")
		}
		vals := map[string]bool{}
		for j, v := range d.Values {
			if strings.TrimSpace(v) == "" || strings.Contains(v, ",") {
				add(fmt.Sprintf("%s.values[%d]", path, j), "must be non-empty and contain no comma")
			}
			if vals[strings.ToLower(v)] {
				add(fmt.Sprintf("%s.values[%d]", path, j), "duplicate value %q", v)
			}
			vals[strings.ToLower(v)] = true
		}
		if len(d.Layers) > 0 && d.Type != "enum" {
			add(path+".layers", "only enum values can carry a policy layer")
		}
		for _, v := range sortedKeys(d.Layers) {
			if d.Type == "enum" && !Contains(d.Values, v) {
				add(path+".layers."+v, "%q is not one of the values %v", v, d.Values)
			}
		}
	}
}

// validateAttrValues checks attribute values against the definitions.
func (p *Policy) validateAttrValues(add func(path, format string, args ...any)) {
	check := func(path string, attrs map[string]string, group bool) {
		for _, name := range sortedKeys(attrs) {
			d := p.Attribute(name)
			if d == nil {
				msg := "unknown attribute %q; define it first with a2h attribute define"
				if s := SimilarNames(name, p.AttributeNames()); len(s) > 0 {
					msg += fmt.Sprintf(" (did you mean %s?)", strings.Join(s, ", "))
				}
				add(path+"."+name, msg, name)
				continue
			}
			if group && !d.AppliesToGroups() {
				add(path+"."+name, "attribute %q applies to contacts, not groups", name)
			} else if !group && !d.AppliesToContacts() {
				add(path+"."+name, "attribute %q applies to groups, not contacts", name)
			}
			if _, err := d.NormalizeValue(attrs[name]); err != nil {
				add(path+"."+name, "%s", err.Error())
			}
		}
	}
	for _, c := range p.Contacts {
		check("contacts["+c.ID+"].attrs", c.Attrs, false)
	}
	for _, g := range p.Groups {
		check("groups["+g.ID+"].attrs", g.Attrs, true)
	}
}

// normalizeAttrValues puts every value whose attribute is defined into
// canonical form.
func (p *Policy) normalizeAttrValues() {
	norm := func(attrs map[string]string) map[string]string {
		if len(attrs) == 0 {
			return nil
		}
		for k, v := range attrs {
			if d := p.Attribute(k); d != nil {
				if n, err := d.NormalizeValue(v); err == nil {
					attrs[k] = n
				}
			} else {
				attrs[k] = strings.TrimSpace(v)
			}
		}
		return attrs
	}
	for i := range p.Contacts {
		p.Contacts[i].Attrs = norm(p.Contacts[i].Attrs)
	}
	for i := range p.Groups {
		p.Groups[i].Attrs = norm(p.Groups[i].Attrs)
	}
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortStrings(s []string) { sort.Strings(s) }
