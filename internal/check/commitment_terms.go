package check

import (
	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("commitment_terms", commitmentTerms{}) }

// commitmentTerms flags promise words. The rule's terms replace the
// built-in list when given.
type commitmentTerms struct{}

func (commitmentTerms) Name() string { return "commitment_terms" }

// DefaultCommitmentTerms is used when a rule gives no terms.
var DefaultCommitmentTerms = []string{"保证", "一定", "肯定能", "绝对", "百分之百", "100%", "包在我身上", "没问题",
	"guarantee", "promise", "definitely", "for sure"}

func (commitmentTerms) Check(in port.CheckInput) port.CheckResult {
	terms := stringsParam(in.Params, "terms")
	if len(terms) == 0 {
		terms = DefaultCommitmentTerms
	}
	ev := findTerms(in.Text, terms)
	if len(ev) == 0 {
		return port.CheckResult{Pass: true}
	}
	return port.CheckResult{Evidence: ev,
		Suggestion: domain.Msg("commitment.suggest", uniqueSnippets(ev))}
}
