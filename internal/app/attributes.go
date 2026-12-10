package app

import (
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
)

// AttributeView is an attribute definition with how many contacts and
// groups use it.
type AttributeView struct {
	domain.AttributeDef
	Used int `json:"used"`
}

func attrUsers(p *domain.Policy, name string) []string {
	var out []string
	for _, c := range p.Contacts {
		if _, ok := c.Attrs[name]; ok {
			out = append(out, c.ID)
		}
	}
	for _, g := range p.Groups {
		if _, ok := g.Attrs[name]; ok {
			out = append(out, g.ID)
		}
	}
	return out
}

// ListAttributes returns the attribute definitions, by name.
func (s *Service) ListAttributes() ([]AttributeView, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	out := []AttributeView{}
	for _, d := range p.Attributes {
		out = append(out, AttributeView{AttributeDef: d, Used: len(attrUsers(p, d.Name))})
	}
	return out, nil
}

// AttributeResult is the outcome of an attribute write.
type AttributeResult struct {
	*MutationResult
	Attribute *domain.AttributeDef `json:"attribute,omitempty"`
}

// DefineAttribute creates an attribute definition or replaces an existing
// one with the same name (values already set must still be valid).
func (s *Service) DefineAttribute(d domain.AttributeDef, dryRun bool) (*AttributeResult, error) {
	d.Name = strings.TrimSpace(d.Name)
	d.Values = cleanValues(d.Values)
	res, p, err := s.mutate("attribute define", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		if domain.Contains(domain.ReservedAttributeNames, d.Name) {
			return nil, Invalid("reserved_attribute", "built-in fields (aliases, responsibilities, familiarity, ...) have their own flags; pick another name", "%q is a built-in field", d.Name)
		}
		if old := p.Attribute(d.Name); old != nil {
			if d.Layers == nil {
				d.Layers = old.Layers // define does not edit layers; keep them
			}
			*old = d
			return nil, nil
		}
		if len(p.Attributes) >= domain.MaxAttributes {
			return nil, Invalid("attribute_limit", "reuse an existing attribute (a2h attribute list) or remove an unused one (a2h attribute remove)", "at most %d attributes can be defined", domain.MaxAttributes)
		}
		p.Attributes = append(p.Attributes, d)
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	out := &AttributeResult{MutationResult: res}
	if a := p.Attribute(d.Name); a != nil {
		cp := *a
		out.Attribute = &cp
	}
	return out, nil
}

func cleanValues(in []string) []string {
	var out []string
	for _, v := range in {
		for _, part := range strings.Split(v, ",") {
			if part = strings.TrimSpace(part); part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

// RemoveAttribute deletes an attribute definition. It is refused while a
// contact, group or rule still uses it.
func (s *Service) RemoveAttribute(name string, dryRun bool) (*MutationResult, error) {
	res, _, err := s.mutate("attribute remove", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		if p.Attribute(name) == nil {
			return nil, unknownAttribute(p, name)
		}
		users := attrUsers(p, name)
		var rules []string
		for _, r := range p.Rules {
			if n, _, ok := domain.ParseAttrScope(r.ScopeID()); r.ScopeType() == "attr" && ok && n == name {
				rules = append(rules, r.ID)
			}
		}
		if len(users)+len(rules) > 0 {
			hint := "clear it first"
			if len(users) > 0 {
				hint += " with a2h contact update --id <id> --remove-attr " + name + " (or a2h group update)"
			}
			if len(rules) > 0 {
				hint += "; delete or re-scope the rules " + strings.Join(rules, ", ")
			}
			e := Conflict("attribute_in_use", hint, "attribute %q is used by %d contacts or groups and %d rules", name, len(users), len(rules))
			e.Details = map[string]any{"used_by": nonNilStrings(users), "rules": nonNilStrings(rules)}
			return nil, e
		}
		p.Attributes = filter(p.Attributes, func(d domain.AttributeDef) bool { return d.Name != name })
		return nil, nil
	})
	return res, err
}

// unknownAttribute is exit 2 with the closest defined names.
func unknownAttribute(p *domain.Policy, name string) *Error {
	similar := domain.SimilarNames(name, p.AttributeNames())
	hint := "define it first with a2h attribute define --name " + name + " --type text --description \"...\" --dry-run, then confirm with the user"
	if len(similar) > 0 {
		hint = "did you mean " + strings.Join(similar, ", ") + "? See a2h attribute list; to add a new one, a2h attribute define --dry-run first"
	} else if len(p.Attributes) > 0 {
		hint = "defined attributes: " + strings.Join(p.AttributeNames(), ", ") + "; or " + hint
	}
	e := Invalid("unknown_attribute", hint, "no attribute %q is defined", name)
	e.Details = map[string]any{"name": name, "similar": nonNilStrings(similar)}
	return e
}

// applyAttrs sets name=value pairs and removes names on an attribute map,
// checking each against its definition. owner is contact or group.
func applyAttrs(p *domain.Policy, attrs map[string]string, set, remove []string, owner string) (map[string]string, error) {
	out := map[string]string{}
	for k, v := range attrs {
		out[k] = v
	}
	for _, name := range remove {
		name = strings.TrimSpace(name)
		if _, ok := out[name]; !ok {
			if p.Attribute(name) == nil {
				return nil, unknownAttribute(p, name)
			}
			return nil, NotFound("attribute_not_set", "see the "+owner+"'s attributes with a2h "+owner+" get", "attribute %q is not set", name)
		}
		delete(out, name)
	}
	for _, kv := range set {
		name, value, ok := strings.Cut(kv, "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			return nil, Invalid("invalid_attr", "write --attr name=value, e.g. --attr customer_tier=A", "--attr %q: expected name=value", kv)
		}
		d := p.Attribute(name)
		if d == nil {
			return nil, unknownAttribute(p, name)
		}
		if owner == "group" && !d.AppliesToGroups() || owner == "contact" && !d.AppliesToContacts() {
			return nil, Invalid("attribute_not_applicable", "redefine it with --applies-to both if it should apply to "+owner+"s too", "attribute %q does not apply to %ss", name, owner)
		}
		v, err := d.NormalizeValue(value)
		if err != nil {
			hint := "see a2h attribute list for its type"
			if d.Type == "enum" {
				hint = "use one of: " + strings.Join(d.Values, ", ")
			}
			return nil, Invalid("invalid_attr", hint, "%s", err.Error())
		}
		out[name] = v
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}
