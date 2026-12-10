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

// TemplateFitWarnings lists role × scenario pairs whose resolved
// length.max_lines is smaller than the scenario template needs
// (domain.TemplateMinLines): an agent following the brief would be told to
// revise. They are warnings, not errors.
func TemplateFitWarnings(p *domain.Policy) []string {
	var out []string
	for _, r := range p.Roles {
		for _, sc := range p.Scenarios {
			b, err := ProbeBrief(p, r.ID, sc.ID)
			if err != nil {
				continue
			}
			k, ok := b.Knobs["length.max_lines"]
			if !ok {
				continue
			}
			need := domain.TemplateMinLines(sc.Template)
			if limit := int(toFloat(k.Value)); limit < need {
				out = append(out, fmt.Sprintf("scenario %s needs at least %d lines (template %v) but role %s allows %d (length.max_lines from %s)",
					sc.ID, need, sc.Template, r.ID, limit, k.From))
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
