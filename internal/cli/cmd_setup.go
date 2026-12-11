package cli

import (
	"time"

	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/domain"
)

func setupCommands() []*Command {
	write := []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict, ExitDryRun}
	return []*Command{
		{
			Name: "setup sources", Summary: "Where to find the user's contacts: recipes per platform, and the CLIs on PATH",
			Examples:  []Example{{"a2h setup sources", "match mcp_pattern against your own tool names"}, {"a2h setup sources --format text", ""}},
			ExitCodes: []int{ExitOK},
			Output:    "[{platform, name, mcp_pattern, clis[], found_clis[], list_chats, get_user, fields[], notes}]; a2h never reads other apps' credentials",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.SetupSources(), nil })
			},
		},
		{
			Name: "setup schema", Summary: "The format of candidates.json",
			Examples:  []Example{{"a2h setup schema", ""}, {"a2h setup schema --format text", ""}},
			ExitCodes: []int{ExitOK},
			Output:    "{version, rules[], sources, window_days, me, people, groups, exclude, ref, example}",
			Run:       func(ctx *Context) (any, error) { return app.SetupSchema(), nil },
		},
		{
			Name: "setup import", Summary: "Load candidates.json: merge people across platforms, match contacts, guess, list what to ask",
			Examples: []Example{
				{"a2h setup import --file candidates.json --dry-run", "stats and question plan, nothing stored"},
				{"a2h setup import --file candidates.json", "starts (or restarts) the setup session; earlier answers carry over"},
			},
			Flags: []Flag{{Name: "file", Type: FlagString, Required: true, Description: "candidates.json (a2h setup schema); - reads stdin"},
				{Name: "fetch-avatars", Type: FlagBool, Default: false, Description: "Download avatar_url images (https, 5 s, 256 KB); otherwise a2h stays offline"}},
			Mutates: true, ExitCodes: write,
			Output: "{session, stats{people, merged, matched, excluded, groups, kept}, plan{questions[{id, name, text, options[], evidence[], ask[], suggest[]}], open[], guessed, deferred, remaining}, avatars, warnings[]}",
			Run: func(ctx *Context) (any, error) {
				data, err := readInput(ctx.String("file"))
				if err != nil {
					return nil, err
				}
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.SetupImport(data, ctx.DryRun, ctx.Bool("fetch-avatars"))
					if err != nil {
						return nil, err
					}
					if ctx.DryRun {
						return &DryRun{DryRun: true, Command: ctx.Command.Name, Changes: []app.Change{}, Details: res}, nil
					}
					return res, nil
				})
			},
		},
		{
			Name: "setup answer", Summary: "Record the user's answers about candidates (any number of times)",
			Examples: []Example{
				{"a2h setup answer --file answers.json", `{"answers": [{"id": "cand_0001", "role": "manager", "confirm": true}], "add": [{"name": "...", "role": "..."}]}`},
				{"a2h setup answer --id cand_0003 --role peer --familiarity acquaintance", "one candidate"},
				{"a2h setup answer --id cand_0007 --skip", ""},
			},
			Flags: []Flag{
				{Name: "file", Type: FlagString, Description: "answers.json; - reads stdin"},
				{Name: "id", Type: FlagString, Description: "One candidate id, e.g. cand_0003"},
				{Name: "role", Type: FlagString, Description: "Role id (a2h role list)"},
				{Name: "familiarity", Type: FlagString, Description: "stranger, acquaintance, familiar or close"},
				{Name: "clearance", Type: FlagString, Description: "public, internal, confidential or restricted"},
				{Name: "name", Type: FlagString, Description: "The name to use instead of the one found"},
				{Name: "alias", Type: FlagString, Repeatable: true, Description: "Another name people use"},
				{Name: "responsibility", Type: FlagString, Repeatable: true, Description: "What they handle"},
				{Name: "group-kind", Type: FlagString, Description: "For a group: chat, team or project"},
				{Name: "key-member", Type: FlagString, Repeatable: true, Description: "For a group: a candidate id of a key member"},
				{Name: "merge-into", Type: FlagString, Description: "The same person as this candidate"},
				{Name: "skip", Type: FlagBool, Default: false, Description: "Do not import this candidate"},
				{Name: "confirm", Type: FlagBool, Default: false, Description: "Accept a2h's guesses for the fields not given"},
			},
			ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound},
			Output:    "{updated[], added[], progress{total, pending, guessed, confirmed, skipped, merged}, plan}",
			Run: func(ctx *Context) (any, error) {
				var in *app.SetupAnswers
				switch {
				case ctx.String("file") != "" && ctx.String("id") != "":
					return nil, usageError("conflicting_flags", "pass --file or --id, not both", "--file and --id both given")
				case ctx.String("file") != "":
					data, err := readInput(ctx.String("file"))
					if err != nil {
						return nil, err
					}
					if in, err = app.ParseSetupAnswers(data); err != nil {
						return nil, err
					}
				case ctx.String("id") != "":
					a := domain.SetupAnswer{Skip: ctx.Bool("skip"), Name: ctx.String("name"), Role: ctx.String("role"), Familiarity: ctx.String("familiarity"),
						Clearance: ctx.String("clearance"), Aliases: ctx.Strings("alias"), Responsibilities: ctx.Strings("responsibility"),
						GroupKind: ctx.String("group-kind"), KeyMembers: ctx.Strings("key-member"), MergeInto: ctx.String("merge-into"), Confirm: ctx.Bool("confirm")}
					in = &app.SetupAnswers{Answers: []app.SetupAnswerEntry{{ID: ctx.String("id"), SetupAnswer: a}}}
				default:
					return nil, usageError("missing_flag", "pass --file answers.json, or --id cand_x with --role, --familiarity, ... or --skip", "setup answer needs --file or --id")
				}
				return withService(ctx, func(s svc) (any, error) { return s.SetupAnswer(in) })
			},
		},
		{
			Name: "setup status", Summary: "Where setup stands: progress, what is left to ask, whether the user confirmed",
			Examples: []Example{
				{"a2h setup status", "resume an interrupted setup from here"},
				{"a2h setup status --wait 600", "wait up to 10 minutes for the user to confirm in the browser"},
			},
			Flags:     []Flag{{Name: "wait", Type: FlagInt, Default: 0, Description: "Seconds to wait for the user's confirmation (at most 600)"}},
			ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound},
			Output:    "{session{id, status, sources[], exclude[], applied_version}, progress, done, plan, timed_out, next}",
			Run: func(ctx *Context) (any, error) {
				wait := ctx.Int("wait")
				if wait < 0 || wait > 600 {
					return nil, usageError("invalid_flag_value", "pass --wait 0 to 600 (seconds)", "--wait must be 0 to 600")
				}
				return withService(ctx, func(s svc) (any, error) { return s.SetupStatusWait(time.Duration(wait) * time.Second) })
			},
		},
		{
			Name: "setup apply", Summary: "Write guessed and confirmed candidates into the policy (source setup); guesses stay marked",
			Examples: []Example{
				{"a2h setup apply --dry-run", "what would be created and updated"},
				{"a2h setup apply", "then a2h setup review"},
			},
			Mutates: true, ExitCodes: write,
			Output: "{changed, changes[], policy_version, created[], updated[], skipped, pending, added_sensitivity[]}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.SetupApply(ctx.DryRun)
					if err != nil {
						return nil, err
					}
					return dryRunOr(ctx, res.MutationResult, res, map[string]any{"created": res.Created, "updated": res.Updated, "added_sensitivity": res.AddedDefaults, "pending": res.Pending, "warnings": res.Warnings})
				})
			},
		},
		{
			Name: "setup confirm", Summary: "Record that the user confirmed setup (when they did so in the conversation, not on the review page)",
			Examples: []Example{
				{`a2h setup confirm --via chat --said "Looks right, go ahead"`, "the user agreed in the conversation"},
				{"a2h setup confirm --dry-run", ""},
			},
			Mutates: true, Decides: true, ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound, ExitDryRun},
			Output: "{session{id, status, confirmed_at, confirmed_via, confirmed_said, ...}, candidates[], progress}",
			Run: func(ctx *Context) (any, error) {
				if ctx.DryRun {
					return &DryRun{DryRun: true, Command: ctx.Command.Name, Changes: []app.Change{{Op: "update", Kind: "setup", Target: "confirm"}}}, nil
				}
				return withService(ctx, func(s svc) (any, error) { return s.ConfirmSetup() })
			},
		},
		{
			Name: "setup review", Summary: "Open the setup review page in the browser for the user to check and confirm",
			Examples: []Example{
				{"a2h setup review", "same as a2h ui --open --page setup"},
				{"a2h setup review --no-open", "print the URL instead"},
			},
			Flags: []Flag{
				{Name: "no-open", Type: FlagBool, Default: false, Description: "Print the URL without opening a browser"},
				{Name: "port", Type: FlagInt, Default: 0, Description: "Loopback port, 0 to choose a free port"},
			},
			ExitCodes: []int{ExitOK, ExitUsage, ExitError},
			Output:    "{url, pid} on startup; serves until interrupted",
			Run: func(ctx *Context) (any, error) {
				return runUI(ctx, UIOptions{Port: ctx.Int("port"), NoOpen: ctx.Bool("no-open"), Page: "setup"})
			},
		},
		{
			Name: "setup reset", Summary: "Delete the setup session, its candidates and the exclude list",
			Examples: []Example{
				{"a2h setup reset --dry-run", "how many candidates would go"},
				{"a2h setup reset", "contacts already written stay"},
			},
			Mutates: true, ExitCodes: write,
			Output: "{total, pending, confirmed, skipped, merged}: what was removed",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.SetupReset(ctx.DryRun)
					if err != nil {
						return nil, err
					}
					if ctx.DryRun {
						return &DryRun{DryRun: true, Command: ctx.Command.Name, Changes: []app.Change{}, Details: res}, nil
					}
					return res, nil
				})
			},
		},
	}
}
