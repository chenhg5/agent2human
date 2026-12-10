package app

import (
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/check"
	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/policy"
)

func defaultPolicy(t *testing.T) *domain.Policy { return defaultPolicyFor(t, "zh") }

func defaultPolicyFor(t *testing.T, lang string) *domain.Policy {
	t.Helper()
	pack, err := policy.Parse(policy.DefaultPackFor(lang))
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
	for _, lang := range policy.DefaultLanguages {
		t.Run(lang, func(t *testing.T) { templatesPassForEveryRole(t, lang) })
	}
}

func templatesPassForEveryRole(t *testing.T, lang string) {
	p := defaultPolicyFor(t, lang)
	if len(p.Roles) != 9 || len(p.Scenarios) != 8 {
		t.Fatalf("expected 9 roles and 8 scenarios, got %d and %d", len(p.Roles), len(p.Scenarios))
	}
	for _, r := range p.Roles {
		for _, sc := range p.Scenarios {
			b, err := ProbeBrief(p, r.ID, sc.ID)
			if err != nil {
				t.Fatal(err)
			}
			d := domain.CanonicalDraft(sc.Template, lang)
			specs := make([]check.Spec, 0, len(b.Checks))
			for _, c := range b.Checks {
				specs = append(specs, check.Spec{RuleID: c.RuleID, Type: c.Type, Params: c.Params, Strength: c.Strength, From: c.From})
			}
			results, err := check.Run(specs, d.Render(lang), d.FactTexts(), lang, b.Locale)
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
				t.Errorf("%s × %s: %s; failed %s\n%s", r.ID, sc.ID, v, strings.Join(failed, "; "), d.Render(lang))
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

// The English pack mirrors the Chinese one: same roles, scenarios, rule
// ids, templates and enforcement, and no CJK text.
func TestEnglishPackMirrorsChinese(t *testing.T) {
	zh, en := defaultPolicyFor(t, "zh"), defaultPolicyFor(t, "en")
	ids := func(p *domain.Policy) string {
		var out []string
		for _, r := range p.Roles {
			out = append(out, "role:"+r.ID+"<"+r.Extends)
		}
		for _, s := range p.Scenarios {
			out = append(out, "scenario:"+s.ID+strings.Join(s.Template, ","))
		}
		for _, r := range p.Rules {
			if r.ScopeType() == "locale" {
				continue // each pack carries its own locale habits
			}
			out = append(out, "rule:"+r.ID+"@"+r.Scope+"/"+r.Strength+"/"+strings.Join(r.Enforcement, ","))
		}
		return strings.Join(out, "\n")
	}
	if ids(zh) != ids(en) {
		t.Fatalf("packs differ:\nzh:\n%s\n\nen:\n%s", ids(zh), ids(en))
	}
	global := 0
	for _, r := range en.Rules {
		if r.Scope == "global" {
			global++
		}
	}
	if len(en.Roles) != 9 || len(en.Scenarios) != 8 || global != 12 {
		t.Fatalf("en pack: %d roles, %d scenarios, %d principles", len(en.Roles), len(en.Scenarios), global)
	}
	for _, r := range string(policy.DefaultPackFor("en")) {
		if r >= 0x2E80 && r <= 0x9FFF || r >= 0xFF00 && r <= 0xFFEF {
			t.Fatalf("English pack contains CJK %q", r)
		}
	}
	if v := en.Knobs.Language; v == nil || *v != "en" {
		t.Fatal("English pack must set language: en")
	}
	if zh.Locale != "zh-CN" || en.Locale != "en-US" || en.Locales["en-US"] == nil || zh.Locales["zh-CN"] == nil {
		t.Fatalf("default locales: zh %q %v, en %q %v", zh.Locale, zh.Locales, en.Locale, en.Locales)
	}
	// Written for English workplaces, not translated: executives get less
	// formality than in the Chinese pack.
	formality := func(p *domain.Policy, role string) int { return *p.Role(role).Knobs.Formality }
	if formality(en, "boss") >= formality(zh, "boss") {
		t.Errorf("the English pack should be less formal toward executives")
	}
}
