package check

import (
	"strings"
	"unicode"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("disclosure", disclosure{}) }

// disclosure blocks a draft that mentions a sensitivity category above the
// recipients' clearance. a2h adds it to every brief with withheld
// categories (params: clearance, categories [{id, name, level, terms}],
// recipient, via). A term with a negation close by in the same clause,
// before or after it, is a refusal, not a disclosure ("不方便透露薪资",
// "年终奖的事不方便透露", "can't share the salary"); negations come from the
// params by locale, else the built-in list.
type disclosure struct{}

func (disclosure) Name() string { return "disclosure" }

// DefaultDisclosureNegations are used when the params give none.
var DefaultDisclosureNegations = map[string]any{
	"zh": []any{"不方便透露", "不能透露", "无法透露", "不便透露", "不能说", "不方便说", "不能谈", "不能告诉"},
	"en": []any{"can't share", "cannot share", "can't discuss", "cannot discuss", "not able to share", "unable to share", "can't tell", "not at liberty to"},
}

func (disclosure) Check(in port.CheckInput) port.CheckResult {
	clearance, _ := in.Params["clearance"].(string)
	recipient, _ := in.Params["recipient"].(string)
	via, _ := in.Params["via"].(string)
	params := in.Params
	if _, ok := params["negations"]; !ok {
		params = map[string]any{"negations": DefaultDisclosureNegations}
	}
	negSpans := findSpans(in.Text, negationsFor(params, in.Locale))
	cats, _ := in.Params["categories"].([]any)
	var ev []port.Evidence
	var names []string
	for _, item := range cats {
		c, _ := item.(map[string]any)
		name, _ := c["name"].(string)
		level, _ := c["level"].(string)
		if domain.ClearanceRank(level) <= domain.ClearanceRank(clearance) {
			continue
		}
		hit := false
		for _, t := range findSpans(in.Text, stringsParam(c, "terms")) {
			if negatedSpan(in.Text, t, negSpans) {
				continue
			}
			e := evidenceAt(in.Text, t[0], t[1])
			if via != "" {
				e.Note = domain.Msg("disclosure.note_via", e.Snippet, name, domain.Msg("clearance."+level), via, recipient, domain.Msg("clearance."+clearance))
			} else {
				e.Note = domain.Msg("disclosure.note", e.Snippet, name, domain.Msg("clearance."+level), recipient, domain.Msg("clearance."+clearance))
			}
			ev = append(ev, e)
			hit = true
		}
		if hit {
			names = append(names, name)
		}
	}
	if len(ev) == 0 {
		return port.CheckResult{Pass: true}
	}
	sortEvidence(ev)
	return port.CheckResult{Evidence: ev, Suggestion: domain.Msg("disclosure.suggest", names)}
}

// negatedSpan reports whether a negation is close to t in the same clause,
// before or after it.
func negatedSpan(text string, t [2]int, negs [][2]int) bool {
	for _, n := range negs {
		switch {
		case n[0] < t[0] && n[1] <= t[1] && (n[1] >= t[0] || closeEnough(strings.TrimSpace(text[n[1]:t[0]]))):
			return true
		case n[0] >= t[1] && closeAfter(text[t[1]:n[0]]):
			return true
		}
	}
	return false
}

// closeAfter is closeEnough with room for the words that usually sit
// between a topic and "不方便透露" ("的事我这边").
func closeAfter(gap string) bool {
	if strings.ContainsAny(gap, "，,。.;；!！?？:：\n") {
		return false
	}
	han := 0
	for _, r := range gap {
		if unicode.Is(unicode.Han, r) {
			han++
		}
	}
	return han <= 6 && len(latinWord.FindAllString(gap, -1)) <= 4
}
