package app

import (
	"context"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/policy"
	"github.com/chenhg5/agent2human/internal/port"
)

// defaultRulesMeta marks a database whose policy has been given the rules
// that were once built into a2h.
const defaultRulesMeta = "default_rules_added"

// formerlyBuiltIn are the rules a2h used to add to every brief by itself.
// They are now ordinary rules in the default packs.
var formerlyBuiltIn = []string{"no_insults", "no_denying_agent", "no_disclosure_above_clearance"}

// addDefaultRules runs once per database: a policy that already has rules
// (it was created before these rules were in the default packs) gets each
// of them that it lacks, from the default pack in the policy's language,
// as a new policy version with source "migration". Ids already taken are
// left alone. A database without rules (before init applies its pack) is
// only marked.
func addDefaultRules(ctx context.Context, st port.Store) error {
	if _, done, err := st.Meta(ctx, defaultRulesMeta); err != nil || done {
		return err
	}
	cur, err := st.LoadPolicy(ctx)
	if err != nil {
		return err
	}
	if len(cur.Rules) > 0 {
		pack, err := policy.Parse(policy.DefaultPackFor(policyLang(cur)))
		if err != nil {
			return err
		}
		next := policy.Clone(cur)
		for _, id := range formerlyBuiltIn {
			if next.Rule(id) == nil {
				if r := pack.Policy.Rule(id); r != nil {
					next.Rules = append(next.Rules, cloneRule(*r))
				}
			}
		}
		next.Normalize()
		merged := policy.Merge(cur, next, true)
		if changes := policy.Diff(cur, merged); len(changes) > 0 {
			_, hash := policy.Snapshot(merged)
			if _, err := st.SavePolicy(ctx, merged, port.PolicyRecord{Hash: hash, Source: "migration", Changes: changes}); err != nil {
				return err
			}
		}
	}
	return st.SetMeta(ctx, defaultRulesMeta, "1")
}

func cloneRule(r domain.Rule) domain.Rule {
	if r.Check != nil {
		c := make(map[string]any, len(r.Check))
		for k, v := range r.Check {
			c[k] = v
		}
		r.Check = c
	}
	r.Enforcement = append([]string(nil), r.Enforcement...)
	return r
}
