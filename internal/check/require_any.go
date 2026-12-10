package check

import (
	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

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
		Evidence:   []port.Evidence{{Note: domain.Msg("require_any.note")}},
		Suggestion: domain.Msg("require_any.suggest", terms),
	}
}
