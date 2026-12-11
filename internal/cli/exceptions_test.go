package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

type exceptionOut struct {
	Rule struct {
		ID          string
		ExceptionOf string `json:"exception_of"`
	}
	Warning        string
	MaybeConflicts []struct {
		RuleID string `json:"rule_id"`
		Reason string
	} `json:"maybe_conflicts"`
}

func secretDraft(t *testing.T, home, to string) (int, bool) {
	t.Helper()
	r := run(t, home, "draft", "check", "--to", to, "--file", writeFile(t, "d.json", `{"text": "测试环境账号 ops，password=Hunter2pass9"}`))
	var o struct {
		Checks []struct {
			RuleID string `json:"rule_id"`
			Pass   bool
		}
	}
	if err := json.Unmarshal([]byte(r.stdout), &o); err != nil {
		t.Fatalf("draft check: %d %s %s", r.code, r.stdout, r.stderr)
	}
	failed := false
	for _, c := range o.Checks {
		failed = failed || (c.RuleID == "no_secrets" && !c.Pass)
	}
	return r.code, failed
}

func personRuleStatus(t *testing.T, home, contact, rule string) (string, string) {
	t.Helper()
	var pr struct {
		Rules []struct {
			Rule   struct{ ID string }
			Status string
			By     *struct{ Scope string }
		}
	}
	ok(t, home, &pr, "contact", "rules", "--id", contact)
	for _, r := range pr.Rules {
		if r.Rule.ID == rule {
			by := ""
			if r.By != nil {
				by = r.By.Scope
			}
			return r.Status, by
		}
	}
	return "", ""
}

// glenn's example: everyone must not send passwords, but people tagged
// 可以收密码 may receive them. The exception is written in the narrow
// layer, which turns the wide rule off there.
func TestPasswordException(t *testing.T) {
	home := initHome(t)
	ok(t, home, nil, "tag", "add", "--name", "可以收密码", "--description", "运维值班，可以直接收测试环境密码")
	ok(t, home, nil, "contact", "add", "--id", "c_ops", "--name", "运维小周", "--role", "peer", "--tag", "可以收密码")
	ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工", "--role", "peer")
	text := "可以直接给 TA 发测试环境的密码"

	// Without marking it, the new rule is flagged as maybe conflicting.
	var o struct {
		Details exceptionOut
	}
	r := run(t, home, "rule", "add", "--scope", "tag:可以收密码", "--kind", "should", "--text", text, "--dry-run")
	if r.code != ExitDryRun || json.Unmarshal([]byte(r.stdout), &o) != nil {
		t.Fatalf("dry run: %d %s", r.code, r.stdout)
	}
	if len(o.Details.MaybeConflicts) == 0 || o.Details.MaybeConflicts[0].RuleID != "no_secrets" || o.Details.MaybeConflicts[0].Reason != "same_check:secret_patterns" {
		t.Fatalf("maybe_conflicts: %+v", o.Details.MaybeConflicts)
	}

	// As an exception: no_secrets is a must rule, so it needs --yes.
	assertError(t, run(t, home, "rule", "add", "--scope", "tag:可以收密码", "--kind", "should", "--text", text, "--exception-of", "no_secrets"), ExitUsage, "confirmation_required")
	r = run(t, home, "rule", "add", "--scope", "tag:可以收密码", "--kind", "should", "--text", text, "--exception-of", "no_secrets", "--dry-run")
	if r.code != ExitDryRun || !strings.Contains(r.stdout, "关掉后") {
		t.Fatalf("exception dry run: %d %s", r.code, r.stdout)
	}
	var added exceptionOut
	ok(t, home, &added, "rule", "add", "--scope", "tag:可以收密码", "--kind", "should", "--text", text, "--exception-of", "no_secrets", "--id", "ops_passwords", "--yes")
	if added.Rule.ExceptionOf != "no_secrets" || len(added.MaybeConflicts) != 0 {
		t.Fatalf("exception: %+v", added)
	}
	var rules []struct {
		ID          string
		ExceptionOf string `json:"exception_of"`
	}
	ok(t, home, &rules, "rule", "list", "--scope", "tag:可以收密码")
	if len(rules) != 1 || rules[0].ExceptionOf != "no_secrets" {
		t.Fatalf("stored exception: %+v", rules)
	}

	// rule list shows the exception on both sides, and filters by kind.
	var listed []struct {
		ID, Kind    string
		ExceptionOf string `json:"exception_of"`
		ExceptedBy  []struct {
			RuleID string `json:"rule_id"`
			Scope  string
		} `json:"excepted_by"`
	}
	ok(t, home, &listed, "rule", "list", "--scope", "global", "--kind", "no_topic")
	seen := false
	for _, l := range listed {
		if l.Kind != "no_topic" {
			t.Fatalf("--kind no_topic listed %+v", l)
		}
		if l.ID == "no_secrets" {
			seen = len(l.ExceptedBy) == 1 && l.ExceptedBy[0].RuleID == "ops_passwords" && l.ExceptedBy[0].Scope == "tag:可以收密码"
		}
	}
	if !seen {
		t.Fatalf("rule list: no_secrets without excepted_by: %+v", listed)
	}
	var one struct {
		ExceptionOf string `json:"exception_of"`
		Kind        string
	}
	ok(t, home, &one, "rule", "get", "--id", "ops_passwords")
	if one.ExceptionOf != "no_secrets" || one.Kind != "should" {
		t.Fatalf("rule get: %+v", one)
	}
	if r := run(t, home, "rule", "list", "--help"); !strings.Contains(r.stdout, "tag:<name>, group:<id> or contact:<id>") || strings.Contains(r.stdout, "scenario:<id>, channel:<id> or contact") {
		t.Fatalf("rule list --help: %s", r.stdout)
	}

	// Tagged: the password goes through; untagged: still blocked.
	if code, failed := secretDraft(t, home, "c_ops"); failed || code == ExitBlocked {
		t.Fatalf("tagged person still blocked: %d", code)
	}
	if code, failed := secretDraft(t, home, "c_li"); !failed || code != ExitBlocked {
		t.Fatalf("untagged person not blocked: %d", code)
	}
	if st, by := personRuleStatus(t, home, "c_ops", "no_secrets"); st != "overridden" || by != "tag:可以收密码" {
		t.Fatalf("c_ops no_secrets: %s by %s", st, by)
	}
	if st, _ := personRuleStatus(t, home, "c_li", "no_secrets"); st != "active" {
		t.Fatalf("c_li no_secrets: %s", st)
	}

	// Removing the exception asks whether to turn the wide rule back on.
	r = run(t, home, "rule", "remove", "--id", "ops_passwords", "--dry-run")
	if r.code != ExitDryRun || !strings.Contains(r.stdout, "--reopen") {
		t.Fatalf("remove dry run: %d %s", r.code, r.stdout)
	}
	ok(t, home, nil, "rule", "remove", "--id", "ops_passwords", "--reopen")
	if code, failed := secretDraft(t, home, "c_ops"); !failed || code != ExitBlocked {
		t.Fatalf("after --reopen the tagged person should be blocked again: %d", code)
	}
}

// Turning a rule off for a whole layer: confirmation for must rules, the
// people it affects, and only wider rules.
func TestRuleOffForLayer(t *testing.T) {
	home := initHome(t)
	ok(t, home, nil, "tag", "add", "--name", "可以收密码")
	ok(t, home, nil, "contact", "add", "--id", "c_ops", "--name", "运维小周", "--role", "peer", "--tag", "可以收密码")
	assertError(t, run(t, home, "rule", "off", "--id", "no_secrets", "--scope", "tag:可以收密码"), ExitUsage, "confirmation_required")
	var o struct {
		Details struct {
			Warning string
			Affects int
			People  []struct{ ID string }
		}
	}
	r := run(t, home, "rule", "off", "--id", "no_secrets", "--scope", "tag:可以收密码", "--dry-run")
	if r.code != ExitDryRun || json.Unmarshal([]byte(r.stdout), &o) != nil || o.Details.Warning == "" || o.Details.Affects != 1 || o.Details.People[0].ID != "c_ops" {
		t.Fatalf("layer dry run: %d %s", r.code, r.stdout)
	}
	ok(t, home, nil, "rule", "off", "--id", "no_secrets", "--scope", "tag:可以收密码", "--yes")
	if st, by := personRuleStatus(t, home, "c_ops", "no_secrets"); st != "overridden" || by != "tag:可以收密码" {
		t.Fatalf("overridden: %s by %s", st, by)
	}
	ok(t, home, nil, "rule", "on", "--id", "no_secrets", "--scope", "tag:可以收密码")
	if st, _ := personRuleStatus(t, home, "c_ops", "no_secrets"); st != "active" {
		t.Fatalf("back on: %s", st)
	}
	// A should rule needs no confirmation; --for is --scope contact:.
	ok(t, home, nil, "rule", "off", "--id", "conclusion_first", "--scope", "role:peer")
	ok(t, home, nil, "rule", "off", "--id", "conclusion_first", "--scope", "contact:c_ops")
	// Only wider rules.
	ok(t, home, nil, "rule", "add", "--scope", "contact:c_ops", "--kind", "should", "--text", "称呼周工", "--id", "ops_name")
	assertError(t, run(t, home, "rule", "off", "--id", "ops_name", "--scope", "tag:可以收密码"), ExitUsage, "invalid_scope")
	ok(t, home, nil, "rule", "add", "--scope", "tag:可以收密码", "--kind", "should", "--text", "先说环境", "--id", "env_first")
	assertError(t, run(t, home, "rule", "off", "--id", "env_first", "--scope", "tag:可以收密码"), ExitUsage, "invalid_scope")
	assertError(t, run(t, home, "rule", "off", "--id", "no_secrets"), ExitUsage, "missing_flag")
}

// Only conflicts that may be real are reported: two restrictions pointing
// the same way add up and are left alone.
func TestMaybeConflictsOnlyWhenReal(t *testing.T) {
	home := initHome(t)
	ok(t, home, nil, "tag", "add", "--name", "周报组")
	ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工", "--role", "peer", "--tag", "周报组")
	add := func(args ...string) []conflict {
		t.Helper()
		var o struct {
			MaybeConflicts []conflict `json:"maybe_conflicts"`
		}
		ok(t, home, &o, append([]string{"rule", "add"}, args...)...)
		return o.MaybeConflicts
	}
	// Two upper limits: the smaller wins, no conflict.
	if c := add("--scope", "platform:mastodon", "--kind", "must", "--text", "正文不超过 500 字", "--check", "max_chars:500"); len(c) != 0 {
		t.Errorf("a stricter limit: %+v", c)
	}
	// Forbidding "保证" points the same way as not promising.
	if c := add("--scope", "platform:mastodon", "--kind", "must", "--text", "不能出现：保证、免费", "--check", "forbid_terms:保证|免费"); len(c) != 0 {
		t.Errorf("same-direction prohibitions: %+v", c)
	}
	if c := add("--scope", "tag:周报组", "--kind", "avoid", "--text", `不要说"保证"`); len(c) != 0 {
		t.Errorf("an avoid like no_commitment: %+v", c)
	}
	// (c) A looser limit will not take effect where the stricter one
	// applies (concise hangs on audience:dm), and says so.
	c := add("--scope", "platform:blog", "--kind", "should", "--text", "可以写到 2000 字")
	if len(c) != 1 || c[0].RuleID != "concise" || c[0].Reason != "looser_limit:max_chars" || !strings.Contains(c[0].Note, "在私聊上不会生效") || !strings.Contains(c[0].Note, "更严") {
		t.Errorf("a looser limit: %+v", c)
	}
	if c := add("--scope", "platform:blog2", "--kind", "must", "--text", "Keep it short", "--check", "max_chars:5000"); len(c) != 1 || c[0].Reason != "looser_limit:max_chars" {
		t.Errorf("a looser check: %+v", c)
	}
	// (a) A permission on what a wider restriction covers.
	if c := add("--scope", "tag:周报组", "--kind", "should", "--text", "可以给 TA 发测试环境的密码"); len(c) == 0 || c[0].RuleID != "no_secrets" || c[0].Reason != "same_check:secret_patterns" {
		t.Errorf("a permission against no_secrets: %+v", c)
	}
	// (b) A requirement against a prohibition over the same words.
	add("--scope", "global", "--kind", "should", "--text", "每周五发周报", "--id", "friday_report")
	if c := add("--scope", "tag:周报组", "--kind", "avoid", "--text", "不要发周报"); len(c) != 1 || c[0].RuleID != "friday_report" || !strings.HasPrefix(c[0].Reason, "opposite_kind:") {
		t.Errorf("opposite kinds: %+v", c)
	}
	// A stricter global limit covers every place: it never takes effect.
	ok(t, home, nil, "rule", "add", "--scope", "global", "--kind", "must", "--text", "最多 10 行", "--id", "ten_lines")
	if c := add("--scope", "tag:周报组", "--kind", "should", "--text", "可以写 20 行"); len(c) != 1 || c[0].RuleID != "ten_lines" || !strings.HasPrefix(c[0].Note, "这条不会生效") {
		t.Errorf("a global limit: %+v", c)
	}
	// Prohibitions that contain 能, can or may inside other words are not
	// permissions: no conflict with no_secrets or a salary rule.
	ok(t, home, nil, "rule", "add", "--scope", "global", "--kind", "no_topic", "--text", "工资", "--id", "no_salary")
	for _, text := range []string{"介绍新功能时不要附密码", "尽可能别在消息里写密码", "能力评估的内容不谈工资", "Never paste the canary password", "The mayor's allowance is not a topic"} {
		if c := add("--scope", "contact:c_li", "--kind", "must", "--text", text); len(c) != 0 {
			t.Errorf("%q reported: %+v", text, c)
		}
	}
	// A real English permission still is one.
	if c := add("--scope", "contact:c_li", "--kind", "should", "--text", "You can send them the staging password"); !containsRule(c, "no_secrets") {
		t.Errorf("an English permission: %+v", c)
	}
	// (c) in the same layer: a looser limit next to a stricter one.
	c = add("--scope", "platform:mastodon", "--kind", "must", "--text", "Toots", "--check", "max_chars:600")
	if len(c) != 1 || c[0].Reason != "looser_limit:max_chars" || !strings.Contains(c[0].Note, "这条不会生效") {
		t.Errorf("same layer, check: %+v", c)
	}
	if c := add("--scope", "platform:mastodon", "--kind", "should", "--text", "最多 600 字"); len(c) != 1 || c[0].Reason != "looser_limit:max_chars" {
		t.Errorf("same layer, text: %+v", c)
	}
	// A stricter limit on another dimension: only there does it not apply.
	c = add("--scope", "contact:c_li", "--kind", "should", "--text", "最多 550 字")
	if len(c) != 1 || c[0].Reason != "looser_limit:max_chars" || !strings.Contains(c[0].Note, "在") || !strings.Contains(strings.ToLower(c[0].Note), "在 mastodon 上") ||
		strings.HasPrefix(c[0].Note, "这条不会生效") || !strings.Contains(c[0].Note, "别处照常生效") {
		t.Errorf("another dimension: %+v", c)
	}
	// Shared function characters or the addressee are not a subject.
	ok(t, home, nil, "tag", "add", "--name", "决策人")
	ok(t, home, nil, "contact", "add", "--id", "c_zhang", "--name", "张总", "--role", "boss", "--tag", "决策人")
	if c := add("--scope", "tag:决策人", "--kind", "should", "--text", "拍板的事给两个选项"); len(c) != 0 {
		t.Errorf("function characters: %+v", c)
	}
	add("--scope", "global", "--kind", "must", "--text", "必须提到预算", "--id", "budget")
	if c := add("--scope", "tag:周报组", "--kind", "avoid", "--text", "不要提预算"); !containsReason(c, "budget", "opposite_kind:预算") {
		t.Errorf("预算: %+v", c)
	}
	add("--scope", "global", "--kind", "should", "--text", "Always attach the report", "--id", "attach_report")
	if c := add("--scope", "tag:周报组", "--kind", "avoid", "--text", "Don't attach files"); !containsReason(c, "attach_report", "opposite_kind:attach") {
		t.Errorf("attach: %+v", c)
	}
	add("--scope", "global", "--kind", "avoid", "--text", "No emoji in messages to the boss", "--id", "boss_emoji_en")
	if c := add("--scope", "tag:周报组", "--kind", "should", "--text", "Give the boss two options"); containsRule(c, "boss_emoji_en") {
		t.Errorf("the addressee is not a subject: %+v", c)
	}
	// The same layer: rules saying opposite things are reported (neither
	// is more specific); a narrower layer is not (it wins anyway).
	add("--scope", "contact:c_zhang", "--kind", "should", "--text", "周末不发非紧急消息", "--id", "zhang_no_weekend")
	if c := add("--scope", "tag:决策人", "--kind", "should", "--text", "周末也可以联系"); containsRule(c, "zhang_no_weekend") {
		t.Errorf("a wider layer reported a narrower rule: %+v", c)
	}
	c = add("--scope", "contact:c_zhang", "--kind", "should", "--text", "周末也可以联系张总")
	if len(c) != 1 || c[0].RuleID != "zhang_no_weekend" || c[0].Note != "和同一层的「周末不发非紧急消息」说法相反，留一条就好" {
		t.Errorf("the same layer: %+v", c)
	}
	if c := add("--scope", "contact:c_zhang", "--kind", "avoid", "--text", "周末不要发长消息"); containsRule(c, "zhang_no_weekend") {
		t.Errorf("same-direction restrictions in one layer: %+v", c)
	}
	// Two prohibitions over the same words: no conflict.
	add("--scope", "global", "--kind", "avoid", "--text", "不要在周末发周报", "--id", "no_weekend_report")
	if c := add("--scope", "tag:周报组", "--kind", "no_topic", "--text", "周报的数字"); containsRule(c, "no_weekend_report") {
		t.Errorf("same-direction over shared words: %+v", c)
	}
}

type conflict struct {
	RuleID string `json:"rule_id"`
	Reason string
	Note   string
}

func containsReason(cs []conflict, id, reason string) bool {
	for _, c := range cs {
		if c.RuleID == id && c.Reason == reason {
			return true
		}
	}
	return false
}

func containsRule(cs []conflict, id string) bool {
	for _, c := range cs {
		if c.RuleID == id {
			return true
		}
	}
	return false
}
