package cli

func digestCommand() *Command {
	return &Command{
		Name: "digest", Summary: "Look back over the week: what went out, what went wrong, what waits for the user, and risky changes they agreed to",
		Examples: []Example{
			{"a2h digest --format text", "a few lines to send the user, problems first, with a link to To do"},
			{"a2h digest --since 14d --no-link", ""},
		},
		Flags: []Flag{
			{Name: "since", Type: FlagString, Default: "7d", Description: "Date, RFC 3339 time, or a span back from now (7d, 36h)"},
			{Name: "no-link", Type: FlagBool, Default: false, Description: "Do not start the workbench for a sign-in link"},
		},
		ExitCodes: []int{ExitOK, ExitUsage},
		Output:    "{since, until, lang, sent{total, agent, as_user}, problems{unchecked, approval_missing, text_changed_after_check, messages[]}, approvals{pending[], decided[{id, status, decided_via, said}]}, people_to_confirm, review{suggestions[],tightened[],after_send[]}, risky_changes[{id, created_at, via, said, consent, action, rule_id, rule_text, scope, scope_name, summary}], link, text}",
		Run: func(ctx *Context) (any, error) {
			return withService(ctx, func(s svc) (any, error) {
				d, err := s.Digest(ctx.String("since"))
				if err != nil {
					return nil, err
				}
				if !ctx.Bool("no-link") && ctx.App.UICtl != nil {
					// The link is a convenience: without it the digest still holds.
					if home, err := ctx.App.Home(); err == nil {
						if info, err := ctx.App.UICtl.Ensure(home, "todo"); err == nil {
							d.SetLink(info.LoginURL)
						}
					}
				}
				if ctx.App.resolveFormat(ctx.Flags) == "text" {
					return Raw(d.Text + "\n"), nil
				}
				return d, nil
			})
		},
	}
}
