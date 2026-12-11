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
// would get, with no contact-level settings.
func ProbeBrief(p *domain.Policy, role string) (*resolve.Brief, error) {
	q := policy.Clone(p)
	q.Contacts = append(q.Contacts, domain.Contact{ID: probeID, Name: "probe", Roles: []domain.ContactRole{{Role: role, Primary: true}}})
	return resolve.Resolve(q, resolve.Input{To: []string{probeID}})
}

// TemplateFitWarnings lists what cannot work as written: message formats
// whose required slots cannot fit a rule's character limit, and rules and
// settings still on scenarios (removed in v0.11), which no longer apply.
func TemplateFitWarnings(p *domain.Policy) []string {
	out := formatFitWarnings(p)
	if w := resolve.ScenarioLeftovers(p); w != "" {
		out = append(out, w)
	}
	return out
}

// formatFitWarnings lists formats whose required slots alone already pass
// a character limit written in a rule where the format is used: every
// draft in that format would have to be revised.
func formatFitWarnings(p *domain.Policy) []string {
	var out []string
	seen := map[string]bool{}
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
		{
			var b *resolve.Brief
			var err error
			if pr.contact != "" {
				b, err = resolve.Resolve(p, resolve.Input{To: []string{pr.contact}})
			} else {
				b, err = ProbeBrief(p, pr.role)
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
