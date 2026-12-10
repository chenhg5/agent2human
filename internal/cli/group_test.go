package cli

import (
	"strings"
	"testing"
)

type groupOut struct {
	ID, Name, Kind, Purpose string
	Aliases                 []string
	Members                 []struct {
		Contact, Name, Role string
		Key                 bool
	}
	Accounts []struct {
		Platform string
		Fields   map[string]string
		Masked   []string
	}
	Attrs map[string]string
	Rules []string
}

type factsOut struct {
	Aliases          []string
	Responsibilities []string
	Familiarity      string
	ReportsTo        string   `json:"reports_to"`
	DirectReports    []string `json:"direct_reports"`
	Groups           []struct {
		Group, Name, Kind, Role string
		Key                     bool
	}
	Attrs map[string]string
}

// groupHome has 张总 (boss), 李工 reporting to 张总, 陈工 (运维), a
// customer_tier attribute, the project g_pay and its chat g_pay_chat.
func groupHome(t *testing.T) string {
	t.Helper()
	home := initHome(t)
	ok(t, home, nil, "contact", "add", "--id", "c_zhang", "--name", "张总", "--role", "boss", "--account", "lark:open_id=ou_zhang")
	ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工", "--role", "peer", "--reports-to", "c_zhang", "--alias", "老李", "--account", "lark:open_id=ou_li")
	ok(t, home, nil, "contact", "add", "--id", "c_chen", "--name", "陈工", "--role", "peer", "--responsibility", "运维", "--familiarity", "familiar")
	ok(t, home, nil, "attribute", "define", "--name", "customer_tier", "--type", "enum", "--values", "A,B,C", "--description", "客户等级", "--searchable")
	ok(t, home, nil, "group", "add", "--id", "g_pay", "--name", "支付项目", "--kind", "project", "--purpose", "支付接口重构", "--alias", "支付")
	ok(t, home, nil, "group", "add", "--id", "g_pay_chat", "--name", "支付对接群", "--kind", "chat", "--link", "g_pay")
	ok(t, home, nil, "group", "member", "add", "--id", "g_pay", "--contact", "c_chen", "--role", "运维")
	ok(t, home, nil, "group", "member", "add", "--id", "g_pay", "--contact", "c_li", "--role", "后端负责人", "--key")
	ok(t, home, nil, "group", "member", "add", "--id", "g_pay_chat", "--contact", "c_zhang", "--key")
	ok(t, home, nil, "group", "member", "add", "--id", "g_pay_chat", "--contact", "c_li")
	ok(t, home, nil, "group", "account", "set", "--id", "g_pay_chat", "--platform", "feishu", "--field", "chat_id=oc_example_pay", "--field", "name=支付对接")
	return home
}

func TestGroupLifecycle(t *testing.T) {
	home := groupHome(t)
	var g groupOut
	ok(t, home, &g, "group", "get", "--id", "g_pay_chat")
	if g.Kind != "chat" || len(g.Members) != 2 || g.Members[0].Contact != "c_zhang" || !g.Members[0].Key || g.Members[0].Name != "张总" {
		t.Fatalf("chat: %+v", g)
	}
	if a := g.Accounts[0]; a.Platform != "lark" || a.Fields["chat_id"] != "oc_***ay" || a.Fields["name"] != "支付对接" || strings.Join(a.Masked, ",") != "chat_id" {
		t.Fatalf("chat accounts are masked: %+v", a)
	}
	ok(t, home, &g, "group", "get", "--id", "g_pay_chat", "--reveal")
	if g.Accounts[0].Fields["chat_id"] != "oc_example_pay" {
		t.Fatalf("--reveal: %+v", g.Accounts[0])
	}
	r := run(t, home, "group", "get", "--id", "g_pay")
	if !strings.Contains(r.stdout, `"linked_from": [`) || !strings.Contains(r.stdout, `"id": "g_pay_chat"`) {
		t.Fatalf("project lists the chat linking to it: %s", r.stdout)
	}

	// member add on an existing member changes role and key.
	ok(t, home, nil, "group", "member", "add", "--id", "g_pay", "--contact", "c_li", "--role", "架构", "--no-key")
	ok(t, home, &g, "group", "get", "--id", "g_pay")
	if m := g.Members[1]; m.Contact != "c_li" || m.Role != "架构" || m.Key {
		t.Fatalf("member update: %+v", g.Members)
	}

	var list []groupOut
	ok(t, home, &list, "group", "list", "--kind", "chat")
	if len(list) != 1 || list[0].ID != "g_pay_chat" {
		t.Fatalf("list --kind chat: %+v", list)
	}

	// contact get shows facts, memberships and direct reports.
	var c factsOut
	ok(t, home, &c, "contact", "get", "--id", "c_li")
	if c.ReportsTo != "c_zhang" || strings.Join(c.Aliases, ",") != "老李" || len(c.Groups) != 2 || c.Groups[0].Group != "g_pay" || c.Groups[0].Role != "架构" {
		t.Fatalf("contact get: %+v", c)
	}
	ok(t, home, &c, "contact", "get", "--id", "c_zhang")
	if strings.Join(c.DirectReports, ",") != "c_li" {
		t.Fatalf("direct reports: %+v", c.DirectReports)
	}

	// Update and dry-run.
	r = run(t, home, "group", "update", "--id", "g_pay", "--purpose", "新的用途", "--add-alias", "payment", "--dry-run")
	if r.code != ExitDryRun || !strings.Contains(r.stdout, `"target": "g_pay"`) {
		t.Fatalf("update --dry-run: %d %s %s", r.code, r.stdout, r.stderr)
	}
	ok(t, home, &g, "group", "get", "--id", "g_pay")
	if g.Purpose != "支付接口重构" {
		t.Fatal("dry run wrote")
	}
	ok(t, home, nil, "group", "update", "--id", "g_pay", "--purpose", "新的用途", "--add-alias", "payment", "--remove-alias", "支付")
	ok(t, home, &g, "group", "get", "--id", "g_pay")
	if g.Purpose != "新的用途" || strings.Join(g.Aliases, ",") != "payment" {
		t.Fatalf("update: %+v", g)
	}

	// Removing a member, an account and the chat.
	ok(t, home, nil, "group", "member", "remove", "--id", "g_pay_chat", "--contact", "c_li")
	ok(t, home, nil, "group", "account", "remove", "--id", "g_pay_chat", "--platform", "lark")
	ok(t, home, &g, "group", "get", "--id", "g_pay_chat")
	if len(g.Members) != 1 || len(g.Accounts) != 0 {
		t.Fatalf("after removes: %+v", g)
	}
	if r := run(t, home, "group", "remove", "--id", "g_pay_chat", "--dry-run"); r.code != ExitDryRun {
		t.Fatalf("remove --dry-run: %d", r.code)
	}
	assertError(t, run(t, home, "group", "remove", "--id", "g_pay_chat"), ExitUsage, "confirmation_required")
	ok(t, home, nil, "group", "remove", "--id", "g_pay_chat", "--yes")
	r = run(t, home, "group", "get", "--id", "g_pay")
	if strings.Contains(r.stdout, "g_pay_chat") {
		t.Fatalf("link to the removed chat remains: %s", r.stdout)
	}
}

func TestGroupErrors(t *testing.T) {
	home := groupHome(t)
	assertError(t, run(t, home, "group", "get", "--id", "g_nope"), ExitNotFound, "group_not_found")
	assertError(t, run(t, home, "group", "add", "--id", "g_pay", "--name", "x", "--kind", "team"), ExitConflict, "group_exists")
	assertError(t, run(t, home, "group", "add", "--id", "c_li", "--name", "x", "--kind", "team"), ExitConflict, "id_taken")
	assertError(t, run(t, home, "contact", "add", "--id", "g_pay", "--name", "x"), ExitConflict, "id_taken")
	assertError(t, run(t, home, "group", "add", "--id", "g_x", "--name", "x", "--kind", "club"), ExitUsage, "invalid_kind")
	assertError(t, run(t, home, "group", "list", "--kind", "club"), ExitUsage, "invalid_kind")
	assertError(t, run(t, home, "group", "add", "--id", "g_x", "--name", "x", "--kind", "team", "--link", "g_nope"), ExitNotFound, "group_not_found")
	assertError(t, run(t, home, "group", "update", "--id", "g_pay"), ExitUsage, "nothing_to_update")
	assertError(t, run(t, home, "group", "member", "add", "--id", "g_pay", "--contact", "c_nobody"), ExitNotFound, "contact_not_found")
	assertError(t, run(t, home, "group", "member", "add", "--id", "g_pay", "--contact", "c_li", "--key", "--no-key"), ExitUsage, "conflicting_flags")
	assertError(t, run(t, home, "group", "member", "remove", "--id", "g_pay", "--contact", "c_zhang"), ExitNotFound, "member_not_found")
	assertError(t, run(t, home, "group", "account", "set", "--id", "g_pay", "--platform", "lark", "--field", "chat_id=oc_x"), ExitUsage, "not_a_chat")
	assertError(t, run(t, home, "group", "account", "remove", "--id", "g_pay_chat", "--platform", "slack"), ExitNotFound, "account_not_found")
	ok(t, home, nil, "group", "add", "--id", "g_other", "--name", "另一个群", "--kind", "chat")
	e := assertError(t, run(t, home, "group", "account", "set", "--id", "g_other", "--platform", "lark", "--field", "chat_id=oc_example_pay"), ExitConflict, "identity_conflict")
	if strings.Contains(e["message"].(string), "oc_example_pay") {
		t.Errorf("conflict repeats the chat id: %v", e["message"])
	}
	// A team or project is not a recipient; the suggestion names its chats and members.
	e = assertError(t, run(t, home, "contact", "reach", "--to", "g_pay"), ExitNotFound, "not_a_chat")
	if s := e["suggestion"].(string); !strings.Contains(s, "g_pay_chat") || !strings.Contains(s, "c_chen (运维)") {
		t.Errorf("suggestion: %s", s)
	}
	assertError(t, run(t, home, "message", "log", "add", "--to", "g_pay", "--text", "x", "--status", "sent", "--method", "api"), ExitNotFound, "not_a_chat")
}

func TestContactFacts(t *testing.T) {
	home := groupHome(t)
	ok(t, home, nil, "contact", "update", "--id", "c_chen", "--alias", "小陈", "--responsibility", "值班", "--familiarity", "close", "--reports-to", "c_li")
	var c factsOut
	ok(t, home, &c, "contact", "get", "--id", "c_chen")
	if strings.Join(c.Aliases, ",") != "小陈" || strings.Join(c.Responsibilities, ",") != "运维,值班" || c.Familiarity != "close" || c.ReportsTo != "c_li" {
		t.Fatalf("facts: %+v", c)
	}
	ok(t, home, nil, "contact", "update", "--id", "c_chen", "--remove-alias", "小陈", "--remove-responsibility", "值班", "--familiarity", "", "--reports-to", "")
	c = factsOut{}
	ok(t, home, &c, "contact", "get", "--id", "c_chen")
	if len(c.Aliases) != 0 || strings.Join(c.Responsibilities, ",") != "运维" || c.Familiarity != "" || c.ReportsTo != "" {
		t.Fatalf("cleared: %+v", c)
	}
	if r := run(t, home, "contact", "update", "--id", "c_chen", "--familiarity", "close", "--dry-run"); r.code != ExitDryRun {
		t.Fatalf("dry run: %d %s", r.code, r.stderr)
	}
	assertError(t, run(t, home, "contact", "update", "--id", "c_chen", "--familiarity", "bestie"), ExitUsage, "invalid_familiarity")
	assertError(t, run(t, home, "contact", "update", "--id", "c_chen", "--reports-to", "c_chen"), ExitUsage, "invalid_reports_to")
	assertError(t, run(t, home, "contact", "update", "--id", "c_zhang", "--reports-to", "c_li"), ExitUsage, "reports_to_cycle")
	assertError(t, run(t, home, "contact", "update", "--id", "c_chen", "--reports-to", "c_nobody"), ExitNotFound, "contact_not_found")
	assertError(t, run(t, home, "contact", "update", "--id", "c_chen", "--remove-alias", "nope"), ExitNotFound, "alias_not_found")
	assertError(t, run(t, home, "contact", "update", "--id", "c_chen", "--remove-responsibility", "nope"), ExitNotFound, "responsibility_not_found")

	// Deleting a contact clears memberships and reports_to pointing at it.
	ok(t, home, nil, "contact", "delete", "--id", "c_zhang", "--yes")
	ok(t, home, &c, "contact", "get", "--id", "c_li")
	if c.ReportsTo != "" {
		t.Fatalf("reports_to still points at a deleted contact: %+v", c)
	}
	var g groupOut
	ok(t, home, &g, "group", "get", "--id", "g_pay_chat")
	if len(g.Members) != 1 || g.Members[0].Contact != "c_li" {
		t.Fatalf("members after delete: %+v", g.Members)
	}
}

func TestMergeMovesMembershipsAndReports(t *testing.T) {
	home := groupHome(t)
	ok(t, home, nil, "contact", "add", "--id", "c_li2", "--name", "李工", "--role", "peer", "--responsibility", "支付接口")
	ok(t, home, nil, "contact", "update", "--id", "c_chen", "--reports-to", "c_li2")
	ok(t, home, nil, "group", "member", "add", "--id", "g_pay", "--contact", "c_li2", "--role", "后端")
	ok(t, home, nil, "group", "add", "--id", "g_team", "--name", "后端组", "--kind", "team")
	ok(t, home, nil, "group", "member", "add", "--id", "g_team", "--contact", "c_li2", "--key")
	ok(t, home, nil, "contact", "merge", "--id", "c_li2", "--into", "c_li")
	var c factsOut
	ok(t, home, &c, "contact", "get", "--id", "c_chen")
	if c.ReportsTo != "c_li" {
		t.Fatalf("reports_to not moved: %+v", c)
	}
	ok(t, home, &c, "contact", "get", "--id", "c_li")
	if strings.Join(c.Responsibilities, ",") != "支付接口" || len(c.Groups) != 3 {
		t.Fatalf("merged: %+v", c)
	}
	for _, m := range c.Groups {
		if m.Group == "g_pay" && (m.Role != "后端负责人" || !m.Key) {
			t.Errorf("existing membership keeps its role: %+v", m)
		}
		if m.Group == "g_team" && !m.Key {
			t.Errorf("moved membership keeps key: %+v", m)
		}
	}
}

func TestAttributes(t *testing.T) {
	home := groupHome(t)
	// Writing an undefined attribute is exit 2 with the closest name.
	e := assertError(t, run(t, home, "contact", "update", "--id", "c_li", "--attr", "customerTier=A"), ExitUsage, "unknown_attribute")
	if !strings.Contains(e["suggestion"].(string), "customer_tier") {
		t.Errorf("suggestion: %v", e["suggestion"])
	}
	assertError(t, run(t, home, "contact", "update", "--id", "c_li", "--attr", "customer_tier=Z"), ExitUsage, "invalid_attr")
	assertError(t, run(t, home, "contact", "update", "--id", "c_li", "--attr", "customer_tier"), ExitUsage, "invalid_attr")
	assertError(t, run(t, home, "group", "update", "--id", "g_pay", "--attr", "customer_tier=A"), ExitUsage, "attribute_not_applicable")
	ok(t, home, nil, "contact", "update", "--id", "c_li", "--attr", "customer_tier=a")
	var c factsOut
	ok(t, home, &c, "contact", "get", "--id", "c_li")
	if c.Attrs["customer_tier"] != "A" {
		t.Fatalf("attrs: %+v", c.Attrs)
	}

	var list []struct {
		Name, Type, Description string
		Values                  []string
		Searchable              bool
		Used                    int
	}
	ok(t, home, &list, "attribute", "list")
	if len(list) != 1 || list[0].Name != "customer_tier" || list[0].Used != 1 || !list[0].Searchable || strings.Join(list[0].Values, ",") != "A,B,C" {
		t.Fatalf("list: %+v", list)
	}

	// Defining: dry-run first; reserved names, missing description, bad type.
	if r := run(t, home, "attribute", "define", "--name", "region", "--type", "text", "--description", "所在区域", "--applies-to", "both", "--dry-run"); r.code != ExitDryRun {
		t.Fatalf("define --dry-run: %d %s", r.code, r.stderr)
	}
	ok(t, home, &list, "attribute", "list")
	if len(list) != 1 {
		t.Fatal("dry run defined the attribute")
	}
	assertError(t, run(t, home, "attribute", "define", "--name", "familiarity", "--type", "text", "--description", "x"), ExitUsage, "reserved_attribute")
	assertError(t, run(t, home, "attribute", "define", "--name", "region", "--type", "text", "--description", " "), ExitUsage, "invalid_input")
	assertError(t, run(t, home, "attribute", "define", "--name", "region", "--type", "color", "--description", "x"), ExitUsage, "invalid_input")
	assertError(t, run(t, home, "attribute", "define", "--name", "region", "--type", "enum", "--description", "x"), ExitUsage, "invalid_input")
	ok(t, home, nil, "attribute", "define", "--name", "region", "--type", "text", "--description", "所在区域", "--applies-to", "both")
	ok(t, home, nil, "group", "update", "--id", "g_pay", "--attr", "region=华东")

	// Redefining must keep existing values valid.
	assertError(t, run(t, home, "attribute", "define", "--name", "customer_tier", "--type", "enum", "--values", "B,C", "--description", "客户等级"), ExitUsage, "invalid_input")

	// Remove is refused while in use.
	e = assertError(t, run(t, home, "attribute", "remove", "--name", "customer_tier"), ExitConflict, "attribute_in_use")
	if used := e["details"].(map[string]any)["used_by"].([]any); len(used) != 1 || used[0] != "c_li" {
		t.Errorf("used_by: %v", used)
	}
	assertError(t, run(t, home, "attribute", "remove", "--name", "customerTier"), ExitUsage, "unknown_attribute")
	ok(t, home, nil, "contact", "update", "--id", "c_li", "--remove-attr", "customer_tier")
	assertError(t, run(t, home, "contact", "update", "--id", "c_li", "--remove-attr", "customer_tier"), ExitNotFound, "attribute_not_set")
	if r := run(t, home, "attribute", "remove", "--name", "customer_tier", "--dry-run"); r.code != ExitDryRun {
		t.Fatalf("remove --dry-run: %d %s", r.code, r.stderr)
	}
	ok(t, home, nil, "attribute", "remove", "--name", "customer_tier")
}

func TestChatAsRecipient(t *testing.T) {
	home := groupHome(t)
	var out reachOut
	r := run(t, home, "contact", "reach", "--to", "g_pay_chat", "--platform", "lark")
	if r.code != ExitOK || !strings.Contains(r.stdout, `"chat_id": "oc_example_pay"`) || !strings.Contains(r.stdout, `"key_members"`) || !strings.Contains(r.stdout, `"open_id": "ou_zhang"`) {
		t.Fatalf("reach a chat: %d %s %s", r.code, r.stdout, r.stderr)
	}
	ok(t, home, &out, "contact", "reach", "--to", "g_pay_chat")
	if out.To[0].ID != "g_pay_chat" || out.To[0].Platforms[0] != "lark" {
		t.Fatalf("reach: %+v", out)
	}
	assertError(t, run(t, home, "contact", "reach", "--to", "g_pay_chat", "--platform", "wechat"), ExitNotFound, "account_not_found")

	var logged logOut
	ok(t, home, &logged, "message", "log", "add", "--to", "g_pay_chat", "--platform", "lark", "--account", "lark.chat_id=oc_example_pay", "--text", "今晚发版", "--status", "sent", "--method", "api")
	if logged.Message.ID == "" || strings.Contains(strings.Join(logged.Warnings, " "), "--account") {
		t.Fatalf("log to a chat: %+v", logged)
	}
	r = run(t, home, "message", "log", "list", "--to", "g_pay_chat")
	if !strings.Contains(r.stdout, logged.Message.ID) {
		t.Fatalf("list by chat: %s", r.stdout)
	}
}

func TestPlatformListGroupFields(t *testing.T) {
	home := initHome(t)
	r := run(t, home, "platform", "list", "--lang", "en")
	for _, want := range []string{`"name": "chat_id"`, `"name": "chatroom_id"`, `"name": "open_conversation_id"`, `"group_fields"`} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("platform list lacks %s", want)
		}
	}
}

type briefOut struct {
	To []struct {
		ID, Kind, Via, Honorific, Familiarity string
		Mention                               bool
		GroupRole                             string `json:"group_role"`
	}
	Knobs map[string]struct {
		Value any
		From  string
	}
	Must, Should []struct {
		RuleID string `json:"rule_id"`
		From   string
	}
	Warnings []string
}

func ruleSet(b briefOut) map[string]bool {
	out := map[string]bool{}
	for _, it := range append(b.Must, b.Should...) {
		out[it.RuleID] = true
	}
	return out
}

func TestChatBriefCLI(t *testing.T) {
	home := groupHome(t)
	ok(t, home, nil, "group", "update", "--id", "g_pay_chat", "--locale", "zh-CN")
	var b briefOut
	ok(t, home, &b, "brief", "get", "--to", "g_pay_chat", "--scenario", "status_update")
	if len(b.To) != 2 || b.To[0].Kind != "chat" || b.To[1].ID != "c_zhang" || !b.To[1].Mention || b.To[1].Via != "g_pay_chat" {
		t.Fatalf("to: %+v", b.To)
	}
	rules := ruleSet(b)
	if !rules["group_no_private"] || !rules["group_mention_actor"] || !rules["boss_no_emoji"] {
		t.Errorf("rules: %v", rules)
	}
	// The boss's line limit (role boss: 6) binds the chat message.
	if k := b.Knobs["length.max_lines"]; k.Value != float64(6) || k.From != "role:boss" {
		t.Errorf("max_lines %+v", k)
	}
	e := assertError(t, run(t, home, "brief", "get", "--to", "g_pay", "--scenario", "status_update"), ExitNotFound, "not_a_chat")
	if !strings.Contains(e["suggestion"].(string), "g_pay_chat") {
		t.Errorf("suggestion %v", e["suggestion"])
	}
}

// Same boss, close vs stranger: only formality, warmth and the
// familiarity rules differ; limits stay.
func TestFamiliarityBriefCLI(t *testing.T) {
	home := groupHome(t)
	get := func(level string) briefOut {
		ok(t, home, nil, "contact", "update", "--id", "c_zhang", "--familiarity", level)
		var b briefOut
		ok(t, home, &b, "brief", "get", "--to", "c_zhang", "--scenario", "status_update")
		return b
	}
	closeB, strangerB := get("close"), get("stranger")
	if closeB.Knobs["formality"].Value != float64(3) || strangerB.Knobs["formality"].Value != float64(5) {
		t.Errorf("formality close=%+v stranger=%+v", closeB.Knobs["formality"], strangerB.Knobs["formality"])
	}
	if f := closeB.Knobs["formality"].From; f != "role:boss + familiarity:close" {
		t.Errorf("from %q", f)
	}
	for path := range closeB.Knobs {
		if path == "formality" || path == "warmth" {
			continue
		}
		if a, b := closeB.Knobs[path], strangerB.Knobs[path]; a.Value != b.Value && path != "timing.quiet_hours" {
			t.Errorf("%s differs: %v vs %v", path, a.Value, b.Value)
		}
	}
	cr, sr := ruleSet(closeB), ruleSet(strangerB)
	if !cr["familiarity_close_skip_pleasantries"] || cr["familiarity_stranger_intro"] || !sr["familiarity_stranger_intro"] || sr["familiarity_close_skip_pleasantries"] {
		t.Errorf("rules close=%v stranger=%v", cr, sr)
	}
	delete(cr, "familiarity_close_skip_pleasantries")
	delete(sr, "familiarity_stranger_intro")
	if len(cr) != len(sr) {
		t.Errorf("other rules differ: %v vs %v", cr, sr)
	}
}

func TestFamiliaritySuggestCLI(t *testing.T) {
	home := groupHome(t)
	var s struct {
		Current, Suggestion, Next string
		Change                    bool
		Sent                      int
	}
	ok(t, home, &s, "contact", "familiarity", "suggest", "--id", "c_zhang")
	if s.Change || s.Sent != 0 {
		t.Fatalf("no history: %+v", s)
	}
	ok(t, home, nil, "message", "log", "add", "--to", "c_zhang", "--text", "x", "--status", "sent", "--method", "api")
	ok(t, home, &s, "contact", "familiarity", "suggest", "--id", "c_zhang")
	if !s.Change || s.Suggestion != "acquaintance" || !strings.Contains(s.Next, "--familiarity acquaintance --dry-run") {
		t.Fatalf("after one message: %+v", s)
	}
	var c factsOut
	ok(t, home, &c, "contact", "get", "--id", "c_zhang")
	if c.Familiarity != "" {
		t.Fatal("suggest wrote")
	}
	assertError(t, run(t, home, "contact", "familiarity", "suggest", "--id", "c_nobody"), ExitNotFound, "contact_not_found")
}

func TestFindAbout(t *testing.T) {
	home := groupHome(t)
	var out struct {
		About      string
		Candidates []struct {
			ID       string
			Score    int
			Reasons  []string
			Fallback []struct{ Contact, Why string }
		}
		Groups []struct {
			ID    string
			Chats []struct{ ID string }
		}
		Suggestion string
	}
	ok(t, home, &out, "contact", "find", "--about", "支付项目今晚要发版，需要运维值守")
	if len(out.Candidates) == 0 || out.Candidates[0].ID != "c_chen" || out.Candidates[0].Score != 160 {
		t.Fatalf("candidates: %+v", out.Candidates)
	}
	if r := out.Candidates[0].Reasons; r[0] != "在支付项目里的组内角色是运维" || r[1] != "职责包含运维" {
		t.Errorf("reasons: %v", r)
	}
	if len(out.Groups) != 1 || out.Groups[0].ID != "g_pay" || out.Groups[0].Chats[0].ID != "g_pay_chat" || !strings.Contains(out.Suggestion, "g_pay_chat") {
		t.Errorf("groups %+v suggestion %s", out.Groups, out.Suggestion)
	}
	// Fallback via reports_to.
	ok(t, home, nil, "contact", "update", "--id", "c_chen", "--reports-to", "c_li")
	ok(t, home, &out, "contact", "find", "--about", "支付项目今晚要发版，需要运维值守")
	if f := out.Candidates[0].Fallback; len(f) != 1 || f[0].Contact != "c_li" {
		t.Errorf("fallback %+v", f)
	}
	// --role filters.
	ok(t, home, &out, "contact", "find", "--about", "支付项目今晚要发版，需要运维值守", "--role", "boss")
	if len(out.Candidates) != 0 {
		t.Errorf("role filter: %+v", out.Candidates)
	}
	// Nobody: exit 0, empty list, a suggestion to ask the user.
	ok(t, home, &out, "contact", "find", "--about", "周末团建")
	if len(out.Candidates) != 0 || !strings.Contains(out.Suggestion, "--responsibility") {
		t.Errorf("none: %+v", out)
	}
	assertError(t, run(t, home, "contact", "find", "--about", " "), ExitUsage, "missing_criteria")
	assertError(t, run(t, home, "contact", "find", "--about", "x", "--query", "y"), ExitUsage, "conflicting_flags")
	// --query now also searches aliases and responsibilities.
	var found []struct {
		ID      string
		Reasons []string
	}
	ok(t, home, &found, "contact", "find", "--query", "老李")
	if len(found) != 1 || found[0].ID != "c_li" {
		t.Errorf("alias query: %+v", found)
	}
	ok(t, home, &found, "contact", "find", "--query", "运维")
	if len(found) != 1 || found[0].ID != "c_chen" {
		t.Errorf("responsibility query: %+v", found)
	}
}
