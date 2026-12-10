package check

import "github.com/chenhg5/agent2human/internal/port"

func init() { Checkers.Register("require_any", requireAny{}) }

// requireAny passes when at least one listed term appears.
type requireAny struct{}

func (requireAny) Name() string { return "require_any" }

func (requireAny) Check(in port.CheckInput) port.CheckResult {
	terms := stringsParam(in.Params, "terms")
	if len(findTerms(in.Text, terms)) > 0 {
		return port.CheckResult{Pass: true}
	}
	return port.CheckResult{
		Evidence:   []port.Evidence{{Note: "none of the required terms appears"}},
		Suggestion: "加入以下之一：" + quoteList(terms),
	}
}
