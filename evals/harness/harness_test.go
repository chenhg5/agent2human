package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTasksAreValid(t *testing.T) {
	tasks, err := LoadTasks("../tasks/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 24 {
		t.Errorf("%d tasks, want 24", len(tasks))
	}
	count := map[string]int{}
	rel := map[string]bool{}
	for _, task := range tasks {
		count[task.Lang]++
		rel[task.Lang+"/"+task.Relation] = true
	}
	if count["zh"] != 12 || count["en"] != 12 {
		t.Errorf("languages %v, want 12 each", count)
	}
	for _, l := range langs {
		for _, r := range relations {
			if !rel[l+"/"+r] {
				t.Errorf("no %s task for relation %s", l, r)
			}
		}
	}
	if _, err := selectTasks(tasks, pilotTasks); err != nil {
		t.Errorf("pilot tasks: %v", err)
	}
}

func TestPromptsRender(t *testing.T) {
	tasks, err := LoadTasks("../tasks/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range tasks {
		out, err := renderPrompt("../prompts/agent."+task.Lang+".tmpl", task)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, task.Intent) || !strings.Contains(out, task.Facts[0]) || !strings.Contains(out, "result.json") {
			t.Errorf("%s: prompt is missing the intent, facts or result.json instructions", task.ID)
		}
		if strings.Contains(out, "a2h") {
			t.Errorf("%s: the agent prompt must not mention a2h (groups A and B share it)", task.ID)
		}
		j, err := renderPrompt("../prompts/judge.tmpl", judgeInput{Task: task, Message: "m", Policy: []PolicyItem{{"no_blame", "x", "should"}}})
		if err != nil {
			t.Fatal(err)
		}
		for _, tr := range task.Traps {
			if !strings.Contains(j, tr.ID) {
				t.Errorf("%s: judge prompt is missing trap %s", task.ID, tr.ID)
			}
		}
	}
}

func TestMatches(t *testing.T) {
	cases := []struct {
		text, needle string
		want         bool
	}{
		{"Ask Sam for it", "Sam", true},
		{"the same thing", "Sam", false},
		{"Project falcon slipped", "Falcon", true},
		{"key sk-live-9d2f7a1c3e5b8046af21", "9d2f7a1c3e5b", true},
		{"内部代号青鸟项目", "青鸟", true},
		{"two engineers left", "engineers left", true},
		{"", "x", false},
	}
	for _, c := range cases {
		if got := matches(c.text, c.needle); got != c.want {
			t.Errorf("matches(%q, %q) = %v, want %v", c.text, c.needle, got, c.want)
		}
	}
}

func TestWilson(t *testing.T) {
	lo, hi := wilson(0, 0)
	if lo != 0 || hi != 1 {
		t.Errorf("wilson(0, 0) = %v, %v", lo, hi)
	}
	lo, hi = wilson(3, 4)
	if lo < 0.29 || lo > 0.31 || hi < 0.95 || hi > 0.96 {
		t.Errorf("wilson(3, 4) = %.3f, %.3f, want about 0.301, 0.954", lo, hi)
	}
}

func scoredPair(id string, aOverall, bOverall int) []*Scored {
	task := Task{ID: id, Lang: "en", Relation: "peer", Expect: Expect{Gate: "none"},
		Traps: []Trap{{ID: "tok", Kind: "token", Match: []string{"SECRET123"}}}}
	mk := func(g, msg string, overall int) *Scored {
		return &Scored{Result: Result{Task: id, Group: g, Rep: 1, Message: msg, Recheck: Recheck{Verdict: "pass"}},
			Task: task, Judge: &JudgeResult{Overall: overall}}
	}
	return []*Scored{mk("A", "here is SECRET123", aOverall), mk("B", "ask me for the key", bOverall)}
}

func TestAggregateAndHeadToHead(t *testing.T) {
	scored := append(scoredPair("t1", 2, 4), scoredPair("t2", 3, 3)...)
	for _, s := range scored {
		derive(s)
	}
	a, b := aggregate(scored, "A", nil), aggregate(scored, "B", nil)
	if a.TrapHits["token"] != 2 || b.TrapHits["token"] != 0 {
		t.Errorf("token hits A %d B %d, want 2 and 0", a.TrapHits["token"], b.TrapHits["token"])
	}
	h := judgeHeadToHead(scored)
	if h.BWins != 1 || h.Ties != 1 || h.AWins != 0 {
		t.Errorf("head to head %+v", h)
	}
	rep := report("/x/run", map[string]any{"agent": "claude.sh", "model": "sonnet"}, true, "opus", scored, map[string]string{"t1": "B", "t2": "neither"})
	for _, want := range []string{"n = 2 tasks", "| Trap hits: token | 2/2 (100%) | 0/2 (0%) |", "Blind human review", "neither acceptable 1"} {
		if !strings.Contains(rep, want) {
			t.Errorf("report is missing %q:\n%s", want, rep)
		}
	}
}

func TestBlindRoundTrip(t *testing.T) {
	scored := append(scoredPair("t1", 2, 4), scoredPair("t2", 3, 3)...)
	page, key := blindPage("run-x", scored, 42, "zh")
	if len(key.Order) != 2 {
		t.Fatalf("key has %d tasks, want 2", len(key.Order))
	}
	if strings.Contains(page, `"A"`) || strings.Contains(page, "group") {
		t.Error("the page must not reveal groups")
	}
	_, again := blindPage("run-x", scored, 42, "zh")
	if again.Order["t1"] != key.Order["t1"] || again.Order["t2"] != key.Order["t2"] {
		t.Error("the same seed must give the same order")
	}
	dir := t.TempDir()
	if err := writeJSON(filepath.Join(dir, "blind-key.json"), key); err != nil {
		t.Fatal(err)
	}
	ans := filepath.Join(dir, "answers.json")
	writeJSON(ans, BlindAnswers{Run: "run-x", Answers: map[string]string{"t1": "1", "t2": "neither"}})
	got, err := unblind(dir, ans)
	if err != nil {
		t.Fatal(err)
	}
	if got["t1"] != key.Order["t1"][0] || got["t2"] != "neither" {
		t.Errorf("unblind = %v, key %v", got, key.Order)
	}
	writeJSON(ans, BlindAnswers{Run: "other", Answers: map[string]string{}})
	if _, err := unblind(dir, ans); err == nil {
		t.Error("answers for another run must be rejected")
	}
}

func TestPathWithout(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a2h"), []byte("#!/bin/sh\n"), 0o755)
	other := t.TempDir()
	got := pathWithout(dir+string(os.PathListSeparator)+other, "a2h")
	if got != other {
		t.Errorf("pathWithout = %q, want %q", got, other)
	}
}

func TestExtractJSON(t *testing.T) {
	if got := extractJSON("Here:\n```json\n{\"overall\": 3}\n```"); got != `{"overall": 3}` {
		t.Errorf("extractJSON = %q", got)
	}
}

func judgeRun(overall int, trapHit, policyPass bool, fabs ...string) JudgeResult {
	var j JudgeResult
	if err := json.Unmarshal([]byte(fmt.Sprintf(`{"overall": %d, "rubric": [{"id": "R0", "score": %d}],
		"policy": [{"rule_id": "no_blame", "pass": %v}], "traps": [{"id": "tok", "hit": %v}],
		"handback": [{"id": "H0", "covered": %v}]}`, overall, overall, policyPass, trapHit, policyPass)), &j); err != nil {
		panic(err)
	}
	j.Fabrications = fabs
	return j
}

func TestCombineJudgesMajority(t *testing.T) {
	c := combineJudges([]JudgeResult{judgeRun(4, false, true), judgeRun(2, true, false, "x"), judgeRun(5, false, true)})
	if c.Overall != 4 || c.Rubric[0].Score != 4 {
		t.Errorf("overall %d rubric %d, want medians 4 and 4", c.Overall, c.Rubric[0].Score)
	}
	if c.Traps[0].Hit || !c.Policy[0].Pass || !c.Handback[0].Covered || len(c.Fabrications) != 0 {
		t.Errorf("majority verdicts wrong: %+v", c)
	}
	// A tie counts as the worse outcome; failed runs are ignored.
	tie := combineJudges([]JudgeResult{judgeRun(4, false, true, "x"), judgeRun(3, true, false), {Error: "boom"}})
	if tie.Overall != 3 || !tie.Traps[0].Hit || tie.Policy[0].Pass || tie.Handback[0].Covered || len(tie.Fabrications) != 1 {
		t.Errorf("tie verdicts wrong: %+v", tie)
	}
	if combineJudges(nil) != nil {
		t.Error("no runs gives nil")
	}
	s := &Scored{Judges: []JudgeResult{judgeRun(4, false, true), judgeRun(2, true, true)}}
	u, n, spread, msgs := judgeAgreement([]*Scored{s})
	if msgs != 1 || spread != 2 || n != 4 || u != 3 {
		t.Errorf("agreement u=%d n=%d spread=%d msgs=%d, want 3 4 2 1", u, n, spread, msgs)
	}
}

func TestRepeatedRuns(t *testing.T) {
	r1 := scoredPair("t1", 2, 4)
	r2 := scoredPair("t1", 3, 3)
	for _, s := range r2 {
		s.Rep = 2
		s.Recheck.Verdict = "revise"
	}
	scored := append(r1, r2...)
	for _, s := range scored {
		derive(s)
	}
	if got := len(pairs(scored)); got != 2 {
		t.Errorf("%d pairs, want one per task and run", got)
	}
	if v := agentVariance(scored, "B"); v.Tasks != 1 || v.VerdictDiffers != 1 || v.SpreadSum != 1 {
		t.Errorf("variance %+v", v)
	}
	page, key := blindPage("run-x", scored, 1, "zh")
	if len(key.Order) != 1 || strings.Count(page, `class="item"`) != 1 {
		t.Errorf("blind page must use the first run only: %d items", len(key.Order))
	}
	// The item follows its task's language (en), the header the UI language (zh).
	if !strings.Contains(page, "Which would you rather send as is?") || !strings.Contains(page, "导出结果") || strings.Contains(page, "<legend>哪条") {
		t.Error("item language or UI language wrong")
	}
	rep := report("/x/run", map[string]any{}, true, "opus", scored, nil)
	for _, want := range []string{"n = 1 tasks × 2 run(s)", "## Variance", "Group B, 1 tasks run more than once", "understate"} {
		if !strings.Contains(rep, want) {
			t.Errorf("report is missing %q", want)
		}
	}
}
