package cli

import "github.com/chenhg5/agent2human/internal/app"

func styleCommands() []*Command {
	write := []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict, ExitDryRun}
	return []*Command{
		{
			Name: "style show", Summary: "Show how the user writes, overall or to one contact (for drafting in their voice)",
			Examples: []Example{
				{"a2h style show", "overall: observed statistics and example sentences"},
				{"a2h style show --contact c_wang", "towards one person: their address, length, emoji, ..."},
			},
			Flags:     []Flag{{Name: "contact", Type: FlagString, Description: "Contact id; omit for the overall style"}},
			ExitCodes: []int{ExitOK, ExitNotFound},
			Output:    "{contact, name, observed{messages, avg_chars, p90_chars, punctuation, emoji, emoji_common[], openings[], closings[], phrases[], address}, sources{field: contact|overall}, examples[{id, contact, text}]}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.StyleShow(ctx.String("contact")) })
			},
		},
		{
			Name: "style example add", Summary: "Keep a sentence the user picked as typical of how they write",
			Examples: []Example{
				{`a2h style example add --text "收到，我看下哈" --dry-run`, "overall (at most 10)"},
				{`a2h style example add --text "王总，好的，我今天下班前给您" --contact c_wang`, "to one person (at most 5)"},
				{"a2h style example add --file sent.txt --contact c_wang", "the user's own sent messages, one per line; only with their consent"},
			},
			Flags: []Flag{{Name: "text", Type: FlagString, Description: "At most 50 characters; only what the user chose"},
				{Name: "file", Type: FlagString, Description: `Several: one sentence per line, or JSON [{"contact", "text"}]; what does not fit the limits is skipped`},
				{Name: "contact", Type: FlagString, Description: "Contact id; omit for the overall style"}},
			Mutates: true, ExitCodes: write,
			Output: "{changed, changes[], example{id, contact, text, created_at}}; with --file {added[], skipped[{line, reason}]}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					if f := ctx.String("file"); f != "" {
						if ctx.String("text") != "" {
							return nil, usageError("conflicting_flags", "pass --text or --file, not both", "--text and --file both given")
						}
						data, err := readInput(f)
						if err != nil {
							return nil, err
						}
						res, err := s.StyleExampleImport(data, ctx.String("contact"), ctx.DryRun)
						if err != nil || !ctx.DryRun {
							return res, err
						}
						return &DryRun{DryRun: true, Command: ctx.Command.Name, Changes: []app.Change{}, Details: res}, nil
					}
					if ctx.String("text") == "" {
						return nil, usageError("missing_flag", `pass --text "a sentence" or --file <path>`, "--text or --file is required")
					}
					res, err := s.StyleExampleAdd(ctx.String("text"), ctx.String("contact"), ctx.DryRun)
					return styleResult(ctx, res, err)
				})
			},
		},
		{
			Name: "style example remove", Summary: "Remove an example sentence",
			Examples: []Example{
				{"a2h style example remove --id se_0002 --dry-run", ""},
				{"a2h style example remove --id se_0002", ""},
			},
			Flags:   []Flag{{Name: "id", Type: FlagString, Required: true, Description: "Example id, e.g. se_0002 (a2h style show)"}},
			Mutates: true, ExitCodes: write,
			Output: "{changed, changes[]}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.StyleExampleRemove(ctx.String("id"), ctx.DryRun)
					return styleResult(ctx, res, err)
				})
			},
		},
	}
}

func styleResult(ctx *Context, res *app.StyleExampleResult, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	if ctx.DryRun {
		return &DryRun{DryRun: true, Command: ctx.Command.Name, Changes: res.Changes, Details: res}, nil
	}
	return res, nil
}
