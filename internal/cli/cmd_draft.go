package cli

import (
	"strings"

	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/check"
)

// exitWith carries a result together with a non-zero success exit code
// (draft check: 20 revise, 22 blocked).
type exitWith struct {
	value any
	code  int
}

func draftCommands() []*Command {
	return []*Command{{
		Name:    "draft check",
		Summary: "Check a draft against the brief's checks: verdict, evidence, suggestions",
		Examples: []Example{
			{"a2h draft check --to c_zhang --scenario bad_news --file draft.json", "exit 0 pass, 20 revise, 22 blocked"},
			{"a2h draft check --to c_zhang,c_li --scenario status_update --file -", "draft on stdin"},
			{"a2h draft check --to c_zhang --file reply.json", "a short reply: no scenario, only general and personal rules; see ack_only"},
		},
		Flags: []Flag{
			{Name: "to", Type: FlagString, Required: true, Description: "Contact id(s), comma-separated"},
			{Name: "scenario", Type: FlagString, Description: "Scenario id; leave it out for a short reply (general and personal rules only)"},
			{Name: "channel", Type: FlagString, Description: "Channel id (optional layer)"},
			{Name: "brief", Type: FlagString, Description: "brief_etag you wrote from; if the brief changed since, warns brief_stale and lists brief_changes[] (the checks always use the current policy)"},
			{Name: "file", Type: FlagString, Required: true, Description: `draft.json: {"summary","points","ask","links","facts"} or {"text"}; - reads stdin`},
		},
		ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound, ExitRevise, ExitBlocked},
		Output:    "{verdict, scenario, ack_only, warnings[], brief_etag, brief_changes[{field, change, from, to, source, rule_id}], brief, checks[{rule_id, type, strength, from, pass, evidence[{snippet, start, end, in, note}], suggestion}], judge[], gate, next, text, policy_version, check_id}; check_id goes into message log add",
		Run: func(ctx *Context) (any, error) {
			var to []string
			for _, id := range strings.Split(ctx.String("to"), ",") {
				if id = strings.TrimSpace(id); id != "" {
					to = append(to, id)
				}
			}
			if len(to) == 0 {
				return nil, usageError("missing_flag_value", "pass --to <contact>[,<contact>...]", "--to has no contact ids")
			}
			data, err := readInput(ctx.String("file"))
			if err != nil {
				return nil, err
			}
			return withService(ctx, func(s svc) (any, error) {
				r, err := s.DraftCheck(app.DraftCheckInput{To: to, Scenario: ctx.String("scenario"), Channel: ctx.String("channel"),
					Draft: data, File: ctx.String("file"), Record: true, Brief: ctx.String("brief")})
				if err != nil {
					return nil, err
				}
				switch r.Verdict {
				case check.Blocked:
					return exitWith{r, ExitBlocked}, nil
				case check.Revise:
					return exitWith{r, ExitRevise}, nil
				}
				return r, nil
			})
		},
	}}
}

func draftRenderCommand() *Command {
	return &Command{
		Name: "draft render", Summary: "Render a passed draft for a channel",
		Examples: []Example{
			{"a2h draft render --check-id ck_0001", "use the checked channel"},
			{"a2h draft render --check-id ck_0001 --channel lark", "prepare a Lark card"},
		},
		Flags: []Flag{
			{Name: "check-id", Type: FlagString, Required: true, Description: "The check_id of a saved draft"},
			{Name: "channel", Type: FlagString, Description: "lark, slack or text; defaults to the check's channel"},
		},
		ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict, ExitBlocked},
		Output:    "{channel, layout, identity, payload, text, visible_text, details_text, footer, thread_replies[]}",
		Run: func(ctx *Context) (any, error) {
			return withService(ctx, func(s svc) (any, error) {
				return s.RenderDraft(ctx.String("check-id"), ctx.String("channel"))
			})
		},
	}
}
