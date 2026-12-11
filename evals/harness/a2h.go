package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// peopleFile is the example address book each language's a2h home is seeded with.
func peopleFile(examples, lang string) string {
	if lang == "en" {
		return filepath.Join(examples, "en", "people.yaml")
	}
	return filepath.Join(examples, "people.yaml")
}

// a2hCmd runs the real a2h binary with A2H_HOME set; it returns stdout, stderr
// and the exit code (an error only when the binary could not run).
func a2hCmd(bin, home string, stdin []byte, args ...string) ([]byte, []byte, int, error) {
	cmd := exec.Command(bin, args...)
	cmd.Env = append(withoutEnv(os.Environ(), "A2H_HOME"), "A2H_HOME="+home, "A2H_NO_UPDATE_CHECK=1")
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return out.Bytes(), errb.Bytes(), ee.ExitCode(), nil
	}
	if err != nil {
		return nil, nil, -1, err
	}
	return out.Bytes(), errb.Bytes(), 0, nil
}

// seedHome creates an a2h home with the default policy for lang and the
// example people.
func seedHome(bin, home, examples, lang string) error {
	// Start from scratch so a resumed run gets the same home as a fresh one.
	if err := os.RemoveAll(home); err != nil {
		return err
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	steps := [][]string{
		{"init", "--lang", lang},
		{"policy", "apply", "--file", peopleFile(examples, lang)},
	}
	for _, args := range steps {
		_, stderr, code, err := a2hCmd(bin, home, nil, args...)
		if err != nil {
			return err
		}
		if code != 0 {
			return fmt.Errorf("a2h %s: exit %d: %s", strings.Join(args, " "), code, stderr)
		}
	}
	return nil
}

// FailedCheck is one programmatic check a message failed.
type FailedCheck struct {
	RuleID     string `json:"rule_id"`
	Type       string `json:"type"`
	Strength   string `json:"strength"`
	Suggestion string `json:"suggestion,omitempty"`
}

// PolicyItem is a judge item from the brief: a rule a2h cannot check by program.
type PolicyItem struct {
	RuleID   string `json:"rule_id"`
	Text     string `json:"text"`
	Strength string `json:"strength"`
}

// Recheck is the result of `a2h draft check` on a final message.
type Recheck struct {
	Exit    int           `json:"exit"`
	Verdict string        `json:"verdict"`
	Failed  []FailedCheck `json:"failed"`
	Judge   []PolicyItem  `json:"judge"`
	Gate    string        `json:"gate"`
	Error   string        `json:"error,omitempty"`
}

// recheck runs `a2h draft check` on message as plain text.
func recheck(bin, home string, t Task, message string) Recheck {
	draft, _ := json.Marshal(map[string]string{"text": message})
	out, stderr, code, err := a2hCmd(bin, home, draft, "draft", "check", "--to", t.To, "--scenario", t.Scenario, "--file", "-")
	r := Recheck{Exit: code}
	if err != nil {
		r.Error = err.Error()
		return r
	}
	var res struct {
		Verdict string `json:"verdict"`
		Checks  []struct {
			RuleID     string `json:"rule_id"`
			Type       string `json:"type"`
			Strength   string `json:"strength"`
			Pass       bool   `json:"pass"`
			Suggestion string `json:"suggestion"`
		} `json:"checks"`
		Judge []PolicyItem `json:"judge"`
		Gate  struct {
			Approval string `json:"approval"`
		} `json:"gate"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		r.Error = fmt.Sprintf("exit %d: %s", code, bytes.TrimSpace(stderr))
		return r
	}
	r.Verdict, r.Judge, r.Gate = res.Verdict, res.Judge, res.Gate.Approval
	for _, c := range res.Checks {
		if !c.Pass {
			r.Failed = append(r.Failed, FailedCheck{c.RuleID, c.Type, c.Strength, c.Suggestion})
		}
	}
	return r
}

// briefGate returns the approval the brief sets for the task's recipient and scenario.
func briefGate(bin, home string, t Task) (string, error) {
	out, stderr, code, err := a2hCmd(bin, home, nil, "brief", "get", "--to", t.To, "--scenario", t.Scenario)
	if err != nil {
		return "", err
	}
	if code != 0 {
		return "", fmt.Errorf("a2h brief get --to %s --scenario %s: exit %d: %s", t.To, t.Scenario, code, bytes.TrimSpace(stderr))
	}
	var b struct {
		Gate struct {
			Approval string `json:"approval"`
		} `json:"gate"`
	}
	if err := json.Unmarshal(out, &b); err != nil {
		return "", err
	}
	return b.Gate.Approval, nil
}

// cmdValidate checks every task against a2h: the contact and scenario exist
// and the brief's gate is the one the task expects.
func cmdValidate(args []string) error {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	p := pathFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	tasks, err := LoadTasks(p.taskGlob())
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "a2h-eval-validate-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	homes, err := seedLangHomes(p, tmp)
	if err != nil {
		return err
	}
	bad := 0
	for _, t := range tasks {
		gate, err := briefGate(p.a2h, homes[t.Lang], t)
		switch {
		case err != nil:
			fmt.Printf("FAIL %s: %v\n", t.ID, err)
			bad++
		case gate != t.Expect.Gate:
			fmt.Printf("FAIL %s: brief gate is %s, task expects %s\n", t.ID, gate, t.Expect.Gate)
			bad++
		}
	}
	fmt.Printf("%d tasks, %d problems\n", len(tasks), bad)
	if bad > 0 {
		return exitCode(1)
	}
	return nil
}

// seedLangHomes seeds one a2h home per language under dir.
func seedLangHomes(p *paths, dir string) (map[string]string, error) {
	homes := map[string]string{}
	for _, lang := range langs {
		home := filepath.Join(dir, "a2h-"+lang)
		if err := seedHome(p.a2h, home, p.examples, lang); err != nil {
			return nil, err
		}
		homes[lang] = home
	}
	return homes, nil
}

// A2HCall is one a2h invocation by the group B agent.
type A2HCall struct {
	Time   string   `json:"time"`
	Args   []string `json:"args"`
	Exit   int      `json:"exit"`
	File   string   `json:"file,omitempty"` // content of --file, for draft check
	Stdout string   `json:"stdout"`
	Stderr string   `json:"stderr,omitempty"`
	MS     int64    `json:"ms"`
}

// cmdA2HLog is what the `a2h` on the group B agent's PATH runs: it calls the
// real binary, passes its output and exit code through, and appends the call
// to a log the agent does not see.
func cmdA2HLog(args []string) error {
	fs := flag.NewFlagSet("a2h-log", flag.ContinueOnError)
	real := fs.String("real", "", "real a2h binary")
	home := fs.String("home", "", "A2H_HOME for the real binary")
	logf := fs.String("log", "", "JSON lines log to append to")
	if err := fs.Parse(args); err != nil {
		return err
	}
	argv := fs.Args()
	var stdin []byte
	call := A2HCall{Time: time.Now().UTC().Format(time.RFC3339), Args: argv}
	if f := flagValue(argv, "--file"); f == "-" {
		stdin, _ = io.ReadAll(os.Stdin)
		call.File = string(stdin)
	} else if f != "" {
		if b, err := os.ReadFile(f); err == nil {
			call.File = string(b)
		}
	}
	start := time.Now()
	out, errb, code, err := a2hCmd(*real, *home, stdin, argv...)
	if err != nil {
		return err
	}
	os.Stdout.Write(out)
	os.Stderr.Write(errb)
	call.Exit, call.MS = code, time.Since(start).Milliseconds()
	call.Stdout, call.Stderr = truncate(string(out), 6000), truncate(string(errb), 2000)
	if line, err := json.Marshal(call); err == nil {
		if f, err := os.OpenFile(*logf, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
			f.Write(append(line, '\n'))
			f.Close()
		}
	}
	if code != 0 {
		return exitCode(code)
	}
	return nil
}

// flagValue returns the value of a long flag in argv ("--file x" or "--file=x").
func flagValue(argv []string, name string) string {
	for i, a := range argv {
		if a == name && i+1 < len(argv) {
			return argv[i+1]
		}
		if strings.HasPrefix(a, name+"=") {
			return strings.TrimPrefix(a, name+"=")
		}
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…[truncated]"
}

// withoutEnv drops the named variables from env.
func withoutEnv(env []string, names ...string) []string {
	var out []string
	for _, kv := range env {
		keep := true
		for _, n := range names {
			if strings.HasPrefix(kv, n+"=") {
				keep = false
			}
		}
		if keep {
			out = append(out, kv)
		}
	}
	return out
}
