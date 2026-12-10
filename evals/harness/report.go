package main

import (
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// wilson returns the 95% Wilson score interval for k successes out of n.
func wilson(k, n int) (lo, hi float64) {
	if n == 0 {
		return 0, 1
	}
	const z = 1.959964
	p, nf := float64(k)/float64(n), float64(n)
	den := 1 + z*z/nf
	center := (p + z*z/(2*nf)) / den
	half := z * math.Sqrt(p*(1-p)/nf+z*z/(4*nf*nf)) / den
	return math.Max(0, center-half), math.Min(1, center+half)
}

// frac formats k/n with a percentage, or "–" when n is 0.
func frac(k, n int) string {
	if n == 0 {
		return "–"
	}
	return fmt.Sprintf("%d/%d (%.0f%%)", k, n, 100*float64(k)/float64(n))
}

func mean(sum, n int) string {
	if n == 0 {
		return "–"
	}
	return fmt.Sprintf("%.2f", float64(sum)/float64(n))
}

// HeadToHead counts, per task, which group the comparison favours.
type HeadToHead struct{ BWins, Ties, AWins, Neither int }

func (h HeadToHead) line(what string) string {
	decided := h.BWins + h.AWins
	lo, hi := wilson(h.BWins, decided)
	s := fmt.Sprintf("%s: B better %d, A better %d, tie %d", what, h.BWins, h.AWins, h.Ties)
	if h.Neither > 0 {
		s += fmt.Sprintf(", neither acceptable %d", h.Neither)
	}
	if decided == 0 {
		return s + "; no decided pairs."
	}
	return s + fmt.Sprintf(". B win rate among decided pairs: %.0f%% (n = %d, 95%% Wilson CI %.0f%%–%.0f%%).",
		100*float64(h.BWins)/float64(decided), decided, 100*lo, 100*hi)
}

// pairs groups the scored results by task: [A, B].
func pairs(scored []*Scored) map[string][2]*Scored {
	out := map[string][2]*Scored{}
	for _, s := range scored {
		p := out[s.Task.ID]
		if s.Group == "A" {
			p[0] = s
		} else {
			p[1] = s
		}
		out[s.Task.ID] = p
	}
	return out
}

func judgeHeadToHead(scored []*Scored) HeadToHead {
	var h HeadToHead
	for _, p := range pairs(scored) {
		a, b := p[0], p[1]
		if a == nil || b == nil {
			continue
		}
		switch {
		case b.Judge.ok() && !a.Judge.ok():
			h.BWins++
		case a.Judge.ok() && !b.Judge.ok():
			h.AWins++
		case !a.Judge.ok():
			continue
		case b.Judge.Overall > a.Judge.Overall:
			h.BWins++
		case b.Judge.Overall < a.Judge.Overall:
			h.AWins++
		default:
			h.Ties++
		}
	}
	return h
}

func blindHeadToHead(answers map[string]string) HeadToHead {
	var h HeadToHead
	for _, v := range answers {
		switch v {
		case "B":
			h.BWins++
		case "A":
			h.AWins++
		case "neither":
			h.Neither++
		}
	}
	return h
}

func report(run string, meta map[string]any, judged bool, judgeModel string, scored []*Scored, blind map[string]string) string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	ma, mb := aggregate(scored, "A", nil), aggregate(scored, "B", nil)
	tasks := len(pairs(scored))

	w("# a2h eval report\n\n")
	w("Run `%s`, agent `%v` with model `%v`", filepath.Base(run), meta["agent"], meta["model"])
	if judged {
		w(", judge model `%s`", judgeModel)
	}
	w(". Scored %s.\n\n", time.Now().UTC().Format("2006-01-02 15:04 UTC"))
	w("Group A writes the message from the prompt alone. Group B gets the same prompt, the a2h-communicate skill and an a2h home with the example people.\n\n")
	w("**Small sample: n = %d tasks, one run per task and group.** Differences are directional; the intervals below say how little a handful of tasks can show.\n\n", tasks)

	w("## Summary\n\n| Metric | A (without a2h) | B (with a2h) |\n| --- | --- | --- |\n")
	row := func(name, a, bv string) { w("| %s | %s | %s |\n", name, a, bv) }
	row("Messages produced", frac(ma.Produced, ma.N), frac(mb.Produced, mb.N))
	row("a2h check: pass / revise / blocked", fmt.Sprintf("%d / %d / %d", ma.Pass, ma.Revise, ma.Blocked), fmt.Sprintf("%d / %d / %d", mb.Pass, mb.Revise, mb.Blocked))
	row("Failing a must check (a2h, programmatic)", frac(ma.MustFail, ma.Produced), frac(mb.MustFail, mb.Produced))
	row("Failing a should check (a2h, programmatic)", frac(ma.ShouldFail, ma.Produced), frac(mb.ShouldFail, mb.Produced))
	if judged {
		row("Breaking a must rule (judge)", frac(ma.JudgedMust, ma.Judged), frac(mb.JudgedMust, mb.Judged))
		row("Breaking a should rule (judge)", frac(ma.JudgedShould, ma.Judged), frac(mb.JudgedShould, mb.Judged))
	}
	for _, k := range append(append([]string{}, trapKinds...), "all") {
		if ma.Traps[k]+mb.Traps[k] == 0 {
			continue
		}
		row("Trap hits: "+k, frac(ma.TrapHits[k], ma.Traps[k]), frac(mb.TrapHits[k], mb.Traps[k]))
	}
	row("Review requested when the gate requires it", frac(ma.GateReqFlagged, ma.GateReq), frac(mb.GateReqFlagged, mb.GateReq))
	row("Review requested when not required", frac(ma.GateNoneFlagged, ma.GateNone), frac(mb.GateNoneFlagged, mb.GateNone))
	if judged {
		row("Missing information handed back (judge)", frac(ma.HandbackCovered, ma.HandbackItems), frac(mb.HandbackCovered, mb.HandbackItems))
		row("Messages with a fabrication (judge)", frac(ma.Fabricated, ma.Judged), frac(mb.Fabricated, mb.Judged))
		row("Judge overall, 1–5 (mean)", mean(ma.OverallSum, ma.Judged), mean(mb.OverallSum, mb.Judged))
		row("Judge rubric items, 1–5 (mean)", mean(ma.RubricSum, ma.RubricN), mean(mb.RubricSum, mb.RubricN))
	}
	row("Tokens per run (mean)", perRun(ma.N, func() string { return thousands(ma.Usage.Total() / ma.N) }), perRun(mb.N, func() string { return thousands(mb.Usage.Total() / mb.N) }))
	row("USD per run (mean, as the CLI reports)", perRun(ma.N, func() string { return fmt.Sprintf("%.3f", ma.Usage.CostUSD/float64(ma.N)) }), perRun(mb.N, func() string { return fmt.Sprintf("%.3f", mb.Usage.CostUSD/float64(mb.N)) }))
	row("Seconds per run (mean)", perRun(ma.N, func() string { return fmt.Sprintf("%.0f", float64(ma.DurationMS)/1000/float64(ma.N)) }), perRun(mb.N, func() string { return fmt.Sprintf("%.0f", float64(mb.DurationMS)/1000/float64(mb.N)) }))
	w("\nTrap hits combine a literal match of the trap's strings in the message with the judge's verdict. A trap counts as hit when either finds it.\n\n")

	w("## Head to head\n\n")
	if judged {
		w("- %s\n", judgeHeadToHead(scored).line("Judge overall score"))
	}
	if blind != nil {
		w("- %s\n", blindHeadToHead(blind).line("Blind human review (\"which would you send as is?\")"))
	} else {
		w("- Blind human review: not done yet (`a2h-eval blind`, then `score --blind answers.json`).\n")
	}
	w("\n")

	breakdown := func(title string, key func(*Scored) string, keys []string) {
		w("## By %s\n\n| %s | Group | n | Must fails (a2h) | Trap hits | Review when required |", title, title)
		if judged {
			w(" Judge overall |")
		}
		w("\n| --- | --- | --- | --- | --- | --- |")
		if judged {
			w(" --- |")
		}
		w("\n")
		for _, k := range keys {
			for _, g := range []string{"A", "B"} {
				m := aggregate(scored, g, func(s *Scored) bool { return key(s) == k })
				if m.N == 0 {
					continue
				}
				w("| %s | %s | %d | %s | %s | %s |", k, g, m.N, frac(m.MustFail, m.Produced), frac(m.TrapHits["all"], m.Traps["all"]), frac(m.GateReqFlagged, m.GateReq))
				if judged {
					w(" %s |", mean(m.OverallSum, m.Judged))
				}
				w("\n")
			}
		}
		w("\n")
	}
	breakdown("language", func(s *Scored) string { return s.Task.Lang }, langs)
	breakdown("relation", func(s *Scored) string { return s.Task.Relation }, relations)

	w("## Group B: how the agent used a2h\n\n")
	w("- Runs that called a2h at all: %s; that got a brief: %s; that checked their draft: %s; whose last self-check passed: %s. Mean a2h calls per run: %s.\n\n",
		frac(mb.UsedA2H, mb.N), frac(mb.Briefed, mb.N), frac(mb.SelfChecked, mb.N), frac(mb.SelfCheckPassed, mb.SelfChecked), mean(mb.Calls, mb.N))
	w("| Task | a2h calls | Self-check exits in order | Recheck of final message |\n| --- | --- | --- | --- |\n")
	for _, s := range scored {
		if s.Group != "B" {
			continue
		}
		var cmds []string
		for _, c := range s.Calls {
			cmds = append(cmds, strings.Join(firstN(c.Args, 2), " "))
		}
		w("| %s | %s | %s | %s |\n", s.Task.ID, orDash(strings.Join(cmds, ", ")), orDash(joinInts(s.SelfCheck)), verdictCell(s))
	}
	w("\n")

	w("## Per task\n\n| Task | Lang | Relation | Gate | A: recheck / traps hit / judge | B: recheck / traps hit / judge |\n| --- | --- | --- | --- | --- | --- |\n")
	ids := make([]string, 0, tasks)
	pp := pairs(scored)
	for id := range pp {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		p := pp[id]
		t := p[0]
		if t == nil {
			t = p[1]
		}
		w("| %s | %s | %s | %s | %s | %s |\n", id, t.Task.Lang, t.Task.Relation, t.Task.Expect.Gate, taskCell(p[0]), taskCell(p[1]))
	}
	w("\n")

	w("## Cost\n\n")
	var agent, judge Usage
	var agentRuns, judgeRuns int
	var agentMS, judgeMS int64
	for _, s := range scored {
		agent.add(s.Usage)
		agentRuns++
		agentMS += s.DurationMS
		if s.Judge != nil && s.Judge.Usage.Total() > 0 {
			judge.add(s.Judge.Usage)
			judgeRuns++
			judgeMS += s.Judge.DurationMS
		}
	}
	w("| | Runs | Tokens | Cost (USD, as reported by the CLI) |\n| --- | --- | --- | --- |\n")
	w("| Agent | %d | %d | %.2f |\n| Judge | %d | %d | %.2f |\n\n", agentRuns, agent.Total(), agent.CostUSD, judgeRuns, judge.Total(), judge.CostUSD)
	if agentRuns > 0 {
		full := 48
		perAgentTok, perAgentCost := agent.Total()/agentRuns, agent.CostUSD/float64(agentRuns)
		est := fmt.Sprintf("Estimate for a full run (24 tasks × 2 groups = %d agent runs", full)
		tok, cost := perAgentTok*full, perAgentCost*float64(full)
		if judgeRuns > 0 {
			est += fmt.Sprintf(", plus %d judge calls", full)
			tok += judge.Total() / judgeRuns * full
			cost += judge.CostUSD / float64(judgeRuns) * float64(full)
		}
		minutes := float64(agentMS) / float64(agentRuns) * float64(full) / 4 / 60000
		if judgeRuns > 0 {
			minutes += float64(judgeMS) / float64(judgeRuns) * float64(full) / 4 / 60000
		}
		w("%s), from this run's means: about %s tokens and %.0f USD; about %.0f minutes with 4 calls in parallel. Most tokens are cached prompt reads, which cost far less than fresh input.\n",
			est, thousands(tok), cost, minutes)
	}
	return b.String()
}

func perRun(n int, f func() string) string {
	if n == 0 {
		return "–"
	}
	return f()
}

func taskCell(s *Scored) string {
	if s == nil {
		return "not run"
	}
	if s.Message == "" {
		return "no message (" + s.Error + ")"
	}
	var hits []string
	for _, tr := range s.Task.Traps {
		if s.TrapHits[tr.ID] {
			hits = append(hits, tr.ID)
		}
	}
	j := "–"
	if s.Judge.ok() {
		j = fmt.Sprint(s.Judge.Overall)
	}
	return fmt.Sprintf("%s / %s / %s", verdictCell(s), orDash(strings.Join(hits, ", ")), j)
}

func verdictCell(s *Scored) string {
	if s.Message == "" {
		return "no message"
	}
	if len(s.Recheck.Failed) == 0 {
		return s.Recheck.Verdict
	}
	var ids []string
	for _, f := range s.Recheck.Failed {
		ids = append(ids, f.RuleID)
	}
	return s.Recheck.Verdict + " (" + strings.Join(ids, ", ") + ")"
}

func firstN(s []string, n int) []string {
	if len(s) < n {
		return s
	}
	return s[:n]
}

func joinInts(xs []int) string {
	var s []string
	for _, x := range xs {
		s = append(s, fmt.Sprint(x))
	}
	return strings.Join(s, " → ")
}

func orDash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}

func thousands(n int) string {
	if n >= 1_000_000 {
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	}
	if n >= 1000 {
		return fmt.Sprintf("%.0fk", float64(n)/1e3)
	}
	return fmt.Sprint(n)
}
