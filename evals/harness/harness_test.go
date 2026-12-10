package main

import (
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
		return &Scored{Result: Result{Task: id, Group: g, Message: msg, Recheck: Recheck{Verdict: "pass"}},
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
	page, key := blindPage("run-x", scored, 42)
	if len(key.Order) != 2 {
		t.Fatalf("key has %d tasks, want 2", len(key.Order))
	}
	if strings.Contains(page, `"A"`) || strings.Contains(page, "group") {
		t.Error("the page must not reveal groups")
	}
	_, again := blindPage("run-x", scored, 42)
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
