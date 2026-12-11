package resolve

import (
	"errors"
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/domain"
)

// v3: base plus familiarity layers, a customer_tier attribute and a chat
// whose key member is the boss.
func v3() *domain.Policy {
	p := base()
	p.Familiarity = map[string]*domain.FamiliarityLayer{
		"close":    {Adjust: &domain.Adjust{Formality: ip(-1), Warmth: ip(1)}},
		"stranger": {Adjust: &domain.Adjust{Formality: ip(2), Warmth: ip(-1)}},
	}
	p.Knobs.Warmth = ip(3)
	p.Scenarios = append(p.Scenarios, domain.Scenario{ID: "plain", Name: "无设置"})
	p.Attributes = []domain.AttributeDef{{Name: "customer_tier", Type: "enum", Values: []string{"A", "B"}, Description: "等级",
		Layers: map[string]*domain.AttributeLayer{"A": {Knobs: &domain.Knobs{Emoji: sp("none")}}}}}
	p.Contacts = append(p.Contacts,
		domain.Contact{ID: "c_client", Name: "刘总", Roles: []domain.ContactRole{{Role: "peer", Primary: true}}, Familiarity: "acquaintance", Attrs: map[string]string{"customer_tier": "A"}},
		domain.Contact{ID: "c_dev", Name: "陈工", Roles: []domain.ContactRole{{Role: "peer", Primary: true}}, Familiarity: "familiar"},
	)
	p.Groups = []domain.Group{
		{ID: "g_chat", Name: "对接群", Kind: "chat", Knobs: &domain.Knobs{Length: &domain.Length{MaxLines: ip(8)}},
			Accounts: domain.Accounts{{Platform: "lark", Fields: map[string]string{"chat_id": "oc_x"}}},
			Members:  []domain.GroupMember{{Contact: "c_boss", Role: "发起人", Key: true}, {Contact: "c_dev", Role: "运维"}, {Contact: "c_peer"}}},
		{ID: "g_proj", Name: "项目", Kind: "project", Links: []string{"g_chat"}},
	}
	p.Rules = []domain.Rule{
		rule("intro", "familiarity:stranger", "should"),
		rule("no_small_talk", "familiarity:close", "should"),
		rule("tier_a_review", "attr:customer_tier=A", "must", "approval"),
		rule("no_private", "group_kind:chat", "must"),
		rule("mention_actor", "group_kind:chat", "should"),
		rule("chat_ticket", "group:g_chat", "should"),
	}
	return p
}

func ruleIDs(b *Brief) string {
	var ids []string
	for _, list := range [][]Item{b.Must, b.Should, b.Avoid} {
		for _, it := range list {
			if it.RuleID != AgentDenialRuleID && it.RuleID != InsultsRuleID { // in every brief
				ids = append(ids, it.RuleID)
			}
		}
	}
	for _, g := range b.Gate.Reasons {
		ids = append(ids, g.RuleID)
	}
	return strings.Join(ids, ",")
}

// Familiarity adjusts tone relative to the role, clamped to 1-5; limits
// are untouched; a later layer that sets the knob wins.
func TestFamiliarityAdjusts(t *testing.T) {
	p := v3()
	boss := p.Contact("c_boss")
	boss.Knobs = nil
	boss.Familiarity = "close"
	closeB := mustResolve(t, p, Input{To: []string{"c_boss"}})
	boss.Familiarity = "stranger"
	strangerB := mustResolve(t, p, Input{To: []string{"c_boss"}})

	if got := knob(closeB, "formality"); got != "3@role:manager + familiarity:close" {
		t.Errorf("close formality %s", got)
	}
	if got := knob(strangerB, "formality"); got != "5@role:manager + familiarity:stranger" {
		t.Errorf("stranger formality %s (4+2 clamps to 5)", got)
	}
	if got := knob(closeB, "warmth"); got != "4@global + familiarity:close" {
		t.Errorf("close warmth %s", got)
	}
	for _, path := range []string{"length.max_lines", "length.max_chars", "emoji"} {
		if knob(closeB, path) != knob(strangerB, path) {
			t.Errorf("%s differs: %s vs %s", path, knob(closeB, path), knob(strangerB, path))
		}
	}
	if ruleIDs(closeB) != "no_small_talk" || ruleIDs(strangerB) != "intro" {
		t.Errorf("rules close=%s stranger=%s", ruleIDs(closeB), ruleIDs(strangerB))
	}
	// The contact sets warmth 4 outright after the familiarity layer: it wins.
	if c := p.Contact("c_boss"); c.Knobs == nil {
		c.Knobs = &domain.Knobs{Warmth: ip(4)}
	} else {
		c.Knobs.Warmth = ip(4)
	}
	b := mustResolve(t, p, Input{To: []string{"c_boss"}})
	if got := knob(b, "warmth"); got != "4@contact:c_boss" {
		t.Errorf("later layer wins: %s", got)
	}
	if len(b.To) != 1 || b.To[0].Familiarity != "stranger" {
		t.Errorf("recipient familiarity: %+v", b.To)
	}
}

func TestFamiliarityMissingWarns(t *testing.T) {
	b := mustResolve(t, v3(), Input{To: []string{"c_peer"}})
	found := false
	for _, w := range b.Warnings {
		found = found || strings.Contains(w, "c_peer has no familiarity")
	}
	if !found {
		t.Errorf("warnings: %v", b.Warnings)
	}
}

// An attribute value is a layer: its knobs apply, attr rules apply.
func TestAttributeLayer(t *testing.T) {
	b := mustResolve(t, v3(), Input{To: []string{"c_client"}})
	if got := knob(b, "emoji"); got != `"none"@attr:customer_tier=A` {
		t.Errorf("emoji %s", got)
	}
	if b.Gate.Approval != "required" || ruleIDs(b) != "tier_a_review" {
		t.Errorf("gate %+v rules %s", b.Gate, ruleIDs(b))
	}
}

// A chat brief: the chat first, then each key member resolved alone and
// combined; the boss's line limit applies to the chat message.
func TestChatBrief(t *testing.T) {
	b := mustResolve(t, v3(), Input{To: []string{"g_chat"}, Channel: "lark"})
	if len(b.To) != 2 || b.To[0].ID != "g_chat" || b.To[0].Kind != "chat" || b.To[1].ID != "c_boss" {
		t.Fatalf("to: %+v", b.To)
	}
	if m := b.To[1]; !m.Mention || m.Via != "g_chat" || m.GroupRole != "发起人" {
		t.Errorf("key member: %+v", m)
	}
	if len(b.To[0].Reach) != 1 || b.To[0].Reach[0].Fields["chat_id"] != "oc_x" {
		t.Errorf("chat reach: %+v", b.To[0].Reach)
	}
	if got := knob(b, "length.max_lines"); !strings.HasPrefix(got, "3@contact:c_boss") {
		t.Errorf("max_lines %s: the boss's limit binds the chat message", got)
	}
	ids := ruleIDs(b)
	for _, want := range []string{"no_private", "mention_actor", "chat_ticket"} {
		if !strings.Contains(ids, want) {
			t.Errorf("rules %s lack %s", ids, want)
		}
	}
	// Non-key members are not resolved.
	for _, r := range b.To {
		if r.ID == "c_dev" || r.ID == "c_peer" {
			t.Errorf("non-key member %s resolved", r.ID)
		}
	}
	if !strings.Contains(strings.Join(b.Warnings, " "), "writing to the chat g_chat") {
		t.Errorf("warnings %v", b.Warnings)
	}
	// Group rule order: group_kind before scenario, group after channel.
	if b.Must[0].RuleID != "no_private" {
		t.Errorf("must %+v", b.Must)
	}
}

func TestProjectIsNotARecipient(t *testing.T) {
	_, err := Resolve(v3(), Input{To: []string{"g_proj"}})
	var nf *NotFoundError
	if !errors.As(err, &nf) || nf.Kind != "chat" || nf.ID != "g_proj" {
		t.Fatalf("err %v", err)
	}
}

func TestReachChat(t *testing.T) {
	p := v3()
	p.Contact("c_boss").Accounts = domain.Accounts{{Platform: "lark", Fields: map[string]string{"open_id": "ou_boss"}}}
	r, err := ReachFor(p, "g_chat", "feishu")
	if err != nil {
		t.Fatal(err)
	}
	if r.Kind != "chat" || r.Accounts[0].Fields["chat_id"] != "oc_x" || len(r.KeyMembers) != 1 || r.KeyMembers[0].Accounts[0].Fields["open_id"] != "ou_boss" {
		t.Fatalf("reach %+v", r)
	}
	var na *NoAccountError
	if _, err := ReachFor(p, "g_chat", "wechat"); !errors.As(err, &na) {
		t.Fatalf("no wechat account: %v", err)
	}
}
