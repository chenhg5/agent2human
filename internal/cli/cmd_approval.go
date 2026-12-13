package cli

import (
	"time"
)

func approvalCommands() []*Command {
	view := "{id, check_id, status: pending|approved|rejected, note, text, to[], scenario, channel, reasons[], created_at, decided_by, decided_at, reason, edited, final_text, final_check_id, send_text, send_check_id}"
	idf := Flag{Name: "id", Type: FlagString, Required: true, Description: "Approval id (ap_0001)"}
	return []*Command{
		{
			Name: "approval request", Summary: "Ask the user to look at a checked draft before it is sent",
			Examples: []Example{
				{"a2h approval request --check-id ck_0012", "when the check's gate requires approval"},
				{`a2h approval request --check-id ck_0012 --note "Dana asked for the date today"`, ""},
			},
			Flags: []Flag{
				{Name: "check-id", Type: FlagString, Required: true, Description: "An ok check whose gate requires approval"},
				{Name: "note", Type: FlagString, Description: "One line for the user: context they need to decide"},
			},
			ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict}, Output: view + "; asking again for the same check returns the same approval",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.RequestApproval(ctx.String("check-id"), ctx.String("note")) })
			},
		},
		{
			Name: "approval get", Summary: "Show an approval and the user's decision",
			Examples:  []Example{{"a2h approval get --id ap_0003", ""}, {"a2h approval get --id ap_0003 --format text", ""}},
			Flags:     []Flag{idf},
			ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound}, Output: view,
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.GetApproval(ctx.String("id")) })
			},
		},
		{
			Name: "approval list", Summary: "List approvals, newest first",
			Examples:  []Example{{"a2h approval list --status pending", "what waits for the user"}, {"a2h approval list", ""}},
			Flags:     []Flag{{Name: "status", Type: FlagString, Enum: []string{"pending", "approved", "rejected"}, Description: "Only approvals in this state"}},
			ExitCodes: []int{ExitOK, ExitUsage}, Output: "[" + view + "]",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.ListApprovals(ctx.String("status")) })
			},
		},
		{
			Name: "approval wait", Summary: "Wait for the user's decision (exit 11 if still pending)",
			Examples: []Example{
				{"a2h approval wait --id ap_0003 --timeout 10m", "exit 0 decided, 11 still pending"},
				{"a2h approval wait --id ap_0003 --timeout 30s", ""},
			},
			Flags:     []Flag{idf, {Name: "timeout", Type: FlagString, Default: "10m", Description: "How long to wait, e.g. 30s, 10m (at most 1h)"}},
			ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound, ExitPending}, Output: view,
			Run: func(ctx *Context) (any, error) {
				d, err := time.ParseDuration(ctx.String("timeout"))
				if err != nil || d <= 0 || d > time.Hour {
					return nil, usageError("invalid_flag_value", "use a duration such as 30s or 10m, at most 1h", "--timeout %q is not a duration up to 1h", ctx.String("timeout"))
				}
				return withService(ctx, func(s svc) (any, error) {
					v, err := s.WaitApproval(ctx.String("id"), d)
					if err == nil && v.Status == "pending" {
						return exitWith{v, ExitPending}, nil
					}
					return v, err
				})
			},
		},
		{
			Name: "approval approve", Summary: "Approve a draft as the user, optionally with an edited text",
			Decides: true,
			Examples: []Example{
				{"a2h approval approve --id ap_0003", ""},
				{`a2h approval approve --id ap_0003 --via chat --said "Send it"`, "the user agreed in the conversation"},
				{"a2h approval approve --id ap_0003 --text-file edited.txt", "the edited text is checked again"},
			},
			Flags: []Flag{idf,
				{Name: "make-rule", Type: FlagString, Description: "User's rule to propose for confirmation"},
				{Name: "text-file", Type: FlagString, Description: "The edited text to send instead; - reads stdin"},
				{Name: "by", Type: FlagString, Description: "Who approved (default: user)"}},
			ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict}, Output: view + " plus recheck (the edited text's draft check)",
			Run: func(ctx *Context) (any, error) {
				var text *string
				if f := ctx.String("text-file"); f != "" {
					data, err := readInput(f)
					if err != nil {
						return nil, err
					}
					t := string(data)
					text = &t
				}
				return withService(ctx, func(s svc) (any, error) {
					return s.Approve(ctx.String("id"), text, ctx.String("by"), ctx.String("make-rule"))
				})
			},
		},
		{
			Name: "approval reject", Summary: "Send a draft back to the agent, with a reason",
			Decides: true,
			Examples: []Example{
				{`a2h approval reject --id ap_0003 --reason "Don't promise Thursday yet"`, ""},
				{`a2h approval reject --id ap_0003 --reason "Too long" --by Sam`, ""},
			},
			Flags: []Flag{idf,
				{Name: "make-rule", Type: FlagString, Description: "User's rule to propose for confirmation"},
				{Name: "reason", Type: FlagString, Required: true, Description: "One sentence: why, so the agent can revise"},
				{Name: "by", Type: FlagString, Description: "Who rejected (default: user)"}},
			ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict}, Output: view,
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					return s.Reject(ctx.String("id"), ctx.String("reason"), ctx.String("by"), ctx.String("make-rule"))
				})
			},
		},
	}
}
