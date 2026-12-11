package cli

import (
	"strings"
	"testing"
)

// Scenarios were removed in v0.11. Older agents still pass --scenario:
// it is accepted everywhere, changes nothing and says so.
func TestScenarioIgnored(t *testing.T) {
	home := judgeHome(t)
	ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工", "--role", "peer")
	type brief struct {
		Knobs map[string]struct{ Value any }
		Must  []struct {
			RuleID string `json:"rule_id"`
		}
		Template []string
		Scenario struct{ ID string }
		Warnings []string
	}
	var plain, old brief
	ok(t, home, &plain, "brief", "get", "--to", "c_zhang")
	ok(t, home, &old, "brief", "get", "--to", "c_zhang", "--scenario", "bad_news")
	if canonJSON(plain.Knobs) != canonJSON(old.Knobs) || canonJSON(plain.Must) != canonJSON(old.Must) || old.Scenario.ID != "" || len(old.Template) != 0 {
		t.Fatalf("--scenario changed the brief:\n%+v\n%+v", plain, old)
	}
	if !strings.Contains(strings.Join(old.Warnings, "\n"), "scenario_ignored") || strings.Contains(strings.Join(plain.Warnings, "\n"), "scenario_ignored") {
		t.Fatalf("warnings: %v / %v", plain.Warnings, old.Warnings)
	}
	g := run(t, home, "brief", "get", "--to", "c_zhang", "--plain", "--scenario", "bad_news")
	if g.code != ExitOK || !strings.Contains(g.stdout, "scenario_ignored") {
		t.Fatalf("plain: %d %s", g.code, g.stdout)
	}
	// Any id, even one that never existed.
	ok(t, home, nil, "brief", "get", "--to", "c_zhang", "--scenario", "no_such_thing")

	// Verdicts are the same with and without it.
	for _, text := range []string{"张总，接口周三上线", "张总，保证周五完成", "张总您好！！！😀😀"} {
		f := writeFile(t, "d.json", `{"text": "`+text+`"}`)
		a, b := run(t, home, "draft", "check", "--to", "c_zhang", "--file", f), run(t, home, "draft", "check", "--to", "c_zhang", "--scenario", "push_back", "--file", f)
		if a.code != b.code || !strings.Contains(b.stdout, "scenario_ignored") {
			t.Errorf("%s: %d vs %d", text, a.code, b.code)
		}
	}

	// The log and voice corrections take it and warn; nothing is stored.
	var lr struct {
		Message  struct{ Scenario string }
		Warnings []string
	}
	ok(t, home, &lr, "message", "log", "add", "--to", "c_li", "--scenario", "ask_info", "--method", "human", "--status", "sent", "--text", "收到")
	if lr.Message.Scenario != "" || !strings.Contains(strings.Join(lr.Warnings, "\n"), "scenario_ignored") {
		t.Fatalf("log: %+v", lr)
	}
	var vr struct{ Warnings []string }
	ok(t, home, &vr, "voice", "correct", "--to", "c_li", "--scenario", "ask_info", "--original", "李工您好，麻烦您", "--text", "李工，麻烦")
	if !strings.Contains(strings.Join(vr.Warnings, "\n"), "scenario_ignored") {
		t.Fatalf("voice: %+v", vr)
	}

	// scenario list and get still answer, empty; they are not in help.
	var list []map[string]any
	ok(t, home, &list, "scenario", "list", "--query", "bad")
	if list == nil || len(list) != 0 {
		t.Fatalf("scenario list: %v", list)
	}
	if h := run(t, home, "--help"); strings.Contains(h.stdout, "scenario") {
		t.Errorf("help still lists scenarios:\n%s", h.stdout)
	}
	if h := run(t, home, "brief", "get", "--help"); strings.Contains(h.stdout, "--scenario") {
		t.Errorf("brief get help still shows --scenario")
	}

	// Nothing new goes on a scenario.
	assertError(t, run(t, home, "rule", "add", "--scope", "scenario:bad_news", "--kind", "should", "--text", "先说影响"), ExitUsage, "scope_removed")
	assertError(t, run(t, home, "knob", "set", "--scope", "scenario:bad_news", "--set", "warmth=4"), ExitUsage, "scope_removed")
}

// Ghostwritten messages wait for the user by what they say: bad news,
// push-back, an apology, a decision asked for. A negation does not count,
// and messages signed by the agent are not held.
func TestGhostwriteRiskByContent(t *testing.T) {
	home := ghostHome(t)
	enableAsUser(t, home, "c_wang")
	for text, want := range map[string]string{
		"王总，上线要延期一周":                  "坏消息",
		"王总，这个需求这周做不了":                "推回",
		"王总，抱歉，是我们的问题":                "道歉",
		"王总，两个方案您定一下":                 "拍板",
		"Wang, the launch is delayed": "坏消息",
	} {
		d, _ := ghostDraftCheck(t, home, text, "--to", "c_wang")
		if d.Gate.Approval != "required" || !strings.Contains(reasonTexts(d.Gate.Reasons), want) {
			t.Errorf("%s: gate %+v", text, d.Gate)
		}
	}
	for _, text := range []string{"王总，上线没有延期", "王总，不用道歉", "王总，好的，收到"} {
		if d, _ := ghostDraftCheck(t, home, text, "--to", "c_wang"); hasReason(d.Gate.Reasons, "as_user_high_risk") {
			t.Errorf("%s: gated %+v", text, d.Gate)
		}
	}
	// Signed by the agent: no ghostwriting approval.
	if d, _ := ghostDraftCheck(t, home, "李工，上线要延期一周", "--to", "c_li"); hasReason(d.Gate.Reasons, "as_user_high_risk") {
		t.Errorf("agent draft gated: %+v", d.Gate)
	}
	// Switched to as_user for one message: held the same way.
	d, _ := ghostDraftCheck(t, home, "李工，上线要延期一周", "--to", "c_li", "--identity", "as_user", "--said", "这条用我的口吻发")
	if d.Gate.Approval != "required" || !hasReason(d.Gate.Reasons, "as_user_high_risk") {
		t.Errorf("requested as_user not gated: %+v", d.Gate)
	}
}

// A v0.10.1 database: unchanged built-in scenarios and their rules go, the
// user's own and changed ones stay without effect, and both briefs and
// policy validate say which. History keeps its scenario.
func TestUpgradeRemovesScenarios(t *testing.T) {
	home := upgradedHome(t, "v0.10.1")
	var v struct {
		SchemaVersion int `json:"schema_version"`
		PolicyFormat  int `json:"policy_format"`
	}
	ok(t, home, &v, "version")
	if v.PolicyFormat != 8 {
		t.Fatalf("version: %+v", v)
	}
	export := run(t, home, "policy", "export").stdout
	if strings.Contains(export, "scenarios:") || strings.Contains(export, "bad_news_early") || strings.Contains(export, "follow_up_reference") ||
		!strings.Contains(export, "my_bad_news") || strings.Contains(export, "scenarios: [") {
		t.Fatalf("export after upgrade:\n%s", export)
	}
	if !strings.HasPrefix(export, "version: 8\n") {
		t.Fatalf("export version: %.40s", export)
	}
	var b struct{ Warnings []string }
	ok(t, home, &b, "brief", "get", "--to", "c_li")
	w := strings.Join(b.Warnings, "\n")
	if !strings.Contains(w, "scenario_leftovers") || !strings.Contains(w, "my_bad_news") || !strings.Contains(w, "scenario:client_reply") || !strings.Contains(w, "scenario:follow_up") {
		t.Fatalf("brief warnings: %v", b.Warnings)
	}
	out := decode(t, run(t, home, "policy", "validate", "--file", writeFile(t, "p.yaml", export)).stdout)
	if vw := canonJSON(out["warnings"]); !strings.Contains(vw, "scenario_leftovers") {
		t.Fatalf("validate warnings: %s", vw)
	}
	// The kept rule does not apply.
	var full struct {
		Should []struct {
			RuleID string `json:"rule_id"`
		}
	}
	ok(t, home, &full, "brief", "get", "--to", "c_zhang")
	if strings.Contains(canonJSON(full.Should), "my_bad_news") {
		t.Fatal("a scenario rule still applies")
	}
	var logs []struct{ Scenario string }
	ok(t, home, &logs, "message", "log", "list")
	if len(logs) != 1 || logs[0].Scenario != "ask_info" {
		t.Fatalf("history lost its scenario: %+v", logs)
	}
	// The risk rule lost its scenarios and got the new wording.
	var r struct {
		Statement string
		Check     map[string]any
	}
	ok(t, home, &r, "rule", "get", "--id", "as_user_high_risk")
	if _, has := r.Check["scenarios"]; has || !strings.Contains(r.Statement, "内容里") {
		t.Fatalf("as_user_high_risk: %+v", r)
	}
	// Export then apply --prune changes nothing; the kept scenarios stay.
	var a applyOut
	ok(t, home, &a, "policy", "apply", "--file", writeFile(t, "e.yaml", export), "--prune")
	if a.Changed {
		t.Fatalf("re-apply changed: %+v", a)
	}
}

// An older policy file with scenarios still imports: built-in ones are
// dropped, the user's kept without effect, with a warning.
func TestOldPolicyFileImports(t *testing.T) {
	home := initHome(t)
	old := `version: 7
scenarios:
  - id: thanks
    name: 感谢
    description: 感谢对方的具体帮助
    template: [specific_help, impact]
    knobs: {warmth: 5}
  - id: client_reply
    name: 回复客户
    template: [summary]
rules:
  - id: bad_news_early
    scope: scenario:bad_news
    category: content
    statement: 坏消息开门见山，说清影响范围和补救方案，不淡化
    strength: must
    enforcement: [guide, judge]
  - id: reply_fast
    scope: scenario:client_reply
    category: timing
    statement: 当天回复
    strength: should
    enforcement: [guide]
`
	f := writeFile(t, "old.yaml", old)
	out := decode(t, run(t, home, "policy", "validate", "--file", f).stdout)
	vw := canonJSON(out["warnings"])
	if !strings.Contains(vw, "scenarios_removed") || !strings.Contains(vw, "scenario:thanks") || !strings.Contains(vw, "client_reply") {
		t.Fatalf("validate: %s", vw)
	}
	var a struct {
		Warnings []string
	}
	ok(t, home, &a, "policy", "apply", "--file", f)
	w := strings.Join(a.Warnings, "\n")
	if !strings.Contains(w, "scenarios_removed") || !strings.Contains(w, "reply_fast") {
		t.Fatalf("apply warnings: %v", a.Warnings)
	}
	export := run(t, home, "policy", "export").stdout
	if strings.Contains(export, "bad_news_early") || !strings.Contains(export, "reply_fast") || strings.Contains(export, "scenarios:") {
		t.Fatalf("export:\n%s", export)
	}
}
