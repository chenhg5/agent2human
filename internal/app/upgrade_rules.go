package app

import (
	"context"
	"strings"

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
	if err := upgradeToPacks(ctx, st); err != nil {
		return err
	}
	if err := openPlatforms(ctx, st); err != nil {
		return err
	}
	if err := addBuiltinFormats(ctx, st); err != nil {
		return err
	}
	return retireScenarios(ctx, st)
}

// scenariosMeta marks a database whose scenarios were retired (v0.11).
const scenariosMeta = "scenarios_removed"

// Statements of as_user_high_risk as shipped before v0.11, which named
// scenarios; an unchanged one gets the default pack's new wording.
var oldRiskStatements = []string{
	"代你发的坏消息、推回、道歉、请对方拍板，以及有承诺、钱、人事或敏感内容的消息，先给你过目",
	"You see bad news, push-back, apologies and requests for a decision sent as you first, and anything sent as you that makes a commitment or touches money, personnel or something sensitive",
}

// retireScenarios runs once per database: scenarios were removed in v0.11.
// Built-in scenarios and scenario rules as shipped are deleted; the
// user's own (or changed) ones stay but no longer apply, and briefs and
// policy validate say so. ghostwrite_risk checks drop their scenarios.
func retireScenarios(ctx context.Context, st port.Store) error {
	if _, done, err := st.Meta(ctx, scenariosMeta); err != nil || done {
		return err
	}
	cur, err := st.LoadPolicy(ctx)
	if err != nil {
		return err
	}
	if len(cur.Rules) > 0 || len(cur.Scenarios) > 0 {
		next := policy.Clone(cur)
		policy.RetireScenarios(next)
		if r := next.Rule("as_user_high_risk"); r != nil && domain.Contains(oldRiskStatements, r.Statement) {
			if pack, err := policy.Parse(policy.DefaultPackFor(policyLang(cur))); err == nil {
				if d := pack.Policy.Rule("as_user_high_risk"); d != nil {
					r.Statement = d.Statement
				}
			}
		}
		next.Normalize()
		if changes := policy.Diff(cur, next); len(changes) > 0 {
			_, hash := policy.Snapshot(next)
			if _, err := st.SavePolicy(ctx, next, port.PolicyRecord{Hash: hash, Source: "migration", Changes: changes}); err != nil {
				return err
			}
		}
	}
	return st.SetMeta(ctx, scenariosMeta, "1")
}

// formatsMeta marks a database as given the built-in message formats.
const formatsMeta = "formats_added"

// addBuiltinFormats runs once per database: a policy made before message
// formats existed gets the default pack's formats it lacks, in the
// policy's language. Nothing uses them until a layer sets
// format.template, so messages stay as they were.
func addBuiltinFormats(ctx context.Context, st port.Store) error {
	if _, done, err := st.Meta(ctx, formatsMeta); err != nil || done {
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
		for _, f := range pack.Policy.Formats {
			if next.Format(f.ID) == nil {
				next.Formats = append(next.Formats, f)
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
	return st.SetMeta(ctx, formatsMeta, "1")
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
// rules the user removed stay removed. Pack public_post, its rules and the
// audience layers are added where missing. One policy version, source
// "migration".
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

const platformsMeta = "platforms_v08"

// presetPlatforms are the public platforms v0.7's default packs added, with
// the limits they shipped (names in both languages).
var presetPlatforms = map[string]struct {
	names                   []string
	maxChars, titleMaxChars int
	hashtags                bool
}{
	"twitter":         {[]string{"推特", "Twitter/X"}, 280, 0, true},
	"wechat_moments":  {[]string{"朋友圈", "WeChat Moments"}, 0, 0, false},
	"xiaohongshu":     {[]string{"小红书", "Xiaohongshu"}, 1000, 20, true},
	"wechat_official": {[]string{"公众号", "WeChat official account"}, 0, 64, false},
}

// openPlatforms runs once per database (v0.8): platforms are no longer
// configured. A preset public platform that nobody changed or uses (no
// public place, rule or pack names it) goes; every other channel's body
// and title limits become must rules on platform:<name>, so every public
// place's verdicts stay the same. Channel settings stay as the platform's
// layer; the other capabilities are a2h's own defaults now. One policy
// version, source "migration".
func openPlatforms(ctx context.Context, st port.Store) error {
	if _, done, err := st.Meta(ctx, platformsMeta); err != nil || done {
		return err
	}
	cur, err := st.LoadPolicy(ctx)
	if err != nil {
		return err
	}
	if len(cur.LegacyChannels) > 0 {
		next := policy.Clone(cur)
		next.LegacyChannels = nil
		used := map[string]bool{}
		for _, g := range cur.Groups {
			used[domain.CanonicalPlatform(g.Platform)] = true
		}
		for _, r := range cur.Rules {
			if t, id, _ := strings.Cut(domain.CanonicalScope(r.Scope), ":"); t == "platform" {
				used[id] = true
			}
		}
		for _, pk := range cur.Packs {
			for _, sc := range pk.Scopes {
				if t, id, _ := strings.Cut(domain.CanonicalScope(sc), ":"); t == "platform" {
					used[id] = true
				}
			}
		}
		for _, c := range cur.LegacyChannels {
			name := domain.CanonicalPlatform(c.ID)
			caps := c.Capabilities
			if pre, ok := presetPlatforms[c.ID]; ok && !used[name] && domain.Contains(pre.names, c.Name) && c.Description == "" &&
				c.Knobs.IsZero() && len(c.DisableRules) == 0 && caps.MaxChars == pre.maxChars && caps.TitleMaxChars == pre.titleMaxChars &&
				caps.Hashtags == pre.hashtags && caps.Public {
				continue // an untouched, unused preset: nothing to keep
			}
			for _, r := range domain.PlatformLimitRules(name, caps.MaxChars, caps.TitleMaxChars, policyLang(cur)) {
				if next.Rule(r.ID) == nil {
					next.Rules = append(next.Rules, r)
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
	return st.SetMeta(ctx, platformsMeta, "1")
}
