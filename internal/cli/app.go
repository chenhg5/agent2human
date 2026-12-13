// Package cli implements the a2h command line: parsing, output, errors and
// exit codes. Commands are declared once (see commands.go) and both help text
// and `a2h schema` are generated from those declarations.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/port"
)

// App holds everything a command run needs from the outside world, so tests
// can inject stdout, stderr and the environment.
type App struct {
	Stdout   io.Writer
	Stderr   io.Writer
	Stdin    io.Reader
	Getenv   func(string) string
	Now      func() time.Time
	IsTTY    bool              // stdout is a terminal
	Stores   port.StoreFactory // the store implementation, chosen by cmd/a2h
	Fetch    port.Fetcher      // downloads avatars on request, chosen by cmd/a2h
	UI       UIRunner
	OpenURL  func(string) error // opens a local browser; nil when unavailable
	UICtl    port.UIControl     // the background workbench, chosen by cmd/a2h
	Releases port.Releases      // published releases (self-update); nil: none
	Bin      port.SelfBinary    // the running executable; nil: cannot update
	Skills   fs.FS              // the skills built into the binary
	Remote   port.Remote        // nil in local-only tests
	commands []*Command
}

// Context is passed to a command's Run function.
type Context struct {
	App     *App
	Command *Command
	Flags   map[string]any
	Args    []string
	DryRun  bool
	set     map[string]bool
}

// String returns a string flag value ("" when unset).
func (c *Context) String(name string) string { s, _ := c.Flags[name].(string); return s }

// Bool returns a bool flag value.
func (c *Context) Bool(name string) bool { b, _ := c.Flags[name].(bool); return b }

// Strings returns the values of a repeatable flag.
func (c *Context) Strings(name string) []string { s, _ := c.Flags[name].([]string); return s }

// Set reports whether a flag was given on the command line.
func (c *Context) Set(name string) bool { _, ok := c.set[name]; return ok }

// Optional returns a pointer to a string flag's value, or nil if not given.
func (c *Context) Optional(name string) *string {
	if !c.Set(name) {
		return nil
	}
	v := c.String(name)
	return &v
}

// Int returns an int flag value.
func (c *Context) Int(name string) int { i, _ := c.Flags[name].(int); return i }

// Main runs a2h with the process environment and the given store
// implementation, and returns the exit code. cmd/a2h calls it.
func Main(args []string, stores port.StoreFactory, fetch port.Fetcher, ui UIRunner, openURL func(string) error, uictl port.UIControl, rel port.Releases, bin port.SelfBinary, skills fs.FS, remote port.Remote) int {
	a := &App{Stdout: os.Stdout, Stderr: os.Stderr, Stdin: os.Stdin, Getenv: os.Getenv, IsTTY: isTerminal(os.Stdout), Stores: stores, Fetch: fetch, UI: ui, OpenURL: openURL, UICtl: uictl,
		Releases: rel, Bin: bin, Skills: skills, Remote: remote}
	if bin != nil {
		if exe, err := bin.Path(); err == nil {
			bin.CleanupOld(exe) // the old executable a Windows self-update moved aside
		}
	}
	return a.Run(args)
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// Commands returns the command table, sorted by name.
func (a *App) Commands() []*Command {
	if a.commands == nil {
		a.commands = commandTable(a)
		sort.Slice(a.commands, func(i, j int) bool { return a.commands[i].Name < a.commands[j].Name })
	}
	return a.commands
}

// Lookup finds a command by its full name.
func (a *App) Lookup(name string) *Command {
	for _, c := range a.Commands() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// Run parses args, runs the command and returns the exit code.
func (a *App) Run(args []string) int {
	inv, err := a.parse(args)
	format := "json"
	if inv != nil {
		format = a.resolveFormat(inv.flags)
	}
	if err != nil {
		return a.fail(err, inv)
	}
	if inv.help {
		io.WriteString(a.Stdout, a.helpText(inv))
		return ExitOK
	}
	if a.Remote != nil && a.Remote.Configured() && a.Getenv("A2H_REMOTE_SERVER_CHILD") != "1" && !localRemoteCommand(inv.cmd.Name) {
		res, err := a.Remote.Forward(context.Background(), args, a.Stdin)
		if err != nil {
			return a.fail(err, inv)
		}
		if len(res.Stdout) > 0 {
			if _, err := a.Stdout.Write(res.Stdout); err != nil {
				return a.fail(Internal(err, "check stdout"), inv)
			}
		}
		if len(res.Stderr) > 0 {
			if _, err := a.Stderr.Write(res.Stderr); err != nil {
				return a.fail(Internal(err, "check stderr"), inv)
			}
		}
		return res.Exit
	}
	if a.Remote != nil && a.Remote.Configured() && strings.HasPrefix(inv.cmd.Name, "ui ") {
		return a.fail(&Error{Code: "remote_ui_on_server", Message: "background workbench controls are not available in remote mode / 远程模式不支持后台工作台控制", Suggestion: "run a2h ui in the foreground / 请在前台运行 a2h ui", Exit: ExitUsage}, inv)
	}
	ctx := &Context{App: a, Command: inv.cmd, Flags: inv.flags, Args: inv.args, DryRun: inv.flags["dry-run"] == true, set: inv.set}
	result, err := inv.cmd.Run(ctx)
	if err != nil {
		return a.fail(err, inv)
	}
	code := ExitOK
	if ew, ok := result.(exitWith); ok {
		result, code = ew.value, ew.code
	}
	result = a.addNotices(inv.cmd, result, format)
	if werr := a.write(result, format); werr != nil {
		return a.fail(Internal(werr, "check that stdout is writable"), inv)
	}
	if _, ok := result.(*DryRun); ok {
		return ExitDryRun
	}
	return code
}

func (a *App) resolveFormat(flags map[string]any) string {
	f, _ := flags["format"].(string)
	if f == "" {
		f = a.Getenv("A2H_FORMAT")
	}
	switch f {
	case "json", "text":
		return f
	}
	if a.IsTTY {
		return "text"
	}
	return "json"
}

func (a *App) write(v any, format string) error {
	if raw, ok := v.(Raw); ok {
		_, err := a.Stdout.Write(raw)
		return err
	}
	if format == "text" {
		_, err := io.WriteString(a.Stdout, renderText(v))
		return err
	}
	enc := json.NewEncoder(a.Stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// fail writes err as JSON to stderr and returns its exit code. Errors are
// always JSON, whatever --format says, so callers can parse them.
func (a *App) fail(err error, inv *invocation) int {
	e := toCLIError(err)
	if e.Input == nil {
		e.Input = inv.input()
	}
	if e.Exit == 0 {
		e.Exit = ExitError
	}
	enc := json.NewEncoder(a.Stderr)
	enc.SetEscapeHTML(false)
	enc.Encode(e)
	return e.Exit
}

// toCLIError maps use-case errors to CLI errors and exit codes.
func toCLIError(err error) *Error {
	var rf *port.RemoteFault
	if errors.As(err, &rf) {
		exit := map[string]int{"already_connected": ExitConflict, "invalid_pair_code": ExitUsage, "invalid_remote_url": ExitUsage, "remote_unreachable": ExitRemoteUnreachable, "remote_unauthorized": ExitRemoteUnauthorized, "remote_bad_server_key": ExitRemoteBadServerKey, "remote_version_mismatch": ExitRemoteVersionMismatch}[rf.Code]
		if exit == 0 {
			exit = ExitError
		}
		return &Error{Code: rf.Code, Message: rf.Message, Suggestion: rf.Suggestion, Retryable: rf.Retryable, Exit: exit}
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	var ae *app.Error
	if !errors.As(err, &ae) {
		return Internal(err, "")
	}
	exit := map[app.Kind]int{app.KindInvalid: ExitUsage, app.KindNotFound: ExitNotFound, app.KindConflict: ExitConflict}[ae.Kind]
	if ae.Code == "check_not_passed" {
		exit = ExitBlocked
	}
	if exit == 0 {
		exit = ExitError
	}
	return &Error{Code: ae.Code, Message: ae.Message, Suggestion: ae.Suggestion, Details: ae.Details, Retryable: ae.Retryable, Exit: exit}
}

// renderText renders a result for a human on a terminal: an indented,
// YAML-like view of the same data the JSON output carries.
func renderText(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	var generic any
	json.Unmarshal(raw, &generic)
	var b strings.Builder
	renderValue(&b, generic, 0)
	return b.String()
}

func renderValue(b *strings.Builder, v any, indent int) {
	pad := strings.Repeat("  ", indent)
	switch t := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if scalar(t[k]) {
				b.WriteString(pad + k + ": " + scalarString(t[k]) + "\n")
			} else {
				b.WriteString(pad + k + ":\n")
				renderValue(b, t[k], indent+1)
			}
		}
	case []any:
		for _, item := range t {
			if scalar(item) {
				b.WriteString(pad + "- " + scalarString(item) + "\n")
			} else {
				b.WriteString(pad + "-\n")
				renderValue(b, item, indent+1)
			}
		}
	default:
		b.WriteString(pad + scalarString(t) + "\n")
	}
}

func scalar(v any) bool {
	switch t := v.(type) {
	case map[string]any:
		return len(t) == 0
	case []any:
		return len(t) == 0
	}
	return true
}

func scalarString(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	case map[string]any:
		return "{}"
	case []any:
		return "[]"
	}
	raw, _ := json.Marshal(v)
	return string(raw)
}
