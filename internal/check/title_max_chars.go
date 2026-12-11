package check

import (
	"strings"
	"unicode/utf8"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("title_max_chars", titleMaxChars{}) }

// titleMaxChars limits the draft's title (its title field) to a number of
// characters; a draft without a title passes. Evidence is in the title
// (In: "title").
type titleMaxChars struct{}

func (titleMaxChars) Name() string { return "title_max_chars" }

func (titleMaxChars) Check(in port.CheckInput) port.CheckResult {
	limit := intParam(in.Params, "value")
	title := strings.TrimSpace(in.Title)
	n := utf8.RuneCountInString(title)
	if n <= limit {
		return port.CheckResult{Pass: true}
	}
	snippet := title
	if r := []rune(title); len(r) > 20 {
		snippet = string(r[:20]) + "…"
	}
	return port.CheckResult{
		Evidence:   []port.Evidence{{Snippet: snippet, Start: 0, End: n, In: "title", Note: domain.Msg("title_max_chars.note", n, limit)}},
		Suggestion: domain.Msg("title_max_chars.suggest", limit, n)}
}
