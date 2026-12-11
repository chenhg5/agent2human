package app

import (
	"context"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/policy"
	"github.com/chenhg5/agent2human/internal/port"
)

// defaultRuleSets are rules a2h used to apply by itself, now ordinary rules
// in the default packs, each set under the meta key that marks a database
// as given them.
var defaultRuleSets = []struct {
	meta string
	ids  []string
}{
	{"default_rules_added", []string{"no_insults", "no_denying_agent", "no_disclosure_above_clearance"}},
	{"ghostwrite_rules_added", []string{"as_user_high_risk", "as_user_sounds_like_you", "as_user_no_agent_style"}},
}

// addDefaultRules runs once per database: a policy that already has rules
// (it was created before these rules were in the default packs) gets each
// of them that it lacks, from the default pack in the policy's language,
// as a new policy version with source "migration". Ids already taken are
// left alone. A database without rules (before init applies its pack) is
// only marked.
func addDefaultRules(ctx context.Context, st port.Store) error {
	for _, set := range defaultRuleSets {
		if err := addRuleSet(ctx, st, set.meta, set.ids); err != nil {
			return err
		}
	}
	return upgradeToPacks(ctx, st)
}

func addRuleSet(ctx context.Context, st port.Store, meta string, ids []string) error {
	if _, done, err := st.Meta(ctx, meta); err != nil || done {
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
		for _, id := range ids {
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
	return st.SetMeta(ctx, meta, "1")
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

// workRuleIDs are the default rules that moved from global into pack work
// in v0.7.
var workRuleIDs = []string{"conclusion_first", "one_core_ask", "clear_ask_and_deadline", "no_commitment", "self_contained", "concise", "no_blame", "respect_quiet_hours"}

// packsMeta marks a database whose policy has been moved to audiences and
// packs (v0.7).
const packsMeta = "packs_v07"

// upgradeToPacks runs once per database. Work habits that still sit at
// global move into pack work (attached to audience:dm and audience:group,
// right after global, so every existing contact's and chat's brief is
// unchanged): the default work rules with their text, kind, why and
// disable_rules entries, and the global knobs length, structure, ask_style
// and timing.quiet_hours. Rules the user added at global stay; default
// rules the user removed stay removed. Pack public_post, its rules, the
// audience layers and the public platforms are added where missing. One
// policy version, source "migration".
func upgradeToPacks(ctx context.Context, st port.Store) error {
	if _, done, err := st.Meta(ctx, packsMeta); err != nil || done {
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
		def := pack.Policy
		next := policy.Clone(cur)
		if next.Pack("work") == nil {
			work := *def.Pack("work")
			work.Knobs = moveWorkKnobs(next)
			next.Packs = append(next.Packs, work)
			for _, id := range workRuleIDs {
				if r := next.Rule(id); r != nil && r.Scope == "global" {
					r.Scope = "pack:work"
				}
			}
		}
		if next.Pack("public_post") == nil {
			next.Packs = append(next.Packs, *def.Pack("public_post"))
			for i := range def.Rules {
				if r := def.Rules[i]; r.Scope == "pack:public_post" && next.Rule(r.ID) == nil {
					next.Rules = append(next.Rules, cloneRule(r))
				}
			}
		}
		for k, l := range def.Audiences {
			if next.Audiences == nil {
				next.Audiences = map[string]*domain.AudienceLayer{}
			}
			if next.Audiences[k] == nil {
				cp := *l
				next.Audiences[k] = &cp
			}
		}
		for _, c := range def.Channels {
			if c.Capabilities != nil && c.Capabilities.Public && next.Channel(c.ID) == nil {
				next.Channels = append(next.Channels, c)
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
	return st.SetMeta(ctx, packsMeta, "1")
}

// moveWorkKnobs takes the work habits out of the global knobs and returns
// them as pack work's knobs (nil when global had none).
func moveWorkKnobs(p *domain.Policy) *domain.Knobs {
	g := p.Knobs
	if g == nil {
		return nil
	}
	k := &domain.Knobs{Length: g.Length, Structure: g.Structure, AskStyle: g.AskStyle}
	g.Length, g.Structure, g.AskStyle = nil, nil, nil
	if g.Timing != nil && g.Timing.QuietHours != nil {
		k.Timing = &domain.Timing{QuietHours: g.Timing.QuietHours}
		g.Timing.QuietHours = nil
		if g.Timing.Timezone == nil && g.Timing.CooldownMinutes == nil {
			g.Timing = nil
		}
	}
	if g.IsZero() {
		p.Knobs = nil
	}
	if k.IsZero() {
		return nil
	}
	return k
}
