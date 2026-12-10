package resolve

import (
	"encoding/json"
	"testing"

	"github.com/chenhg5/agent2human/internal/domain"
)

func TestEtagStableAndScoped(t *testing.T) {
	in := Input{To: []string{"c_boss"}, Scenario: "s", PolicyVersion: "pv_0001"}
	a := mustResolve(t, base(), in)
	in.PolicyVersion = "pv_0002"
	b := mustResolve(t, base(), in)
	if a.BriefEtag == "" || a.BriefEtag != b.BriefEtag {
		t.Fatalf("same content, other policy version: %s vs %s", a.BriefEtag, b.BriefEtag)
	}
	// A change to someone else leaves it alone.
	p := base()
	p.Contact("c_peer").Knobs = &domain.Knobs{Formality: ip(1)}
	if c := mustResolve(t, p, in); c.BriefEtag != a.BriefEtag {
		t.Error("unrelated contact changed the etag")
	}
	// A change to the recipient, their role or the scenario changes it.
	for name, edit := range map[string]func(p *domain.Policy){
		"contact":  func(p *domain.Policy) { p.Contact("c_boss").Knobs.Length.MaxLines = ip(2) },
		"role":     func(p *domain.Policy) { p.Role("boss").Knobs.Emoji = sp("few") },
		"scenario": func(p *domain.Policy) { p.Scenario("s").Template = []string{"ask"} },
		"rule":     func(p *domain.Policy) { p.Rules = append(p.Rules, rule("new_rule", "global", "should")) },
	} {
		p := base()
		edit(p)
		if c := mustResolve(t, p, in); c.BriefEtag == a.BriefEtag {
			t.Errorf("%s change kept the etag", name)
		}
	}
}

func TestChanges(t *testing.T) {
	in := Input{To: []string{"c_boss"}, Scenario: "s"}
	old := mustResolve(t, base(), in)
	p := base()
	p.Contact("c_boss").Knobs.Length.MaxLines = ip(2)
	p.Rules = append(p.Rules, rule("new_rule", "role:boss", "must"))
	p.Sensitivity = []domain.Sensitivity{{ID: "pay", Name: "薪酬", Level: "confidential", Terms: []string{"工资"}}}
	cur := mustResolve(t, p, in)
	got := map[string]BriefChange{}
	for _, c := range Changes(old, cur) {
		got[c.Field+"/"+c.Change+"/"+c.RuleID] = c
	}
	if c, ok := got["knobs.length.max_lines/changed/"]; !ok || c.From != 3 && c.From != float64(3) || c.To != 2 && c.To != float64(2) || c.Source != "contact:c_boss" {
		t.Errorf("max_lines change: %+v (all %v)", c, got)
	}
	if _, ok := got["must/added/new_rule"]; !ok {
		t.Errorf("rule added missing: %v", got)
	}
	if _, ok := got["disclosure.withheld/added/"]; !ok {
		t.Errorf("withheld added missing: %v", got)
	}
	if len(Changes(old, old)) != 0 {
		t.Error("no changes expected against itself")
	}
}

func TestCompactIsAboutHalf(t *testing.T) {
	b := mustResolve(t, goldenPolicy(t), Input{To: []string{"c_zhang"}, Scenario: "bad_news"})
	full, _ := json.Marshal(b)
	short, _ := json.Marshal(Compact(b))
	if len(short)*2 > len(full) {
		t.Errorf("compact is %d bytes, full %d: not half", len(short), len(full))
	}
	c := Compact(b)
	if c.BriefEtag != b.BriefEtag || len(c.Must) != len(b.Must) || c.Approval != b.Gate.Approval || len(c.Knobs) != len(b.Knobs) {
		t.Errorf("compact lost content: %+v", c)
	}
}
