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
			{"a2h draft check --to c_zhang --scenario bad_news --file draft.json", "exit 0 ok, 20 revise, 21 unjudged (tone still to judge), 22 blocked"},
			{"a2h draft check --to c_zhang,c_li --scenario status_update --file -", "draft on stdin"},
			{"a2h draft check --to c_zhang --file reply.json", "a short reply: no scenario, only general and personal rules; see ack_only"},
			{`a2h draft check --to c_li --scenario ask_info --file draft.json --identity as_user --said "这条用我的口吻发"`, "signed as the user asked, for this message only"},
		},
		Flags: append([]Flag{
			{Name: "to", Type: FlagString, Required: true, Description: "Contact id(s), comma-separated"},
			{Name: "scenario", Type: FlagString, Description: "Scenario id; leave it out for a short reply (general and personal rules only)"},
			{Name: "channel", Type: FlagString, Description: "Platform it goes out on, any name (adds the platform:<name> layer)"},
			{Name: "brief", Type: FlagString, Description: "brief_etag you wrote from; if the brief changed since, warns brief_stale and lists brief_changes[] (the checks always use the current policy)"},
			{Name: "file", Type: FlagString, Required: true, Description: `draft.json: {"summary","points","ask","links","facts"} or {"text"}; - reads stdin`},
		}, identityFlags()...),
		ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound, ExitRevise, ExitUnjudged, ExitBlocked},
		Output:    "{verdict: ok|revise|blocked|unjudged, summary{rules, rules_failed, judgment, judged, judgment_failed, judged_by}, judge[{rule_id, question, strength, status: pass|fail|not_judged, answer}], judged_by, judge_error{code, message}, judge_prompt (when unjudged), scenario, ack_only, warnings[], brief_etag, brief_changes[{field, change, from, to, source, rule_id}], brief, checks[{rule_id, type, strength, from, pass, evidence[{snippet, start, end, in, note}], suggestion}], gate, next, text, policy_version, check_id, identity_override{mode, configured, configured_from, said, via}}; check_id goes into draft judge and message log add",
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
					Draft: data, File: ctx.String("file"), Record: true, Brief: ctx.String("brief"), Identity: identityRequest(ctx)})
				if err != nil {
					return nil, err
				}
				return verdictExit(r.Verdict, r), nil
			})
		},
	}, {
		Name:    "draft judge",
		Summary: "Record a subagent's answers to a check's tone and judgment items",
		Examples: []Example{
			{"a2h draft judge --check-id ck_0012 --file answers.json", "answers from a subagent given judge_prompt"},
			{"a2h draft judge --check-id ck_0012 --file - --by agent_self", "only when no subagent could be started"},
		},
		Flags: []Flag{
			{Name: "check-id", Type: FlagString, Required: true, Description: "The check_id of an unjudged draft check"},
			{Name: "file", Type: FlagString, Required: true, Description: `{"answers":[{"rule_id","ok","quote","reason"}]}; - reads stdin`},
			{Name: "by", Type: FlagString, Default: "subagent", Enum: []string{"subagent", "agent_self"}, Description: "Who judged: a subagent, or the agent itself when it could not start one"},
		},
		ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict, ExitRevise, ExitBlocked},
		Output:    "{check_id, verdict: ok|revise|blocked, judged_by, judge[{rule_id, question, strength, status, answer}], next}",
		Run: func(ctx *Context) (any, error) {
			data, err := readInput(ctx.String("file"))
			if err != nil {
				return nil, err
			}
			return withService(ctx, func(s svc) (any, error) {
				r, err := s.DraftJudge(ctx.String("check-id"), data, ctx.String("by"))
				if err != nil {
					return nil, err
				}
				return verdictExit(r.Verdict, r), nil
			})
		},
	}}
}

// verdictExit pairs a draft verdict with its exit code.
func verdictExit(verdict string, r any) any {
	switch verdict {
	case check.Blocked:
		return exitWith{r, ExitBlocked}
	case check.Revise:
		return exitWith{r, ExitRevise}
	case "unjudged":
		return exitWith{r, ExitUnjudged}
	}
	return r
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
