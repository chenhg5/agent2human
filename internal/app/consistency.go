package app

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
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
	return append(out, formatFitWarnings(p)...)
}

// formatFitWarnings lists formats whose required slots alone already pass
// a character limit written in a rule where the format is used: every
// draft in that format would have to be revised.
func formatFitWarnings(p *domain.Policy) []string {
	var out []string
	seen := map[string]bool{}
	scenarios := []string{""}
	for _, sc := range p.Scenarios {
		scenarios = append(scenarios, sc.ID)
	}
	// Roles are probed alone; a contact is probed too when a format or a
	// character limit is set on it.
	type probe struct{ role, contact string }
	var probes []probe
	for _, r := range p.Roles {
		probes = append(probes, probe{role: r.ID})
	}
	own := map[string]bool{}
	for _, f := range p.Formats {
		for _, scope := range p.TemplateUsers(f.ID) {
			own[scope] = true
		}
	}
	for _, r := range p.Rules {
		if t, _ := r.Check["type"].(string); t == "max_chars" {
			own[r.Scope] = true
		}
	}
	for _, c := range p.Contacts {
		if own["contact:"+c.ID] {
			probes = append(probes, probe{contact: c.ID})
		}
	}
	for _, pr := range probes {
		for _, sc := range scenarios {
			var b *resolve.Brief
			var err error
			if pr.contact != "" {
				b, err = resolve.Resolve(p, resolve.Input{To: []string{pr.contact}, Scenario: sc})
			} else {
				b, err = ProbeBrief(p, pr.role, sc)
			}
			if err != nil || b.Format.Template == nil {
				continue
			}
			t := b.Format.Template
			f := p.Format(t.ID)
			if f == nil {
				continue
			}
			need := utf8.RuneCountInString(f.MinSlotsText(i18n.ForBrief(b.Locale, b.Knobs["language"].Value)))
			for _, c := range b.Checks {
				limit := int(toFloat(c.Params["value"]))
				if c.Type != "max_chars" || strings.HasPrefix(c.RuleID, "knob:") || limit >= need {
					continue
				}
				key := t.ID + "|" + c.RuleID
				if seen[key] {
					continue
				}
				seen[key] = true
				where := "role " + pr.role
				if pr.contact != "" {
					where = "contact " + pr.contact
				}
				if sc != "" {
					where += ", scenario " + sc
				}
				out = append(out, fmt.Sprintf("format %s (from %s) needs at least %d characters for its required slots but rule %s allows %d (%s)",
					t.ID, t.From, need, c.RuleID, limit, where))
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
