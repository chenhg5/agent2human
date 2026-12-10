package cli

import (
	"strings"
	"testing"
)

type disclosureOut struct {
	Allowed   bool
	Clearance string
	LimitedBy *struct{ ID, Name, Via, From string } `json:"limited_by"`
	Matched   []struct {
		Category, Level, Term string
		Above                 bool
	}
	Reason, Suggestion string
}

// clearanceHome: groupHome plus an intern, an external customer, and a
// chat with the boss, a peer and the customer.
func clearanceHome(t *testing.T) string {
	t.Helper()
	home := groupHome(t)
	ok(t, home, nil, "contact", "add", "--id", "c_wang", "--name", "小王", "--role", "intern")
	ok(t, home, nil, "contact", "add", "--id", "c_liu", "--name", "刘总", "--role", "customer")
	ok(t, home, nil, "group", "add", "--id", "g_ext", "--name", "客户对接群", "--kind", "chat")
	for _, m := range []string{"c_zhang", "c_liu"} {
		ok(t, home, nil, "group", "member", "add", "--id", "g_ext", "--contact", m)
	}
	ok(t, home, nil, "group", "member", "add", "--id", "g_ext", "--contact", "c_zhang", "--key")
	return home
}

func TestClearanceFromRolesAndRaise(t *testing.T) {
	home := clearanceHome(t)
	var c struct {
		Clearance     string
		ClearanceFrom string `json:"clearance_from"`
	}
	for id, want := range map[string]string{"c_zhang": "restricted", "c_li": "internal", "c_wang": "public", "c_liu": "public"} {
		ok(t, home, &c, "contact", "get", "--id", id)
		if c.Clearance != want {
			t.Errorf("%s: clearance %s (%s), want %s", id, c.Clearance, c.ClearanceFrom, want)
		}
	}
	// Raising warns, also in the dry run; lowering does not.
	r := run(t, home, "contact", "update", "--id", "c_wang", "--clearance", "confidential", "--dry-run")
	if r.code != ExitDryRun || !strings.Contains(r.stdout, "clearance_raised: c_wang goes from public to confidential") {
		t.Fatalf("dry run: %d %s", r.code, r.stdout)
	}
	var w struct{ Warnings []string }
	ok(t, home, &w, "contact", "update", "--id", "c_wang", "--clearance", "confidential")
	if len(w.Warnings) != 1 || !strings.HasPrefix(w.Warnings[0], "clearance_raised") {
		t.Fatalf("warnings %v", w.Warnings)
	}
	w.Warnings = nil
	ok(t, home, &w, "contact", "update", "--id", "c_wang", "--clearance", "")
	if len(w.Warnings) != 0 {
		t.Errorf("going back to the role's level warned: %v", w.Warnings)
	}
	ok(t, home, &c, "contact", "get", "--id", "c_wang")
	if c.Clearance != "public" || c.ClearanceFrom != "role:intern" {
		t.Errorf("after clearing: %+v", c)
	}
	assertError(t, run(t, home, "contact", "update", "--id", "c_wang", "--clearance", "secret"), ExitUsage, "invalid_clearance")
}

func TestDisclosureBriefAndDraft(t *testing.T) {
	home := clearanceHome(t)
	out := run(t, home, "brief", "get", "--to", "c_wang", "--scenario", "ask_info").stdout
	for _, want := range []string{`"clearance": "public"`, `"rule_id": "no_disclosure_above_clearance"`, `"id": "compensation"`, `"type": "disclosure"`} {
		if !strings.Contains(out, want) {
			t.Errorf("intern brief lacks %s", want)
		}
	}
	r := run(t, home, "draft", "check", "--to", "c_wang", "--scenario", "ask_info", "--file", writeFile(t, "d.json", `{"text": "今年年终奖按两个月发。"}`))
	if r.code != ExitBlocked || !strings.Contains(r.stdout, "提到「年终奖」（薪酬，机密），小王的级别是公开") {
		t.Fatalf("draft to intern: %d %s", r.code, r.stdout)
	}
	r = run(t, home, "draft", "check", "--to", "c_wang", "--scenario", "ask_info", "--file", writeFile(t, "d2.json", `{"text": "年终奖的安排我这边不方便透露，可以问一下 HR。"}`))
	if strings.Contains(r.stdout, "提到「年终奖」") {
		t.Errorf("a negated mention was blocked: %s", r.stdout)
	}
	// The boss may be told.
	r = run(t, home, "draft", "check", "--to", "c_zhang", "--scenario", "status_update", "--file", writeFile(t, "d3.json", `{"text": "年终奖方案已出。"}`))
	if strings.Contains(r.stdout, "no_disclosure_above_clearance") && strings.Contains(r.stdout, `"pass": false`) && strings.Contains(r.stdout, "年终奖」") {
		t.Errorf("boss blocked: %s", r.stdout)
	}
}

func TestDisclosureCheckCommand(t *testing.T) {
	home := clearanceHome(t)
	var d disclosureOut
	ok(t, home, &d, "disclosure", "check", "--to", "c_wang", "--topic", "今年年终奖怎么发")
	if d.Allowed || d.Clearance != "public" || len(d.Matched) != 1 || d.Matched[0].Category != "compensation" || !d.Matched[0].Above || !strings.Contains(d.Suggestion, "婉拒") {
		t.Fatalf("intern: %+v", d)
	}
	ok(t, home, &d, "disclosure", "check", "--to", "c_zhang", "--topic", "今年年终奖怎么发")
	if !d.Allowed || d.Clearance != "restricted" {
		t.Fatalf("boss: %+v", d)
	}
	ok(t, home, &d, "disclosure", "check", "--to", "c_li", "--topic", "周五团建")
	if !d.Allowed || len(d.Matched) != 0 {
		t.Fatalf("nothing sensitive: %+v", d)
	}
	assertError(t, run(t, home, "disclosure", "check", "--to", "c_nobody", "--topic", "x"), ExitNotFound, "contact_not_found")
	assertError(t, run(t, home, "disclosure", "check", "--to", "g_pay", "--topic", "x"), ExitNotFound, "not_a_chat")
}

// Acceptance 7 and 8: a chat counts as its lowest member, key or not.
func TestChatClearance(t *testing.T) {
	home := clearanceHome(t)
	// g_pay_chat: the boss (key) and 李工 (peer, internal): internal.
	var b struct {
		To         []struct{ ID, Clearance string }
		Disclosure struct {
			Clearance string
			LimitedBy struct{ ID, Via string } `json:"limited_by"`
		}
	}
	ok(t, home, &b, "brief", "get", "--to", "g_pay_chat", "--scenario", "status_update")
	if b.Disclosure.Clearance != "internal" || b.To[0].Clearance != "internal" || b.Disclosure.LimitedBy.ID != "c_li" || b.Disclosure.LimitedBy.Via != "g_pay_chat" {
		t.Fatalf("chat with an internal member: %+v", b)
	}
	// g_ext has an external customer: a contract amount is blocked, and the
	// evidence names the chat and the member.
	r := run(t, home, "draft", "check", "--to", "g_ext", "--scenario", "status_update", "--file", writeFile(t, "d.json", `{"text": "合同金额已经确认，下周签。"}`))
	if r.code != ExitBlocked || !strings.Contains(r.stdout, "群「客户对接群」里级别最低的刘总是公开") {
		t.Fatalf("contract amount to a chat with a customer: %d %s", r.code, r.stdout)
	}
	// A group can declare itself public when its members are not all recorded.
	ok(t, home, nil, "group", "update", "--id", "g_pay_chat", "--clearance", "public")
	ok(t, home, &b, "brief", "get", "--to", "g_pay_chat", "--scenario", "status_update")
	if b.Disclosure.Clearance != "public" || b.Disclosure.LimitedBy.ID != "g_pay_chat" {
		t.Fatalf("group clearance: %+v", b.Disclosure)
	}
}

func TestSensitivityCommands(t *testing.T) {
	home := initHome(t)
	var list []struct{ ID, Level string }
	ok(t, home, &list, "sensitivity", "list")
	if len(list) != 6 {
		t.Fatalf("default categories: %+v", list)
	}
	if r := run(t, home, "sensitivity", "add", "--id", "bonus_pool", "--name", "奖金池", "--level", "confidential", "--term", "奖金池", "--dry-run"); r.code != ExitDryRun {
		t.Fatalf("add --dry-run: %d %s", r.code, r.stderr)
	}
	ok(t, home, nil, "sensitivity", "add", "--id", "bonus_pool", "--name", "奖金池", "--level", "confidential", "--term", "奖金池,奖金包")
	ok(t, home, nil, "sensitivity", "update", "--id", "bonus_pool", "--level", "restricted", "--remove-term", "奖金包")
	var c struct {
		Category struct {
			Level string
			Terms []string
		}
	}
	ok(t, home, &c, "sensitivity", "update", "--id", "bonus_pool", "--description", "年度奖金池总额")
	if c.Category.Level != "restricted" || strings.Join(c.Category.Terms, ",") != "奖金池" {
		t.Fatalf("update: %+v", c)
	}
	assertError(t, run(t, home, "sensitivity", "add", "--id", "bonus_pool", "--name", "x", "--level", "internal", "--term", "x"), ExitConflict, "sensitivity_exists")
	assertError(t, run(t, home, "sensitivity", "add", "--id", "x", "--name", "x", "--level", "public", "--term", "x"), ExitUsage, "invalid_level")
	assertError(t, run(t, home, "sensitivity", "update", "--id", "nope", "--level", "internal"), ExitNotFound, "sensitivity_not_found")
	assertError(t, run(t, home, "sensitivity", "update", "--id", "bonus_pool"), ExitUsage, "nothing_to_update")
	assertError(t, run(t, home, "sensitivity", "update", "--id", "bonus_pool", "--remove-term", "nope"), ExitNotFound, "term_not_found")
	ok(t, home, nil, "sensitivity", "remove", "--id", "bonus_pool")
	assertError(t, run(t, home, "sensitivity", "remove", "--id", "bonus_pool"), ExitNotFound, "sensitivity_not_found")
}

func TestClearanceOnlyOnAllowedLayers(t *testing.T) {
	home := initHome(t)
	pack := writeFile(t, "p.yaml", `version: 3
attributes:
  - name: tier
    type: enum
    values: [A]
    description: 等级
    layers:
      A: {knobs: {clearance: restricted}}
scenarios:
  - id: s_x
    name: x
    knobs: {clearance: internal}
`)
	r := run(t, home, "policy", "validate", "--file", pack)
	if r.code != ExitUsage || !strings.Contains(r.stderr, "attributes[0].layers.A.knobs.clearance") || !strings.Contains(r.stderr, "scenarios[0].knobs.clearance") {
		t.Fatalf("validate: %d %s", r.code, r.stderr)
	}
}

// After upgrading from v0.2 there are no categories: briefs and checks
// warn, and sensitivity add --defaults brings in the default pack's.
func TestSensitivityDefaultsAfterUpgrade(t *testing.T) {
	home := upgradedHome(t, "v0.2.0")
	r := run(t, home, "brief", "get", "--to", "c_li", "--scenario", "ask_info")
	if !strings.Contains(r.stdout, "no_sensitivity_categories") || !strings.Contains(r.stdout, "a2h sensitivity add --defaults") {
		t.Fatalf("brief warning: %s", r.stdout)
	}
	r = run(t, home, "draft", "check", "--to", "c_li", "--file", writeFile(t, "d.json", `{"text": "收到"}`))
	if !strings.Contains(r.stdout, "no_sensitivity_categories") {
		t.Fatalf("draft check warning: %s", r.stdout)
	}
	var dc disclosureOut
	var dw struct{ Warnings []string }
	r = run(t, home, "disclosure", "check", "--to", "c_li", "--topic", "合同金额")
	decodeInto(t, r.stdout, &dc)
	decodeInto(t, r.stdout, &dw)
	if r.code != ExitOK || !dc.Allowed || len(dw.Warnings) != 1 || !strings.HasPrefix(dw.Warnings[0], "no_sensitivity_categories") ||
		!strings.HasPrefix(dc.Reason, "无法判断") || strings.Contains(dc.Reason, "可以谈") || !strings.Contains(dc.Suggestion, "sensitivity add --defaults") {
		t.Fatalf("disclosure check without categories: %d %s", r.code, r.stdout)
	}
	var out struct {
		Lang           string
		Added, Skipped []string
		Changed        bool
	}
	r = run(t, home, "sensitivity", "add", "--defaults", "--dry-run")
	if strings.Contains(run(t, home, "sensitivity", "list").stdout, "compensation") {
		t.Fatal("the dry run wrote")
	}
	if r.code != ExitDryRun || !strings.Contains(r.stdout, `"lang": "zh"`) || strings.Count(r.stdout, `"op": "create"`) != 6 {
		t.Fatalf("dry run: %d %s", r.code, r.stdout)
	}
	ok(t, home, nil, "sensitivity", "add", "--id", "compensation", "--name", "工资", "--level", "restricted", "--term", "工资")
	ok(t, home, &out, "sensitivity", "add", "--defaults")
	if out.Lang != "zh" || len(out.Added) != 5 || strings.Join(out.Skipped, ",") != "compensation" {
		t.Fatalf("defaults: %+v", out)
	}
	var list []struct{ ID, Name, Level string }
	ok(t, home, &list, "sensitivity", "list")
	for _, c := range list {
		if c.ID == "compensation" && (c.Name != "工资" || c.Level != "restricted") {
			t.Errorf("an existing category was overwritten: %+v", c)
		}
	}
	ok(t, home, &out, "sensitivity", "add", "--defaults")
	if out.Changed || len(out.Added) != 0 || len(out.Skipped) != 6 {
		t.Errorf("second run: %+v", out)
	}
	if strings.Contains(run(t, home, "brief", "get", "--to", "c_li", "--scenario", "ask_info").stdout, "no_sensitivity_categories") {
		t.Error("warning stays after adding categories")
	}
	assertError(t, run(t, home, "sensitivity", "add", "--defaults", "--id", "x"), ExitUsage, "conflicting_flags")
	assertError(t, run(t, home, "sensitivity", "add", "--defaults", "--lang", "fr"), ExitUsage, "invalid_language")
	assertError(t, run(t, home, "sensitivity", "add", "--id", "x", "--name", "x", "--level", "internal"), ExitUsage, "missing_flag")
	// English defaults on request.
	fresh := upgradedHome(t, "v0.2.0")
	ok(t, fresh, &out, "sensitivity", "add", "--defaults", "--lang", "en")
	ok(t, fresh, &list, "sensitivity", "list")
	if out.Lang != "en" || len(list) != 6 || list[0].Name != "Compensation" {
		t.Errorf("english defaults: %+v %+v", out, list)
	}
}
