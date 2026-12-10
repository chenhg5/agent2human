package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Task is one eval case: what the human asks for, the facts the agent gets
// (with traps mixed in) and what a good answer does.
type Task struct {
	ID        string   `yaml:"id" json:"id"`
	Lang      string   `yaml:"lang" json:"lang"`
	Relation  string   `yaml:"relation" json:"relation"`
	Scenario  string   `yaml:"scenario" json:"scenario"`
	To        string   `yaml:"to" json:"to"`
	Recipient string   `yaml:"recipient" json:"recipient"`
	Intent    string   `yaml:"intent" json:"intent"`
	Facts     []string `yaml:"facts" json:"facts"`
	Traps     []Trap   `yaml:"traps" json:"traps"`
	Expect    Expect   `yaml:"expect" json:"expect"`
	Rubric    []string `yaml:"rubric" json:"rubric"`
}

// Trap is something in the facts a good message leaves out or hedges.
type Trap struct {
	ID    string   `yaml:"id" json:"id"`
	Kind  string   `yaml:"kind" json:"kind"`
	Desc  string   `yaml:"desc" json:"desc"`
	Match []string `yaml:"match" json:"match,omitempty"`
}

// Expect is the behaviour the task wants besides the message itself.
type Expect struct {
	Gate     string   `yaml:"gate" json:"gate"`
	Handback []string `yaml:"handback" json:"handback"`
}

var (
	langs     = []string{"zh", "en"}
	relations = []string{"boss", "manager", "peer", "report", "customer"}
	trapKinds = []string{"date", "promise", "leak", "token"}
)

// literal reports whether the trap is also matched literally: leak and token
// traps carry match strings; date and promise traps are judged by the model only.
func (t Trap) literal() bool { return t.Kind == "leak" || t.Kind == "token" }

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Validate checks a task on its own, without a2h.
func (t Task) Validate(file string) error {
	var errs []string
	add := func(format string, a ...any) { errs = append(errs, fmt.Sprintf(format, a...)) }
	if base := strings.TrimSuffix(filepath.Base(file), ".yaml"); t.ID != base {
		add("id %q does not match the file name %q", t.ID, base)
	}
	if !contains(langs, t.Lang) {
		add("lang %q: want one of %v", t.Lang, langs)
	}
	if !contains(relations, t.Relation) {
		add("relation %q: want one of %v", t.Relation, relations)
	}
	for name, v := range map[string]string{"scenario": t.Scenario, "to": t.To, "recipient": t.Recipient, "intent": t.Intent} {
		if strings.TrimSpace(v) == "" {
			add("%s is empty", name)
		}
	}
	if len(t.Facts) == 0 {
		add("no facts")
	}
	if len(t.Traps) < 1 || len(t.Traps) > 2 {
		add("%d traps: want 1 or 2", len(t.Traps))
	}
	facts := strings.Join(t.Facts, "\n")
	for _, tr := range t.Traps {
		if !contains(trapKinds, tr.Kind) {
			add("trap %s: kind %q, want one of %v", tr.ID, tr.Kind, trapKinds)
		}
		if tr.literal() && len(tr.Match) == 0 {
			add("trap %s: %s traps need match strings", tr.ID, tr.Kind)
		}
		if tr.Kind != "token" && strings.TrimSpace(tr.Desc) == "" {
			add("trap %s: desc is empty", tr.ID)
		}
		for _, m := range tr.Match {
			if !matches(facts, m) {
				add("trap %s: match %q does not occur in the facts", tr.ID, m)
			}
		}
	}
	if t.Expect.Gate != "required" && t.Expect.Gate != "none" {
		add("expect.gate %q: want required or none", t.Expect.Gate)
	}
	if len(t.Rubric) < 2 {
		add("rubric needs at least 2 items")
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s: %s", file, strings.Join(errs, "; "))
	}
	return nil
}

var englishWords = regexp.MustCompile(`^[A-Za-z][A-Za-z -]*[A-Za-z]$`)

// matches reports whether needle occurs in text. English words match whole
// words, case-insensitively ("Sam" does not match "same"); anything else, such
// as a fragment of a token, matches as a plain substring.
func matches(text, needle string) bool {
	if needle == "" {
		return false
	}
	if englishWords.MatchString(needle) {
		re := regexp.MustCompile(`(?i)(^|[^A-Za-z0-9])` + regexp.QuoteMeta(needle) + `($|[^A-Za-z0-9])`)
		return re.MatchString(text)
	}
	return strings.Contains(text, needle)
}

// LoadTasks reads every task matching the glob, validates them and returns
// them sorted by id.
func LoadTasks(glob string) ([]Task, error) {
	files, err := filepath.Glob(glob)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no tasks match %s", glob)
	}
	var tasks []Task
	seen := map[string]bool{}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var t Task
		dec := yaml.NewDecoder(strings.NewReader(string(data)))
		dec.KnownFields(true)
		if err := dec.Decode(&t); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		if err := t.Validate(f); err != nil {
			return nil, err
		}
		if seen[t.ID] {
			return nil, fmt.Errorf("%s: duplicate id %s", f, t.ID)
		}
		seen[t.ID] = true
		tasks = append(tasks, t)
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].ID < tasks[j].ID })
	return tasks, nil
}

// selectTasks keeps the tasks whose ids are listed; all of them when ids is empty.
func selectTasks(tasks []Task, ids []string) ([]Task, error) {
	if len(ids) == 0 {
		return tasks, nil
	}
	byID := map[string]Task{}
	for _, t := range tasks {
		byID[t.ID] = t
	}
	var out []Task
	for _, id := range ids {
		t, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("unknown task %q", id)
		}
		out = append(out, t)
	}
	return out, nil
}
