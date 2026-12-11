package app

import (
	"fmt"
	"sort"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
)

// Source says where a rule or setting comes from (docs/api.md).
type Source struct {
	Layer string `json:"layer"` // global | locale | role | familiarity | attr | tag | group | contact | scenario | channel | a2h
	ID    string `json:"id"`
	Scope string `json:"scope"`
	Name  string `json:"name"`
}

// PersonRef names a contact.
type PersonRef struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	HasAvatar bool   `json:"has_avatar"`
}

// RuleView is a rule as people see it: one sentence, a kind and where it
// hangs.
type RuleView struct {
	ID         string `json:"id"`
	Scope      string `json:"scope"`
	Source     Source `json:"source"`
	Text       string `json:"text"`
	Kind       string `json:"kind"` // must | should | avoid | no_topic | approve
	Why        string `json:"why,omitempty"`
	AutoCheck  bool   `json:"auto_check"`
	CanTurnOff bool   `json:"can_turn_off"`
	Builtin    bool   `json:"builtin"`
	Affects    int    `json:"affects"`
}

// policyLang is the language of the policy's own text: its language knob,
// else its locale.
func policyLang(p *domain.Policy) string {
	if p.Knobs != nil && p.Knobs.Language != nil {
		return i18n.Lang(*p.Knobs.Language)
	}
	return i18n.ForBrief(p.Locale, nil)
}

// sourceOf describes a scope (global, role:boss, tag:VIP, a2h, ...).
func sourceOf(p *domain.Policy, scope, lang string) Source {
	layer, id, _ := strings.Cut(scope, ":")
	s := Source{Layer: layer, ID: id, Scope: scope, Name: id}
	switch layer {
	case "global":
		s.Name = i18n.T(lang, "scope.global")
	case "a2h", "clearance":
		s.Layer, s.Name = "a2h", i18n.T(lang, "scope.a2h")
	case "role":
		if r := p.Role(id); r != nil {
			s.Name = r.Name
		}
	case "group":
		if g := p.Group(id); g != nil {
			s.Name = g.Name
		}
	case "contact":
		if c := p.Contact(id); c != nil {
			s.Name = c.Name
		}
	case "scenario":
		if sc := p.Scenario(id); sc != nil {
			s.Name = sc.Name
		}
	case "channel":
		if ch := p.Channel(id); ch != nil {
			s.Name = ch.Name
		}
	case "familiarity":
		s.Name = i18n.T(lang, "familiarity."+id)
	}
	return s
}

// membersOf lists the contacts a scope covers, by id.
func membersOf(p *domain.Policy, scope string) []*domain.Contact {
	layer, id, _ := strings.Cut(scope, ":")
	var out []*domain.Contact
	for i := range p.Contacts {
		c := &p.Contacts[i]
		in := false
		switch layer {
		case "global", "scenario", "channel":
			in = true
		case "role":
			for _, r := range c.Roles {
				in = in || domain.Contains(p.RoleChain(r.Role), id)
			}
		case "tag":
			in = domain.Contains(c.Tags, id)
		case "contact":
			in = c.ID == id
		case "group":
			if g := p.Group(id); g != nil {
				in = g.Member(c.ID) != nil
			}
		case "familiarity":
			in = c.Familiarity == id
		case "locale":
			in = p.EffectiveLocale(c) == id
		case "attr":
			if name, value, ok := domain.ParseAttrScope(id); ok {
				in = c.Attrs[name] == value
			}
		}
		if in {
			out = append(out, c)
		}
	}
	return out
}

func (s *Service) personRef(g *viewCtx, c *domain.Contact) PersonRef {
	return PersonRef{ID: c.ID, Name: c.Name, HasAvatar: g != nil && g.avatar(c.ID)}
}

func ruleView(p *domain.Policy, r *domain.Rule, lang string) RuleView {
	return RuleView{ID: r.ID, Scope: r.Scope, Source: sourceOf(p, r.Scope, lang), Text: r.Statement, Kind: r.Kind(), Why: r.Why,
		AutoCheck: r.Has("check"), CanTurnOff: r.CanTurnOff(), Affects: len(membersOf(p, r.Scope))}
}

// RuleInput is a rule written by a person (rule add, rule update, the
// web form). Nil fields are left as they are on update.
type RuleInput struct {
	ID    string
	Scope *string
	Text  *string
	Kind  *string
	Why   *string
}

// RuleResult is a rule after a change.
type RuleResult struct {
	Rule          *RuleView             `json:"rule"`
	Changes       []Change              `json:"changes"`
	PolicyVersion *domain.PolicyVersion `json:"policy_version"`
	DryRun        bool                  `json:"dry_run,omitempty"`
}

// ListRuleViews returns the rules of one scope, or all, as people see them.
func (s *Service) ListRuleViews(scope string) ([]RuleView, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	lang := policyLang(p)
	out := []RuleView{}
	for i := range p.Rules {
		if scope == "" || p.Rules[i].Scope == scope {
			out = append(out, ruleView(p, &p.Rules[i], lang))
		}
	}
	return out, nil
}

func nextRuleID(p *domain.Policy) string {
	for n := len(p.Rules) + 1; ; n++ {
		id := fmt.Sprintf("r_%04d", n)
		if p.Rule(id) == nil {
			return id
		}
	}
}

func checkDuplicate(p *domain.Policy, r *domain.Rule) error {
	key := domain.NormalizeStatement(r.Statement)
	for _, o := range p.Rules {
		if o.ID != r.ID && o.Scope == r.Scope && domain.NormalizeStatement(o.Statement) == key {
			e := Conflict("duplicate_rule", "edit rule "+o.ID+" instead, or say something different", "rule %s in %s already says this", o.ID, r.Scope)
			e.Details = map[string]any{"rule": o.ID}
			return e
		}
	}
	return nil
}

func checkRuleScope(p *domain.Policy, scope string) error {
	t, id, _ := strings.Cut(scope, ":")
	switch {
	case !domain.Contains(domain.ScopeTypes, t) || (t == "global") != (id == ""):
		return Invalid("invalid_scope", "use global, role:<id>, tag:<name>, group:<id> or contact:<id>", "%q is not a scope", scope)
	case t == "tag" && !domain.Contains(p.DeclaredTags(), id):
		return NotFound("tag_not_found", "create it first with a2h tag add --name "+id+", or tag a contact with it", "no tag %q", id)
	}
	return nil
}

// AddRule adds a rule written by a person.
func (s *Service) AddRule(in RuleInput, dryRun bool) (*RuleResult, error) {
	if in.Scope == nil || in.Text == nil || in.Kind == nil || strings.TrimSpace(*in.Text) == "" {
		return nil, Invalid("missing_field", "pass scope, text and kind", "a rule needs a scope, a text and a kind")
	}
	var id string
	res, p, err := s.mutate("rule add", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		if err := checkRuleScope(p, *in.Scope); err != nil {
			return nil, err
		}
		r := domain.Rule{ID: in.ID, Scope: *in.Scope, Enabled: boolPtr(true)}
		if r.ID == "" {
			r.ID = nextRuleID(p)
		} else if p.Rule(r.ID) != nil {
			return nil, Conflict("rule_exists", "pick another id, or use a2h rule update --id "+r.ID, "rule %q already exists", r.ID)
		}
		if err := r.ApplyKind(*in.Kind, *in.Text); err != nil {
			return nil, Invalid("invalid_kind", "use must, should, avoid, no_topic or approve", "%s", err.Error())
		}
		if in.Why != nil {
			r.Why = strings.TrimSpace(*in.Why)
		}
		if err := checkDuplicate(p, &r); err != nil {
			return nil, err
		}
		id = r.ID
		p.Rules = append(p.Rules, r)
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	return ruleResult(res, p, id), nil
}

func ruleResult(res *MutationResult, p *domain.Policy, id string) *RuleResult {
	out := &RuleResult{Changes: res.Changes, PolicyVersion: res.PolicyVersion, DryRun: res.DryRun}
	if r := p.Rule(id); r != nil {
		v := ruleView(p, r, policyLang(p))
		out.Rule = &v
	}
	return out
}

// UpdateRule changes a rule's text, kind, scope or why.
func (s *Service) UpdateRule(in RuleInput, dryRun bool) (*RuleResult, error) {
	if in.Scope == nil && in.Text == nil && in.Kind == nil && in.Why == nil {
		return nil, Invalid("nothing_to_update", "pass --text, --kind, --scope or --why", "no change given")
	}
	res, p, err := s.mutate("rule update", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		r := p.Rule(in.ID)
		if r == nil {
			return nil, ruleNotFound(in.ID)
		}
		if in.Scope != nil {
			if err := checkRuleScope(p, *in.Scope); err != nil {
				return nil, err
			}
			r.Scope = *in.Scope
		}
		text, kind := r.Statement, r.Kind()
		if in.Text != nil {
			text = *in.Text
		}
		if in.Kind != nil {
			kind = *in.Kind
		}
		if strings.TrimSpace(text) == "" {
			return nil, Invalid("missing_field", "pass a non-empty --text", "a rule needs a text")
		}
		if in.Text != nil || in.Kind != nil {
			keepCheck := r.Check
			if err := r.ApplyKind(kind, text); err != nil {
				return nil, Invalid("invalid_kind", "use must, should, avoid, no_topic or approve", "%s", err.Error())
			}
			if r.Check == nil && keepCheck != nil && in.Text == nil && kind != "approve" {
				// A kind change keeps a check the pack wrote by hand.
				r.Check = keepCheck
				r.Enforcement = append(r.Enforcement, "check")
			}
		}
		if in.Why != nil {
			r.Why = strings.TrimSpace(*in.Why)
		}
		if !r.CanTurnOff() {
			// A rule that can no longer be turned off cannot stay off anywhere.
			removeDisables(p, r.ID)
		}
		return nil, checkDuplicate(p, r)
	})
	if err != nil {
		return nil, err
	}
	return ruleResult(res, p, in.ID), nil
}

// RuleRemoval is the result of rule remove.
type RuleRemoval struct {
	Removed       string                `json:"removed"`
	TurnedOffFor  []string              `json:"turned_off_for"` // layers whose disable_rules listed it
	Changes       []Change              `json:"changes"`
	PolicyVersion *domain.PolicyVersion `json:"policy_version"`
	DryRun        bool                  `json:"dry_run,omitempty"`
}

// RemoveRule deletes a rule and every disable_rules entry naming it.
func (s *Service) RemoveRule(id string, dryRun bool) (*RuleRemoval, error) {
	out := &RuleRemoval{Removed: id, TurnedOffFor: []string{}}
	res, _, err := s.mutate("rule remove", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		if p.Rule(id) == nil {
			return nil, ruleNotFound(id)
		}
		p.Rules = filter(p.Rules, func(r domain.Rule) bool { return r.ID != id })
		out.TurnedOffFor = append(out.TurnedOffFor, removeDisables(p, id)...)
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	out.Changes, out.PolicyVersion, out.DryRun = res.Changes, res.PolicyVersion, res.DryRun
	return out, nil
}

func ruleNotFound(id string) *Error {
	return NotFound("rule_not_found", "list rules with a2h rule list", "no rule %q", id)
}

// disableLists returns every layer's disable_rules with its scope.
func disableLists(p *domain.Policy) map[string]*[]string {
	out := map[string]*[]string{}
	for tag, l := range p.Locales {
		if l != nil {
			out["locale:"+tag] = &l.DisableRules
		}
	}
	for i := range p.Roles {
		out["role:"+p.Roles[i].ID] = &p.Roles[i].DisableRules
	}
	for i := range p.Scenarios {
		out["scenario:"+p.Scenarios[i].ID] = &p.Scenarios[i].DisableRules
	}
	for i := range p.Channels {
		out["channel:"+p.Channels[i].ID] = &p.Channels[i].DisableRules
	}
	for i := range p.Contacts {
		out["contact:"+p.Contacts[i].ID] = &p.Contacts[i].DisableRules
	}
	for i := range p.Groups {
		out["group:"+p.Groups[i].ID] = &p.Groups[i].DisableRules
	}
	for i := range p.Tags {
		out["tag:"+p.Tags[i].Name] = &p.Tags[i].DisableRules
	}
	for lvl, l := range p.Familiarity {
		if l != nil {
			out["familiarity:"+lvl] = &l.DisableRules
		}
	}
	for _, d := range p.Attributes {
		for v, l := range d.Layers {
			if l != nil {
				out["attr:"+d.Name+"="+v] = &l.DisableRules
			}
		}
	}
	return out
}

// removeDisables drops rule id from every disable_rules list and returns
// the scopes that listed it, sorted.
func removeDisables(p *domain.Policy, id string) []string {
	var out []string
	for scope, list := range disableLists(p) {
		if domain.Contains(*list, id) {
			*list = filter(*list, func(r string) bool { return r != id })
			if len(*list) == 0 {
				*list = nil
			}
			out = append(out, scope)
		}
	}
	sort.Strings(out)
	return out
}

func boolPtr(b bool) *bool { return &b }
