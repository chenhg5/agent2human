package check

import (
	"github.com/chenhg5/agent2human/internal/i18n"
	"github.com/chenhg5/agent2human/internal/port"
)

// Spec is one check to run, as listed in a brief.
type Spec struct {
	RuleID   string
	Type     string
	Params   map[string]any
	Strength string // must | should | avoid | hint (a2h's own hints; never change the verdict)
	From     string
}

// Result is one check's outcome, with its text rendered in one language.
type Result struct {
	RuleID     string     `json:"rule_id"`
	Type       string     `json:"type"`
	Strength   string     `json:"strength"`
	From       string     `json:"from"`
	Pass       bool       `json:"pass"`
	Evidence   []Evidence `json:"evidence"`
	Suggestion string     `json:"suggestion,omitempty"`
}

// Evidence is port.Evidence with its note rendered.
type Evidence struct {
	Section string `json:"section,omitempty"` // conclusion or details
	Snippet string `json:"snippet"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
	In      string `json:"in,omitempty"`
	Note    string `json:"note,omitempty"`
}

// Verdicts.
const (
	OK      = "ok"
	Revise  = "revise"  // a should or avoid check failed
	Blocked = "blocked" // a must check failed
)

// Run executes specs in order against the text (and facts, for secret
// checks) and renders suggestions and notes in lang (zh or en). Every type
// must be registered; an unknown type is an error that lists the
// registered ones.
func Run(specs []Spec, text string, facts []string, lang, locale string) ([]Result, error) {
	return RunDraft(specs, text, "", facts, lang, locale)
}

// RunDraft is Run for a draft with a title (checked by title_max_chars).
func RunDraft(specs []Spec, text, title string, facts []string, lang, locale string) ([]Result, error) {
	out := make([]Result, 0, len(specs))
	for _, s := range specs {
		c, err := Lookup(s.Type)
		if err != nil {
			return nil, err
		}
		r := c.Check(port.CheckInput{Text: text, Title: title, Facts: facts, Params: s.Params, Locale: locale})
		ev := make([]Evidence, 0, len(r.Evidence))
		for _, e := range r.Evidence {
			ev = append(ev, Evidence{Snippet: e.Snippet, Start: e.Start, End: e.End, In: e.In, Note: i18n.Render(lang, e.Note)})
		}
		res := Result{RuleID: s.RuleID, Type: s.Type, Strength: s.Strength, From: s.From, Pass: r.Pass, Evidence: ev}
		if !r.Pass {
			res.Suggestion = i18n.Render(lang, r.Suggestion)
		}
		out = append(out, res)
	}
	return out, nil
}

// Verdict summarizes results: blocked if a must check failed, revise if a
// should or avoid check failed, otherwise ok.
func Verdict(results []Result) string {
	v := OK
	for _, r := range results {
		if r.Pass || r.Strength == "hint" { // hints never change the verdict
			continue
		}
		if r.Strength == "must" {
			return Blocked
		}
		v = Revise
	}
	return v
}
