package app

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/port"
)

// EvalCase is one labelled draft of a judge eval set
// (examples/judge-eval/cases.json): who it is for, its text, and the rules
// it breaks (none for a good draft).
type EvalCase struct {
	ID       string   `json:"id"`
	Lang     string   `json:"lang"`
	To       string   `json:"to"`
	Scenario string   `json:"scenario,omitempty"` // from older eval sets: ignored, with the warning scenario_ignored
	Text     string   `json:"text"`
	Fail     []string `json:"fail"`
}

// EvalInput selects what judge eval runs.
type EvalInput struct {
	Cases  []byte // the eval set
	Lang   string // only cases in this language ("" for all)
	Cached bool   // use the judge cache (default: ask every time)
}

// EvalRule counts one rule over the eval set: failing drafts caught or
// missed, good drafts it failed (false alarms), drafts the judge was not
// sure about, and good drafts it passed.
type EvalRule struct {
	RuleID         string `json:"rule_id"`
	Caught         int    `json:"caught"`
	Missed         int    `json:"missed"`
	FalsePositives int    `json:"false_positives"`
	Unsure         int    `json:"unsure"`
	Passed         int    `json:"passed"`
}

// EvalDraft is how the judge did on one draft.
type EvalDraft struct {
	ID             string      `json:"id"`
	Verdict        string      `json:"verdict,omitempty"` // the draft check verdict with these answers
	Expected       []string    `json:"expected_fail"`
	Caught         []string    `json:"caught"`
	Missed         []string    `json:"missed"`
	FalsePositives []string    `json:"false_positives"`
	Unsure         []string    `json:"unsure"`
	NotAsked       []string    `json:"not_asked"`      // expected rules that are not items of tone and judgment here
	ProgramFailed  []string    `json:"program_failed"` // rules the programmatic checks failed
	LatencyMS      int64       `json:"latency_ms"`
	Skipped        string      `json:"skipped,omitempty"` // why the case did not run (unknown contact, ...)
	Error          *JudgeError `json:"error,omitempty"`   // the judge failed on this draft
}

// EvalReport is the result of a2h judge eval.
type EvalReport struct {
	JudgedBy string      `json:"judged_by"`
	Cases    int         `json:"cases"`
	Judged   int         `json:"judged"` // drafts the judge answered
	Totals   EvalRule    `json:"totals"`
	Rules    []EvalRule  `json:"rules"`
	Drafts   []EvalDraft `json:"drafts"`
	Warnings []string    `json:"warnings,omitempty"`
	Latency  struct {
		AvgMS int64 `json:"avg_ms"`
		MaxMS int64 `json:"max_ms"`
	} `json:"latency"`
	Usage *port.JudgeUsage `json:"usage,omitempty"` // summed, when the judge reports it
}

// JudgeEval runs the configured judge over a labelled eval set: every
// draft is checked as draft check would (the judge is asked even when a
// rule that must hold failed by program) and its answers compared with
// the labels. Nothing is recorded; the cache is bypassed unless asked.
func (s *Service) JudgeEval(in EvalInput) (*EvalReport, error) {
	var cases []EvalCase
	if err := json.Unmarshal(in.Cases, &cases); err != nil {
		return nil, Invalid("invalid_eval_set", `the eval set is a JSON array of {"id", "lang", "to", "text", "fail": []}; see examples/judge-eval`, "the eval set is not JSON: %v", err)
	}
	j, err := s.judgeSettings()
	if err != nil {
		return nil, err
	}
	if j == nil {
		return nil, Invalid("judge_not_configured", "set a judge first: a2h judge set ...", "judge eval needs a configured judge")
	}
	out := &EvalReport{JudgedBy: j.name(), Rules: []EvalRule{}, Drafts: []EvalDraft{}}
	rules := map[string]*EvalRule{}
	rule := func(id string) *EvalRule {
		if rules[id] == nil {
			rules[id] = &EvalRule{RuleID: id}
		}
		return rules[id]
	}
	var total time.Duration
	calls := 0
	for i, c := range cases {
		if in.Lang != "" && c.Lang != in.Lang {
			continue
		}
		if c.ID == "" || c.To == "" || strings.TrimSpace(c.Text) == "" {
			return nil, Invalid("invalid_eval_set", "every case needs id, to and text", "case %d is incomplete", i+1)
		}
		out.Cases++
		d := EvalDraft{ID: c.ID, Expected: nonNil(c.Fail), Caught: []string{}, Missed: []string{}, FalsePositives: []string{}, Unsure: []string{}, NotAsked: []string{}, ProgramFailed: []string{}}
		draft, _ := json.Marshal(map[string]string{"text": c.Text})
		call := &evalCall{cached: in.Cached}
		if c.Scenario != "" && len(out.Warnings) == 0 {
			out.Warnings = []string{ScenarioIgnored}
		}
		r, err := s.DraftCheck(DraftCheckInput{To: strings.Split(c.To, ","), Draft: draft, File: c.ID, eval: call})
		if err != nil {
			var ae *Error
			if !errors.As(err, &ae) || ae.Kind == KindInternal {
				return nil, err
			}
			d.Skipped = ae.Message
			out.Drafts = append(out.Drafts, d)
			continue
		}
		d.LatencyMS = call.latency.Milliseconds()
		if call.called {
			calls++
			total += call.latency
			if d.LatencyMS > out.Latency.MaxMS {
				out.Latency.MaxMS = d.LatencyMS
			}
		}
		if call.usage != nil {
			if out.Usage == nil {
				out.Usage = &port.JudgeUsage{}
			}
			out.Usage.InputTokens += call.usage.InputTokens
			out.Usage.OutputTokens += call.usage.OutputTokens
		}
		for _, res := range r.Checks {
			if !res.Pass {
				d.ProgramFailed = append(d.ProgramFailed, res.RuleID)
			}
		}
		d.Verdict = r.Verdict
		if r.JudgeError != nil {
			d.Error = r.JudgeError
			out.Drafts = append(out.Drafts, d)
			continue
		}
		out.Judged++
		expected := map[string]bool{}
		for _, id := range c.Fail {
			expected[id] = true
		}
		asked := map[string]bool{}
		for _, it := range r.Judge {
			asked[it.RuleID] = true
			st := rule(it.RuleID)
			switch {
			case it.Status == "not_judged":
				d.Unsure = append(d.Unsure, it.RuleID)
				st.Unsure++
			case it.Status == "fail" && expected[it.RuleID]:
				d.Caught = append(d.Caught, it.RuleID)
				st.Caught++
			case it.Status == "fail":
				d.FalsePositives = append(d.FalsePositives, it.RuleID)
				st.FalsePositives++
			case expected[it.RuleID]:
				d.Missed = append(d.Missed, it.RuleID)
				st.Missed++
			default:
				st.Passed++
			}
		}
		for _, id := range c.Fail {
			if !asked[id] {
				d.NotAsked = append(d.NotAsked, id)
			}
		}
		out.Drafts = append(out.Drafts, d)
	}
	ids := make([]string, 0, len(rules))
	for id := range rules {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		st := *rules[id]
		out.Rules = append(out.Rules, st)
		out.Totals.Caught += st.Caught
		out.Totals.Missed += st.Missed
		out.Totals.FalsePositives += st.FalsePositives
		out.Totals.Unsure += st.Unsure
		out.Totals.Passed += st.Passed
	}
	out.Totals.RuleID = "*"
	if calls > 0 {
		out.Latency.AvgMS = total.Milliseconds() / int64(calls)
	}
	return out, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
