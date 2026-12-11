// Package judge decides the semantic part of a draft check: the prompt a
// model or a subagent gets, reading and checking answers, and the
// verdict. It is pure; judges (internal/adapter/judge/...) register in
// Types by their type name and do the I/O.
package judge

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/chenhg5/agent2human/internal/port"
	"github.com/chenhg5/agent2human/internal/registry"
)

// Types holds the judges by type: llm, decision, command.
var Types = registry.New[port.Judge]("judge type")

// DecisionProviders holds the decision judges by provider: generic (a2h's
// decision protocol) and services with an adapter of their own (typesafe).
var DecisionProviders = registry.New[port.Judge]("decision provider")

// System is the instruction every model judge and subagent gets.
func System(lang string) string {
	reasonLang := "English"
	if lang == "zh" {
		reasonLang = "Chinese"
	}
	return `You check a message an assistant drafted for a person, before it is sent. You did not write it. Judge every question honestly and strictly; never answer so that the draft passes, and do not rewrite it.
For each question give: ok (true when the draft meets it, false when it does not, null only when you truly cannot tell), quote (the exact words of the draft your answer rests on, copied character for character; "" only when ok is true and nothing in the draft bears on it), and reason (one short sentence in ` + reasonLang + `).
Reply with JSON only, no prose and no code fence: {"answers":[{"rule_id":"...","ok":true,"quote":"...","reason":"..."}]}`
}

// Input is the user message: the request as JSON.
func Input(req port.JudgeRequest) string {
	in := struct {
		Recipients []port.JudgeRecipient `json:"recipients"`
		Questions  []port.JudgeQuestion  `json:"questions"`
		Draft      string                `json:"draft"`
	}{req.Recipients, req.Questions, req.Draft}
	b, _ := json.MarshalIndent(in, "", "  ")
	return string(b)
}

// Prompt is one self-contained prompt a subagent can be given as is.
func Prompt(req port.JudgeRequest) string {
	return System(req.Lang) + "\n\n" + Input(req)
}

// Parse reads answers from a reply: the JSON object, also inside a code
// fence or after a sentence.
func Parse(reply string) ([]port.JudgeAnswer, error) {
	start, end := strings.Index(reply, "{"), strings.LastIndex(reply, "}")
	if start < 0 || end < start {
		return nil, errors.New("the reply holds no JSON object")
	}
	var out struct {
		Answers []port.JudgeAnswer `json:"answers"`
	}
	if err := json.Unmarshal([]byte(reply[start:end+1]), &out); err != nil {
		return nil, fmt.Errorf("the reply is not the answer JSON: %v", err)
	}
	return out.Answers, nil
}

// Problem is what is wrong with one answer.
type Problem struct {
	ID      string `json:"rule_id"`
	Message string `json:"message"`
}

// Check verifies answers against the questions and the draft: every
// question answered once, with a reason; no unknown ids; a failing answer
// quotes the draft, and every quote is found in it (spaces ignored, quote marks
// folded). allowUnknown lets a judge say it cannot tell (ok null).
func Check(answers []port.JudgeAnswer, qs []port.JudgeQuestion, draft string, allowUnknown bool) []Problem {
	var ps []Problem
	want := map[string]bool{}
	for _, q := range qs {
		want[q.ID] = true
	}
	seen := map[string]bool{}
	folded := fold(draft)
	for _, a := range answers {
		switch {
		case !want[a.ID]:
			ps = append(ps, Problem{a.ID, "no such question"})
			continue
		case seen[a.ID]:
			ps = append(ps, Problem{a.ID, "answered twice"})
			continue
		}
		seen[a.ID] = true
		if a.OK == nil && !allowUnknown {
			ps = append(ps, Problem{a.ID, "ok must be true or false"})
		}
		if strings.TrimSpace(a.Reason) == "" {
			ps = append(ps, Problem{a.ID, "reason is missing"})
		}
		switch {
		case a.OK != nil && !*a.OK && strings.TrimSpace(a.Quote) == "":
			ps = append(ps, Problem{a.ID, "a failing answer must quote the draft"})
		case strings.TrimSpace(a.Quote) != "" && !strings.Contains(folded, fold(a.Quote)):
			ps = append(ps, Problem{a.ID, "the quote is not in the draft"})
		}
	}
	for _, q := range qs {
		if !seen[q.ID] {
			ps = append(ps, Problem{q.ID, "not answered"})
		}
	}
	return ps
}

func fold(s string) string {
	s = strings.NewReplacer("“", `"`, "”", `"`, "‘", "'", "’", "'", "「", `"`, "」", `"`).Replace(s)
	// Spaces carry no meaning in a quote (and none at all in Chinese text).
	return strings.Join(strings.Fields(s), "")
}

// Verdicts of a draft check.
const (
	OK       = "ok"       // every rule checked and met
	Revise   = "revise"   // a should or avoid item failed
	Blocked  = "blocked"  // a must item failed
	Unjudged = "unjudged" // no rule broken, but semantic items are still to judge
)

// Verdict combines the programmatic checks' verdict (ok, revise or
// blocked) with the answers: a failed must item blocks, another failure
// asks for a revision, and items without an answer make an otherwise
// clean draft unjudged.
func Verdict(hard string, qs []port.JudgeQuestion, answers []port.JudgeAnswer) string {
	byID := map[string]port.JudgeAnswer{}
	for _, a := range answers {
		byID[a.ID] = a
	}
	v, missing := hard, false
	for _, q := range qs {
		a, ok := byID[q.ID]
		switch {
		case !ok || a.OK == nil:
			missing = true
		case !*a.OK && q.Strength == "must":
			v = Blocked
		case !*a.OK && v != Blocked:
			v = Revise
		}
	}
	if v == OK && missing {
		return Unjudged
	}
	return v
}
