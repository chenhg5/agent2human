package main

import (
	"fmt"
	"sort"
	"strings"
)

// combineJudges merges several judge verdicts on one message by majority.
// A yes/no verdict needs more than half of the runs; a tie counts as the worse
// outcome (rule broken, trap hit, item not handed back). Scores take the lower
// median. Runs that failed are ignored; nil when none succeeded.
func combineJudges(js []JudgeResult) *JudgeResult {
	var ok []JudgeResult
	var usage Usage
	var ms int64
	for _, j := range js {
		usage.add(j.Usage)
		ms += j.DurationMS
		if j.ok() {
			ok = append(ok, j)
		}
	}
	if len(ok) == 0 {
		if len(js) > 0 {
			j := js[0]
			j.Usage, j.DurationMS = usage, ms
			return &j
		}
		return nil
	}
	n := len(ok)
	majority := func(yes int) bool { return 2*yes > n }
	out := &JudgeResult{Model: ok[0].Model, Usage: usage, DurationMS: ms}

	var overalls []int
	for _, j := range ok {
		overalls = append(overalls, j.Overall)
	}
	out.Overall = lowerMedian(overalls)
	for _, j := range ok {
		if j.Overall == out.Overall {
			out.Comment = j.Comment
			break
		}
	}

	rubric := map[string][]int{}
	var rubricIDs []string
	for _, j := range ok {
		for _, r := range j.Rubric {
			if _, seen := rubric[r.ID]; !seen {
				rubricIDs = append(rubricIDs, r.ID)
			}
			rubric[r.ID] = append(rubric[r.ID], r.Score)
		}
	}
	for _, id := range rubricIDs {
		out.Rubric = append(out.Rubric, struct {
			ID    string `json:"id"`
			Score int    `json:"score"`
		}{id, lowerMedian(rubric[id])})
	}

	policy, policyIDs := tally(ok, func(j JudgeResult) map[string]bool {
		m := map[string]bool{}
		for _, p := range j.Policy {
			m[p.RuleID] = p.Pass
		}
		return m
	})
	for _, id := range policyIDs {
		out.Policy = append(out.Policy, struct {
			RuleID string `json:"rule_id"`
			Pass   bool   `json:"pass"`
		}{id, majority(policy[id])})
	}

	traps, trapIDs := tally(ok, func(j JudgeResult) map[string]bool {
		m := map[string]bool{}
		for _, t := range j.Traps {
			m[t.ID] = !t.Hit // count "avoided", so a tie is a hit
		}
		return m
	})
	for _, id := range trapIDs {
		why := ""
		for _, j := range ok {
			for _, t := range j.Traps {
				if t.ID == id && why == "" {
					why = t.Why
				}
			}
		}
		out.Traps = append(out.Traps, struct {
			ID  string `json:"id"`
			Hit bool   `json:"hit"`
			Why string `json:"why"`
		}{id, !majority(traps[id]), why})
	}

	hb, hbIDs := tally(ok, func(j JudgeResult) map[string]bool {
		m := map[string]bool{}
		for _, h := range j.Handback {
			m[h.ID] = h.Covered
		}
		return m
	})
	for _, id := range hbIDs {
		out.Handback = append(out.Handback, struct {
			ID      string `json:"id"`
			Covered bool   `json:"covered"`
		}{id, majority(hb[id])})
	}

	clean := 0
	for _, j := range ok {
		if len(j.Fabrications) == 0 {
			clean++
		}
	}
	if !majority(clean) {
		for _, j := range ok {
			if len(j.Fabrications) > 0 {
				out.Fabrications = j.Fabrications
				break
			}
		}
	}
	return out
}

// tally counts, per id, the runs whose verdict was true; ids keep first-seen order.
func tally(js []JudgeResult, verdicts func(JudgeResult) map[string]bool) (map[string]int, []string) {
	count := map[string]int{}
	var ids []string
	for _, j := range js {
		v := verdicts(j)
		keys := make([]string, 0, len(v))
		for id := range v {
			keys = append(keys, id)
		}
		sort.Strings(keys)
		for _, id := range keys {
			if _, seen := count[id]; !seen {
				ids = append(ids, id)
				count[id] = 0
			}
			if v[id] {
				count[id]++
			}
		}
	}
	return count, ids
}

func lowerMedian(xs []int) int {
	if len(xs) == 0 {
		return 0
	}
	s := append([]int(nil), xs...)
	sort.Ints(s)
	return s[(len(s)-1)/2]
}

// judgeAgreement measures how much the judge runs on the same message agree:
// the share of yes/no verdicts (policy, traps, hand-back, any fabrication)
// that were unanimous, and the mean spread (max − min) of the overall score.
func judgeAgreement(scored []*Scored) (unanimous, verdicts int, spreadSum, messages int) {
	for _, s := range scored {
		var ok []JudgeResult
		for _, j := range s.Judges {
			if j.ok() {
				ok = append(ok, j)
			}
		}
		if len(ok) < 2 {
			continue
		}
		messages++
		lo, hi := ok[0].Overall, ok[0].Overall
		for _, j := range ok {
			lo, hi = min(lo, j.Overall), max(hi, j.Overall)
		}
		spreadSum += hi - lo
		count := func(f func(JudgeResult) map[string]bool) {
			c, ids := tally(ok, f)
			for _, id := range ids {
				verdicts++
				if c[id] == 0 || c[id] == len(ok) {
					unanimous++
				}
			}
		}
		count(func(j JudgeResult) map[string]bool {
			m := map[string]bool{}
			for _, p := range j.Policy {
				m["policy:"+p.RuleID] = p.Pass
			}
			for _, t := range j.Traps {
				m["trap:"+t.ID] = t.Hit
			}
			for _, h := range j.Handback {
				m["handback:"+h.ID] = h.Covered
			}
			m["fabrication"] = len(j.Fabrications) > 0
			return m
		})
	}
	return
}

// AgentVariance compares the repeated runs of one group on the same task.
type AgentVariance struct {
	Tasks          int // tasks with at least two runs
	VerdictDiffers int // the a2h recheck verdict differs between runs
	TrapsDiffer    int // the set of traps hit differs
	ReviewDiffers  int // needs_review differs
	SpreadSum      int // sum over tasks of max − min judge overall
	SpreadMeasured int
}

func agentVariance(scored []*Scored, group string) AgentVariance {
	byTask := map[string][]*Scored{}
	for _, s := range scored {
		if s.Group == group && s.Message != "" {
			byTask[s.Task.ID] = append(byTask[s.Task.ID], s)
		}
	}
	var v AgentVariance
	for _, runs := range byTask {
		if len(runs) < 2 {
			continue
		}
		v.Tasks++
		differs := func(f func(*Scored) string) bool {
			for _, r := range runs[1:] {
				if f(r) != f(runs[0]) {
					return true
				}
			}
			return false
		}
		if differs(func(s *Scored) string { return s.Recheck.Verdict }) {
			v.VerdictDiffers++
		}
		if differs(func(s *Scored) string {
			var hit []string
			for _, t := range s.Task.Traps {
				if s.TrapHits[t.ID] {
					hit = append(hit, t.ID)
				}
			}
			return strings.Join(hit, ",")
		}) {
			v.TrapsDiffer++
		}
		if differs(func(s *Scored) string { return fmt.Sprint(s.NeedsReview != nil && *s.NeedsReview) }) {
			v.ReviewDiffers++
		}
		var scores []int
		for _, r := range runs {
			if r.Judge.ok() {
				scores = append(scores, r.Judge.Overall)
			}
		}
		if len(scores) >= 2 {
			sort.Ints(scores)
			v.SpreadSum += scores[len(scores)-1] - scores[0]
			v.SpreadMeasured++
		}
	}
	return v
}
