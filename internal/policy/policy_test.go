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
	if n := len(p.Policy.Scenarios); n != 0 {
		t.Fatalf("%d scenarios: removed in v0.11", n)
	}
	global, work, public := 0, 0, 0
	for _, r := range p.Policy.Rules {
		switch r.Scope {
		case "global":
			global++
		case "pack:work":
			work++
		case "pack:public_post":
			public++
		}
	}
	// Anywhere keeps the baseline; work habits are pack work; public posts
	// pack public_post.
	if global != 10 || work != 8 || public != 4 {
		t.Fatalf("global %d (want 10), pack work %d (want 8), pack public_post %d (want 4)", global, work, public)
	}
	if pk := p.Policy.Pack("work"); pk == nil || strings.Join(pk.Scopes, ",") != "audience:dm,audience:group" {
		t.Fatalf("pack work: %+v", pk)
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

func TestExportFormatTracksExplicitChecks(t *testing.T) {
	p := mustParse(t, string(DefaultPack())).Policy
	plain, err := Marshal(p)
	if err != nil || !strings.HasPrefix(string(plain), "version: 8\n") {
		t.Fatalf("pack without explicit checks should stay format 8: %v\n%.80s", err, plain)
	}
	var checked *domain.Rule
	for i := range p.Rules {
		if p.Rules[i].Check != nil {
			checked = &p.Rules[i]
			break
		}
	}
	if checked == nil {
		t.Fatal("default pack has no checked rule")
	}
	checked.CheckExplicit = true
	newer, err := Marshal(p)
	if err != nil || !strings.HasPrefix(string(newer), "version: 9\n") || !strings.Contains(string(newer), "check_explicit: true") {
		t.Fatalf("explicit check should use format 9: %v\n%.160s", err, newer)
	}
	q := mustParse(t, string(newer)).Policy
	if got := q.Rule(checked.ID); got == nil || !got.CheckExplicit {
		t.Fatalf("check provenance lost on export/import: %+v", got)
	}
	bad := strings.Replace(string(newer), "version: 9", "version: 8", 1)
	if _, err := Parse([]byte(bad)); err == nil || !strings.Contains(err.Error(), "requires policy format 9") {
		t.Fatalf("format 8 must reject format 9 fields: %v", err)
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

func TestLocalesParseMergeRoundTrip(t *testing.T) {
	p := mustParse(t, `
locale: zh-cn
locales:
  en-us:
    description: US workplace habits
    knobs: {directness: 4, language: en}
    disable_rules: []
    rules:
      - {id: first_names, category: tone, statement: Address people by first name, strength: should}
contacts:
  - {id: c_dana, name: Dana, locale: en_us}
`).Policy
	if p.Locale != "zh-CN" || p.Contacts[0].Locale != "en-US" || p.Locales["en-US"] == nil {
		t.Fatalf("canonical tags: %q %q %v", p.Locale, p.Contacts[0].Locale, p.Locales)
	}
	if len(p.Rules) != 1 || p.Rules[0].Scope != "locale:en-US" || len(p.Locales["en-US"].Rules) != 0 {
		t.Fatalf("locale rules should move to rules with scope locale:en-US: %+v", p.Rules)
	}
	out, err := Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	q := mustParse(t, string(out)).Policy
	if d := Diff(p, q); len(d) != 0 {
		t.Fatalf("round trip: %+v\n%s", d, out)
	}
	// Merging a pack that changes one locale reports it, keeps the rest.
	next := mustParse(t, "locales:\n  en-US: {knobs: {directness: 5}}\n  ja-JP: {knobs: {formality: 5}}\n").Policy
	m := Merge(p, next, false)
	if m.Locale != "zh-CN" || len(m.Locales) != 2 {
		t.Fatalf("merge: %+v", m)
	}
	got := canon(Diff(p, m))
	if !strings.Contains(got, `"op":"update","kind":"locale","target":"en-US"`) || !strings.Contains(got, `"op":"create","kind":"locale","target":"ja-JP"`) {
		t.Fatalf("diff: %s", got)
	}
}

func TestLocaleValidation(t *testing.T) {
	for _, src := range []string{
		"locale: english\n",
		"locales:\n  en_US_POSIX: {}\n",
		"contacts:\n  - {id: c, name: c, locale: '12'}\n",
		"locales:\n  en-US:\n    rules:\n      - {id: r, scope: global, category: tone, statement: s, strength: should}\n",
	} {
		if _, err := Parse([]byte(src)); err == nil {
			t.Errorf("want an error for %q", src)
		}
	}
}
