package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMaskValue(t *testing.T) {
	cases := []struct{ kind, in, want string }{
		{KindPhone, "+8613800000000", "+86138****0000"},
		{KindPhone, "+14155550100", "+141****0100"},
		{KindPhone, "+12345", "******"},
		{KindEmail, "zhang@example.com", "z***@example.com"},
		{KindEmail, "a@b.co", "a***@b.co"},
		{KindLarkUnionID, "on_abc", "on_abc"},
		{KindSlackUserID, "U123", "U123"},
	}
	for _, tc := range cases {
		if got := MaskValue(tc.kind, tc.in); got != tc.want {
			t.Errorf("MaskValue(%s, %s) = %s, want %s", tc.kind, tc.in, got, tc.want)
		}
	}
	if !Sensitive(KindPhone) || !Sensitive(KindEmail) || Sensitive(KindLarkOpenID) {
		t.Fatal("Sensitive kinds wrong")
	}
}

func TestRoleChain(t *testing.T) {
	p := Policy{Roles: []Role{{ID: "manager"}, {ID: "boss", Extends: "manager"}, {ID: "ceo", Extends: "boss"}, {ID: "loop", Extends: "loop2"}, {ID: "loop2", Extends: "loop"}}}
	cases := map[string]string{"ceo": "[manager boss ceo]", "manager": "[manager]", "nope": "[]", "loop": "[loop2 loop]"}
	for id, want := range cases {
		if got := "[" + strings.Join(p.RoleChain(id), " ") + "]"; got != want {
			t.Errorf("RoleChain(%s) = %s, want %s", id, got, want)
		}
	}
	if !p.HasRole("ceo", "manager") || p.HasRole("manager", "boss") {
		t.Fatal("HasRole wrong")
	}
}

func jsonStr(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestMergeContacts(t *testing.T) {
	from := Contact{ID: "c_a", Name: "张总", Org: "示例科技", Title: "CEO", Notes: "旧备注",
		Roles:        []ContactRole{{Role: "partner", Primary: true}, {Role: "boss"}},
		Identities:   []Identity{{"phone", "+8613800000000"}, {"email", "zhang@example.com"}},
		Tags:         []string{"只看结论", "飞书"},
		Knobs:        &Knobs{Formality: ip(5), Emoji: sp("none"), Length: &Length{MaxLines: ip(5), MaxChars: ip(200)}},
		DisableRules: []string{"concise"}}
	into := Contact{ID: "c_b", Name: "张总", Notes: "新备注",
		Roles:      []ContactRole{{Role: "boss", Primary: true}},
		Identities: []Identity{{"email", "zhang@example.com"}, {"lark_union_id", "on_zhang"}},
		Tags:       []string{"只看结论"},
		Knobs:      &Knobs{Formality: ip(4), Length: &Length{MaxLines: ip(3)}}}

	got, conflicts := MergeContacts(from, into)

	if got.ID != "c_b" || got.Org != "示例科技" || got.Title != "CEO" || got.Notes != "新备注" {
		t.Fatalf("profile: %+v", got)
	}
	if jsonStr(got.Identities) != `[{"kind":"email","value":"zhang@example.com"},{"kind":"lark_union_id","value":"on_zhang"},{"kind":"phone","value":"+8613800000000"}]` {
		t.Fatalf("identities: %s", jsonStr(got.Identities))
	}
	if got.PrimaryRole() != "boss" || len(got.Roles) != 2 || got.Roles[1].Role != "partner" || got.Roles[1].Primary {
		t.Fatalf("roles: %+v", got.Roles)
	}
	if jsonStr(got.Tags) != `["只看结论","飞书"]` || jsonStr(got.DisableRules) != `["concise"]` {
		t.Fatalf("tags/disable: %v %v", got.Tags, got.DisableRules)
	}
	// Knobs: target wins on formality and max_lines; emoji and max_chars come from `from`.
	if *got.Knobs.Formality != 4 || *got.Knobs.Length.MaxLines != 3 || *got.Knobs.Emoji != "none" || *got.Knobs.Length.MaxChars != 200 {
		t.Fatalf("knobs: %s", jsonStr(got.Knobs))
	}
	want := map[string]bool{"notes": true, "primary_role": true, "knobs.formality": true, "knobs.length.max_lines": true}
	for _, c := range conflicts {
		if !want[c.Field] {
			t.Errorf("unexpected conflict %+v", c)
		}
		delete(want, c.Field)
	}
	if len(want) > 0 {
		t.Fatalf("missing conflicts %v in %s", want, jsonStr(conflicts))
	}
}

func TestMergeContactsTakesPrimaryWhenTargetHasNone(t *testing.T) {
	got, _ := MergeContacts(Contact{ID: "a", Name: "x", Roles: []ContactRole{{Role: "peer", Primary: true}}}, Contact{ID: "b", Name: "x"})
	if got.PrimaryRole() != "peer" {
		t.Fatalf("roles %+v", got.Roles)
	}
}

func TestMergeKnobsNil(t *testing.T) {
	k := &Knobs{Warmth: ip(2)}
	if got, c := MergeKnobs(nil, k); got != k || c != nil {
		t.Fatal("nil from")
	}
	if got, c := MergeKnobs(k, nil); got != k || c != nil {
		t.Fatal("nil into")
	}
}
