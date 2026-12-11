package domain

import (
	"strings"
	"testing"
)

func v3Policy() *Policy {
	return &Policy{
		Roles: []Role{{ID: "boss", Name: "上级"}},
		Contacts: []Contact{
			{ID: "c_zhang", Name: "张总", Familiarity: "close"},
			{ID: "c_li", Name: "李工", ReportsTo: "c_zhang", Attrs: map[string]string{"customer_tier": "a"}},
		},
		Groups: []Group{
			{ID: "g_pay", Name: "支付项目", Kind: "project", Members: []GroupMember{{Contact: "c_li", Role: " 运维 "}}, Links: []string{"g_chat"}},
			{ID: "g_chat", Name: "对接群", Kind: "chat", Members: []GroupMember{{Contact: "c_zhang", Key: true}},
				Accounts: Accounts{{Platform: "feishu", Fields: map[string]string{"chat_id": "oc_example"}}}},
		},
		Attributes:  []AttributeDef{{Name: "customer_tier", Type: "enum", Values: []string{"A", "B"}, Description: "客户等级"}},
		Familiarity: map[string]*FamiliarityLayer{"close": {Adjust: &Adjust{Formality: intp(-1)}}},
		Rules: []Rule{{ID: "r1", Scope: "attr:customer_tier=A", Category: "content", Statement: "x", Strength: "should"},
			{ID: "r2", Scope: "group_kind:chat", Category: "content", Statement: "x", Strength: "must"},
			{ID: "r3", Scope: "familiarity:stranger", Category: "content", Statement: "x", Strength: "should"},
			{ID: "r4", Scope: "group:g_chat", Category: "content", Statement: "x", Strength: "should"}},
	}
}

func intp(v int) *int { return &v }

func TestV3PolicyValid(t *testing.T) {
	p := v3Policy()
	if ps := p.Validate(); len(ps) > 0 {
		t.Fatal(ps)
	}
	if ps := p.Normalize(); len(ps) > 0 {
		t.Fatal(ps)
	}
	if ps := p.ValidateRefs(); len(ps) > 0 {
		t.Fatal(ps)
	}
	if got := p.Contact("c_li").Attrs["customer_tier"]; got != "A" {
		t.Errorf("enum value normalized to %q, want A", got)
	}
	g := p.Group("g_chat")
	if g.Accounts[0].Platform != "lark" {
		t.Errorf("platform alias not resolved: %s", g.Accounts[0].Platform)
	}
	if p.Group("g_pay").Members[0].Role != "运维" {
		t.Error("member role not trimmed")
	}
	if ms := p.MembershipsOf("c_zhang"); len(ms) != 1 || ms[0].Group != "g_chat" || !ms[0].Key {
		t.Errorf("memberships %+v", ms)
	}
	if got := p.GroupAccountOwner(AccountRef{"lark", "chat_id", "oc_example"}); got != "g_chat" {
		t.Errorf("GroupAccountOwner = %q", got)
	}
}

func TestV3PolicyProblems(t *testing.T) {
	cases := []struct {
		name string
		edit func(p *Policy)
		want string // substring of a problem, from Validate or ValidateRefs
	}{
		{"group kind", func(p *Policy) { p.Groups[0].Kind = "club" }, "groups[0].kind"},
		{"group id clashes with contact", func(p *Policy) { p.Groups[0].ID = "c_li" }, "share one id space"},
		{"member twice", func(p *Policy) { p.Groups[0].Members = append(p.Groups[0].Members, GroupMember{Contact: "c_li"}) }, "listed twice"},
		{"unknown member", func(p *Policy) { p.Groups[0].Members[0].Contact = "c_nobody" }, "unknown contact \"c_nobody\""},
		{"unknown link", func(p *Policy) { p.Groups[0].Links = []string{"g_nope"} }, "unknown group \"g_nope\""},
		{"self link", func(p *Policy) { p.Groups[0].Links = []string{"g_pay"} }, "link to itself"},
		{"accounts on a project", func(p *Policy) {
			p.Groups[0].Accounts = Accounts{{Platform: "lark", Fields: map[string]string{"chat_id": "oc_x"}}}
		}, "only a chat has platform accounts"},
		{"chat id on two groups", func(p *Policy) {
			p.Groups = append(p.Groups, Group{ID: "g_two", Name: "二", Kind: "chat", Accounts: Accounts{{Platform: "lark", Fields: map[string]string{"chat_id": "oc_example"}}}})
		}, "also belongs to group"},
		{"familiarity value", func(p *Policy) { p.Contacts[0].Familiarity = "bestie" }, "contacts[0].familiarity"},
		{"reports to self", func(p *Policy) { p.Contacts[0].ReportsTo = "c_zhang" }, "report to themselves"},
		{"reports to unknown", func(p *Policy) { p.Contacts[0].ReportsTo = "c_nobody" }, "unknown contact \"c_nobody\""},
		{"reporting cycle", func(p *Policy) { p.Contacts[0].ReportsTo = "c_li" }, "reporting cycle"},
		{"unknown attribute", func(p *Policy) { p.Contacts[0].Attrs = map[string]string{"customerTier": "A"} }, "did you mean customer_tier"},
		{"bad enum value", func(p *Policy) { p.Contacts[1].Attrs["customer_tier"] = "Z" }, "must be one of A, B"},
		{"attribute on wrong owner", func(p *Policy) { p.Groups[0].Attrs = map[string]string{"customer_tier": "A"} }, "applies to contacts, not groups"},
		{"reserved attribute name", func(p *Policy) { p.Attributes[0].Name = "familiarity" }, "built-in field"},
		{"attribute without description", func(p *Policy) { p.Attributes[0].Description = "" }, "description"},
		{"enum without values", func(p *Policy) { p.Attributes[0].Values = nil }, "an enum needs values"},
		{"layer on unknown value", func(p *Policy) {
			p.Attributes[0].Layers = map[string]*AttributeLayer{"Z": {Knobs: &Knobs{Formality: intp(4)}}}
		}, "not one of the values"},
		{"too many attributes", func(p *Policy) {
			for i := 0; i < MaxAttributes; i++ {
				p.Attributes = append(p.Attributes, AttributeDef{Name: "a" + strings.Repeat("x", i+1), Type: "text", Description: "d"})
			}
		}, "at most 50 attributes"},
		{"attr scope value", func(p *Policy) { p.Rules[0].Scope = "attr:customer_tier=Z" }, "must be one of A, B"},
		{"attr scope shape", func(p *Policy) { p.Rules[0].Scope = "attr:customer_tier" }, "attr:<name>=<value>"},
		{"unknown familiarity scope", func(p *Policy) { p.Rules[2].Scope = "familiarity:bestie" }, "unknown familiarity"},
		{"unknown group kind scope", func(p *Policy) { p.Rules[1].Scope = "group_kind:club" }, "unknown group_kind"},
		{"unknown familiarity level", func(p *Policy) { p.Familiarity["bestie"] = &FamiliarityLayer{} }, "unknown familiarity level"},
		{"adjust out of range", func(p *Policy) { p.Familiarity["close"].Adjust.Formality = intp(-5) }, "between -4 and +4"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := v3Policy()
			c.edit(p)
			ps := p.Validate()
			if len(ps) == 0 {
				p.Normalize()
				ps = p.ValidateRefs()
			}
			for _, pr := range ps {
				if strings.Contains(pr.Error(), c.want) {
					return
				}
			}
			t.Errorf("want a problem containing %q, got %v", c.want, ps)
		})
	}
}

func TestAttributeValues(t *testing.T) {
	cases := []struct {
		def       AttributeDef
		in, want  string
		wantError bool
	}{
		{AttributeDef{Name: "n", Type: "number"}, " 3.50 ", "3.5", false},
		{AttributeDef{Name: "n", Type: "number"}, "three", "", true},
		{AttributeDef{Name: "d", Type: "date"}, "2026-12-31", "2026-12-31", false},
		{AttributeDef{Name: "d", Type: "date"}, "31/12/2026", "", true},
		{AttributeDef{Name: "e", Type: "enum", Values: []string{"A", "B"}}, "b", "B", false},
		{AttributeDef{Name: "t", Type: "text"}, "  华东 ", "华东", false},
		{AttributeDef{Name: "t", Type: "text"}, "  ", "", true},
	}
	for _, c := range cases {
		got, err := c.def.NormalizeValue(c.in)
		if (err != nil) != c.wantError || got != c.want {
			t.Errorf("%s(%q) = %q, %v", c.def.Type, c.in, got, err)
		}
	}
}

func TestSimilarNames(t *testing.T) {
	names := []string{"customer_tier", "region", "contract_end"}
	if got := SimilarNames("customerTier", names); len(got) == 0 || got[0] != "customer_tier" {
		t.Errorf("customerTier → %v", got)
	}
	if got := SimilarNames("regoin", names); len(got) == 0 || got[0] != "region" {
		t.Errorf("regoin → %v", got)
	}
	if got := SimilarNames("budget", names); len(got) != 0 {
		t.Errorf("budget → %v, want none", got)
	}
}

func TestMergeContactsV3Fields(t *testing.T) {
	from := Contact{ID: "c_a", Name: "A", Aliases: []string{"老A"}, Responsibilities: []string{"运维"}, Familiarity: "close", Attrs: map[string]string{"tier": "A", "region": "北"}}
	into := Contact{ID: "c_b", Name: "A", Aliases: []string{"阿A"}, Familiarity: "familiar", Attrs: map[string]string{"tier": "B"}}
	out, conflicts := MergeContacts(from, into)
	if strings.Join(out.Aliases, ",") != "阿A,老A" || strings.Join(out.Responsibilities, ",") != "运维" {
		t.Errorf("lists %v %v", out.Aliases, out.Responsibilities)
	}
	if out.Familiarity != "familiar" || out.Attrs["tier"] != "B" || out.Attrs["region"] != "北" {
		t.Errorf("merged %+v", out)
	}
	var fields []string
	for _, c := range conflicts {
		fields = append(fields, c.Field)
	}
	if strings.Join(fields, ",") != "familiarity,attrs.tier" {
		t.Errorf("conflicts %v", fields)
	}
}

func TestGroupPlatformFields(t *testing.T) {
	for _, pl := range KnownPlatforms {
		n := 0
		for _, f := range pl.Fields {
			if f.Group {
				n++
				if !f.ID || !IsIDField(pl.ID, f.Name) {
					t.Errorf("%s.%s: group fields are identifier fields", pl.ID, f.Name)
				}
			}
		}
		if n == 0 {
			t.Errorf("%s has no group chat field", pl.ID)
		}
	}
}
