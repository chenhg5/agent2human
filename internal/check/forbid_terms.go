package check

import (
	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("forbid_terms", forbidTerms{}) }

// forbidTerms fails on any listed term (case-insensitive for Latin letters).
type forbidTerms struct{}

func (forbidTerms) Name() string { return "forbid_terms" }

func (forbidTerms) Check(in port.CheckInput) port.CheckResult {
	ev := findTerms(in.Text, stringsParam(in.Params, "terms"))
	if len(ev) == 0 {
		return port.CheckResult{Pass: true}
	}
	return port.CheckResult{Evidence: ev, Suggestion: domain.Msg("terms.suggest", uniqueSnippets(ev))}
}
