package check

import (
	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("ghostwrite_risk", ghostwriteRisk{}) }

// ghostwriteRisk fails when a ghostwritten draft brings bad news, pushes
// back, apologizes, asks for a decision, makes a commitment or touches
// money, personnel or a sensitivity category (GhostwriteRisks). A rule with
// this check asks for the user's approval rather than blocking: briefs give
// it the strength "hint", and draft check turns a failure into gate
// reasons. categories is filled in by the brief from the policy's
// sensitivity categories. A scenarios param (before v0.11) is ignored.
type ghostwriteRisk struct{}

func (ghostwriteRisk) Name() string { return "ghostwrite_risk" }

func (ghostwriteRisk) Check(in port.CheckInput) port.CheckResult {
	risks := GhostwriteRisks(in.Text, in.Locale, categoriesParam(in.Params))
	if len(risks) == 0 {
		return port.CheckResult{Pass: true}
	}
	return port.CheckResult{Evidence: []port.Evidence{}, Suggestion: domain.Msg("ghostwrite.risk_hint")}
}

// categoriesParam reads a categories param ([{id, name, level, terms}]).
func categoriesParam(p map[string]any) []domain.Sensitivity {
	var out []domain.Sensitivity
	list, _ := p["categories"].([]any)
	for _, item := range list {
		m, _ := item.(map[string]any)
		id, _ := m["id"].(string)
		name, _ := m["name"].(string)
		level, _ := m["level"].(string)
		out = append(out, domain.Sensitivity{ID: id, Name: name, Level: level, Terms: stringsParam(m, "terms")})
	}
	return out
}
