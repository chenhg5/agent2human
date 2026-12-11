package cli

import (
	"strings"

	"github.com/chenhg5/agent2human/internal/app"
)

func judgeCommands() []*Command {
	out := "{configured, type, provider, model, base_url, key_env, command[], timeout_seconds, key_present, judged_by, types[]}"
	return []*Command{
		{
			Name: "judge set", Summary: "Choose who judges tone and judgment in draft check: a model, a decision model or a command",
			Examples: []Example{
				{"a2h judge set --type llm --provider anthropic --model claude-opus-5-5 --key-env ANTHROPIC_API_KEY", ""},
				{"a2h judge set --type llm --provider openai --base-url https://llm.example.com/v1 --model my-model --key-env MY_LLM_KEY", "any OpenAI-compatible API"},
				{"a2h judge set --type command --command './my-judge --fast'", "JSON on stdin, JSON on stdout (docs/judge.md)"},
			},
			Flags: []Flag{
				{Name: "type", Type: FlagString, Required: true, Enum: []string{"llm", "decision", "command"}, Description: "llm (a general model), decision (a decision model), command (an external program)"},
				{Name: "provider", Type: FlagString, Enum: []string{"anthropic", "openai"}, Description: "llm: anthropic, or openai for any OpenAI-compatible API"},
				{Name: "model", Type: FlagString, Description: "llm and decision: the model id"},
				{Name: "base-url", Type: FlagString, Description: "llm: the API base URL (openai-compatible services); decision: its endpoint"},
				{Name: "key-env", Type: FlagString, Description: "Name of the environment variable that holds the key (the key itself is never stored)"},
				{Name: "command", Type: FlagString, Description: "command: the program and its arguments, separated by spaces"},
				{Name: "timeout", Type: FlagInt, Default: app.DefaultJudgeTimeout, Description: "Seconds draft check waits before it answers unjudged (1-60)"},
			},
			Mutates: true, ExitCodes: []int{ExitOK, ExitUsage, ExitDryRun}, Output: out,
			Run: func(ctx *Context) (any, error) {
				j := app.JudgeSettings{Type: ctx.String("type"), Provider: ctx.String("provider"), Model: ctx.String("model"),
					BaseURL: ctx.String("base-url"), KeyEnv: ctx.String("key-env"), Command: strings.Fields(ctx.String("command")), TimeoutSeconds: ctx.Int("timeout")}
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
