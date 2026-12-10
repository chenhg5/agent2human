package cli

import (
	"github.com/chenhg5/agent2human/internal/app"
)

func sensitivityCommands() []*Command {
	id := Flag{Name: "id", Type: FlagString, Required: true, Description: "Category id, e.g. compensation"}
	write := []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict, ExitDryRun}
	level := Flag{Name: "level", Type: FlagString, Description: "Clearance needed to be told: internal, confidential or restricted"}
	setRun := func(create bool) func(ctx *Context) (any, error) {
		return func(ctx *Context) (any, error) {
			in := app.SensitivityInput{ID: ctx.String("id"), Name: ctx.Optional("name"), Level: ctx.Optional("level"), Desc: ctx.Optional("description"),
				AddTerms: ctx.Strings("term"), RemoveTerms: ctx.Strings("remove-term")}
			if !create && in.Name == nil && in.Level == nil && in.Desc == nil && len(in.AddTerms)+len(in.RemoveTerms) == 0 {
				return nil, usageError("nothing_to_update", "pass --name, --level, --description, --term or --remove-term", "no change requested")
			}
			return withService(ctx, func(s svc) (any, error) {
				res, err := s.SetSensitivity(in, create, ctx.DryRun)
				if err != nil {
					return nil, err
				}
				return dryRunOr(ctx, res.MutationResult, res, map[string]any{"category": res.Category})
			})
		}
	}
	return []*Command{
		{
			Name: "sensitivity list", Summary: "List sensitivity categories: what information needs which clearance",
			Examples:  []Example{{"a2h sensitivity list", ""}, {"a2h sensitivity list --format text", ""}},
			ExitCodes: []int{ExitOK}, Output: "[{id, name, level, terms[], description}]",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.ListSensitivity() })
			},
		},
		{
			Name: "sensitivity add", Summary: "Add a sensitivity category, or the default ones with --defaults",
			Examples: []Example{
				{"a2h sensitivity add --defaults --dry-run", "the default pack's categories in the policy's language; existing ids are skipped"},
				{"a2h sensitivity add --id bonus_pool --name 奖金池 --level confidential --term 奖金池 --term 奖金包 --dry-run", ""},
				{"a2h sensitivity add --id m_and_a --name \"M&A\" --level restricted --term acquisition --term merger", ""},
			},
			Flags: []Flag{
				{Name: "id", Type: FlagString, Description: "Category id, e.g. compensation (required unless --defaults)"},
				{Name: "name", Type: FlagString, Description: "Display name (required unless --defaults)"},
				{Name: "level", Type: FlagString, Description: level.Description + " (required unless --defaults)"},
				{Name: "term", Type: FlagString, Repeatable: true, Description: "A word or phrase that shows a text touches this category (required unless --defaults)"},
				{Name: "description", Type: FlagString, Description: "What the category covers"},
				{Name: "defaults", Type: FlagBool, Default: false, Description: "Add the default pack's categories instead (after upgrading from v0.2)"},
				{Name: "lang", Type: FlagString, Description: "With --defaults: zh or en (default: the policy's language)"},
			},
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version, category}; with --defaults {changed, changes[], policy_version, lang, added[], skipped[]}",
			Run: func(ctx *Context) (any, error) {
				if ctx.Bool("defaults") {
					if ctx.String("id") != "" || ctx.String("name") != "" || ctx.String("level") != "" || len(ctx.Strings("term")) > 0 {
						return nil, usageError("conflicting_flags", "use --defaults alone (with --lang), or --id/--name/--level/--term for one category", "--defaults cannot be combined with --id, --name, --level or --term")
					}
					return withService(ctx, func(s svc) (any, error) {
						res, err := s.AddDefaultSensitivity(ctx.String("lang"), ctx.DryRun)
						if err != nil {
							return nil, err
						}
						return dryRunOr(ctx, res.MutationResult, res, map[string]any{"lang": res.Lang, "added": res.Added, "skipped": res.Skipped})
					})
				}
				for _, f := range []string{"id", "name", "level"} {
					if ctx.String(f) == "" {
						return nil, usageError("missing_flag", "pass --id, --name, --level and --term, or --defaults", "--%s is required", f)
					}
				}
				if len(ctx.Strings("term")) == 0 {
					return nil, usageError("missing_flag", "pass at least one --term", "--term is required")
				}
				return setRun(true)(ctx)
			},
		},
		{
			Name: "sensitivity update", Summary: "Change a sensitivity category's name, level, terms or description",
			Examples: []Example{
				{"a2h sensitivity update --id compensation --term 股票 --dry-run", "add a term"},
				{"a2h sensitivity update --id compensation --level restricted --remove-term 调薪", ""},
			},
			Flags: []Flag{id, {Name: "name", Type: FlagString, Description: "New display name"}, level,
				{Name: "term", Type: FlagString, Repeatable: true, Description: "Term to add"},
				{Name: "remove-term", Type: FlagString, Repeatable: true, Description: "Term to remove"},
				{Name: "description", Type: FlagString, Description: "New description"},
			},
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version, category}",
			Run: setRun(false),
		},
		{
			Name: "sensitivity remove", Summary: "Remove a sensitivity category",
			Examples: []Example{{"a2h sensitivity remove --id bonus_pool --dry-run", ""}, {"a2h sensitivity remove --id bonus_pool", ""}},
			Flags:    []Flag{id},
			Mutates:  true, ExitCodes: write, Output: "{changed, changes[], policy_version}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.RemoveSensitivity(ctx.String("id"), ctx.DryRun)
					if err != nil {
						return nil, err
					}
					return dryRunOr(ctx, res, res, nil)
				})
			},
		},
		{
			Name: "disclosure check", Summary: "Before answering: may this topic be discussed with these recipients?",
			Examples: []Example{
				{"a2h disclosure check --to c_intern --topic \"今年年终奖怎么发\"", "not allowed: decline as the suggestion says"},
				{"a2h disclosure check --to g_pay_chat --topic \"contract amount\"", "a chat: the lowest clearance among all its members"},
			},
			Flags: []Flag{
				{Name: "to", Type: FlagString, Required: true, Description: "Contact or chat id(s), comma-separated"},
				{Name: "topic", Type: FlagString, Required: true, Description: "The question or keywords"},
			},
			ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound},
			Output:    "{to[], allowed, clearance, limited_by{id, name, via, from}, matched[{category, name, level, term, above}], reason, suggestion, warnings[]}; exit 0 either way",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.DisclosureCheck(splitIDs(ctx.String("to")), ctx.String("topic")) })
			},
		},
	}
}
