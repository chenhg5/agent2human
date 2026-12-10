// Command a2h-eval runs the a2h A/B evaluation: the same messaging tasks are
// given to an agent without a2h (group A) and with the a2h-communicate skill
// and a seeded a2h home (group B); the messages are then checked, judged and
// prepared for a blind human review. See evals/README.md.
//
// It spends tokens through the agent CLI, so it is never run by `go test` or CI.
package main

import (
	"fmt"
	"os"
)

const usage = `usage: a2h-eval <command> [flags]

commands:
  validate   check the task files against a2h (contacts, scenarios, gates); free
  run        run the agent on each task in groups A and B; spends tokens
  score      judge the messages, compute the metrics, write report.md; judging spends tokens
  blind      write blind.html and blind-key.json for a human review
  a2h-log    (internal) the logging a2h wrapper used in group B
  claude-log (internal) print the final text of a claude stream-json log

Run "a2h-eval <command> -h" for the flags of a command.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	cmds := map[string]func([]string) error{
		"validate":   cmdValidate,
		"run":        cmdRun,
		"score":      cmdScore,
		"blind":      cmdBlind,
		"a2h-log":    cmdA2HLog,
		"claude-log": cmdClaudeLog,
	}
	cmd, ok := cmds[os.Args[1]]
	if !ok {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err := cmd(os.Args[2:]); err != nil {
		if code, ok := err.(exitCode); ok {
			os.Exit(int(code))
		}
		fmt.Fprintln(os.Stderr, "a2h-eval:", err)
		os.Exit(1)
	}
}

// exitCode lets a command exit with a specific code without printing.
type exitCode int

func (e exitCode) Error() string { return fmt.Sprintf("exit %d", int(e)) }
