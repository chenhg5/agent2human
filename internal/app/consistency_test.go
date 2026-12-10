package app

import (
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/check"
	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/policy"
)

func defaultPolicy(t *testing.T) *domain.Policy {
	t.Helper()
	pack, err := policy.Parse(policy.DefaultPack())
	if err != nil {
		t.Fatal(err)
	}
	return policy.Merge(&domain.Policy{}, pack.Policy, false)
}

// The default pack must be self-consistent: a well-formed draft that follows
// a scenario's template passes draft check for a contact with any single
// default role (the gate may still require approval). If this fails, the
// pack's limits contradict its own templates.
func TestDefaultPackTemplatesPassForEveryRole(t *testing.T) {
	p := defaultPolicy(t)
	if len(p.Roles) != 8 || len(p.Scenarios) != 8 {
		t.Fatalf("expected 8 roles and 8 scenarios, got %d and %d", len(p.Roles), len(p.Scenarios))
	}
	for _, r := range p.Roles {
		for _, sc := range p.Scenarios {
			b, err := ProbeBrief(p, r.ID, sc.ID)
			if err != nil {
				t.Fatal(err)
			}
			d := domain.CanonicalDraft(sc.Template)
			specs := make([]check.Spec, 0, len(b.Checks))
			for _, c := range b.Checks {
				specs = append(specs, check.Spec{RuleID: c.RuleID, Type: c.Type, Params: c.Params, Strength: c.Strength, From: c.From})
			}
			results, err := check.Run(specs, d.Render(), d.FactTexts())
			if err != nil {
				t.Fatal(err)
			}
			if v := check.Verdict(results); v != check.Pass {
				var failed []string
				for _, res := range results {
					if !res.Pass {
						failed = append(failed, res.RuleID+" ("+res.Suggestion+")")
					}
				}
				t.Errorf("%s × %s: %s; failed %s\n%s", r.ID, sc.ID, v, strings.Join(failed, "; "), d.Render())
			}
		}
	}
	if w := TemplateFitWarnings(p); len(w) > 0 {
		t.Errorf("default pack has template/limit conflicts:\n%s", strings.Join(w, "\n"))
	}
}

func TestTemplateFitWarnings(t *testing.T) {
	p := defaultPolicy(t)
	four := 4
	for i := range p.Roles {
		if p.Roles[i].ID == "boss" {
			p.Roles[i].Knobs.Length.MaxLines = &four
		}
	}
	w := strings.Join(TemplateFitWarnings(p), "\n")
	if !strings.Contains(w, "scenario bad_news needs at least 6 lines") || !strings.Contains(w, "role boss allows 4 (length.max_lines from role:boss)") {
		t.Fatalf("warnings:\n%s", w)
	}
	if strings.Contains(w, "role peer") {
		t.Fatalf("peer has no line limit: %s", w)
	}
}
