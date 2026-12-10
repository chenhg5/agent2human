package check

import (
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("commitment_terms", commitmentTerms{}) }

// commitmentTerms flags promise words. The rule's terms replace the
// built-in list when given. A term is not a promise when a negation from the
// rule's negations for the brief's locale comes shortly before it in the same
// clause ("不能保证", "can't guarantee"); a negation after the term does not
// count ("保证不会延期", "I guarantee we won't slip").
type commitmentTerms struct{}

func (commitmentTerms) Name() string { return "commitment_terms" }

// DefaultCommitmentTerms is used when a rule gives no terms.
var DefaultCommitmentTerms = []string{"保证", "一定", "肯定能", "绝对", "百分之百", "100%", "包在我身上", "没问题",
	"guarantee", "promise", "definitely", "for sure"}

// Negation window: at most this many Han characters and this many Latin
// words between the end of the negation and the term.
const (
	negationMaxHan   = 4
	negationMaxWords = 3
)

func (commitmentTerms) Check(in port.CheckInput) port.CheckResult {
	terms := stringsParam(in.Params, "terms")
	if len(terms) == 0 {
		terms = DefaultCommitmentTerms
	}
	termSpans := findSpans(in.Text, terms)
	negSpans := findSpans(in.Text, negationsFor(in.Params, in.Locale))
	var ev []port.Evidence
	prevNegated, prevEnd := false, -1
	for _, t := range termSpans {
		negated := false
		for _, n := range negSpans {
			if n[0] < t[0] && n[1] <= t[1] && (n[1] >= t[0] || closeEnough(in.Text[n[1]:t[0]])) {
				negated = true
				break
			}
		}
		// The negation's scope carries over to the next promise word close
		// by in the same clause: "不能保证周五一定能演示".
		if !negated && prevNegated && prevEnd <= t[0] && closeEnough(in.Text[prevEnd:t[0]]) {
			negated = true
		}
		prevNegated, prevEnd = negated, t[1]
		if !negated {
			ev = append(ev, evidenceAt(in.Text, t[0], t[1]))
		}
	}
	if len(ev) == 0 {
		return port.CheckResult{Pass: true}
	}
	return port.CheckResult{Evidence: ev,
		Suggestion: domain.Msg("commitment.suggest", uniqueSnippets(ev))}
}

// negationsFor picks the negations for locale from the locale-keyed param:
// the exact tag (en-US) first, then its language (en). None when neither is
// configured, so every promise word is reported.
func negationsFor(params map[string]any, locale string) []string {
	m, _ := params["negations"].(map[string]any)
	if len(m) == 0 || locale == "" {
		return nil
	}
	for _, key := range []string{locale, domain.LocaleLanguage(locale)} {
		for tag, list := range m {
			if strings.EqualFold(tag, key) {
				return stringsParam(map[string]any{"x": list}, "x")
			}
		}
	}
	return nil
}

// findSpans returns the byte spans of every occurrence of each term
// (case-insensitive), sorted by start.
func findSpans(text string, terms []string) [][2]int {
	var out [][2]int
	for _, term := range terms {
		re := regexp.MustCompile("(?i)" + regexp.QuoteMeta(term))
		for _, m := range re.FindAllStringIndex(text, -1) {
			out = append(out, [2]int{m[0], m[1]})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

var latinWord = regexp.MustCompile(`[A-Za-z0-9'’]+`)

// closeEnough reports whether gap is short and does not end the clause.
func closeEnough(gap string) bool {
	if strings.ContainsAny(gap, "，,。.;；!！?？:：\n") {
		return false
	}
	han := 0
	for _, r := range gap {
		if unicode.Is(unicode.Han, r) {
			han++
		}
	}
	return han <= negationMaxHan && len(latinWord.FindAllString(gap, -1)) <= negationMaxWords
}
