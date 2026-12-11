package app

import (
	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/policy"
)

// defaultPackRules is the default pack in the policy's language.
func defaultPackRules(p *domain.Policy) (*domain.Policy, error) {
	pack, err := policy.Parse(policy.DefaultPackFor(policyLang(p)))
	if err != nil {
		return nil, Internal(err, "report this as a bug")
	}
	return pack.Policy, nil
}

// MissingDefaultRules lists the default pack's rules the policy does not
// have (removed ones), as they would be restored.
func (s *Service) MissingDefaultRules() ([]RuleView, error) { return s.DefaultRules(true) }

// DefaultRules lists the default pack's rules (only those the policy lacks
// with missingOnly).
func (s *Service) DefaultRules(missingOnly bool) ([]RuleView, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	def, err := defaultPackRules(p)
	if err != nil {
		return nil, err
	}
	out := []RuleView{}
	lang := policyLang(p)
	for i := range def.Rules {
		r := &def.Rules[i]
		if !missingOnly || p.Rule(r.ID) == nil {
			out = append(out, ruleView(p, r, lang))
		}
	}
	return out, nil
}

// RestoreRule writes a default rule back exactly as the default pack has
// it (check params and why included).
func (s *Service) RestoreRule(id string, dryRun bool) (*RuleResult, error) {
	res, p, err := s.mutate("rule restore", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		if p.Rule(id) != nil {
			return nil, Conflict("rule_exists", "it is already in the policy; change it with a2h rule update --id "+id, "rule %q exists", id)
		}
		def, err := defaultPackRules(p)
		if err != nil {
			return nil, err
		}
		r := def.Rule(id)
		if r == nil {
			return nil, NotFound("default_rule_not_found", "list the default rules that can be restored with a2h rule restore --list", "the default pack has no rule %q", id)
		}
		p.Rules = append(p.Rules, cloneRule(*r))
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	return ruleResult(res, p, id), nil
}
