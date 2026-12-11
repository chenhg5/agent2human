package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/adapter/sqlite"
	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/domain"
)

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

type result struct {
	code   int
	stdout string
	stderr string
}

// run executes a2h with A2H_HOME in a temp dir and no HOME, so tests never
// touch the caller's home directory.
func run(t *testing.T, home string, args ...string) result {
	t.Helper()
	var out, errOut bytes.Buffer
	env := map[string]string{"A2H_HOME": home}
	a := &App{Stdout: &out, Stderr: &errOut, Getenv: func(k string) string { return env[k] }, Stores: sqlite.Factory{}}
	code := a.Run(args)
	return result{code, out.String(), errOut.String()}
}

func decode(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("not valid JSON: %v\n%s", err, s)
	}
	return m
}

// assertError checks the exit code and the exact error JSON shape on stderr.
func assertError(t *testing.T, r result, exit int, code string) map[string]any {
	t.Helper()
	if r.code != exit {
		t.Fatalf("exit %d, want %d\nstdout: %s\nstderr: %s", r.code, exit, r.stdout, r.stderr)
	}
	if r.stdout != "" {
		t.Fatalf("stdout must be empty on error, got %q", r.stdout)
	}
	e := decode(t, r.stderr)
	keys := make([]string, 0, len(e))
	for k := range e {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) == 6 && keys[0] == "details" {
		keys = keys[1:] // details is the one optional key
	}
	if want := []string{"error", "input", "message", "retryable", "suggestion"}; !reflect.DeepEqual(keys, want) {
		t.Fatalf("error keys %v, want %v", keys, want)
	}
	if e["error"] != code {
		t.Fatalf("error code %v, want %s", e["error"], code)
	}
	if e["message"] == "" || e["suggestion"] == "" {
		t.Fatalf("message and suggestion must be set: %v", e)
	}
	if _, ok := e["input"].(map[string]any)["argv"]; !ok {
		t.Fatalf("input.argv missing: %v", e["input"])
	}
	return e
}

func TestUsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
		code string
	}{
		{"unknown command", []string{"nope"}, "unknown_command"},
		{"unknown flag", []string{"init", "--bogus"}, "unknown_flag"},
		{"short flag", []string{"init", "-f"}, "short_flag"},
		{"positional arg", []string{"init", "now"}, "unexpected_argument"},
		{"missing value", []string{"version", "--format"}, "missing_flag_value"},
		{"bad enum", []string{"version", "--format", "xml"}, "invalid_flag_value"},
		{"bad bool", []string{"init", "--force=maybe"}, "invalid_flag_value"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertError(t, run(t, t.TempDir(), tc.args...), ExitUsage, tc.code)
		})
	}
}

func TestUnknownCommandSuggestsNearest(t *testing.T) {
	e := assertError(t, run(t, t.TempDir(), "versoin"), ExitUsage, "unknown_command")
	if !strings.Contains(e["suggestion"].(string), "a2h version") {
		t.Fatalf("suggestion %q should name a2h version", e["suggestion"])
	}
}

func TestNonTTYOutputIsJSON(t *testing.T) {
	r := run(t, t.TempDir(), "version")
	if r.code != ExitOK || r.stderr != "" {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	v := decode(t, r.stdout)
	for _, k := range []string{"version", "go", "schema_version", "policy_format"} {
		if _, ok := v[k]; !ok {
			t.Fatalf("version output lacks %q: %v", k, v)
		}
	}
}

func TestTextFormat(t *testing.T) {
	r := run(t, t.TempDir(), "version", "--format", "text")
	if r.code != ExitOK || !strings.Contains(r.stdout, "schema_version: ") || strings.Contains(r.stdout, "{") {
		t.Fatalf("text output: exit %d\n%s", r.code, r.stdout)
	}
	if strings.Contains(r.stdout, "\x1b[") {
		t.Fatal("text output must not contain ANSI escapes")
	}
}

func TestSchemaListsEveryCommand(t *testing.T) {
	a := &App{Getenv: func(string) string { return "" }}
	r := run(t, t.TempDir(), "schema")
	if r.code != ExitOK {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	var s struct {
		Commands []struct {
			Name     string
			Examples []Example
			Flags    []Flag
			Mutates  bool
		}
		ExitCodes   []ExitCode `json:"exit_codes"`
		GlobalFlags []Flag     `json:"global_flags"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &s); err != nil {
		t.Fatal(err)
	}
	visible := 0
	for _, c := range a.Commands() {
		if !c.Hidden {
			visible++
		}
	}
	if len(s.Commands) != visible {
		t.Fatalf("schema has %d commands, table has %d visible", len(s.Commands), visible)
	}
	if len(s.ExitCodes) != len(ExitCodes) || len(s.GlobalFlags) != len(GlobalFlags) {
		t.Fatal("schema must list all exit codes and global flags")
	}
	for _, c := range s.Commands {
		if len(c.Examples) == 0 {
			t.Errorf("%s: no examples", c.Name)
		}
		hasDryRun := false
		for _, f := range c.Flags {
			hasDryRun = hasDryRun || f.Name == "dry-run"
		}
		if c.Mutates != hasDryRun {
			t.Errorf("%s: mutates=%v but dry-run flag=%v", c.Name, c.Mutates, hasDryRun)
		}
	}
}

func TestSchemaOneCommand(t *testing.T) {
	r := run(t, t.TempDir(), "schema", "init")
	if r.code != ExitOK {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	if c := decode(t, r.stdout); c["name"] != "init" {
		t.Fatalf("got %v", c["name"])
	}
	assertError(t, run(t, t.TempDir(), "schema", "nope"), ExitNotFound, "command_not_found")
}

func TestHelp(t *testing.T) {
	a := &App{Getenv: func(string) string { return "" }}
	pages := [][]string{{}, {"--help"}}
	for _, c := range a.Commands() {
		pages = append(pages, append(strings.Fields(c.Name), "--help"))
	}
	for _, args := range pages {
		r := run(t, t.TempDir(), args...)
		if r.code != ExitOK || r.stderr != "" {
			t.Fatalf("%v: exit %d, stderr %q", args, r.code, r.stderr)
		}
		lines := strings.Split(strings.TrimRight(r.stdout, "\n"), "\n")
		if len(lines) > 50 {
			t.Errorf("%v: help has %d lines, limit is 50", args, len(lines))
		}
		ex := strings.Index(r.stdout, "Examples:")
		fl := strings.Index(r.stdout, "lags:")
		if ex < 0 || (fl >= 0 && fl < ex) {
			t.Errorf("%v: examples must come first\n%s", args, r.stdout)
		}
	}
}

func TestInitLifecycle(t *testing.T) {
	home := filepath.Join(t.TempDir(), "a2h")
	db := filepath.Join(home, app.DBFile)

	// Dry run on a fresh home: exit 10, structured diff, nothing written.
	r := run(t, home, "init", "--dry-run")
	if r.code != ExitDryRun {
		t.Fatalf("dry-run exit %d: %s", r.code, r.stderr)
	}
	plan := decode(t, r.stdout)
	if plan["dry_run"] != true || len(plan["changes"].([]any)) == 0 {
		t.Fatalf("dry-run output: %v", plan)
	}
	if exists(home) {
		t.Fatal("dry-run created the home directory")
	}

	// First init.
	r = run(t, home, "init")
	if r.code != ExitOK {
		t.Fatalf("init exit %d: %s", r.code, r.stderr)
	}
	out := decode(t, r.stdout)
	if out["database"] != db || out["schema_version"].(float64) < 1 {
		t.Fatalf("init output: %v", out)
	}
	if fi, err := os.Stat(home); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("home permissions: %v %v", fi, err)
	}

	// Second init: conflict.
	assertError(t, run(t, home, "init"), ExitConflict, "already_initialized")
	// Dry run on an initialized home without --force is also a conflict.
	assertError(t, run(t, home, "init", "--dry-run"), ExitConflict, "already_initialized")

	// --force --dry-run previews a replace.
	r = run(t, home, "init", "--force", "--dry-run")
	if r.code != ExitDryRun || !strings.Contains(r.stdout, `"replace"`) {
		t.Fatalf("force dry-run: exit %d\n%s", r.code, r.stdout)
	}
	// --force recreates.
	if r = run(t, home, "init", "--force"); r.code != ExitOK {
		t.Fatalf("init --force exit %d: %s", r.code, r.stderr)
	}
}

func TestInitWithoutHome(t *testing.T) {
	var out, errOut bytes.Buffer
	a := &App{Stdout: &out, Stderr: &errOut, Getenv: func(string) string { return "" }, Stores: sqlite.Factory{}}
	assertError(t, result{a.Run([]string{"init"}), out.String(), errOut.String()}, ExitError, "no_home")
}

func TestHelpWithoutCommandNeverHangs(t *testing.T) {
	// No args prints root help and exits 0 without reading stdin.
	if r := run(t, t.TempDir()); r.code != ExitOK || !strings.Contains(r.stdout, "Commands:") {
		t.Fatalf("exit %d\n%s", r.code, r.stdout)
	}
}

func TestExitCodesAreUniqueAndSorted(t *testing.T) {
	for i := 1; i < len(ExitCodes); i++ {
		if ExitCodes[i].Code <= ExitCodes[i-1].Code {
			t.Fatalf("exit codes not strictly ascending at %v", ExitCodes[i])
		}
	}
}

func TestShortHelpAndHelpCommand(t *testing.T) {
	home := t.TempDir()
	for _, args := range [][]string{{"-h"}, {"help"}, {"init", "-h"}, {"help", "init"}, {"help", "policy", "apply"}, {"help", "policy"}, {"policy", "apply", "-h"}} {
		r := run(t, home, args...)
		if r.code != ExitOK || r.stderr != "" || !strings.HasPrefix(r.stdout, "a2h") {
			t.Fatalf("%v: exit %d stderr %q\n%s", args, r.code, r.stderr, r.stdout)
		}
	}
	if a, b := run(t, home, "help", "init").stdout, run(t, home, "init", "--help").stdout; a != b {
		t.Fatal("a2h help init and a2h init --help differ")
	}
	if a, b := run(t, home, "-h").stdout, run(t, home, "--help").stdout; a != b {
		t.Fatal("-h and --help differ")
	}
	assertError(t, run(t, home, "help", "nope"), ExitUsage, "unknown_command")
	assertError(t, run(t, home, "init", "-f"), ExitUsage, "short_flag")
}

func TestRedactArgv(t *testing.T) {
	masks := map[string]func(string) string{"token-file": func(string) string { return "***" }, "identity": domain.MaskArg}
	got := redactArgv([]string{"x", "--token-file", "/secret", "--token-file=/s2", "--file", "a.yaml", "--token-file",
		"--identity", "phone:138 0000 0000", "--identity=email:Zhang@Example.com", "--identity", "phone:12345678901x", "--identity", "lark_union_id:on_1"}, masks)
	want := []string{"x", "--token-file", "***", "--token-file=***", "--file", "a.yaml", "--token-file",
		"--identity", "phone:+86138****0000", "--identity=email:z***@example.com", "--identity", "phone:***", "--identity", "lark_union_id:on_1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestSensitiveFlagIsMaskedInErrors(t *testing.T) {
	var out, errOut bytes.Buffer
	a := &App{Stdout: &out, Stderr: &errOut, Getenv: func(string) string { return "" }, Stores: sqlite.Factory{}}
	a.Commands() // build the table, then add a command with a sensitive flag
	a.commands = append(a.commands, &Command{Name: "probe", Summary: "s", Examples: []Example{{"a2h probe", ""}},
		Flags: []Flag{{Name: "secret", Type: FlagString, Sensitive: true, Description: "d"}},
		Run: func(*Context) (any, error) {
			return nil, &Error{Code: "boom", Message: "m", Suggestion: "s", Exit: ExitError}
		}})
	a.Run([]string{"probe", "--secret", "hunter2"})
	if strings.Contains(errOut.String(), "hunter2") || !strings.Contains(errOut.String(), `"***"`) {
		t.Fatalf("secret not masked: %s", errOut.String())
	}
}

func TestDatabaseIsOwnerOnly(t *testing.T) {
	home := t.TempDir()
	run(t, home, "init")
	fi, err := os.Stat(filepath.Join(home, app.DBFile))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("a2h.db mode %v, want 0600 (%v)", fi.Mode().Perm(), err)
	}
	// An existing world-readable database is tightened when opened.
	os.Chmod(filepath.Join(home, app.DBFile), 0o644)
	run(t, home, "policy", "export")
	if fi, _ := os.Stat(filepath.Join(home, app.DBFile)); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode after open %v, want 0600", fi.Mode().Perm())
	}
}
