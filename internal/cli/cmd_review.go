package cli

import (
	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/domain"
)

func reviewCommands() []*Command {
	codes := []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict}
	scope := Flag{Name: "scope", Type: FlagString, Description: "global, role:<role> or contact:<contact>"}
	setScope := scope
	setScope.Required = true
	return []*Command{
		{Name: "review show", Summary: "Show review levels, thresholds and change history", Examples: []Example{{"a2h review show", ""}}, ExitCodes: codes, Output: "{settings,scopes[],history[]}",
			Run: func(c *Context) (any, error) {
				return withService(c, func(s svc) (any, error) { return s.ReviewShow() })
			}},
		{Name: "review set", Summary: "Set the review level for a specific scope", Decides: true, Examples: []Example{{"a2h review set --scope global --level all", ""}},
			Flags:     []Flag{setScope, {Name: "level", Type: FlagString, Required: true, Enum: domain.ReviewLevels, Description: "Review level"}, {Name: "reason", Type: FlagString, Description: "Why the level changed"}, {Name: "by", Type: FlagString, Description: "Who changed the level (default: user)"}},
			ExitCodes: codes, Output: "{scope,from,to,by,via,reason,at,counts}", Run: func(c *Context) (any, error) {
				return withService(c, func(s svc) (any, error) {
					return s.ReviewSet(app.ReviewUpdate{Scope: c.String("scope"), Level: c.String("level"), Reason: c.String("reason"), By: c.String("by")})
				})
			}},
		{Name: "review configure", Summary: "Replace thresholds for review suggestions and sampling", Decides: true,
			Examples: []Example{{"a2h review configure --window-days 7 --min-count 20 --min-unchanged-percent 90 --max-rejected 0 --sample-percent 20", ""}},
			Flags: []Flag{{Name: "window-days", Type: FlagInt, Required: true, Description: "Days in the suggestion window"}, {Name: "min-count", Type: FlagInt, Required: true, Description: "Minimum decided approvals"},
				{Name: "min-unchanged-percent", Type: FlagInt, Required: true, Description: "Minimum percentage approved unchanged"}, {Name: "max-rejected", Type: FlagInt, Required: true, Description: "Maximum rejections allowed"},
				{Name: "sample-percent", Type: FlagInt, Required: true, Description: "Share of routine drafts sampled"},
				{Name: "min-global-contacts", Type: FlagInt, Description: "Distinct contacts for global suggestions (default 5; omit to keep)"},
				{Name: "min-role-contacts", Type: FlagInt, Description: "Distinct contacts for role suggestions (default 3; omit to keep)"}},
			ExitCodes: codes, Output: "{window_days,min_count,min_unchanged_percent,max_rejected,sample_percent,min_global_contacts,min_role_contacts}", Run: func(c *Context) (any, error) {
				return withService(c, func(s svc) (any, error) {
					return s.ReviewConfigure(domain.ReviewSettings{WindowDays: c.Int("window-days"), MinCount: c.Int("min-count"), MinUnchangedPercent: c.Int("min-unchanged-percent"), MaxRejected: c.Int("max-rejected"), SamplePercent: c.Int("sample-percent"), MinGlobalContacts: c.Int("min-global-contacts"), MinRoleContacts: c.Int("min-role-contacts")})
				})
			}},
		{Name: "review stats", Summary: "Count approval decisions and feedback by scope", Examples: []Example{{"a2h review stats --scope contact:c_dana --since 7d", ""}},
			Flags: []Flag{scope, {Name: "since", Type: FlagString, Description: "Date, RFC 3339 time or duration (default: configured window)"}}, ExitCodes: codes, Output: "{scope:{approvals,pending,unchanged,edited,rejected,good,bad,unchanged_rate}}",
			Run: func(c *Context) (any, error) {
				return withService(c, func(s svc) (any, error) { return s.ReviewStats(c.String("scope"), c.String("since")) })
			}},
		{Name: "review rate", Summary: "Record feedback on a sent message", Decides: true,
			Examples: []Example{{"a2h review rate --message ml_0001 --good", ""}, {`a2h review rate --message ml_0002 --bad --reason "Too much detail" --better-text-file better.txt`, ""}},
			Flags: []Flag{{Name: "message", Type: FlagString, Required: true, Description: "Outgoing message log ID"}, {Name: "good", Type: FlagBool, Description: "Positive feedback"}, {Name: "bad", Type: FlagBool, Description: "Negative feedback"},
				{Name: "reason", Type: FlagString, Description: "Why (required for bad)"}, {Name: "better-text-file", Type: FlagString, Description: "User's better text; - reads stdin"},
				{Name: "make-rule", Type: FlagString, Description: "User's rule to propose for confirmation"}, {Name: "by", Type: FlagString, Description: "Who rated (default: user)"}},
			ExitCodes: codes, Output: "{message_id,to[],good,reason?,at,by,via,rule_proposal?,tightened[]}", Run: runReviewRate},
		{Name: "review ratings", Summary: "List ratings on sent messages", Examples: []Example{{"a2h review ratings", ""}}, ExitCodes: codes, Output: "[rating...]",
			Run: func(c *Context) (any, error) {
				return withService(c, func(s svc) (any, error) { return s.ReviewRatings() })
			}},
		{Name: "review proposals", Summary: "List rule proposals from review feedback", Examples: []Example{{"a2h review proposals", ""}}, ExitCodes: codes, Output: "[rule_proposal...]",
			Run: func(c *Context) (any, error) {
				return withService(c, func(s svc) (any, error) { return s.ReviewProposals() })
			}},
		{Name: "review confirm", Summary: "Confirm a rule proposal and add it to the policy", Decides: true, Examples: []Example{{"a2h review confirm --id rp_ap_0001", ""}},
			Flags: []Flag{{Name: "id", Type: FlagString, Required: true, Description: "Rule proposal ID"}}, ExitCodes: codes, Output: "{id,scope,text,kind,source,status,at,rule_id}",
			Run: func(c *Context) (any, error) {
				return withService(c, func(s svc) (any, error) { return s.ReviewConfirm(c.String("id")) })
			}},
	}
}

func runReviewRate(c *Context) (any, error) {
	good, bad := c.Bool("good"), c.Bool("bad")
	if good == bad {
		return nil, usageError("invalid_rating", "pass either --good or --bad", "choose one rating")
	}
	in := app.ReviewRateInput{MessageID: c.String("message"), Good: &good, Reason: c.String("reason"), MakeRule: c.String("make-rule"), By: c.String("by")}
	if file := c.String("better-text-file"); file != "" {
		text, err := readInput(file)
		if err != nil {
			return nil, err
		}
		in.BetterText = string(text)
	}
	return withService(c, func(s svc) (any, error) { return s.ReviewRate(in) })
}
