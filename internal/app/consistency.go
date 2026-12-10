package app

import (
	"fmt"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/policy"
	"github.com/chenhg5/agent2human/internal/resolve"
)

// probeID is the id of the synthetic contact used to resolve a role alone.
const probeID = "probe"

// ProbeBrief resolves the brief a contact with only `role` (as primary)
// would get in `scenario`, with no contact-level settings.
func ProbeBrief(p *domain.Policy, role, scenario string) (*resolve.Brief, error) {
	q := policy.Clone(p)
	q.Contacts = append(q.Contacts, domain.Contact{ID: probeID, Name: "probe", Roles: []domain.ContactRole{{Role: role, Primary: true}}})
	return resolve.Resolve(q, resolve.Input{To: []string{probeID}, Scenario: scenario})
}

// TemplateFitWarnings lists role and scenario pairs whose line budgets
// cannot fit the smallest draft described by the scenario template.
func TemplateFitWarnings(p *domain.Policy) []string {
	var out []string
	for _, r := range p.Roles {
		for _, sc := range p.Scenarios {
			b, err := ProbeBrief(p, r.ID, sc.ID)
			if err != nil {
				continue
			}
			need := domain.TemplateMinLines(sc.Template)
			section := ""
			if b.Format.Layout == "layered" {
				d := domain.CanonicalDraft(sc.Template, "en")
				conclusion, details := d.RenderLayered("en")
				need = domain.NonBlankLines(conclusion)
				section = " in the conclusion"
				if limit, ok := b.Knobs["format.details_max_lines"]; ok && b.Format.DetailsMaxLines < domain.NonBlankLines(details) {
					out = append(out, fmt.Sprintf("scenario %s needs at least %d lines in details (template %v) but role %s allows %d (format.details_max_lines from %s)",
						sc.ID, domain.NonBlankLines(details), sc.Template, r.ID, b.Format.DetailsMaxLines, limit.From))
				}
			}
			if k, ok := b.Knobs["length.max_lines"]; ok && int(toFloat(k.Value)) < need {
				out = append(out, fmt.Sprintf("scenario %s needs at least %d lines%s (template %v) but role %s allows %d (length.max_lines from %s)",
					sc.ID, need, section, sc.Template, r.ID, int(toFloat(k.Value)), k.From))
			}
		}
	}
	return out
}

func toFloat(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	}
	return 0
}
