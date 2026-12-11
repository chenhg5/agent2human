package cli

import "strings"

// Schema is the output of `a2h schema`.
type Schema struct {
	Name        string     `json:"name"`
	Version     string     `json:"version"`
	GlobalFlags []Flag     `json:"global_flags"`
	ExitCodes   []ExitCode `json:"exit_codes"`
	Commands    []*Command `json:"commands"`
}

func schemaCommand(a *App) *Command {
	return &Command{
		Name:    "schema",
		Summary: "Describe commands, flags and exit codes as JSON",
		Examples: []Example{
			{"a2h schema", "the whole command tree"},
			{"a2h schema init", "one command"},
			{"a2h schema policy apply", "a noun-verb command"},
		},
		Arg:       &Arg{Name: "command", Variadic: true, Description: "Command to describe, e.g. init or \"policy apply\"; omit for all"},
		ExitCodes: []int{ExitOK, ExitNotFound},
		Output:    "{name, version, global_flags, exit_codes, commands[]} or one command",
		Run: func(ctx *Context) (any, error) {
			if len(ctx.Args) == 0 {
				cmds := make([]*Command, 0, len(a.Commands()))
				for _, c := range a.Commands() {
					if !c.Hidden {
						cmds = append(cmds, withAllFlags(c))
					}
				}
				return Schema{Name: "a2h", Version: Version, GlobalFlags: GlobalFlags, ExitCodes: ExitCodes, Commands: cmds}, nil
			}
			name := strings.Join(ctx.Args, " ")
			c := a.Lookup(name)
			if c == nil {
				return nil, NotFound("command_not_found", a.suggestCommand(name), "no command %q", name)
			}
			return withAllFlags(c), nil
		},
	}
}

// withAllFlags returns a copy of c whose Flags include --dry-run when it mutates.
func withAllFlags(c *Command) *Command {
	cp := *c
	cp.Flags = nil
	for _, f := range c.AllFlags() {
		if !f.Hidden {
			cp.Flags = append(cp.Flags, f)
		}
	}
	return &cp
}
