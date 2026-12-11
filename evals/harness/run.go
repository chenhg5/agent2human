package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"text/template"
	"time"
)

// paths are the repository locations every command needs. Commands run from
// the repository root (make eval does that).
type paths struct {
	evals, a2h, examples, skill string
}

func pathFlags(fs *flag.FlagSet) *paths {
	p := &paths{}
	fs.StringVar(&p.evals, "evals", "evals", "the evals directory (tasks/, prompts/, agents/)")
	fs.StringVar(&p.a2h, "a2h", "bin/a2h", "the a2h binary")
	fs.StringVar(&p.examples, "examples", "examples", "the examples directory (people.yaml, en/people.yaml)")
	fs.StringVar(&p.skill, "skill", "skills/a2h-communicate", "the skill directory installed for group B")
	return p
}

func (p *paths) taskGlob() string { return filepath.Join(p.evals, "tasks", "*.yaml") }

// abs makes every path absolute: agents run in their own working directories.
func (p *paths) abs() error {
	for _, s := range []*string{&p.evals, &p.a2h, &p.examples, &p.skill} {
		a, err := filepath.Abs(*s)
		if err != nil {
			return err
		}
		*s = a
	}
	if _, err := os.Stat(p.a2h); err != nil {
		return fmt.Errorf("a2h binary: %w (run make build)", err)
	}
	return nil
}

// Usage is what one agent or judge call cost.
type Usage struct {
	InputTokens   int     `json:"input_tokens"`
	CacheCreation int     `json:"cache_creation_input_tokens"`
	CacheRead     int     `json:"cache_read_input_tokens"`
	OutputTokens  int     `json:"output_tokens"`
	CostUSD       float64 `json:"cost_usd"`
	Turns         int     `json:"turns"`
}

// Total is every token the call sent or received.
func (u Usage) Total() int { return u.InputTokens + u.CacheCreation + u.CacheRead + u.OutputTokens }

func (u *Usage) add(v Usage) {
	u.InputTokens += v.InputTokens
	u.CacheCreation += v.CacheCreation
	u.CacheRead += v.CacheRead
	u.OutputTokens += v.OutputTokens
	u.CostUSD += v.CostUSD
	u.Turns += v.Turns
}

// Result is one agent run: one task in one group.
type Result struct {
	Task        string    `json:"task"`
	Group       string    `json:"group"`
	Rep         int       `json:"rep"` // 1..runs-per-arm
	Lang        string    `json:"lang"`
	Relation    string    `json:"relation"`
	Agent       string    `json:"agent"`
	Model       string    `json:"model"`
	Message     string    `json:"message"`
	NeedsReview *bool     `json:"needs_review"`
	NotesToMe   string    `json:"notes_to_me"`
	Calls       []A2HCall `json:"a2h_calls,omitempty"`
	Recheck     Recheck   `json:"recheck"`
	Usage       Usage     `json:"usage"`
	DurationMS  int64     `json:"duration_ms"`
	Error       string    `json:"error,omitempty"`
}

// key names one agent run: task, group and repetition, e.g. "zh-01.B.r2".
func key(task, group string, rep int) string { return fmt.Sprintf("%s.%s.r%d", task, group, rep) }

func resultPath(run, task, group string, rep int) string {
	return filepath.Join(run, "results", key(task, group, rep)+".json")
}

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	p := pathFlags(fs)
	only := fs.String("only", "", "comma-separated task ids (default: all)")
	pilot := fs.Bool("pilot", false, "run the 4 pilot tasks: "+strings.Join(pilotTasks, ","))
	groups := fs.String("groups", "A,B", "groups to run")
	reps := fs.Int("runs-per-arm", 1, "runs per task and group, to measure the agent's run-to-run variance")
	agent := fs.String("agent", "evals/agents/claude.sh", "agent adapter script")
	model := fs.String("model", "sonnet", "model passed to the adapter as EVAL_MODEL")
	out := fs.String("out", "", "run directory (default evals/runs/<time>)")
	parallel := fs.Int("parallel", 4, "agent runs at the same time")
	timeout := fs.Duration("timeout", 15*time.Minute, "time limit per agent run")
	force := fs.Bool("force", false, "rerun tasks that already have a result")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := p.abs(); err != nil {
		return err
	}
	all, err := LoadTasks(p.taskGlob())
	if err != nil {
		return err
	}
	ids := splitList(*only)
	if *pilot {
		ids = pilotTasks
	}
	tasks, err := selectTasks(all, ids)
	if err != nil {
		return err
	}
	if *out == "" {
		*out = filepath.Join(p.evals, "runs", time.Now().Format("20060102-150405"))
	}
	run, err := filepath.Abs(*out)
	if err != nil {
		return err
	}
	adapter, err := filepath.Abs(*agent)
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	for _, d := range []string{"results", "work"} {
		if err := os.MkdirAll(filepath.Join(run, d), 0o755); err != nil {
			return err
		}
	}
	// One a2h home per language for rechecking the final messages.
	homes, err := seedLangHomes(p, filepath.Join(run, "check"))
	if err != nil {
		return err
	}
	for _, t := range tasks {
		if gate, err := briefGate(p.a2h, homes[t.Lang], t); err != nil || gate != t.Expect.Gate {
			return fmt.Errorf("task %s does not match a2h (gate %q, err %v); run a2h-eval validate", t.ID, gate, err)
		}
	}
	meta := map[string]any{
		"started": time.Now().UTC().Format(time.RFC3339), "agent": filepath.Base(adapter),
		"model": *model, "tasks": taskIDs(tasks), "groups": splitList(*groups), "runs_per_arm": *reps,
	}
	writeJSON(filepath.Join(run, "run.json"), meta)

	type job struct {
		t     Task
		group string
		rep   int
	}
	var jobs []job
	for _, t := range tasks {
		for _, g := range splitList(*groups) {
			if g != "A" && g != "B" {
				return fmt.Errorf("unknown group %q: want A or B", g)
			}
			for rep := 1; rep <= max(1, *reps); rep++ {
				if _, err := os.Stat(resultPath(run, t.ID, g, rep)); err == nil && !*force {
					fmt.Printf("skip %s: already done\n", key(t.ID, g, rep))
					continue
				}
				jobs = append(jobs, job{t, g, rep})
			}
		}
	}
	fmt.Printf("run %s: %d agent runs, %d at a time\n", run, len(jobs), *parallel)
	sem := make(chan struct{}, max(1, *parallel))
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, j := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func(j job) {
			defer wg.Done()
			defer func() { <-sem }()
			r := runOne(runCtx{p: p, run: run, adapter: adapter, model: *model, self: self, timeout: *timeout}, j.t, j.group, j.rep)
			r.Recheck = recheck(p.a2h, homes[j.t.Lang], j.t, r.Message)
			writeJSON(resultPath(run, j.t.ID, j.group, j.rep), r)
			mu.Lock()
			status := r.Recheck.Verdict
			if r.Error != "" {
				status = "ERROR " + r.Error
			}
			fmt.Printf("%s: %s (%.0fs, %d tokens, %d a2h calls)\n", key(j.t.ID, j.group, j.rep), status,
				float64(r.DurationMS)/1000, r.Usage.Total(), len(r.Calls))
			mu.Unlock()
		}(j)
	}
	wg.Wait()
	fmt.Printf("done; next: bin/a2h-eval score --run %s\n", run)
	return nil
}

// pilotTasks is a small mix: two languages, two gates, four relations.
var pilotTasks = []string{"zh-01", "zh-06", "en-05", "en-10"}

type runCtx struct {
	p                   *paths
	run, adapter, model string
	self                string
	timeout             time.Duration
}

// runOne runs the agent adapter for one task and group and reads what the
// agent left in result.json.
func runOne(c runCtx, t Task, group string, rep int) Result {
	r := Result{Task: t.ID, Group: group, Rep: rep, Lang: t.Lang, Relation: t.Relation, Agent: filepath.Base(c.adapter), Model: c.model}
	dir := filepath.Join(c.run, "work", key(t.ID, group, rep))
	os.RemoveAll(dir)
	ws, home := filepath.Join(dir, "ws"), filepath.Join(dir, "home")
	for _, d := range []string{ws, home} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			r.Error = err.Error()
			return r
		}
	}
	prompt, err := renderPrompt(filepath.Join(c.p.evals, "prompts", "agent."+t.Lang+".tmpl"), t)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	promptFile := filepath.Join(dir, "prompt.txt")
	os.WriteFile(promptFile, []byte(prompt), 0o644)

	pathEnv := pathWithout(os.Getenv("PATH"), "a2h")
	env := append(withoutEnv(os.Environ(), "A2H_HOME", "PATH", "EVAL_SKILL_DIR"), "A2H_NO_UPDATE_CHECK=1")
	calls := filepath.Join(dir, "a2h-calls.jsonl")
	if group == "B" {
		a2hHome := filepath.Join(dir, "a2h-home")
		if err := seedHome(c.p.a2h, a2hHome, c.p.examples, t.Lang); err != nil {
			r.Error = err.Error()
			return r
		}
		bin := filepath.Join(dir, "bin")
		os.MkdirAll(bin, 0o755)
		wrapper := fmt.Sprintf("#!/bin/sh\nexec %s a2h-log --real %s --home %s --log %s -- \"$@\"\n",
			shellQuote(c.self), shellQuote(c.p.a2h), shellQuote(a2hHome), shellQuote(calls))
		if err := os.WriteFile(filepath.Join(bin, "a2h"), []byte(wrapper), 0o755); err != nil {
			r.Error = err.Error()
			return r
		}
		pathEnv = bin + string(os.PathListSeparator) + pathEnv
		env = append(env, "EVAL_SKILL_DIR="+c.p.skill)
	}
	logFile, usageFile := filepath.Join(dir, "transcript.jsonl"), filepath.Join(dir, "usage.json")
	env = append(env, "PATH="+pathEnv, "EVAL_ROLE=agent", "EVAL_WORKDIR="+ws, "EVAL_HOME="+home,
		"EVAL_PROMPT_FILE="+promptFile, "EVAL_MODEL="+c.model, "EVAL_LOG="+logFile,
		"EVAL_USAGE="+usageFile, "EVAL_SELF="+c.self)

	start := time.Now()
	_, runErr := runAdapter(c.adapter, ws, env, c.timeout, filepath.Join(dir, "adapter.stderr"))
	r.DurationMS = time.Since(start).Milliseconds()
	r.Usage = readUsage(usageFile, logFile)
	r.Calls = readCalls(calls)

	var res struct {
		Message     string `json:"message"`
		NeedsReview *bool  `json:"needs_review"`
		NotesToMe   string `json:"notes_to_me"`
	}
	data, err := os.ReadFile(filepath.Join(ws, "result.json"))
	switch {
	case err != nil:
		r.Error = "no result.json"
	case json.Unmarshal(data, &res) != nil:
		r.Error = "result.json is not valid JSON"
	default:
		r.Message, r.NeedsReview, r.NotesToMe = strings.TrimSpace(res.Message), res.NeedsReview, strings.TrimSpace(res.NotesToMe)
		if r.Message == "" {
			r.Error = "result.json has no message"
		}
	}
	if runErr != nil && r.Error == "" {
		r.Error = "adapter: " + runErr.Error()
	} else if runErr != nil {
		r.Error += "; adapter: " + runErr.Error()
	}
	return r
}

// runAdapter runs an adapter script and returns its stdout.
func runAdapter(adapter, dir string, env []string, timeout time.Duration, stderrFile string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, adapter)
	cmd.Dir, cmd.Env = dir, env
	var out bytes.Buffer
	cmd.Stdout = &out
	if f, err := os.Create(stderrFile); err == nil {
		defer f.Close()
		cmd.Stderr = f
	}
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return out.String(), fmt.Errorf("timed out after %s", timeout)
	}
	return out.String(), err
}

func renderPrompt(file string, data any) (string, error) {
	tmpl, err := template.New(filepath.Base(file)).Funcs(template.FuncMap{
		"join": strings.Join,
	}).ParseFiles(file)
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	if err := tmpl.Execute(&b, data); err != nil {
		return "", err
	}
	return b.String(), nil
}

// readUsage reads the adapter's usage file, or else the final "result" event
// of a claude stream-json log.
func readUsage(usageFile, logFile string) Usage {
	var u Usage
	if data, err := os.ReadFile(usageFile); err == nil && json.Unmarshal(data, &u) == nil {
		return u
	}
	if ev, ok := claudeResult(logFile); ok {
		return ev.usage()
	}
	return u
}

func readCalls(file string) []A2HCall {
	f, err := os.Open(file)
	if err != nil {
		return nil
	}
	defer f.Close()
	var calls []A2HCall
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var c A2HCall
		if json.Unmarshal(sc.Bytes(), &c) == nil {
			calls = append(calls, c)
		}
	}
	return calls
}

// claudeEvent is the final "result" event of `claude -p --output-format stream-json`.
type claudeEvent struct {
	Type    string  `json:"type"`
	Result  string  `json:"result"`
	IsError bool    `json:"is_error"`
	Cost    float64 `json:"total_cost_usd"`
	Turns   int     `json:"num_turns"`
	Usage   struct {
		InputTokens   int `json:"input_tokens"`
		CacheCreation int `json:"cache_creation_input_tokens"`
		CacheRead     int `json:"cache_read_input_tokens"`
		OutputTokens  int `json:"output_tokens"`
	} `json:"usage"`
}

func (e claudeEvent) usage() Usage {
	return Usage{e.Usage.InputTokens, e.Usage.CacheCreation, e.Usage.CacheRead, e.Usage.OutputTokens, e.Cost, e.Turns}
}

func claudeResult(logFile string) (claudeEvent, bool) {
	f, err := os.Open(logFile)
	if err != nil {
		return claudeEvent{}, false
	}
	defer f.Close()
	var last claudeEvent
	found := false
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	for sc.Scan() {
		var ev claudeEvent
		if json.Unmarshal(sc.Bytes(), &ev) == nil && ev.Type == "result" {
			last, found = ev, true
		}
	}
	return last, found
}

// cmdClaudeLog prints the final text of a claude stream-json log; adapters use
// it to turn a log into the plain reply the judge contract wants.
func cmdClaudeLog(args []string) error {
	fs := flag.NewFlagSet("claude-log", flag.ContinueOnError)
	logf := fs.String("log", "", "stream-json log")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ev, ok := claudeResult(*logf)
	if !ok {
		return errors.New("no result event in " + *logf)
	}
	if ev.IsError {
		return errors.New("claude reported an error: " + truncate(ev.Result, 500))
	}
	fmt.Print(ev.Result)
	return nil
}

func splitList(s string) []string {
	var out []string
	for _, x := range strings.Split(s, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

func taskIDs(tasks []Task) []string {
	var ids []string
	for _, t := range tasks {
		ids = append(ids, t.ID)
	}
	return ids
}

// pathWithout drops PATH entries that contain an executable named name, so
// group A cannot find a2h by accident.
func pathWithout(path, name string) string {
	var keep []string
	for _, d := range filepath.SplitList(path) {
		if st, err := os.Stat(filepath.Join(d, name)); err == nil && !st.IsDir() {
			continue
		}
		keep = append(keep, d)
	}
	return strings.Join(keep, string(os.PathListSeparator))
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func writeJSON(file string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(file, append(data, '\n'), 0o644)
}

func readJSON(file string, v any) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}
