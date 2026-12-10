package cli

import "strings"

func helpCommand(a *App) *Command {
	return &Command{
		Name:    "help",
		Summary: "Show help for a2h or a command (same as --help or -h)",
		Examples: []Example{
			{"a2h help", "overview"},
			{"a2h help policy apply", "one command"},
			{"a2h help policy", "the commands of a noun"},
		},
		Arg:       &Arg{Name: "command", Variadic: true, Description: "Command or noun to explain; omit for the overview"},
		ExitCodes: []int{ExitOK, ExitUsage},
		Output:    "help text (not JSON)",
		Run: func(ctx *Context) (any, error) {
			name := strings.Join(ctx.Args, " ")
			inv := &invocation{path: ctx.Args}
			if c := a.Lookup(name); c != nil && name != "" {
				inv.cmd = c
			} else if name != "" && !a.isGroup(ctx.Args) {
				return nil, usageError("unknown_command", a.suggestCommand(name), "unknown command %q", name)
			}
			return Raw(a.helpText(inv)), nil
		},
	}
}
