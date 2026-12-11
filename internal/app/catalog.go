package app

import (
	"context"
	"slices"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
)

// load opens the store and reads the whole policy.
func (s *Service) load() (*domain.Policy, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	p, err := st.LoadPolicy(context.Background())
	if err != nil {
		return nil, Internal(err, "")
	}
	return p, nil
}

// RoleView is a role with its inheritance chain and the rules attached to it.
type RoleView struct {
	domain.Role
	Chain []string `json:"chain"` // root first, ends with this role
	Rules []string `json:"rules"` // ids of rules scoped to this role
}

// ScenarioView is a scenario with the rules attached to it.
type ScenarioView struct {
	domain.Scenario
	Rules []string `json:"rules"`
}

func scopedRules(p *domain.Policy, scope string) []string {
	out := []string{}
	for _, r := range p.Rules {
		if r.Scope == scope {
			out = append(out, r.ID)
		}
	}
	return out
}

// ListRoles returns every role.
func (s *Service) ListRoles() ([]RoleView, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	out := []RoleView{}
	for _, r := range p.Roles {
		out = append(out, RoleView{Role: r, Chain: p.RoleChain(r.ID), Rules: scopedRules(p, "role:"+r.ID)})
	}
	return out, nil
}

// GetRole returns one role.
func (s *Service) GetRole(id string) (*RoleView, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	r := p.Role(id)
	if r == nil {
		return nil, NotFound("role_not_found", "run a2h role list to see role ids", "no role %q", id)
	}
	return &RoleView{Role: *r, Chain: p.RoleChain(id), Rules: scopedRules(p, "role:"+id)}, nil
}

// ListScenarios returns scenarios matching all whitespace-separated query terms.
func (s *Service) ListScenarios(query string) ([]ScenarioView, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	out := []ScenarioView{}
	terms := strings.Fields(strings.ToLower(query))
	for _, sc := range p.Scenarios {
		searchable := strings.ToLower(sc.ID + "\n" + sc.Name + "\n" + sc.Description)
		if slices.ContainsFunc(terms, func(term string) bool { return !strings.Contains(searchable, term) }) {
			continue
		}
		out = append(out, ScenarioView{Scenario: sc, Rules: scopedRules(p, "scenario:"+sc.ID)})
	}
	return out, nil
}

// GetScenario returns one scenario.
func (s *Service) GetScenario(id string) (*ScenarioView, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	sc := p.Scenario(id)
	if sc == nil {
		return nil, NotFound("scenario_not_found", "run a2h scenario list to see scenario ids", "no scenario %q", id)
	}
	return &ScenarioView{Scenario: *sc, Rules: scopedRules(p, "scenario:"+id)}, nil
}

// RuleFilter narrows ListRules; empty fields match everything.
type RuleFilter struct {
	Scope       string // global | role:<id> | tag:<name> | group:<id> | contact:<id> | ...
	Strength    string // must | should | avoid (as stored)
	Kind        string // must | should | avoid | no_topic | approve (as people see it)
	Enforcement string
}

// ListedRule is a stored rule with what people see on it: its kind, the
// wider rule it is an exception to, and its exceptions.
type ListedRule struct {
	domain.Rule
	Kind        string    `json:"kind"`
	ExceptionOf string    `json:"exception_of"`
	ExceptedBy  []RuleRef `json:"excepted_by"`
}

func listedRule(p *domain.Policy, r domain.Rule) ListedRule {
	by := exceptionsTo(p, r.ID)
	if by == nil {
		by = []RuleRef{}
	}
	return ListedRule{Rule: r, Kind: r.Kind(), ExceptionOf: r.ExceptionOf, ExceptedBy: by}
}

// ListRules returns the rules matching f.
func (s *Service) ListRules(f RuleFilter) ([]ListedRule, error) {
	f.Scope = domain.CanonicalScope(f.Scope)
	if f.Scope != "" {
		t, id, _ := strings.Cut(f.Scope, ":")
		if !domain.Contains(domain.ScopeTypes, t) || (t == "global") != (id == "") {
			return nil, Invalid("invalid_scope", "use global, role:<id>, tag:<name>, group:<id> or contact:<id> (also platform:<name>, locale:, familiarity:, attr:, scenario:)", "bad scope %q", f.Scope)
		}
	}
	if f.Kind != "" && !domain.Contains(domain.RuleKinds, f.Kind) {
		return nil, Invalid("invalid_kind", "use must, should, avoid, no_topic or approve", "unknown kind %q", f.Kind)
	}
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	out := []ListedRule{}
	for _, r := range p.Rules {
		if (f.Scope == "" || r.Scope == f.Scope) && (f.Strength == "" || r.Strength == f.Strength) &&
			(f.Kind == "" || r.Kind() == f.Kind) && (f.Enforcement == "" || r.Has(f.Enforcement)) {
			out = append(out, listedRule(p, r))
		}
	}
	return out, nil
}

// GetRule returns one rule.
func (s *Service) GetRule(id string) (*ListedRule, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	r := p.Rule(id)
	if r == nil {
		return nil, NotFound("rule_not_found", "run a2h rule list to see rule ids", "no rule %q", id)
	}
	l := listedRule(p, *r)
	return &l, nil
}
