package resolve

import (
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/policy"
)

var update = flag.Bool("update", false, "rewrite golden files")

func ip(v int) *int       { return &v }
func sp(v string) *string { return &v }
func bp(v bool) *bool     { return &v }

func rule(id, scope, strength string, enforcement ...string) domain.Rule {
	if len(enforcement) == 0 {
		enforcement = []string{"guide"}
	}
	return domain.Rule{ID: id, Scope: scope, Category: "tone", Statement: "规则 " + id, Strength: strength,
		Enforcement: enforcement, Overridable: bp(strength != "must"), Enabled: bp(true), Version: 1}
}

// base: global → manager → boss; a scenario and a channel.
func base() *domain.Policy {
	return &domain.Policy{
		Knobs: &domain.Knobs{Formality: ip(3), Emoji: sp("few"), Structure: sp("conclusion_first"),
			Length: &domain.Length{MaxChars: ip(600), Level: sp("short")}, Timing: &domain.Timing{CooldownMinutes: ip(10)}},
		Roles: []domain.Role{
			{ID: "manager", Name: "上级", Knobs: &domain.Knobs{Formality: ip(4), Length: &domain.Length{MaxLines: ip(6)}}},
			{ID: "boss", Name: "老板", Extends: "manager", Knobs: &domain.Knobs{Length: &domain.Length{MaxLines: ip(4), MaxChars: ip(900)}, Emoji: sp("none")}},
			{ID: "peer", Name: "平级", Knobs: &domain.Knobs{Formality: ip(2), Emoji: sp("free"), Structure: sp("bullets")}},
		},
		Scenarios: []domain.Scenario{{ID: "s", Name: "场景", Template: []string{"summary", "ask"}, Knobs: &domain.Knobs{Warmth: ip(4)}}},
		Platforms: []domain.PlatformLayer{{Name: "lark", Knobs: &domain.Knobs{Length: &domain.Length{MaxChars: ip(300)}}}},
		Contacts: []domain.Contact{
			{ID: "c_boss", Name: "老板", Roles: []domain.ContactRole{{Role: "boss", Primary: true}}, Knobs: &domain.Knobs{Length: &domain.Length{MaxLines: ip(3)}, Timing: &domain.Timing{CooldownMinutes: ip(60)}}},
			{ID: "c_peer", Name: "同事", Roles: []domain.ContactRole{{Role: "peer", Primary: true}}},
			{ID: "c_none", Name: "无角色"},
		},
	}
}

func mustResolve(t *testing.T, p *domain.Policy, in Input) *Brief {
	t.Helper()
	b, err := Resolve(p, in)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func knob(b *Brief, path string) string {
	k, ok := b.Knobs[path]
	if !ok {
		return "-"
	}
	v, _ := json.Marshal(k.Value)
	return string(v) + "@" + k.From
}

// Rule 1: the most specific layer wins; role chain applies parent → child.
func TestKnobsMostSpecificWins(t *testing.T) {
	b := mustResolve(t, base(), Input{To: []string{"c_boss"}, Scenario: "s"})
	cases := map[string]string{
		"formality":        `4@role:manager`,            // manager overrides global; boss inherits
		"emoji":            `"none"@role:boss`,          // child overrides
		"structure":        `"conclusion_first"@global`, // nobody overrides
		"warmth":           `4@scenario:s`,
		"length.max_chars": `600@global`, // boss's 900 is looser: limits only tighten
		"length.max_lines": `3@contact:c_boss`,
	}
	for path, want := range cases {
		if got := knob(b, path); got != want {
			t.Errorf("%s = %s, want %s", path, got, want)
		}
	}
}

// Rule 1: with several roles, the primary role's chain applies last.
func TestPrimaryRoleTakesPrecedence(t *testing.T) {
	p := base()
	p.Contacts = append(p.Contacts, domain.Contact{ID: "c_both", Name: "x", Roles: []domain.ContactRole{{Role: "peer", Primary: true}, {Role: "boss"}}})
	b := mustResolve(t, p, Input{To: []string{"c_both"}, Scenario: "s"})
	if got := knob(b, "formality"); got != `2@role:peer` {
		t.Fatalf("formality %s, want the primary role's", got)
	}
	if got := knob(b, "length.max_lines"); got != `4@role:boss` {
		t.Fatalf("limits still tighten across roles: %s", got)
	}
}

// Rule 3: numeric limits only tighten; From names the deciding layer.
func TestLimitsOnlyTighten(t *testing.T) {
	b := mustResolve(t, base(), Input{To: []string{"c_boss"}, Scenario: "s", Channel: "lark"})
	cases := map[string]string{
		"length.max_chars":        `300@platform:lark`,
		"length.max_lines":        `3@contact:c_boss`,
		"timing.cooldown_minutes": `60@contact:c_boss`, // cooldown tightens upwards
	}
	for path, want := range cases {
		if got := knob(b, path); got != want {
			t.Errorf("%s = %s, want %s", path, got, want)
		}
	}
}

// Rule 2: rules are unioned; disable_rules turns off any rule (must ones
// too) from the same or a less specific layer only.
func TestRulesUnionAndDisable(t *testing.T) {
	p := base()
	p.Rules = []domain.Rule{
		rule("g_soft", "global", "should"), rule("g_hard", "global", "must"),
		rule("m_rule", "role:manager", "should"), rule("b_rule", "role:boss", "should"),
		rule("s_rule", "scenario:s", "should"), rule("c_rule", "contact:c_boss", "should"),
		rule("p_rule", "role:peer", "should"),
	}
	p.Contacts[0].DisableRules = []string{"g_soft", "g_hard"} // contact disables global rules, must ones too
	p.Roles[0].DisableRules = []string{"c_rule"}              // a role may not disable a contact rule
	b := mustResolve(t, p, Input{To: []string{"c_boss"}, Scenario: "s"})
	var got []string
	for _, it := range userRules(append(b.Must, b.Should...)) {
		got = append(got, it.RuleID)
	}
	if strings.Join(got, ",") != "m_rule,b_rule,s_rule,c_rule" {
		t.Fatalf("active rules %v", got)
	}
	if len(b.Disabled) != 2 || b.Disabled[0].RuleID != "g_hard" || b.Disabled[1].RuleID != "g_soft" || b.Disabled[1].From != "contact:c_boss" || b.Disabled[1].Scope != "global" {
		t.Fatalf("disabled %+v", b.Disabled)
	}
	w := strings.Join(b.Warnings, "\n")
	if strings.Contains(w, "cannot disable g_hard") || !strings.Contains(w, "cannot disable c_rule") {
		t.Fatalf("warnings %v", b.Warnings)
	}
}

func TestDisabledRuleIsAllowed(t *testing.T) {
	p := base()
	r := rule("off", "global", "should")
	r.Enabled = bp(false)
	p.Rules = []domain.Rule{r}
	b := mustResolve(t, p, Input{To: []string{"c_peer"}, Scenario: "s"})
	if len(userRules(b.Must))+len(b.Should)+len(b.Avoid) != 0 {
		t.Fatal("rules with enabled: false must not apply")
	}
}

// userRules drops the rule a2h adds to every brief.
func userRules(items []Item) []Item {
	var out []Item
	for _, it := range items {
		if it.RuleID != AgentDenialRuleID && it.RuleID != InsultsRuleID {
			out = append(out, it)
		}
	}
	return out
}

// No rule is built in: a brief checks only what the policy holds.
func TestNoBuiltInRules(t *testing.T) {
	p := base()
	p.Sensitivity = []domain.Sensitivity{{ID: "pay", Name: "薪酬", Level: "confidential", Terms: []string{"工资"}}}
	checksOf := func(b *Brief) map[string]Check {
		out := map[string]Check{}
		for _, c := range b.Checks {
			out[c.RuleID] = c
		}
		return out
	}
	b := mustResolve(t, p, Input{To: []string{"c_peer"}})
	got := checksOf(b)
	for _, id := range []string{AgentDenialRuleID, InsultsRuleID, DisclosureRuleID} {
		if _, ok := got[id]; ok {
			t.Fatalf("%s checked without being in the policy: %+v", id, b.Checks)
		}
	}
	if len(b.Must) != 0 || len(b.JudgeItems) != 0 {
		t.Fatalf("must %+v judge %+v", b.Must, b.JudgeItems)
	}
	if len(b.Disclosure.Withheld) != 1 {
		t.Fatalf("withheld %+v: the categories still resolve", b.Disclosure.Withheld)
	}

	// The same rules written into the policy are checked like any other.
	withCheck := func(id, typ string, enf ...string) domain.Rule {
		r := rule(id, "global", "must", enf...)
		r.Check = map[string]any{"type": typ}
		return r
	}
	p.Rules = []domain.Rule{withCheck(InsultsRuleID, "no_insults", "check", "judge"), withCheck(AgentDenialRuleID, "no_agent_denial", "check"),
		withCheck(DisclosureRuleID, "disclosure", "check", "judge")}
	b = mustResolve(t, p, Input{To: []string{"c_peer"}})
	got = checksOf(b)
	if got[InsultsRuleID].Type != "no_insults" || got[AgentDenialRuleID].Type != "no_agent_denial" || got[InsultsRuleID].From != "global" {
		t.Fatalf("checks %+v", b.Checks)
	}
	d := got[DisclosureRuleID]
	if d.Type != "disclosure" || d.Params["clearance"] != domain.DefaultClearance || d.Params["categories"] == nil || d.Strength != "must" {
		t.Fatalf("disclosure check %+v", d)
	}
	var judged []string
	for _, j := range b.JudgeItems {
		judged = append(judged, j.RuleID+": "+j.Question)
	}
	if len(judged) != 2 || !strings.Contains(judged[0], "规则 no_insults") || !strings.Contains(judged[1], "薪酬") {
		t.Fatalf("judge items %v", judged)
	}

	// Nothing withheld: the disclosure rule has nothing to check.
	p.Sensitivity = nil
	b = mustResolve(t, p, Input{To: []string{"c_peer"}})
	if _, ok := checksOf(b)[DisclosureRuleID]; ok {
		t.Fatalf("disclosure checked with nothing withheld: %+v", b.Checks)
	}
}

// Rule 4: several recipients combine to the strictest, rules and gates union.
func TestSeveralRecipients(t *testing.T) {
	p := base()
	p.Rules = []domain.Rule{rule("approve_boss", "role:boss", "must", "approval"), rule("p_rule", "role:peer", "should")}
	p.Contacts[1].DisableRules = []string{"p_rule"}
	b := mustResolve(t, p, Input{To: []string{"c_peer", "c_boss", "c_peer"}, Scenario: "s"})
	if len(b.To) != 2 || b.To[0].ID != "c_peer" {
		t.Fatalf("recipients %+v (duplicates dropped, order kept)", b.To)
	}
	cases := map[string]string{
		"formality":        `4@role:manager`,            // highest
		"emoji":            `"none"@role:boss`,          // most conservative
		"length.max_lines": `3@contact:c_boss`,          // smallest (peer has none)
		"structure":        `"conclusion_first"@global`, // from the most formal recipient
	}
	for path, want := range cases {
		if got := knob(b, path); got != want {
			t.Errorf("%s = %s, want %s", path, got, want)
		}
	}
	if b.Gate.Approval != "required" || b.Gate.Reasons[0].RuleID != "approve_boss" {
		t.Fatalf("gate %+v", b.Gate)
	}
	w := strings.Join(b.Warnings, "\n")
	if !strings.Contains(w, "several recipients (c_peer, c_boss)") || !strings.Contains(w, "knob structure differs") {
		t.Fatalf("warnings %v", b.Warnings)
	}
	// p_rule is disabled for c_peer and does not apply to c_boss.
	if len(b.Disabled) != 1 || b.Disabled[0].RuleID != "p_rule" {
		t.Fatalf("disabled %+v", b.Disabled)
	}
}

func TestNumericChecksTighten(t *testing.T) {
	p := base()
	chk := func(id, strength string, value int) domain.Rule {
		r := rule(id, "global", strength, "check")
		r.Check = map[string]any{"type": "max_chars", "value": value}
		return r
	}
	p.Rules = []domain.Rule{chk("soft_300", "should", 300), chk("hard_600", "must", 600), chk("soft_500", "should", 500)}
	b := mustResolve(t, p, Input{To: []string{"c_peer"}, Scenario: "s"})
	var got []string
	for _, c := range b.Checks {
		if c.Type == "max_chars" {
			v, _ := json.Marshal(c.Params["value"])
			got = append(got, c.RuleID+"="+string(v)+"/"+c.Strength+"+"+strings.Join(c.Covers, "+"))
		}
	}
	// must ≤600 stays (stronger); should ≤300 covers the looser should ≤500 and the global knob (600).
	if strings.Join(got, " ") != "hard_600=600/must+ soft_300=300/should+soft_500+knob:length.max_chars" {
		t.Fatalf("checks %v", got)
	}
}

func TestChecksJudgeGate(t *testing.T) {
	p := base()
	c := rule("no_promise", "global", "must", "check", "judge")
	c.Check = map[string]any{"type": "commitment_terms", "terms": []any{"保证"}}
	p.Rules = []domain.Rule{c, rule("needs_ok", "role:boss", "must", "approval")}
	b := mustResolve(t, p, Input{To: []string{"c_boss"}, Scenario: "s"})
	if len(b.JudgeItems) != 1 || b.JudgeItems[0].RuleID != "no_promise" || !strings.Contains(b.JudgeItems[0].Question, "规则 no_promise") {
		t.Fatalf("judge %+v", b.JudgeItems)
	}
	found := false
	for _, ch := range b.Checks {
		if ch.RuleID == "no_promise" && ch.Type == "commitment_terms" && ch.Params["type"] == nil {
			found = true
		}
	}
	if !found {
		t.Fatalf("checks %+v", b.Checks)
	}
	if b.Gate.Approval != "required" {
		t.Fatal("gate")
	}
	for _, it := range append(b.Must, b.Should...) {
		if it.RuleID == "needs_ok" {
			t.Fatal("approval-only rules belong in the gate, not in do/dont")
		}
	}
	nb := mustResolve(t, p, Input{To: []string{"c_peer"}, Scenario: "s"})
	if nb.Gate.Approval != "none" || len(nb.Gate.Reasons) != 0 {
		t.Fatalf("peer gate %+v", nb.Gate)
	}
}

func TestItemsGroupedByStrength(t *testing.T) {
	p := base()
	p.Rules = []domain.Rule{rule("m", "global", "must"), rule("s", "global", "should"), rule("a", "global", "avoid"),
		rule("m_check", "global", "must", "check", "guide")}
	p.Rules[3].Check = map[string]any{"type": "secret_patterns"}
	b := mustResolve(t, p, Input{To: []string{"c_peer"}, Scenario: "s"})
	ids := func(items []Item) string {
		var out []string
		for _, it := range items {
			out = append(out, it.RuleID)
		}
		return strings.Join(out, ",")
	}
	if ids(userRules(b.Must)) != "m,m_check" || ids(b.Should) != "s" || ids(b.Avoid) != "a" {
		t.Fatalf("must=%s should=%s avoid=%s", ids(b.Must), ids(b.Should), ids(b.Avoid))
	}
}

func TestHonorificStaysPerRecipient(t *testing.T) {
	p := base()
	p.Contacts[0].Knobs.Honorific = sp("王总")
	p.Contacts[1].Knobs = &domain.Knobs{Honorific: sp("小李")}
	for _, to := range [][]string{{"c_boss"}, {"c_boss", "c_peer"}} {
		b := mustResolve(t, p, Input{To: to, Scenario: "s"})
		if b.To[0].Honorific != "王总" || (len(b.To) > 1 && b.To[1].Honorific != "小李") {
			t.Fatalf("%v: recipients %+v", to, b.To)
		}
		if _, ok := b.Knobs["honorific"]; ok {
			t.Fatalf("%v: honorific must not be a merged knob", to)
		}
		if strings.Contains(strings.Join(b.Warnings, ""), "honorific") {
			t.Fatalf("%v: no honorific warning expected: %v", to, b.Warnings)
		}
	}
}

func TestWarningsAndErrors(t *testing.T) {
	b := mustResolve(t, base(), Input{To: []string{"c_none"}, Scenario: "s"})
	if !strings.Contains(strings.Join(b.Warnings, ""), "c_none has no role") {
		t.Fatalf("warnings %v", b.Warnings)
	}
	for _, in := range []Input{
		{To: []string{"c_x"}, Scenario: "s"},
		{To: []string{"c_boss"}, Scenario: "x"},
		{To: []string{"c_boss"}, Scenario: "s", Channel: "not a name"},
	} {
		var nf *NotFoundError
		if _, err := Resolve(base(), in); !errors.As(err, &nf) {
			t.Errorf("%+v: want NotFoundError, got %v", in, err)
		}
	}
}

// --- golden tests on the default pack plus synthetic people ---

func goldenPolicy(t *testing.T) *domain.Policy {
	t.Helper()
	def, err := policy.Parse(policy.DefaultPack())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/people.yaml")
	if err != nil {
		t.Fatal(err)
	}
	people, err := policy.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	p := policy.Merge(policy.Merge(&domain.Policy{}, def.Policy, false), people.Policy, false)
	if ps := p.ValidateRefs(); len(ps) > 0 {
		t.Fatal(ps)
	}
	return p
}

func TestGolden(t *testing.T) {
	cases := []struct {
		name string
		in   Input
	}{
		{"zhang_bad_news", Input{To: []string{"c_zhang"}, Scenario: "bad_news"}},
		{"li_ask_info", Input{To: []string{"c_li"}, Scenario: "ask_info"}},
		{"zhang_li_status_update", Input{To: []string{"c_zhang", "c_li"}, Scenario: "status_update"}},
		{"wang_disable_rules", Input{To: []string{"c_wang"}, Scenario: "request_decision", Channel: "lark"}},
	}
	p := goldenPolicy(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.in.PolicyVersion = "pv_test"
			b := mustResolve(t, p, tc.in)
			got, _ := json.MarshalIndent(b, "", "  ")
			got = append(got, '\n')
			path := filepath.Join("testdata", "golden", tc.name+".json")
			if *update {
				if err := os.WriteFile(path, got, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v (run go test ./internal/resolve -update)", err)
			}
			if string(got) != string(want) {
				t.Fatalf("brief differs from %s (run with -update if intended):\n%s", path, got)
			}
			// Same input, same output.
			again, _ := json.MarshalIndent(mustResolve(t, p, tc.in), "", "  ")
			if string(again)+"\n" != string(got) {
				t.Fatal("output is not stable")
			}
		})
	}
}

func TestGoldenBriefsDiffer(t *testing.T) {
	p := goldenPolicy(t)
	zhang := mustResolve(t, p, Input{To: []string{"c_zhang"}, Scenario: "bad_news"})
	li := mustResolve(t, p, Input{To: []string{"c_li"}, Scenario: "ask_info"})
	for _, path := range []string{"formality", "emoji", "length.max_lines"} {
		if knob(zhang, path) == knob(li, path) {
			t.Errorf("%s should differ: %s", path, knob(zhang, path))
		}
	}
	if zhang.Gate.Approval != "required" || li.Gate.Approval != "none" {
		t.Errorf("gates: %s %s", zhang.Gate.Approval, li.Gate.Approval)
	}
	// Every item explains where it came from.
	for _, b := range []*Brief{zhang, li} {
		for _, k := range b.Knobs {
			if k.From == "" {
				t.Fatal("knob without source")
			}
		}
		for _, it := range append(append(b.Must, b.Should...), b.Avoid...) {
			if it.From == "" || it.RuleID == "" || it.RuleVersion == 0 {
				t.Fatalf("item without source: %+v", it)
			}
		}
	}
}

// Locale is a layer between global and the role chain: global → locale →
// role → ... → contact, and From shows locale:<tag>.
func TestLocaleLayerOrder(t *testing.T) {
	p := base()
	p.Locale = "zh-CN"
	p.Locales = map[string]*domain.LocaleLayer{
		"en-US": {Knobs: &domain.Knobs{Directness: ip(5), Warmth: ip(2), Formality: ip(2), Length: &domain.Length{MaxChars: ip(500)}}},
	}
	p.Rules = []domain.Rule{rule("first_names", "locale:en-US", "should"), rule("zh_titles", "locale:zh-CN", "should")}
	p.Contacts[0].Locale = "en-US" // c_boss
	p.Contacts[0].Knobs.Warmth = ip(3)

	b := mustResolve(t, p, Input{To: []string{"c_boss"}, Scenario: "s"})
	cases := map[string]string{
		"directness":       `5@locale:en-US`,   // set only by the locale layer
		"formality":        `4@role:manager`,   // the role chain overrides the locale
		"warmth":           `3@contact:c_boss`, // the contact overrides everything
		"length.max_chars": `500@locale:en-US`, // limits tighten across layers
	}
	for path, want := range cases {
		if got := knob(b, path); got != want {
			t.Errorf("%s = %s, want %s", path, got, want)
		}
	}
	if b.Locale != "en-US" || b.To[0].Locale != "en-US" {
		t.Fatalf("locale %q / %q", b.Locale, b.To[0].Locale)
	}
	var rules []string
	for _, it := range b.Should {
		rules = append(rules, it.RuleID+"@"+it.From)
	}
	if strings.Join(rules, ",") != "first_names@locale:en-US" {
		t.Fatalf("only the recipient's locale rules apply: %v", rules)
	}

	// Without a contact locale, the policy default applies.
	nb := mustResolve(t, p, Input{To: []string{"c_peer"}, Scenario: "s"})
	if nb.Locale != "zh-CN" || nb.Should[0].RuleID != "zh_titles" {
		t.Fatalf("default locale: %q %+v", nb.Locale, nb.Should)
	}
	// Without any locale setting, the language knob decides.
	p.Locale = ""
	if got := mustResolve(t, p, Input{To: []string{"c_peer"}, Scenario: "s"}).Locale; got != "zh-CN" {
		t.Fatalf("derived locale %q", got)
	}
}

func TestSeveralLocalesWarn(t *testing.T) {
	p := base()
	p.Contacts[0].Locale = "en-US"
	p.Contacts[1].Locale = "zh-CN"
	b := mustResolve(t, p, Input{To: []string{"c_boss", "c_peer"}, Scenario: "s"})
	w := strings.Join(b.Warnings, "\n")
	if !strings.Contains(w, "recipients use different locales (en-US, zh-CN)") || !strings.Contains(w, "separate message") {
		t.Fatalf("warnings: %v", b.Warnings)
	}
	p.Contacts[1].Locale = "en-US"
	if w := strings.Join(mustResolve(t, p, Input{To: []string{"c_boss", "c_peer"}, Scenario: "s"}).Warnings, "\n"); strings.Contains(w, "locales") {
		t.Fatalf("same locale should not warn: %s", w)
	}
}

// Any platform name is a layer: rules on platform:<name> apply there, and
// an unknown platform is plain text with no other effect.
func TestAnyPlatformIsALayer(t *testing.T) {
	p := base()
	p.Rules = append(p.Rules, domain.Rule{ID: "md_limit", Scope: "platform:mastodon", Category: "format", Statement: "At most 500", Strength: "must",
		Enforcement: []string{"check"}, Check: map[string]any{"type": "max_chars", "value": 500}, Overridable: bp(false), Enabled: bp(true)})
	b := mustResolve(t, p, Input{To: []string{"c_peer"}, Scenario: "s", Channel: "Mastodon"})
	found := false
	for _, c := range b.Checks {
		if c.RuleID == "md_limit" && c.From == "platform:mastodon" {
			found = true
		}
	}
	if !found || b.Channel == nil || b.Channel.ID != "mastodon" || b.Format.Capabilities.Markdown || b.Format.MaxChars != 500 {
		t.Fatalf("checks %+v channel %+v format %+v", b.Checks, b.Channel, b.Format)
	}
	b = mustResolve(t, p, Input{To: []string{"c_peer"}, Scenario: "s", Channel: "推特"})
	for _, c := range b.Checks {
		if c.RuleID == "md_limit" {
			t.Fatal("a mastodon rule applied on 推特")
		}
	}
	if b.Channel.ID != "推特" {
		t.Fatalf("channel %+v", b.Channel)
	}
	b = mustResolve(t, p, Input{To: []string{"c_peer"}, Scenario: "s", Channel: "飞书"})
	if b.Channel.ID != "lark" || !b.Format.Capabilities.Card {
		t.Fatalf("飞书 is lark: %+v %+v", b.Channel, b.Format.Capabilities)
	}
}
