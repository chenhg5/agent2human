package cli

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/domain"
)

// ruleEditCommands are the commands that write rules, layer settings and
// tags, and show what applies to one person.
func ruleEditCommands() []*Command {
	write := []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict, ExitDryRun}
	read := []int{ExitOK, ExitUsage, ExitNotFound}
	scopeHelp := "Where it hangs: global (anywhere), audience:dm|group|public, platform:<any name>, role:<id>, tag:<name>, group:<id> or contact:<id>"
	kindHelp := "must, should (better to), avoid (try not to), no_topic (never bring up) or approve (the user checks it first)"
	ruleOut := "{rule: {id, scope, source, text, kind, why, when, exception_of, excepted_by[], auto_check, check?, can_turn_off, affects}, warning, maybe_conflicts[{rule_id, text, reason}], changes[], policy_version}"
	forFlag := Flag{Name: "for", Type: FlagString, Description: "Contact id (same as --scope contact:<id>)"}
	layerFlag := Flag{Name: "scope", Type: FlagString, Description: "Layer: role:<id>, tag:<name>, group:<id> or contact:<id>"}
	exceptionFlags := []Flag{
		{Name: "exception-of", Type: FlagString, Description: "Wider rule this one is an exception to; it is turned off in this rule's layer"},
		{Name: "yes", Type: FlagBool, Default: false, Description: "Confirm turning off a must, no_topic or approve rule (after the user agreed)"},
	}
	return []*Command{
		{
			Name: "rule add", Summary: "Add a rule in one sentence: where it hangs and what kind",
			Examples: []Example{
				{`a2h rule add --scope role:boss --kind should --text "Lead with the conclusion"`, ""},
				{`a2h rule add --scope tag:key_account --kind avoid --text 'Never say "guarantee"' --why "Legal asked"`, "quoted words become a programmatic check"},
				{`a2h rule add --scope contact:c_zhang --kind approve --text "Show me anything about the budget first"`, ""},
				{`a2h rule add --scope platform:mastodon --kind must --text "At most 500 characters" --check max_chars:500`, "any platform name"},
			},
			Flags: []Flag{
				{Name: "scope", Type: FlagString, Description: scopeHelp + " (or --pack)"},
				{Name: "pack", Type: FlagString, Description: "Put the rule in this pack instead (scope pack:<id>); it applies where the pack is attached"},
				{Name: "text", Type: FlagString, Required: true, Description: "The rule, one sentence"},
				{Name: "kind", Type: FlagString, Required: true, Enum: domain.RuleKinds, Description: kindHelp},
				{Name: "why", Type: FlagString, Description: "Why the rule exists (optional)"},
				{Name: "id", Type: FlagString, Description: "Rule id (default: r_NNNN)"},
				{Name: "check", Type: FlagString, Description: "A programmatic check, type:value: max_chars:280, title_max_chars:20, max_lines:5, forbid_terms:a|b"},
				exceptionFlags[0], exceptionFlags[1],
			},
			Mutates: true, ExitCodes: write, Output: ruleOut,
			Run: func(ctx *Context) (any, error) {
				scope := ctx.Optional("scope")
				if pk := ctx.String("pack"); pk != "" {
					if scope != nil {
						return nil, usageError("conflicting_flags", "pass --scope or --pack, not both", "a rule hangs on one scope")
					}
					s := "pack:" + pk
					scope = &s
				}
				if scope == nil {
					return nil, usageError("missing_flag", "pass --scope <scope> or --pack <id>", "rule add needs --scope or --pack")
				}
				chk, err := parseCheckFlag(ctx.String("check"))
				if err != nil {
					return nil, err
				}
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.AddRule(app.RuleInput{ID: ctx.String("id"), Scope: scope, Text: ctx.Optional("text"), Kind: ctx.Optional("kind"), Why: ctx.Optional("why"),
						ExceptionOf: ctx.Optional("exception-of"), Confirm: ctx.Bool("yes"), Check: chk}, ctx.DryRun)
					return dryRunResult(ctx, res, err, func() []app.Change { return res.Changes })
				})
			},
		},
		{
			Name: "rule update", Summary: "Change a rule's text, kind, scope, why or program check",
			Examples: []Example{
				{`a2h rule update --id r_0007 --kind must`, ""},
				{`a2h rule update --id r_0007 --check max_chars:280 --dry-run`, "preview a program check"},
				{`a2h rule update --id r_0007 --check none`, "give the rule to the judge"},
			},
			Flags: []Flag{idFlag("Rule"),
				{Name: "scope", Type: FlagString, Description: scopeHelp},
				{Name: "text", Type: FlagString, Description: "New text"},
				{Name: "kind", Type: FlagString, Enum: domain.RuleKinds, Description: kindHelp},
				{Name: "why", Type: FlagString, Description: "New reason (\"\" clears)"},
				{Name: "check", Type: FlagString, Description: "Set type:value (e.g. max_chars:280, forbid_terms:a|b), or none to remove the check"},
				exceptionFlags[0], exceptionFlags[1],
			},
			Mutates: true, ExitCodes: write, Output: ruleOut,
			Run: func(ctx *Context) (any, error) {
				var chk map[string]any
				if ctx.Set("check") {
					v := strings.TrimSpace(ctx.String("check"))
					if v == "" {
						return nil, usageError("invalid_check", "pass a check such as max_chars:280, or --check none", "check cannot be empty")
					}
					if v != "none" {
						var err error
						chk, err = parseCheckFlag(v)
						if err != nil {
							return nil, err
						}
					}
				}
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.UpdateRule(app.RuleInput{ID: ctx.String("id"), Scope: ctx.Optional("scope"), Text: ctx.Optional("text"), Kind: ctx.Optional("kind"), Why: ctx.Optional("why"),
						ExceptionOf: ctx.Optional("exception-of"), Confirm: ctx.Bool("yes"), Check: chk, CheckSet: ctx.Set("check")}, ctx.DryRun)
					return dryRunResult(ctx, res, err, func() []app.Change { return res.Changes })
				})
			},
		},
		{
			Name: "rule remove", Summary: "Delete a rule (and take it off every turned-off list)",
			Examples: []Example{
				{"a2h rule remove --id r_0007 --dry-run", "see what changes"},
				{"a2h rule remove --id r_0007", ""},
			},
			Flags: []Flag{idFlag("Rule"),
				{Name: "reopen", Type: FlagBool, Default: false, Description: "For an exception: turn the wider rule back on in its layer"}},
			Mutates: true, ExitCodes: write, Output: "{removed, turned_off_for[], exception_of, reopened, hint, changes[], policy_version}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.RemoveRule(ctx.String("id"), ctx.Bool("reopen"), ctx.DryRun)
					return dryRunResult(ctx, res, err, func() []app.Change { return res.Changes })
				})
			},
		},
		{
			Name: "rule restore", Summary: "Put back a default rule that was removed, exactly as the default pack has it",
			Examples: []Example{
				{"a2h rule restore --list", "default rules not in the policy"},
				{"a2h rule restore --id no_insults --dry-run", ""},
			},
			Flags: []Flag{{Name: "id", Type: FlagString, Description: "Default rule id to restore"},
				{Name: "list", Type: FlagBool, Default: false, Description: "List the default rules the policy does not have"}},
			Mutates: true, ExitCodes: write, Output: ruleOut + "; with --list: [{rule view}]",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					if ctx.Bool("list") {
						return s.MissingDefaultRules()
					}
					if ctx.String("id") == "" {
						return nil, usageError("missing_flag", "pass --id <rule> or --list", "rule restore needs --id or --list")
					}
					res, err := s.RestoreRule(ctx.String("id"), ctx.DryRun)
					return dryRunResult(ctx, res, err, func() []app.Change { return res.Changes })
				})
			},
		},
		{
			Name: "rule off", Summary: "Turn a wider rule off for one person or a whole layer (an exception)",
			Examples: []Example{
				{"a2h rule off --id boss_no_emoji --for c_zhang", ""},
				{"a2h rule off --id no_secrets --scope tag:may_receive_passwords --dry-run", "a must, no_topic or approve rule: the dry run shows a warning and who it affects; ask the user, then rerun with --yes"},
			},
			Flags: []Flag{idFlag("Rule"), forFlag, layerFlag,
				{Name: "yes", Type: FlagBool, Default: false, Description: "Confirm turning off a must, no_topic or approve rule (after the user agreed)"}},
			Mutates: true, ExitCodes: write, Output: "--for: the person's rules (see contact rules); --scope: {scope, source, rule_id, off, affects, people[], warning, changes[], policy_version}",
			Run: func(ctx *Context) (any, error) { return turnRule(ctx, true) },
		},
		{
			Name: "rule on", Summary: "Turn a rule back on for one person",
			Examples: []Example{
				{"a2h rule on --id boss_no_emoji --for c_zhang", ""},
				{"a2h rule on --id r_0007 --for c_li --dry-run", ""},
			},
			Flags:   []Flag{idFlag("Rule"), forFlag, layerFlag},
			Mutates: true, ExitCodes: write, Output: "as rule off",
			Run: func(ctx *Context) (any, error) { return turnRule(ctx, false) },
		},
		{
			Name: "contact rules", Summary: "Every rule and setting that applies to a person, and where each comes from",
			Examples: []Example{
				{"a2h contact rules --id c_zhang", ""},
				{"a2h contact rules --id c_li --format text", ""},
			},
			Flags:     []Flag{idFlag("Contact")},
			ExitCodes: read, Output: "{person, sources[{source, affects}], rules[{rule, status: active|off|overridden, by?, only_in?}], knobs[{path, value, source, overridden[]}]}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.PersonRulesOf(ctx.String("id")) })
			},
		},
		{
			Name: "rule scope", Summary: "Who a scope covers (how many people a rule there affects)",
			Examples: []Example{
				{"a2h rule scope --scope tag:key_account", ""},
				{"a2h rule scope --scope role:boss", ""},
			},
			Flags:     []Flag{{Name: "scope", Type: FlagString, Required: true, Description: scopeHelp}},
			ExitCodes: read, Output: "{scope, source, count, members[{id, name, has_avatar}]}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.MembersOf(ctx.String("scope")) })
			},
		},
		{
			Name: "knob set", Summary: "Set or clear settings (formality, length, emoji, ...) on one layer",
			Examples: []Example{
				{"a2h knob set --scope role:boss --set formality=4 --set length.max_lines=3", ""},
				{"a2h knob set --scope tag:key_account --unset emoji", "back to the wider layers' value"},
			},
			Flags: []Flag{
				{Name: "scope", Type: FlagString, Required: true, Description: "global, role:<id>, tag:<name>, group:<id>, contact:<id>, locale:<tag> or platform:<name>"},
				{Name: "set", Type: FlagString, Repeatable: true, Description: "path=value, e.g. formality=4 or length.max_lines=3 (see docs/policy.md)"},
				{Name: "unset", Type: FlagString, Repeatable: true, Description: "Setting path to clear"},
				{Name: "yes", Type: FlagBool, Default: false, Description: "Confirm turning on ghostwriting (identity.mode) after the user agreed"},
			},
			Mutates: true, ExitCodes: write, Output: "{scope, source, knobs, changes[], policy_version}",
			Run: func(ctx *Context) (any, error) {
				patch, err := knobPatch(ctx.Strings("set"), ctx.Strings("unset"))
				if err != nil {
					return nil, err
				}
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.PatchKnobs(ctx.String("scope"), patch, ctx.DryRun, ctx.Bool("yes"))
					return dryRunResult(ctx, res, err, func() []app.Change { return res.Changes })
				})
			},
		},
		{
			Name: "tag list", Summary: "List tags with how many people and rules each has",
			Examples:  []Example{{"a2h tag list", ""}, {"a2h tag list --format text", ""}},
			ExitCodes: read, Output: "[{name, description, members, rules, knobs}]",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.ListTags() })
			},
		},
		{
			Name: "tag add", Summary: "Create a tag that rules and settings can hang on",
			Examples: []Example{
				{"a2h tag add --name key_account", ""},
				{`a2h tag add --name key_account --description "Our five largest customers"`, ""},
			},
			Flags: []Flag{
				{Name: "name", Type: FlagString, Required: true, Description: "Tag name: up to 40 characters, no ':' or ','"},
				{Name: "description", Type: FlagString, Description: "What the tag means"},
			},
			Mutates: true, ExitCodes: write, Output: "{tag, changes[], policy_version}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.AddTag(ctx.String("name"), ctx.String("description"), ctx.DryRun)
					return dryRunResult(ctx, res, err, func() []app.Change { return res.Changes })
				})
			},
		},
		{
			Name: "tag update", Summary: "Rename a tag everywhere, or change its description",
			Examples: []Example{
				{"a2h tag update --name vip --to key_account", "contacts and rule scopes follow"},
				{`a2h tag update --name key_account --description "Top customers"`, ""},
			},
			Flags: []Flag{
				{Name: "name", Type: FlagString, Required: true, Description: "Tag to change"},
				{Name: "to", Type: FlagString, Description: "New name"},
				{Name: "description", Type: FlagString, Description: "New description"},
			},
			Mutates: true, ExitCodes: write, Output: "{tag, changes[], policy_version}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.UpdateTag(ctx.String("name"), ctx.Optional("to"), ctx.Optional("description"), ctx.DryRun)
					return dryRunResult(ctx, res, err, func() []app.Change { return res.Changes })
				})
			},
		},
		{
			Name: "tag remove", Summary: "Take a tag off everyone and delete its rules and settings",
			Examples: []Example{
				{"a2h tag remove --name old_project --dry-run", "who loses it and which rules go"},
				{"a2h tag remove --name old_project", ""},
			},
			Flags:   []Flag{{Name: "name", Type: FlagString, Required: true, Description: "Tag to remove"}},
			Mutates: true, ExitCodes: write, Output: "{removed, untagged[], rules_removed[], changes[], policy_version}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.RemoveTag(ctx.String("name"), ctx.DryRun)
					return dryRunResult(ctx, res, err, func() []app.Change { return res.Changes })
				})
			},
		},
	}
}

// dryRunResult returns res, or the dry-run envelope with res as details.
func dryRunResult[T any](ctx *Context, res *T, err error, changes func() []app.Change) (any, error) {
	if err != nil {
		return nil, err
	}
	if ctx.DryRun {
		return &DryRun{DryRun: true, Command: ctx.Command.Name, Changes: changes(), Details: res}, nil
	}
	return res, nil
}

func turnRule(ctx *Context, off bool) (any, error) {
	person, scope := ctx.String("for"), ctx.String("scope")
	if id, ok := strings.CutPrefix(scope, "contact:"); ok && person == "" {
		person, scope = id, ""
	}
	if (person == "") == (scope == "") {
		return nil, usageError("missing_flag", "pass --for <contact> or --scope role:<id>|tag:<name>|group:<id>|contact:<id>", "rule off/on needs exactly one of --for and --scope")
	}
	return withService(ctx, func(s svc) (any, error) {
		if scope != "" {
			res, err := s.TurnRuleIn(scope, ctx.String("id"), off, ctx.Bool("yes"), ctx.DryRun)
			return dryRunResult(ctx, res, err, func() []app.Change { return res.Changes })
		}
		res, err := s.TurnRule(person, ctx.String("id"), off, ctx.Bool("yes"), ctx.DryRun)
		return dryRunResult(ctx, res, err, func() []app.Change { return res.Changes })
	})
}

// knobPatch turns --set path=value and --unset path into a JSON merge
// patch. Values that read as JSON (numbers, true, false) keep their type;
// anything else is a string.
func knobPatch(sets, unsets []string) ([]byte, error) {
	if len(sets)+len(unsets) == 0 {
		return nil, usageError("missing_flag", "pass --set path=value or --unset path", "nothing to change")
	}
	root := map[string]any{}
	put := func(path string, v any) error {
		parts := strings.Split(path, ".")
		m := root
		for i, p := range parts {
			if p == "" {
				return usageError("invalid_flag_value", "write a path such as formality or length.max_lines", "bad setting path %q", path)
			}
			if i == len(parts)-1 {
				m[p] = v
				break
			}
			next, ok := m[p].(map[string]any)
			if !ok {
				next = map[string]any{}
				m[p] = next
			}
			m = next
		}
		return nil
	}
	for _, s := range sets {
		path, raw, ok := strings.Cut(s, "=")
		if !ok {
			return nil, usageError("invalid_flag_value", "write --set path=value, e.g. --set formality=4", "--set %q: expected path=value", s)
		}
		var v any
		if json.Unmarshal([]byte(raw), &v) != nil {
			v = raw
		}
		if _, isObj := v.(map[string]any); isObj {
			v = raw
		}
		if err := put(strings.TrimSpace(path), v); err != nil {
			return nil, err
		}
	}
	for _, path := range unsets {
		if err := put(strings.TrimSpace(path), nil); err != nil {
			return nil, err
		}
	}
	return json.Marshal(root)
}

// parseCheckFlag reads --check type[:value]: a number for a value param
// (max_chars:280), a |-separated list for terms, domains or patterns
// (forbid_terms:a|b). nil when not given.
func parseCheckFlag(v string) (map[string]any, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	typ, arg, _ := strings.Cut(v, ":")
	params, ok := domain.CheckTypes[typ]
	if !ok {
		return nil, usageError("invalid_check", "use one of "+strings.Join(domain.CheckTypeNames(), ", ")+", e.g. --check max_chars:280", "unknown check type %q", typ)
	}
	spec := map[string]any{"type": typ}
	if arg == "" {
		return spec, nil
	}
	if kind, ok := params["value"]; ok {
		if kind == "int" {
			n, err := strconv.Atoi(arg)
			if err != nil {
				return nil, usageError("invalid_check", "give a whole number, e.g. --check "+typ+":280", "%s needs a number, got %q", typ, arg)
			}
			spec["value"] = n
		} else {
			spec["value"] = arg
		}
		return spec, nil
	}
	for _, list := range []string{"terms", "domains", "patterns"} {
		if _, ok := params[list]; ok {
			var items []any
			for _, t := range strings.Split(arg, "|") {
				if t = strings.TrimSpace(t); t != "" {
					items = append(items, t)
				}
			}
			spec[list] = items
			return spec, nil
		}
	}
	return nil, usageError("invalid_check", "add it in a policy pack with its params (docs/policy.md)", "check %s takes no value on the command line", typ)
}
