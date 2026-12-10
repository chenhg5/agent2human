package check

import (
	"github.com/chenhg5/agent2human/internal/port"
)

// Spec is one check to run, as listed in a brief.
type Spec struct {
	RuleID   string
	Type     string
	Params   map[string]any
	Strength string // must | should | avoid
	From     string
}

// Result is one check's outcome.
type Result struct {
	RuleID     string          `json:"rule_id"`
	Type       string          `json:"type"`
	Strength   string          `json:"strength"`
	From       string          `json:"from"`
	Pass       bool            `json:"pass"`
	Evidence   []port.Evidence `json:"evidence"`
	Suggestion string          `json:"suggestion,omitempty"`
}

// Verdicts.
const (
	Pass    = "pass"
	Revise  = "revise"  // a should or avoid check failed
	Blocked = "blocked" // a must check failed
)

// Run executes specs in order against the text (and facts, for secret
// checks). Every type must be registered; an unknown type is an error that
// lists the registered ones.
func Run(specs []Spec, text string, facts []string) ([]Result, error) {
	out := make([]Result, 0, len(specs))
	for _, s := range specs {
		c, err := Lookup(s.Type)
		if err != nil {
			return nil, err
		}
		r := c.Check(port.CheckInput{Text: text, Facts: facts, Params: s.Params})
		ev := r.Evidence
		if ev == nil {
			ev = []port.Evidence{}
		}
		res := Result{RuleID: s.RuleID, Type: s.Type, Strength: s.Strength, From: s.From, Pass: r.Pass, Evidence: ev}
		if !r.Pass {
			res.Suggestion = r.Suggestion
		}
		out = append(out, res)
	}
	return out, nil
}

// Verdict summarizes results: blocked if a must check failed, revise if a
// should or avoid check failed, otherwise pass.
func Verdict(results []Result) string {
	v := Pass
	for _, r := range results {
		if r.Pass {
			continue
		}
		if r.Strength == "must" {
			return Blocked
		}
		v = Revise
	}
	return v
}
