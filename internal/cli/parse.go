package cli

import (
	"sort"

	"github.com/chenhg5/agent2human/internal/domain"
	"strconv"
	"strings"
)

type invocation struct {
	cmd   *Command
	path  []string // command words as typed (for errors and group help)
	flags map[string]any
	args  []string
	help  bool
	raw   []string
	set   map[string]bool // flags given on the command line (before defaults)
}

func (inv *invocation) input() map[string]any {
	masks := map[string]func(string) string{}
	if inv.cmd != nil {
		for _, f := range inv.cmd.AllFlags() {
			switch {
			case f.Sensitive:
				masks[f.Name] = func(string) string { return "***" }
			case f.Identity:
				masks[f.Name] = domain.MaskArg
			}
		}
	}
	in := map[string]any{"argv": redactArgv(inv.raw, masks)}
	if inv.cmd != nil {
		in["command"] = inv.cmd.Name
	}
	return in
}

// redactArgv masks the values of flags that have a mask (sensitive flags
// become "***", identity flags keep their kind but hide phone and email
// values), in both the --name value and --name=value forms.
func redactArgv(argv []string, masks map[string]func(string) string) []string {
	out := append([]string{}, argv...)
	for i := 0; i < len(out); i++ {
		if !strings.HasPrefix(out[i], "--") {
			continue
		}
		name, value, hasValue := strings.Cut(out[i][2:], "=")
		mask := masks[name]
		if mask == nil {
			continue
		}
		if hasValue {
			out[i] = "--" + name + "=" + mask(value)
		} else if i+1 < len(out) && !strings.HasPrefix(out[i+1], "--") {
			out[i+1] = mask(out[i+1])
			i++
		}
	}
	return out
}

// parse resolves the command from the leading words, then parses long flags.
// It never reads stdin and never prompts: missing input is an error.
func (a *App) parse(args []string) (*invocation, error) {
	inv := &invocation{flags: map[string]any{}, raw: append([]string{}, args...)}
	if inv.raw == nil {
		inv.raw = []string{}
	}
	var words, rest []string
	for i, arg := range args {
		if strings.HasPrefix(arg, "-") {
			rest = args[i:]
			break
		}
		words = append(words, arg)
	}
	// Longest command name matching a prefix of the words.
	for n := len(words); n > 0; n-- {
		if c := a.Lookup(strings.Join(words[:n], " ")); c != nil {
			inv.cmd = c
			inv.path = words[:n]
			inv.args = append([]string{}, words[n:]...)
			break
		}
	}
	if inv.cmd == nil {
		inv.path = words
	}

	// Parse flags against the command's flags plus the global ones.
	known := map[string]Flag{}
	for _, f := range GlobalFlags {
		known[f.Name] = f
	}
	if inv.cmd != nil {
		for _, f := range inv.cmd.AllFlags() {
			known[f.Name] = f
		}
	}
	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		if arg == "-h" {
			inv.flags["help"] = true
			continue
		}
		if !strings.HasPrefix(arg, "--") {
			if strings.HasPrefix(arg, "-") && arg != "-" {
				return inv, usageError("short_flag", "a2h uses long flags only (plus -h), e.g. --help or --format json",
					"short flag %q is not supported", arg)
			}
			if inv.cmd != nil && inv.cmd.Arg != nil {
				inv.args = append(inv.args, arg)
				continue
			}
			return inv, usageError("unexpected_argument", "pass values with long flags, e.g. --name value; see a2h "+strings.Join(inv.path, " ")+" --help",
				"unexpected argument %q", arg)
		}
		name, value, hasValue := strings.Cut(arg[2:], "=")
		f, ok := known[name]
		if !ok {
			return inv, usageError("unknown_flag", suggestFlag(name, known),
				"unknown flag --%s", name)
		}
		if f.Type == FlagBool {
			if !hasValue {
				inv.flags[name] = true
				continue
			}
			b, err := strconv.ParseBool(value)
			if err != nil {
				return inv, usageError("invalid_flag_value", "use --"+name+" or --"+name+"=false",
					"--%s expects true or false, got %q", name, value)
			}
			inv.flags[name] = b
			continue
		}
		if !hasValue {
			if i+1 >= len(rest) || strings.HasPrefix(rest[i+1], "--") {
				return inv, usageError("missing_flag_value", "pass a value: --"+name+" <value>",
					"--%s needs a value", name)
			}
			i++
			value = rest[i]
		}
		if len(f.Enum) > 0 && !contains(f.Enum, value) {
			return inv, usageError("invalid_flag_value", "use one of: "+strings.Join(f.Enum, ", "),
				"--%s must be one of %s, got %q", name, strings.Join(f.Enum, "|"), value)
		}
		if f.Repeatable {
			prev, _ := inv.flags[name].([]string)
			inv.flags[name] = append(prev, value)
			continue
		}
		if f.Type == FlagInt {
			n, err := strconv.Atoi(value)
			if err != nil {
				return inv, usageError("invalid_flag_value", "pass a whole number", "--%s expects an integer, got %q", name, value)
			}
			inv.flags[name] = n
			continue
		}
		inv.flags[name] = value
	}
	inv.help = inv.flags["help"] == true
	inv.set = map[string]bool{}
	for k := range inv.flags {
		inv.set[k] = true
	}

	if inv.cmd == nil {
		// Root or a noun group: help is fine, anything else is a usage error.
		if len(inv.path) == 0 || a.isGroup(inv.path) {
			if inv.help || len(inv.path) == 0 {
				inv.help = true
				return inv, nil
			}
			return inv, usageError("missing_verb", "run a2h "+strings.Join(inv.path, " ")+" --help to list its commands",
				"%q needs a verb: %s", strings.Join(inv.path, " "), strings.Join(a.groupVerbs(inv.path), ", "))
		}
		return inv, usageError("unknown_command", a.suggestCommand(strings.Join(inv.path, " ")),
			"unknown command %q", strings.Join(inv.path, " "))
	}
	if inv.help {
		return inv, nil
	}
	if len(inv.args) > 0 && inv.cmd.Arg == nil {
		return inv, usageError("unexpected_argument", "pass values with long flags; see a2h "+inv.cmd.Name+" --help",
			"unexpected argument %q", inv.args[0])
	}
	for _, f := range inv.cmd.AllFlags() {
		if _, set := inv.flags[f.Name]; set {
			continue
		}
		if f.Required {
			return inv, usageError("missing_flag", "pass --"+f.Name+"; see a2h "+inv.cmd.Name+" --help",
				"--%s is required", f.Name)
		}
		if f.Default != nil {
			inv.flags[f.Name] = f.Default
		}
	}
	return inv, nil
}

func (a *App) isGroup(path []string) bool { return len(a.groupVerbs(path)) > 0 }

func (a *App) groupVerbs(path []string) []string {
	prefix := strings.Join(path, " ") + " "
	var verbs []string
	for _, c := range a.Commands() {
		if strings.HasPrefix(c.Name, prefix) {
			verbs = append(verbs, strings.TrimPrefix(c.Name, prefix))
		}
	}
	return verbs
}

func (a *App) suggestCommand(name string) string {
	best, bestDist := "", 1<<30
	for _, c := range a.Commands() {
		if c.Hidden {
			continue
		}
		if d := distance(name, c.Name); d < bestDist {
			best, bestDist = c.Name, d
		}
	}
	if best != "" && bestDist <= 3 {
		return "did you mean \"a2h " + best + "\"? run a2h --help to list commands"
	}
	return "run a2h --help to list commands"
}

func suggestFlag(name string, known map[string]Flag) string {
	names := make([]string, 0, len(known))
	for n := range known {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if distance(name, n) <= 2 {
			return "did you mean --" + n + "?"
		}
	}
	return "run the command with --help to list its flags"
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// distance is the Levenshtein edit distance.
func distance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}
