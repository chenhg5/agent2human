package cli

import (
	"strconv"
	"strings"

	"github.com/chenhg5/agent2human/internal/app"
)

// threshold reads --pass-above or --fail-below: nil when not given.
func threshold(ctx *Context, name string) (*float64, error) {
	v := strings.TrimSpace(ctx.String(name))
	if v == "" {
		return nil, nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f < 0 || f > 1 {
		return nil, usageError("invalid_flag", "give a probability between 0 and 1, e.g. --"+name+" 0.65", "--%s is not a number between 0 and 1", name)
	}
	return &f, nil
}

func judgeCommands() []*Command {
	out := "{configured, type, provider, model, base_url, key_env, command[], timeout_seconds, pass_above, fail_below, key_present, judged_by, types[]}"
	return []*Command{
		{
			Name: "judge set", Summary: "Choose who judges tone and judgment in draft check: a model, a decision model or a command",
			Examples: []Example{
				{"a2h judge set --type llm --provider anthropic --model claude-opus-5-5 --key-env ANTHROPIC_API_KEY", ""},
				{"a2h judge set --type llm --provider openai --base-url https://llm.example.com/v1 --model my-model --key-env MY_LLM_KEY", "any OpenAI-compatible API"},
				{"a2h judge set --type decision --provider typesafe --key-env TYPESAFE_API_KEY", "Jev; unsure items go to a subagent"},
				{"a2h judge set --type command --command './my-judge --fast'", "JSON on stdin, JSON on stdout (docs/judge.md)"},
			},
			Flags: []Flag{
				{Name: "type", Type: FlagString, Required: true, Enum: []string{"llm", "decision", "command"}, Description: "llm (a general model), decision (a decision model), command (an external program)"},
				{Name: "provider", Type: FlagString, Enum: []string{"anthropic", "openai", "generic", "typesafe"}, Description: "llm: anthropic, or openai for any OpenAI-compatible API; decision: generic (default) or typesafe"},
				{Name: "model", Type: FlagString, Description: "llm and decision: the model id"},
				{Name: "base-url", Type: FlagString, Description: "llm: the API base URL (openai-compatible services); decision: its endpoint"},
				{Name: "key-env", Type: FlagString, Sensitive: true, Description: "Name of the environment variable that holds the key (the key itself is never stored)"},
				{Name: "command", Type: FlagString, Description: "command: the program and its arguments, separated by spaces"},
				{Name: "timeout", Type: FlagInt, Default: app.DefaultJudgeTimeout, Description: "Seconds draft check waits before it answers unjudged (1-60)"},
				{Name: "pass-above", Type: FlagString, Description: "typesafe: an item passes at this probability of yes or above (default 0.65)"},
				{Name: "fail-below", Type: FlagString, Description: "typesafe: an item fails at this probability or below (default 0.05); in between a subagent judges"},
			},
			Mutates: true, ExitCodes: []int{ExitOK, ExitUsage, ExitDryRun}, Output: out,
			Run: func(ctx *Context) (any, error) {
				j := app.JudgeSettings{Type: ctx.String("type"), Provider: ctx.String("provider"), Model: ctx.String("model"),
					BaseURL: ctx.String("base-url"), KeyEnv: ctx.String("key-env"), Command: strings.Fields(ctx.String("command")), TimeoutSeconds: ctx.Int("timeout")}
				var err error
				if j.PassAbove, err = threshold(ctx, "pass-above"); err != nil {
					return nil, err
				}
				if j.FailBelow, err = threshold(ctx, "fail-below"); err != nil {
					return nil, err
				}
				return withService(ctx, func(s svc) (any, error) {
					v, err := s.JudgeSet(j, ctx.DryRun)
					if err != nil || !ctx.DryRun {
						return v, err
					}
					return &DryRun{DryRun: true, Command: ctx.Command.Name, Changes: []app.Change{{Op: "update", Kind: "settings", Target: "judge"}}, Details: v}, nil
				})
			},
		},
		{
			Name: "judge show", Summary: "Show who judges tone and whether its key is set",
			Examples:  []Example{{"a2h judge show", ""}, {"a2h judge show --format text", ""}},
			ExitCodes: []int{ExitOK}, Output: out,
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.JudgeShow() })
			},
		},
		{
			Name: "judge test", Summary: "Ask the judge about a synthetic draft once",
			Examples:  []Example{{"a2h judge test", ""}, {"a2h judge test --lang en", ""}},
			Flags:     []Flag{{Name: "lang", Type: FlagString, Default: "zh", Enum: []string{"zh", "en"}, Description: "Language of the synthetic draft"}},
			ExitCodes: []int{ExitOK, ExitError}, Output: "{ok, judged_by, latency_ms, answers[], error{code, message}}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					r, err := s.JudgeTest(ctx.String("lang"))
					if err == nil && !r.OK {
						return exitWith{r, ExitError}, nil
					}
					return r, err
				})
			},
		},
		{
			Name: "judge eval", Summary: "Run the judge over a labelled set of drafts and count what it caught, missed, raised wrongly or left open",
			Examples: []Example{
				{"a2h judge eval --file examples/judge-eval/cases.json --lang zh", "with examples/people.yaml applied"},
				{"a2h judge eval --file cases.json --cached", "reuse cached answers"},
			},
			Flags: []Flag{
				{Name: "file", Type: FlagString, Required: true, Description: `JSON array of {"id","lang","to","scenario","text","fail":[rule ids]}; - reads stdin`},
				{Name: "lang", Type: FlagString, Enum: []string{"zh", "en"}, Description: "Only the cases in this language"},
				{Name: "cached", Type: FlagBool, Description: "Use cached answers (default: ask the judge every time)"},
			},
			ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound},
			Output:    "{judged_by, cases, judged, totals{caught, missed, false_positives, unsure, passed}, rules[{rule_id, caught, missed, false_positives, unsure, passed}], drafts[{id, verdict, expected_fail[], caught[], missed[], false_positives[], unsure[], not_asked[], program_failed[], latency_ms, skipped, error}], latency{avg_ms, max_ms}, usage{input_tokens, output_tokens}}",
			Run: func(ctx *Context) (any, error) {
				data, err := readInput(ctx.String("file"))
				if err != nil {
					return nil, err
				}
				return withService(ctx, func(s svc) (any, error) {
					return s.JudgeEval(app.EvalInput{Cases: data, Lang: ctx.String("lang"), Cached: ctx.Bool("cached")})
				})
			},
		},
		{
			Name: "judge clear", Summary: "Remove the judge: draft check then asks for a subagent's judgment",
			Examples: []Example{{"a2h judge clear", ""}, {"a2h judge clear --dry-run", ""}},
			Mutates:  true, ExitCodes: []int{ExitOK, ExitDryRun}, Output: out,
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					v, err := s.JudgeClear(ctx.DryRun)
					if err != nil || !ctx.DryRun {
						return v, err
					}
					return &DryRun{DryRun: true, Command: ctx.Command.Name, Changes: []app.Change{{Op: "delete", Kind: "settings", Target: "judge"}}, Details: v}, nil
				})
			},
		},
	}
}
