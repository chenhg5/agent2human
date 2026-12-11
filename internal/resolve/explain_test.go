package resolve

import (
	"testing"

	"github.com/chenhg5/agent2human/internal/domain"
)

// A tag layer sits between roles and the contact: its knobs override the
// role's, its disable_rules turn a role rule off for its members
// (overridden), and the contact's own list turns rules off for them (off).
func TestExplainTagsAndStatuses(t *testing.T) {
	p := base()
	p.Contacts[0].Tags = []string{"vip"}
	p.Contacts[0].DisableRules = []string{"tag_reply"}
	p.Tags = []domain.TagLayer{{Name: "vip", Knobs: &domain.Knobs{Formality: ip(5)}, DisableRules: []string{"mgr_should"}}}
	p.Groups = []domain.Group{{ID: "g_team", Name: "团队", Kind: "team", Members: []domain.GroupMember{{Contact: "c_boss"}}}}
	p.Rules = []domain.Rule{
		rule("g_rule", "global", "should"),
		rule("mgr_should", "role:manager", "should"),
		rule("mgr_must", "role:manager", "must"),
		rule("tag_reply", "tag:vip", "should"),
		rule("tag_must", "tag:vip", "must"),
		rule("team_rule", "group:g_team", "should"),
		rule("mine", "contact:c_boss", "avoid"),
		rule("other_tag", "tag:other", "should"),
	}
	e, err := Explain(p, "c_boss")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]RuleState{}
	var order []string
	for _, st := range e.Rules {
		got[st.Rule.ID] = st
		order = append(order, st.Rule.ID)
	}
	want := map[string]string{"g_rule": "active", "mgr_should": "overridden", "mgr_must": "active", "tag_reply": "off", "tag_must": "active", "team_rule": "active", "mine": "active"}
	for id, status := range want {
		if got[id].Status != status {
			t.Errorf("%s: status %q, want %q", id, got[id].Status, status)
		}
	}
	if got["mgr_should"].By != "tag:vip" || got["tag_reply"].By != "contact:c_boss" || got["team_rule"].OnlyIn != "group:g_team" {
		t.Errorf("by/only_in: %+v %+v %+v", got["mgr_should"], got["tag_reply"], got["team_rule"])
	}
	if _, ok := got["other_tag"]; ok {
		t.Error("a rule of another tag applies")
	}
	if order[0] != "g_rule" || order[len(order)-1] != "team_rule" {
		t.Errorf("order: %v", order)
	}
	layers := e.Layers
	if layers[len(layers)-1] != "contact:c_boss" || layers[len(layers)-2] != "tag:vip" {
		t.Errorf("layers: %v", layers)
	}
	for _, k := range e.Knobs {
		if k.Path == "formality" {
			if k.Value != 5 && k.Value != float64(5) || k.From != "tag:vip" || len(k.Overridden) != 2 {
				t.Errorf("formality: %+v", k)
			}
		}
	}
	if _, err := Explain(p, "c_nobody"); err == nil {
		t.Error("unknown contact")
	}

	// The brief resolves the same way.
	b, err := Resolve(p, Input{To: []string{"c_boss"}, Scenario: "s"})
	if err != nil {
		t.Fatal(err)
	}
	if b.Knobs["formality"].From != "tag:vip" {
		t.Errorf("brief formality from %s", b.Knobs["formality"].From)
	}
	for _, it := range b.Should {
		if it.RuleID == "mgr_should" || it.RuleID == "tag_reply" {
			t.Errorf("%s should be off", it.RuleID)
		}
	}
}
