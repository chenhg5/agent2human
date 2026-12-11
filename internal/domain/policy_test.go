package domain

import (
	"strings"
	"testing"
)

func ip(v int) *int       { return &v }
func sp(v string) *string { return &v }
func bp(v bool) *bool     { return &v }

func paths(ps []Problem) string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Path+": "+p.Message)
	}
	return strings.Join(out, "\n")
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name string
		p    Policy
		want string // substring of one problem; "" means valid
	}{
		{"valid", Policy{Roles: []Role{{ID: "boss", Name: "老板"}}}, ""},
		{"bad version", Policy{Version: 9}, "version: unsupported"},
		{"bad id", Policy{Roles: []Role{{ID: "Boss", Name: "x"}}}, "roles[0].id"},
		{"duplicate id", Policy{Roles: []Role{{ID: "a", Name: "x"}, {ID: "a", Name: "y"}}}, "roles[1].id: duplicate"},
		{"missing name", Policy{Scenarios: []Scenario{{ID: "s"}}}, "scenarios[0].name: is required"},
		{"self extend", Policy{Roles: []Role{{ID: "a", Name: "x", Extends: "a"}}}, "cannot extend itself"},
		{"knob range", Policy{Knobs: &Knobs{Formality: ip(7)}}, "knobs.formality: must be 1-5"},
		{"knob enum", Policy{Knobs: &Knobs{Emoji: sp("lots")}}, "knobs.emoji"},
		{"quiet hours", Policy{Knobs: &Knobs{Timing: &Timing{QuietHours: sp("10pm-9am")}}}, "knobs.timing.quiet_hours"},
		{"max chars", Policy{Knobs: &Knobs{Length: &Length{MaxChars: ip(0)}}}, "knobs.length.max_chars"},
		{"two primaries", Policy{Contacts: []Contact{{ID: "c", Name: "x", Roles: []ContactRole{{"a", true}, {"b", true}}}}}, "at most one role"},
		{"bad identity", Policy{Contacts: []Contact{{ID: "c", Name: "x", Identities: []Identity{{"phone", "12"}}}}}, "contacts[0].identities[0]"},
		{"dup identity", Policy{Contacts: []Contact{
			{ID: "a", Name: "x", Identities: []Identity{{"email", "A@x.com"}}},
			{ID: "b", Name: "y", Identities: []Identity{{"email", "a@x.com"}}}}}, "also belongs to contact \"a\""},
		{"bad scope", Policy{Rules: []Rule{rule("r", "team:x")}}, "rules[0].scope"},
		{"global with id", Policy{Rules: []Rule{rule("r", "global:x")}}, "global takes no id"},
		{"bad strength", Policy{Rules: []Rule{func() Rule { r := rule("r", "global"); r.Strength = "may"; return r }()}}, "rules[0].strength"},
		{"check without spec", Policy{Rules: []Rule{func() Rule { r := rule("r", "global"); r.Enforcement = []string{"check"}; return r }()}}, "check spec is required"},
		{"spec without check", Policy{Rules: []Rule{func() Rule {
			r := rule("r", "global")
			r.Check = map[string]any{"type": "max_chars", "value": 1}
			return r
		}()}}, "does not include check"},
		{"must overridable", Policy{Rules: []Rule{func() Rule { r := rule("r", "global"); r.Strength = "must"; r.Overridable = bp(true); return r }()}}, "cannot be overridable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := paths(tc.p.Validate())
			if tc.want == "" && got != "" {
				t.Fatalf("want valid, got:\n%s", got)
			}
			if tc.want != "" && !strings.Contains(got, tc.want) {
				t.Fatalf("want a problem containing %q, got:\n%s", tc.want, got)
			}
		})
	}
}

func rule(id, scope string) Rule {
	return Rule{ID: id, Scope: scope, Category: "tone", Statement: "s", Strength: "should", Enforcement: []string{"guide"}}
}

func TestValidateCheckSpec(t *testing.T) {
	cases := []struct {
		spec map[string]any
		want string
	}{
		{map[string]any{"type": "max_chars", "value": 100}, ""},
		{map[string]any{"type": "max_chars", "value": 1.5}, "whole number"},
		{map[string]any{"type": "max_chars"}, "is required"},
		{map[string]any{"type": "forbid_terms", "terms": []any{"a"}}, ""},
		{map[string]any{"type": "forbid_terms", "terms": []any{}}, "non-empty list"},
		{map[string]any{"type": "regex_forbid", "patterns": []any{"("}}, "invalid regular expression"},
		{map[string]any{"type": "secret_patterns"}, ""},
		{map[string]any{"type": "commitment_terms"}, ""},
		{map[string]any{"type": "commitment_terms", "negations": map[string]any{"zh": []any{"不能"}, "en-US": []any{"can't"}}}, ""},
		{map[string]any{"type": "commitment_terms", "negations": []any{"不能"}}, "map locales"},
		{map[string]any{"type": "commitment_terms", "negations": map[string]any{"not a tag!": []any{"x"}}}, "not a locale"},
		{map[string]any{"type": "commitment_terms", "negations": map[string]any{"zh": []any{}}}, "non-empty list"},
		{map[string]any{"type": "language_is", "value": "fr"}, "zh or en"},
		{map[string]any{"type": "max_chars", "value": 1, "extra": 2}, "unknown param"},
		{map[string]any{"type": "quiet_hours"}, "unknown check type"},
	}
	for _, tc := range cases {
		got := paths(ValidateCheckSpec("check", tc.spec))
		if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
			t.Errorf("%v: got %q, want %q", tc.spec, got, tc.want)
		}
	}
}

func TestValidateRefs(t *testing.T) {
	base := func() Policy {
		return Policy{
			Roles:     []Role{{ID: "manager", Name: "上级"}, {ID: "boss", Name: "老板", Extends: "manager"}},
			Scenarios: []Scenario{{ID: "bad_news", Name: "坏消息"}},
			Rules: []Rule{
				func() Rule { r := rule("hard", "global"); r.Strength = "must"; r.Overridable = bp(false); return r }(),
				func() Rule { r := rule("soft", "global"); r.Overridable = bp(true); return r }(),
			},
		}
	}
	cases := []struct {
		name   string
		mutate func(*Policy)
		want   string
	}{
		{"valid", func(*Policy) {}, ""},
		{"unknown parent", func(p *Policy) { p.Roles[0].Extends = "ceo" }, "roles[manager].extends: unknown role"},
		{"cycle", func(p *Policy) { p.Roles[0].Extends = "boss" }, "cycle"},
		{"contact role", func(p *Policy) { p.Contacts = []Contact{{ID: "c", Name: "x", Roles: []ContactRole{{Role: "vip"}}}} }, "contacts[c].roles: unknown role"},
		{"rule scope", func(p *Policy) { p.Rules[0].Scope = "scenario:nope" }, "rules[hard].scope: unknown scenario"},
		{"disable must", func(p *Policy) { p.Roles[1].DisableRules = []string{"hard"} }, ""}, // any rule can be turned off
		{"disable soft", func(p *Policy) { p.Roles[1].DisableRules = []string{"soft"} }, ""},
		{"disable unknown", func(p *Policy) { p.Scenarios[0].DisableRules = []string{"x"} }, "unknown rule"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := base()
			tc.mutate(&p)
			got := paths(p.ValidateRefs())
			if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNormalizeFillsDefaultsAndSorts(t *testing.T) {
	p := Policy{
		Roles:    []Role{{ID: "b", Name: "b"}, {ID: "a", Name: "a", Knobs: &Knobs{}}},
		Rules:    []Rule{{ID: "m", Strength: "must"}, {ID: "s", Strength: "should"}},
		Contacts: []Contact{{ID: "c", Identities: []Identity{{"phone", "13800000000"}, {"email", "X@Y.com"}}}},
	}
	if ps := p.Normalize(); len(ps) != 0 {
		t.Fatal(ps)
	}
	if p.Roles[0].ID != "a" || p.Roles[0].Knobs != nil {
		t.Fatalf("roles not sorted or empty knobs kept: %+v", p.Roles)
	}
	m, s := p.Rules[0], p.Rules[1]
	if m.IsOverridable() || !s.IsOverridable() || !m.IsEnabled() || m.Enforcement[0] != "guide" {
		t.Fatalf("defaults: %+v %+v", m, s)
	}
	if got := p.Contacts[0].Identities; got[0].String() != "email:x@y.com" || got[1].String() != "phone:+8613800000000" {
		t.Fatalf("identities: %v", got)
	}
}

// Platform names are open: any name works, known ones fold their aliases,
// and v0.7 channels become platform layers and limit rules.
func TestPlatformsAreOpen(t *testing.T) {
	for in, want := range map[string]string{"Feishu": "lark", "飞书": "lark", "WeChat": "wechat", "微信": "wechat", " Mastodon ": "mastodon", "推特": "推特", "Bluesky": "bluesky"} {
		if got := CanonicalPlatform(in); got != want {
			t.Errorf("CanonicalPlatform(%q) = %q, want %q", in, got, want)
		}
	}
	for _, bad := range []string{"", "a b", "x:y", "a,b", strings.Repeat("长", 41)} {
		if ValidatePlatformName(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if CanonicalScope("channel:Feishu") != "platform:lark" || CanonicalScope("platform:推特") != "platform:推特" || CanonicalScope("role:boss") != "role:boss" {
		t.Error("CanonicalScope")
	}
	p := Policy{Locale: "zh-CN",
		LegacyChannels: []LegacyChannel{
			{ID: "twitter", Name: "推特", Capabilities: &LegacyCapabilities{MaxChars: 280, Public: true}},
			{ID: "lark", Name: "飞书", Capabilities: &LegacyCapabilities{Card: true}},
			{ID: "slack", Name: "Slack", Knobs: &Knobs{Emoji: sp("none")}},
			{ID: "小红书", Name: "小红书", Capabilities: &LegacyCapabilities{MaxChars: 1000, TitleMaxChars: 20}},
		},
		Rules: []Rule{{ID: "x", Scope: "channel:Feishu", Category: "format", Statement: "s", Strength: "should", Enforcement: []string{"guide"}}},
		Packs: []Pack{{ID: "p", Name: "P", Scopes: []string{"channel:twitter"}}},
	}
	if ps := p.Normalize(); len(ps) > 0 {
		t.Fatal(ps)
	}
	if len(p.Platforms) != 1 || p.Platforms[0].Name != "slack" || p.LegacyChannels != nil {
		t.Errorf("platforms %+v", p.Platforms)
	}
	byID := map[string]Rule{}
	for _, r := range p.Rules {
		byID[r.ID] = r
	}
	if r := byID["twitter_max_chars"]; r.Scope != "platform:twitter" || r.Statement != "正文不超过 280 字" || r.Strength != "must" || r.Check["type"] != "max_chars" {
		t.Errorf("twitter rule %+v", r)
	}
	n := 0
	for id, r := range byID {
		if r.Scope == "platform:小红书" {
			n++
			if !ValidID(id) {
				t.Errorf("rule id %q", id)
			}
		}
	}
	if n != 2 || byID["x"].Scope != "platform:lark" || p.Packs[0].Scopes[0] != "platform:twitter" {
		t.Errorf("%d rules on 小红书; x %+v; pack %+v", n, byID["x"], p.Packs[0])
	}
	if ps := p.Validate(); len(ps) > 0 {
		t.Errorf("validate: %v", ps)
	}
}
