package cli

import (
	"fmt"
	"strings"
)

// helpText renders help for the root, a noun group or a command. Examples
// come first; every page stays under 50 lines (enforced by tests).
func (a *App) helpText(inv *invocation) string {
	if inv.cmd != nil {
		return a.commandHelp(inv.cmd)
	}
	if len(inv.path) > 0 && a.isGroup(inv.path) {
		return a.groupHelp(strings.Join(inv.path, " "))
	}
	return a.rootHelp()
}

func (a *App) rootHelp() string {
	var b strings.Builder
	b.WriteString("a2h — communication policy for agents: who to talk to, how, and whether a draft follows the rules\n\n")
	b.WriteString("Examples:\n")
	writeExamples(&b, []Example{
		{"a2h init", "create ~/.a2h/a2h.db (or $A2H_HOME)"},
	})
	b.WriteString("\nCommands:\n")
	// Groups with two or more verbs (contact, role, judge, ...) take one line; a2h <group>
	// lists them with summaries.
	groups := map[string][]string{}
	for _, c := range a.Commands() {
		if c.Hidden {
			continue
		}
		if noun, verb, ok := strings.Cut(c.Name, " "); ok {
			groups[noun] = append(groups[noun], verb)
		}
	}
	done := map[string]bool{}
	for _, c := range a.Commands() {
		if c.Name == "help" || c.Hidden {
			continue // the --help line below says a2h help <command>
		}
		noun, _, _ := strings.Cut(c.Name, " ")
		if verbs := groups[noun]; len(verbs) > 1 {
			if !done[noun] {
				done[noun] = true
				fmt.Fprintf(&b, "  %-22s %s (a2h %s for summaries)\n", noun+" <verb>", strings.Join(verbs, ", "), noun)
			}
			continue
		}
		fmt.Fprintf(&b, "  %-22s %s\n", c.Name, c.Summary)
	}
	b.WriteString("\nGlobal flags: --format auto|json|text (default auto: text on a terminal, JSON otherwise; env A2H_FORMAT), --help (also -h, a2h help <command>)\n")
	b.WriteString("\nExit codes (output: JSON on stdout when not a terminal; errors are JSON on stderr):\n")
	for _, e := range ExitCodes {
		if e.Code >= ExitRevise && e.Code <= ExitBlocked {
			if e.Code == ExitRevise {
				b.WriteString("  20/21/22 draft check: revise / unjudged / blocked\n")
			}
			continue
		}
		if e.Code >= ExitRemoteUnreachable {
			if e.Code == ExitRemoteUnreachable {
				b.WriteString("  30-33 remote errors: unreachable / unauthorized / bad server key / version mismatch\n")
			}
			continue
		}
		fmt.Fprintf(&b, "  %-3d %s\n", e.Code, e.Meaning)
	}
	return b.String()
}

func (a *App) groupHelp(group string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "a2h %s — commands:\n\n", group)
	for _, c := range a.Commands() {
		if strings.HasPrefix(c.Name, group+" ") && !c.Hidden {
			fmt.Fprintf(&b, "  %-22s %s\n", c.Name, c.Summary)
		}
	}
	fmt.Fprintf(&b, "\nRun a2h %s <verb> --help for details.\n", group)
	return b.String()
}

func (a *App) commandHelp(c *Command) string {
	var b strings.Builder
	fmt.Fprintf(&b, "a2h %s — %s\n\n", c.Name, c.Summary)
	b.WriteString("Examples:\n")
	writeExamples(&b, c.Examples)
	usage := "a2h " + c.Name
	if c.Arg != nil {
		usage += " [" + c.Arg.Name + "]"
	}
	if len(c.AllFlags()) > 0 {
		usage += " [flags]"
	}
	fmt.Fprintf(&b, "\nUsage: %s\n", usage)
	if c.Arg != nil {
		fmt.Fprintf(&b, "  %-24s %s\n", c.Arg.Name, c.Arg.Description)
	}
	if flags := c.AllFlags(); len(flags) > 0 {
		b.WriteString("\n")
		writeFlags(&b, "Flags", flags)
	}
	if c.Output != "" {
		fmt.Fprintf(&b, "\nOutput: %s\n", c.Output)
	}
	codes := make([]string, 0, len(c.ExitCodes))
	for _, code := range c.ExitCodes {
		for _, e := range ExitCodes {
			if e.Code == code {
				codes = append(codes, fmt.Sprintf("%d %s", code, e.Name))
			}
		}
	}
	fmt.Fprintf(&b, "Exit codes: %s\n", strings.Join(codes, ", "))
	b.WriteString("Global flags: --format auto|json|text, --help (-h). Errors: JSON on stderr.\n")
	return b.String()
}

func writeExamples(b *strings.Builder, examples []Example) {
	for _, e := range examples {
		if e.Comment != "" {
			fmt.Fprintf(b, "  %-34s # %s\n", e.Command, e.Comment)
		} else {
			fmt.Fprintf(b, "  %s\n", e.Command)
		}
	}
}

func writeFlags(b *strings.Builder, title string, flags []Flag) {
	b.WriteString(title + ":\n")
	for _, f := range flags {
		if f.Hidden {
			continue
		}
		name := "--" + f.Name
		switch {
		case len(f.Enum) > 0:
			name += " <" + strings.Join(f.Enum, "|") + ">"
		case f.Type != FlagBool:
			name += " <" + string(f.Type) + ">"
		}
		desc := f.Description
		if f.Required {
			desc += " (required)"
		}
		if f.Repeatable {
			desc += " (repeatable)"
		}
		if f.Env != "" {
			desc += " [env " + f.Env + "]"
		}
		fmt.Fprintf(b, "  %-24s %s\n", name, desc)
	}
}
