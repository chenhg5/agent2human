package cli

import "github.com/chenhg5/agent2human/internal/domain"

var idFlag = func(what string) Flag {
	return Flag{Name: "id", Type: FlagString, Required: true, Description: what + " id"}
}

func catalogCommands() []*Command {
	read := []int{ExitOK, ExitUsage, ExitNotFound}
	return []*Command{
		{
			Name: "role list", Summary: "List roles with their inheritance chain and rules",
			Examples:  []Example{{"a2h role list", ""}, {"a2h role list --format text", "human-readable"}},
			ExitCodes: read, Output: "[{id, name, extends, description, knobs, disable_rules, chain[], rules[]}]",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.ListRoles() })
			},
		},
		{
			Name: "role get", Summary: "Show one role",
			Examples:  []Example{{"a2h role get --id boss", ""}, {"a2h role get --id customer", ""}},
			Flags:     []Flag{idFlag("Role")},
			ExitCodes: read, Output: "{id, name, extends, description, knobs, disable_rules, chain[], rules[]}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.GetRole(ctx.String("id")) })
			},
		},
		{
			Name: "scenario list", Summary: "List scenarios (communication intents) with their templates",
			Examples:  []Example{{"a2h scenario list --query 'decline request'", "find a scenario for declining a request"}, {"a2h scenario list", "list every scenario"}},
			Flags:     []Flag{{Name: "query", Type: FlagString, Description: "Match every space-separated term in the id, name, or description (case-insensitive)"}},
			ExitCodes: read, Output: "[{id, name, description, template[], knobs, disable_rules, rules[]}]",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.ListScenarios(ctx.String("query")) })
			},
		},
		{
			Name: "scenario get", Summary: "Show one scenario",
			Examples:  []Example{{"a2h scenario get --id bad_news", ""}, {"a2h scenario get --id follow_up", ""}},
			Flags:     []Flag{idFlag("Scenario")},
			ExitCodes: read, Output: "{id, name, description, template[], knobs, disable_rules, rules[]}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.GetScenario(ctx.String("id")) })
			},
		},
		{
			Name: "rule list", Summary: "List rules, optionally by scope, strength or enforcement",
			Examples: []Example{
				{"a2h rule list --scope global", "the general principles"},
				{"a2h rule list --scope role:boss", ""},
				{"a2h rule list --kind no_topic --scope tag:key_account", "what never to bring up with them"},
			},
			Flags: []Flag{
				{Name: "scope", Type: FlagString, Description: "global, role:<id>, tag:<name>, group:<id> or contact:<id> (also locale:, familiarity:, attr:, scenario:, channel:)"},
				{Name: "kind", Type: FlagString, Enum: domain.RuleKinds, Description: "Only rules of this kind: must, should, avoid, no_topic or approve"},
				{Name: "strength", Type: FlagString, Enum: domain.Strengths, Description: "Only rules of this stored strength (must, should, avoid; no_topic and approve rules are must)"},
				{Name: "enforcement", Type: FlagString, Enum: domain.EnforcementKinds, Description: "Only rules enforced this way"},
			},
			ExitCodes: read, Output: "[{rule fields (see docs/policy.md), kind, exception_of, excepted_by[{rule_id, scope}]}]",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					return s.ListRules(ruleFilter(ctx))
				})
			},
		},
		{
			Name: "rule get", Summary: "Show one rule, with its version",
			Examples:  []Example{{"a2h rule get --id no_commitment", ""}, {"a2h rule get --id boss_no_emoji", ""}},
			Flags:     []Flag{idFlag("Rule")},
			ExitCodes: read, Output: "rule (see docs/policy.md) plus version, kind, exception_of, excepted_by[]",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.GetRule(ctx.String("id")) })
			},
		},
	}
}
