package policy

import (
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/domain"
)

func mustParse(t *testing.T, src string) *Pack {
	t.Helper()
	p, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDefaultPack(t *testing.T) {
	p := mustParse(t, string(DefaultPack()))
	if ps := p.Policy.ValidateRefs(); len(ps) > 0 {
		t.Fatal(ps)
	}
	want := map[string]bool{"boss": true, "manager": true, "peer": true, "cross_team": true, "report": true, "customer": true, "user": true, "partner": true}
	for _, r := range p.Policy.Roles {
		delete(want, r.ID)
	}
	if len(want) > 0 {
		t.Fatalf("default roles missing: %v", want)
	}
	if n := len(p.Policy.Scenarios); n != 8 {
		t.Fatalf("%d scenarios, want 8", n)
	}
	global := 0
	for _, r := range p.Policy.Rules {
		if r.Scope == "global" {
			global++
		}
	}
	if global < 12 {
		t.Fatalf("%d global principles, want at least 12", global)
	}
}

func TestRoundTrip(t *testing.T) {
	p := mustParse(t, string(DefaultPack()))
	out, err := Marshal(p.Policy)
	if err != nil {
		t.Fatal(err)
	}
	q := mustParse(t, string(out))
	if d := Diff(p.Policy, q.Policy); len(d) != 0 {
		t.Fatalf("round trip changed: %+v", d)
	}
	again, _ := Marshal(q.Policy)
	if string(again) != string(out) {
		t.Fatal("export is not stable")
	}
}

func TestParseErrorsAreLocated(t *testing.T) {
	cases := []struct {
		name, src string
		line      int
		want      string
	}{
		{"empty", "  \n", 0, "empty"},
		{"not a mapping", "- a\n- b\n", 1, "mapping"},
		{"syntax", "roles:\n  - id: a\n    name: b\n    extends: : x\n", 4, "mapping values are not allowed"},
		{"unknown field", "roles:\n  - id: a\n    name: b\n    color: red\n", 4, "field color not found"},
		{"wrong type", "roles:\n  - id: a\n    name: b\n    knobs: {formality: high}\n", 4, "cannot unmarshal"},
		{"bad value", "rules:\n  - id: r\n    scope: global\n    category: mood\n    statement: s\n    strength: should\n", 4, "rules[0].category"},
		{"nested", "contacts:\n  - id: c\n    name: n\n    identities:\n      - phone:+86 138 0000 0000\n      - fax:1\n", 6, "unknown identity kind"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(tc.src))
			inv, ok := err.(*InvalidError)
			if !ok {
				t.Fatalf("want *InvalidError, got %v", err)
			}
			p := inv.Problems[0]
			if p.Line != tc.line || !strings.Contains(p.String(), tc.want) {
				t.Fatalf("got %+v; want line %d containing %q", p, tc.line, tc.want)
			}
		})
	}
}

func TestLocateByID(t *testing.T) {
	src := "roles:\n  - id: a\n    name: A\n  - id: b\n    name: B\n    extends: zz\n"
	p := mustParse(t, src)
	got := p.Locate(p.Policy.ValidateRefs())
	if len(got) != 1 || got[0].Line != 6 || got[0].Path != "roles[b].extends" {
		t.Fatalf("got %+v", got)
	}
}

func TestMergeAndDiff(t *testing.T) {
	cur := mustParse(t, `
knobs: {formality: 3}
roles:
  - {id: a, name: A}
  - {id: b, name: B}
rules:
  - {id: r1, scope: global, category: tone, statement: old, strength: should}
  - {id: r2, scope: global, category: tone, statement: keep, strength: should}
`).Policy
	cur = Merge(&domain.Policy{}, cur, false) // assign versions
	pack := mustParse(t, `
roles:
  - {id: a, name: A2}
  - {id: c, name: C}
rules:
  - {id: r1, scope: global, category: tone, statement: new, strength: should}
`).Policy

	kept := Merge(cur, pack, false)
	if kept.Knobs == nil || len(kept.Roles) != 3 || len(kept.Rules) != 2 {
		t.Fatalf("merge without prune lost objects: %+v", kept)
	}
	got := Diff(cur, kept)
	want := []Change{
		{Op: "update", Kind: "role", Target: "a", Fields: []string{"name"}},
		{Op: "create", Kind: "role", Target: "c"},
		{Op: "update", Kind: "rule", Target: "r1", Fields: []string{"statement"}},
	}
	if canon(got) != canon(want) {
		t.Fatalf("diff:\n got %s\nwant %s", canon(got), canon(want))
	}
	for _, r := range kept.Rules {
		if v := map[string]int{"r1": 2, "r2": 1}[r.ID]; r.Version != v {
			t.Fatalf("rule %s version %d, want %d", r.ID, r.Version, v)
		}
	}

	pruned := Merge(cur, pack, true)
	got = Diff(cur, pruned)
	deletes := 0
	for _, c := range got {
		if c.Op == "delete" {
			deletes++
		}
	}
	if deletes != 3 { // knobs, role b, rule r2
		t.Fatalf("prune: %s", canon(got))
	}
	if d := Diff(pruned, Merge(pruned, pack, true)); len(d) != 0 {
		t.Fatalf("second apply not empty: %s", canon(d))
	}
}
