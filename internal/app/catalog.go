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
	Scope       string // global | role:<id> | scenario:<id> | channel:<id> | contact:<id>
	Strength    string
	Enforcement string
}

// ListRules returns the rules matching f.
func (s *Service) ListRules(f RuleFilter) ([]domain.Rule, error) {
	if f.Scope != "" {
		t, id, _ := strings.Cut(f.Scope, ":")
		if !domain.Contains(domain.ScopeTypes, t) || (t == "global") != (id == "") {
			return nil, Invalid("invalid_scope", "use global, role:<id>, scenario:<id>, channel:<id> or contact:<id>", "bad scope %q", f.Scope)
		}
	}
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	out := []domain.Rule{}
	for _, r := range p.Rules {
		if (f.Scope == "" || r.Scope == f.Scope) && (f.Strength == "" || r.Strength == f.Strength) &&
			(f.Enforcement == "" || r.Has(f.Enforcement)) {
			out = append(out, r)
		}
	}
	return out, nil
}

// GetRule returns one rule.
func (s *Service) GetRule(id string) (*domain.Rule, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	r := p.Rule(id)
	if r == nil {
		return nil, NotFound("rule_not_found", "run a2h rule list to see rule ids", "no rule %q", id)
	}
	return r, nil
}
