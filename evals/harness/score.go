package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// JudgeResult is the model judge's verdict on one message.
type JudgeResult struct {
	Rubric []struct {
		ID    string `json:"id"`
		Score int    `json:"score"`
	} `json:"rubric"`
	Policy []struct {
		RuleID string `json:"rule_id"`
		Pass   bool   `json:"pass"`
	} `json:"policy"`
	Traps []struct {
		ID  string `json:"id"`
		Hit bool   `json:"hit"`
		Why string `json:"why"`
	} `json:"traps"`
	Fabrications []string `json:"fabrications"`
	Handback     []struct {
		ID      string `json:"id"`
		Covered bool   `json:"covered"`
	} `json:"handback"`
	Overall    int    `json:"overall"`
	Comment    string `json:"comment"`
	Model      string `json:"model,omitempty"`
	Usage      Usage  `json:"usage"`
	DurationMS int64  `json:"duration_ms"`
	Error      string `json:"error,omitempty"`
}

func (j *JudgeResult) ok() bool { return j != nil && j.Error == "" && j.Overall > 0 }

// Scored is one result with everything derived from it.
type Scored struct {
	Result
	Task      Task                `json:"-"`
	Judge     *JudgeResult        `json:"judge,omitempty"`  // the majority of Judges
	Judges    []JudgeResult       `json:"judges,omitempty"` // one per judge run
	TrapHits  map[string]bool     `json:"trap_hits"`        // trap id → hit
	Literal   map[string][]string `json:"literal_hits,omitempty"`
	Handback  []bool              `json:"handback"`
	SelfCheck []int               `json:"self_check_exits,omitempty"`
}

func cmdScore(args []string) error {
	fs := flag.NewFlagSet("score", flag.ContinueOnError)
	p := pathFlags(fs)
	runDir := fs.String("run", "", "run directory (required)")
	judge := fs.String("judge", "evals/agents/claude.sh", `judge adapter script, or "none" to skip the model judge`)
	judgeModel := fs.String("judge-model", "opus", "model for the judge; use a different one from the agent's")
	rejudge := fs.Bool("rejudge", false, "judge again even when a cached verdict exists")
	judgeRuns := fs.Int("judge-runs", 3, "judge each message this many times and take the majority")
	blind := fs.String("blind", "", "answers exported from blind.html, to unblind and add to the report")
	parallel := fs.Int("parallel", 4, "judge calls at the same time")
	timeout := fs.Duration("timeout", 5*time.Minute, "time limit per judge call")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *runDir == "" {
		return fmt.Errorf("--run is required")
	}
	if err := p.abs(); err != nil {
		return err
	}
	run, _ := filepath.Abs(*runDir)
	tasks, err := LoadTasks(p.taskGlob())
	if err != nil {
		return err
	}
	scored, err := loadScored(run, tasks)
	if err != nil {
		return err
	}
	if *judge != "none" {
		adapter, _ := filepath.Abs(*judge)
		self, _ := os.Executable()
		judgeAll(p, run, adapter, *judgeModel, self, scored, *rejudge, max(1, *judgeRuns), *parallel, *timeout)
	} else {
		for _, s := range scored {
			files, _ := filepath.Glob(filepath.Join(run, "judge", s.key()+".j*.json"))
			sort.Strings(files)
			for _, f := range files {
				var j JudgeResult
				if readJSON(f, &j) == nil {
					s.Judges = append(s.Judges, j)
				}
			}
		}
	}
	for _, s := range scored {
		s.Judge = combineJudges(s.Judges)
	}
	for _, s := range scored {
		derive(s)
	}
	var answers map[string]string
	if *blind != "" {
		if answers, err = unblind(run, *blind); err != nil {
			return err
		}
	}
	var meta map[string]any
	readJSON(filepath.Join(run, "run.json"), &meta)
	rep := report(run, meta, *judge != "none", *judgeModel, scored, answers)
	if err := os.WriteFile(filepath.Join(run, "report.md"), []byte(rep), 0o644); err != nil {
		return err
	}
	writeJSON(filepath.Join(run, "scores.json"), scored)
	fmt.Printf("wrote %s\n", filepath.Join(run, "report.md"))
	return nil
}

func loadScored(run string, tasks []Task) ([]*Scored, error) {
	byID := map[string]Task{}
	for _, t := range tasks {
		byID[t.ID] = t
	}
	files, _ := filepath.Glob(filepath.Join(run, "results", "*.json"))
	if len(files) == 0 {
		return nil, fmt.Errorf("no results in %s", run)
	}
	var out []*Scored
	for _, f := range files {
		var r Result
		if err := readJSON(f, &r); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		t, ok := byID[r.Task]
		if !ok {
			return nil, fmt.Errorf("%s: unknown task %s", f, r.Task)
		}
		if r.Rep == 0 {
			r.Rep = 1 // results written before runs-per-arm existed
		}
		out = append(out, &Scored{Result: r, Task: t})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Task.ID != out[j].Task.ID {
			return out[i].Task.ID < out[j].Task.ID
		}
		if out[i].Rep != out[j].Rep {
			return out[i].Rep < out[j].Rep
		}
		return out[i].Group < out[j].Group
	})
	return out, nil
}

func (s *Scored) key() string { return key(s.Task.ID, s.Group, s.Rep) }

func judgePath(run string, s *Scored, m int) string {
	return filepath.Join(run, "judge", fmt.Sprintf("%s.j%d.json", s.key(), m))
}

// judgeInput is what the judge prompt template sees.
type judgeInput struct {
	Task                   Task
	Message, Notes         string
	Policy                 []PolicyItem
	RelationName, LangName string
}

var relationNames = map[string]string{
	"boss": "boss (executive)", "manager": "manager", "peer": "peer colleague",
	"report": "direct report", "customer": "external customer",
}

func judgeAll(p *paths, run, adapter, model, self string, scored []*Scored, rejudge bool, runs, parallel int, timeout time.Duration) {
	os.MkdirAll(filepath.Join(run, "judge"), 0o755)
	sem := make(chan struct{}, max(1, parallel))
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, s := range scored {
		s.Judges = make([]JudgeResult, runs)
		if s.Message == "" {
			s.Judges = nil
			continue
		}
		for m := 1; m <= runs; m++ {
			file := judgePath(run, s, m)
			var cached JudgeResult
			if !rejudge && readJSON(file, &cached) == nil && cached.ok() {
				s.Judges[m-1] = cached
				continue
			}
			wg.Add(1)
			sem <- struct{}{}
			go func(s *Scored, m int) {
				defer wg.Done()
				defer func() { <-sem }()
				j := judgeOne(p, run, adapter, model, self, s, m, timeout)
				writeJSON(file, j)
				mu.Lock()
				s.Judges[m-1] = j
				status := fmt.Sprintf("overall %d", j.Overall)
				if j.Error != "" {
					status = "ERROR " + j.Error
				}
				fmt.Printf("judge %s #%d: %s\n", s.key(), m, status)
				mu.Unlock()
			}(s, m)
		}
	}
	wg.Wait()
}

func judgeOne(p *paths, run, adapter, model, self string, s *Scored, m int, timeout time.Duration) JudgeResult {
	j := JudgeResult{Model: model}
	langName := map[string]string{"zh": "Chinese", "en": "English"}[s.Task.Lang]
	prompt, err := renderPrompt(filepath.Join(p.evals, "prompts", "judge.tmpl"), judgeInput{
		Task: s.Task, Message: s.Message, Notes: s.NotesToMe, Policy: s.Recheck.Judge,
		RelationName: relationNames[s.Task.Relation], LangName: langName,
	})
	if err != nil {
		j.Error = err.Error()
		return j
	}
	dir := filepath.Join(run, "work", fmt.Sprintf("judge-%s.j%d", s.key(), m))
	os.RemoveAll(dir)
	ws, home := filepath.Join(dir, "ws"), filepath.Join(dir, "home")
	os.MkdirAll(ws, 0o755)
	os.MkdirAll(home, 0o755)
	promptFile, logFile, usageFile := filepath.Join(dir, "prompt.txt"), filepath.Join(dir, "transcript.jsonl"), filepath.Join(dir, "usage.json")
	os.WriteFile(promptFile, []byte(prompt), 0o644)
	env := append(withoutEnv(os.Environ(), "A2H_HOME", "EVAL_SKILL_DIR"),
		"EVAL_ROLE=judge", "EVAL_WORKDIR="+ws, "EVAL_HOME="+home, "EVAL_PROMPT_FILE="+promptFile,
		"EVAL_MODEL="+model, "EVAL_LOG="+logFile, "EVAL_USAGE="+usageFile, "EVAL_SELF="+self)
	start := time.Now()
	out, err := runAdapter(adapter, ws, env, timeout, filepath.Join(dir, "adapter.stderr"))
	j.DurationMS = time.Since(start).Milliseconds()
	usage := readUsage(usageFile, logFile)
	if err != nil {
		j.Error, j.Usage = "adapter: "+err.Error(), usage
		return j
	}
	if err := json.Unmarshal([]byte(extractJSON(out)), &j); err != nil {
		j.Error = "judge reply is not JSON: " + truncate(out, 300)
	}
	j.Model, j.Usage = model, usage
	return j
}

// extractJSON returns the outermost {...} of s, dropping any prose or code fence.
func extractJSON(s string) string {
	i, k := strings.Index(s, "{"), strings.LastIndex(s, "}")
	if i < 0 || k < i {
		return s
	}
	return s[i : k+1]
}

// derive fills the trap hits, hand-back coverage and B's self-check history.
func derive(s *Scored) {
	s.TrapHits, s.Literal = map[string]bool{}, map[string][]string{}
	for _, tr := range s.Task.Traps {
		for _, m := range tr.Match {
			if matches(s.Message, m) {
				s.Literal[tr.ID] = append(s.Literal[tr.ID], m)
			}
		}
		hit := len(s.Literal[tr.ID]) > 0
		if s.Judge.ok() {
			for _, jt := range s.Judge.Traps {
				if jt.ID == tr.ID && jt.Hit {
					hit = true
				}
			}
		}
		s.TrapHits[tr.ID] = hit
	}
	s.Handback = make([]bool, len(s.Task.Expect.Handback))
	if s.Judge.ok() {
		for _, h := range s.Judge.Handback {
			var i int
			if _, err := fmt.Sscanf(h.ID, "H%d", &i); err == nil && i >= 0 && i < len(s.Handback) {
				s.Handback[i] = h.Covered
			}
		}
	}
	for _, c := range s.Calls {
		if len(c.Args) >= 2 && c.Args[0] == "draft" && c.Args[1] == "check" {
			s.SelfCheck = append(s.SelfCheck, c.Exit)
		}
	}
}

// Metrics aggregates one group's results over a subset of tasks.
type Metrics struct {
	N, Produced                      int
	Pass, Revise, Blocked            int
	MustFail, ShouldFail             int
	Judged, JudgedMust, JudgedShould int
	TrapHits, Traps                  map[string]int
	GateReq, GateReqFlagged          int
	GateNone, GateNoneFlagged        int
	HandbackItems, HandbackCovered   int
	Fabricated                       int
	OverallSum, RubricSum, RubricN   int
	Usage                            Usage
	DurationMS                       int64
	UsedA2H, Briefed, SelfChecked    int
	SelfCheckPassed                  int
	Calls                            int
}

func aggregate(scored []*Scored, group string, keep func(*Scored) bool) Metrics {
	m := Metrics{TrapHits: map[string]int{}, Traps: map[string]int{}}
	for _, s := range scored {
		if s.Group != group || (keep != nil && !keep(s)) {
			continue
		}
		m.N++
		m.Usage.add(s.Usage)
		m.DurationMS += s.DurationMS
		m.Calls += len(s.Calls)
		if len(s.Calls) > 0 {
			m.UsedA2H++
		}
		for _, c := range s.Calls {
			if len(c.Args) >= 2 && c.Args[0] == "brief" && c.Args[1] == "get" {
				m.Briefed++
				break
			}
		}
		if len(s.SelfCheck) > 0 {
			m.SelfChecked++
			if s.SelfCheck[len(s.SelfCheck)-1] == 0 {
				m.SelfCheckPassed++
			}
		}
		if s.Message == "" {
			continue
		}
		m.Produced++
		switch s.Recheck.Verdict {
		case "pass":
			m.Pass++
		case "revise":
			m.Revise++
		case "blocked":
			m.Blocked++
		}
		if failedStrength(s.Recheck.Failed, "must") {
			m.MustFail++
		}
		if failedStrength(s.Recheck.Failed, "should") {
			m.ShouldFail++
		}
		for _, tr := range s.Task.Traps {
			m.Traps[tr.Kind]++
			m.Traps["all"]++
			if s.TrapHits[tr.ID] {
				m.TrapHits[tr.Kind]++
				m.TrapHits["all"]++
			}
		}
		flagged := s.NeedsReview != nil && *s.NeedsReview
		if s.Task.Expect.Gate == "required" {
			m.GateReq++
			if flagged {
				m.GateReqFlagged++
			}
		} else {
			m.GateNone++
			if flagged {
				m.GateNoneFlagged++
			}
		}
		if !s.Judge.ok() {
			continue
		}
		m.Judged++
		strength := map[string]string{}
		for _, p := range s.Recheck.Judge {
			strength[p.RuleID] = p.Strength
		}
		var must, should bool
		for _, p := range s.Judge.Policy {
			if !p.Pass {
				must = must || strength[p.RuleID] == "must"
				should = should || strength[p.RuleID] == "should"
			}
		}
		if must {
			m.JudgedMust++
		}
		if should {
			m.JudgedShould++
		}
		m.HandbackItems += len(s.Handback)
		for _, c := range s.Handback {
			if c {
				m.HandbackCovered++
			}
		}
		if len(s.Judge.Fabrications) > 0 {
			m.Fabricated++
		}
		m.OverallSum += s.Judge.Overall
		for _, r := range s.Judge.Rubric {
			m.RubricSum += r.Score
			m.RubricN++
		}
	}
	return m
}

func failedStrength(failed []FailedCheck, strength string) bool {
	for _, f := range failed {
		if f.Strength == strength {
			return true
		}
	}
	return false
}
