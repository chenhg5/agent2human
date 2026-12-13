package cli

import (
	"strings"
	"testing"
)

type logOut struct {
	Message struct {
		ID                    string
		To                    []string
		Platform              string
		Account               *struct{ Platform, Field, Value string }
		Scenario              string
		Text                  *string
		TextSHA256            string `json:"text_sha256"`
		CheckID               string `json:"check_id"`
		Verdict               string
		Approval              string
		ApprovedBy            string `json:"approved_by"`
		Method, Status, Error string
		TextChanged           bool `json:"text_changed_after_check"`
		Unchecked             bool
		ApprovalMissing       bool `json:"approval_missing"`
	}
	Flags    []string
	Warnings []string
}

type checkOut struct {
	Verdict string
	CheckID string `json:"check_id"`
	Next    string
	Gate    struct{ Approval string }
}

const finalText = "结论：接口联调改到周四。原因是测试环境周三才就绪，我这边已经准备好用例。"

// messageHome has 张总 (boss: approval required) with a wechat account and
// 李工 (peer: no approval).
func messageHome(t *testing.T) string {
	t.Helper()
	home := initHome(t)
	ok(t, home, nil, "review", "set", "--scope", "global", "--level", "after")
	ok(t, home, nil, "contact", "add", "--id", "c_zhang", "--name", "张总", "--role", "boss", "--account", "wechat:wxid=wxid_zhang,remark=张总")
	ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工", "--role", "peer")
	useFakeJudge(t, home, "ok")
	return home
}

func draftCheck(t *testing.T, home, to string) checkOut {
	t.Helper()
	var c checkOut
	ok(t, home, &c, "draft", "check", "--to", to, "--file", writeFile(t, "d.json", `{"text": "`+finalText+`"}`))
	if c.Verdict != "ok" || !strings.HasPrefix(c.CheckID, "ck_") {
		t.Fatalf("draft check: %+v", c)
	}
	return c
}

func logAdd(t *testing.T, home string, args ...string) logOut {
	t.Helper()
	var out logOut
	ok(t, home, &out, append([]string{"message", "log", "add"}, args...)...)
	return out
}

func TestMessageLogCheckedAndUnchanged(t *testing.T) {
	home := messageHome(t)
	c := draftCheck(t, home, "c_li")
	if c.CheckID != "ck_0001" || !strings.Contains(c.Next, "message log add --check-id ck_0001 --to c_li") {
		t.Fatalf("next should say how to log: %s", c.Next)
	}
	// The same text, with different line endings and trailing spaces.
	text := writeFile(t, "final.txt", "\r\n"+finalText+"  \r\n")
	out := logAdd(t, home, "--check-id", c.CheckID, "--to", "c_li", "--platform", "feishu", "--method", "computer_use", "--status", "sent", "--text-file", text)
	m := out.Message
	if m.ID != "ml_0001" || m.CheckID != "ck_0001" || m.Verdict != "ok" || m.Scenario != "" || m.Platform != "lark" || m.Approval != "none" {
		t.Fatalf("entry: %+v", m)
	}
	if m.TextChanged || m.Unchecked || m.ApprovalMissing || len(out.Flags) != 0 || len(out.Warnings) != 0 {
		t.Fatalf("a checked, unchanged, unapproved-gate message has no flags: %+v", out)
	}
	if m.Text == nil || !strings.Contains(*m.Text, "接口联调") || len(m.TextSHA256) != 64 {
		t.Fatalf("text and hash: %+v", m)
	}
}

func TestMessageLogTextChangedAfterCheck(t *testing.T) {
	home := messageHome(t)
	c := draftCheck(t, home, "c_li")
	changed := finalText + "另外这周五我一定把文档补齐。"
	r := run(t, home, "message", "log", "add", "--check-id", c.CheckID, "--to", "c_li", "--method", "cli", "--status", "sent", "--text", changed)
	if r.code != ExitOK {
		t.Fatalf("a flagged entry is still written: %d %s", r.code, r.stderr)
	}
	var out logOut
	ok(t, home, &out.Message, "message", "log", "get", "--id", "ml_0001")
	if !out.Message.TextChanged || out.Message.Unchecked || out.Message.CheckID != c.CheckID {
		t.Fatalf("flag missing: %+v", out.Message)
	}
	if !strings.Contains(r.stdout, `"text_changed_after_check"`) || !strings.Contains(r.stdout, "text_changed_after_check: the text differs") {
		t.Fatalf("warning missing: %s", r.stdout)
	}
	var list []struct {
		ID          string
		TextChanged bool `json:"text_changed_after_check"`
	}
	ok(t, home, &list, "message", "log", "list", "--flag", "text_changed")
	if len(list) != 1 || list[0].ID != "ml_0001" || !list[0].TextChanged {
		t.Fatalf("list --flag text_changed: %+v", list)
	}
	ok(t, home, &list, "message", "log", "list", "--flag", "unchecked")
	if len(list) != 0 {
		t.Fatalf("list --flag unchecked: %+v", list)
	}
}

func TestMessageLogUnchecked(t *testing.T) {
	home := messageHome(t)
	out := logAdd(t, home, "--to", "c_li", "--method", "human", "--status", "sent", "--text", "好的，收到。")
	if !out.Message.Unchecked || out.Message.TextChanged || out.Message.ApprovalMissing || strings.Join(out.Flags, ",") != "unchecked" {
		t.Fatalf("unchecked: %+v", out)
	}
	if len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0], "draft check") {
		t.Fatalf("warning: %v", out.Warnings)
	}
	var list []struct{ ID string }
	ok(t, home, &list, "message", "log", "list", "--flag", "unchecked")
	if len(list) != 1 {
		t.Fatalf("list --flag unchecked: %+v", list)
	}
}

func TestMessageLogApprovalMissing(t *testing.T) {
	home := messageHome(t)
	c := draftCheck(t, home, "c_zhang")
	if c.Gate.Approval != "required" || !strings.Contains(c.Next, "--approved-by") {
		t.Fatalf("boss gate: %+v", c)
	}
	text := writeFile(t, "final.txt", finalText)
	out := logAdd(t, home, "--check-id", c.CheckID, "--to", "c_zhang", "--account", "wechat.wxid=wxid_zhang", "--method", "computer_use", "--status", "scheduled", "--text-file", text)
	if !out.Message.ApprovalMissing || out.Message.Approval != "required" || out.Message.TextChanged || out.Message.Unchecked {
		t.Fatalf("approval missing: %+v", out.Message)
	}
	if out.Message.Platform != "wechat" || out.Message.Account == nil || out.Message.Account.Value != "wxid_zhang" {
		t.Fatalf("platform from --account: %+v", out.Message)
	}
	if !strings.Contains(strings.Join(out.Warnings, ";"), "approval_missing") {
		t.Fatalf("warnings: %v", out.Warnings)
	}
	// With an approver the same message is clean.
	out = logAdd(t, home, "--check-id", c.CheckID, "--to", "c_zhang", "--method", "computer_use", "--status", "sent", "--text-file", text, "--approved-by", "本人")
	if out.Message.ApprovalMissing || out.Message.ApprovedBy != "本人" || len(out.Flags) != 0 {
		t.Fatalf("approved: %+v", out)
	}
	var list []struct{ ID string }
	ok(t, home, &list, "message", "log", "list", "--flag", "approval_missing")
	if len(list) != 1 || list[0].ID != "ml_0001" {
		t.Fatalf("list --flag approval_missing: %+v", list)
	}
}

func TestMessageLogListGetPruneAndErrors(t *testing.T) {
	home := messageHome(t)
	text := writeFile(t, "final.txt", "周四上线。")
	logAdd(t, home, "--to", "c_zhang", "--platform", "wechat", "--method", "computer_use", "--status", "sent", "--text-file", text)
	out := logAdd(t, home, "--to", "c_li,c_zhang", "--platform", "lark", "--method", "api", "--status", "failed", "--error", "rate limited", "--text-file", text, "--no-text")
	if out.Message.Text != nil || len(out.Message.TextSHA256) != 64 {
		t.Fatalf("--no-text keeps only the hash: %+v", out.Message)
	}
	out = logAdd(t, home, "--to", "c_li", "--method", "cli", "--status", "failed", "--text-file", text)
	if !strings.Contains(strings.Join(out.Warnings, ";"), "--error") {
		t.Fatalf("failed without --error should warn: %v", out.Warnings)
	}

	var list []struct {
		ID     string
		To     []string
		Status string
		Text   *string
	}
	ok(t, home, &list, "message", "log", "list")
	if len(list) != 3 || list[0].ID != "ml_0003" {
		t.Fatalf("list newest first: %+v", list)
	}
	ok(t, home, &list, "message", "log", "list", "--to", "c_zhang")
	if len(list) != 2 || list[0].ID != "ml_0002" || list[1].ID != "ml_0001" {
		t.Fatalf("list --to: %+v", list)
	}
	ok(t, home, &list, "message", "log", "list", "--platform", "feishu", "--status", "failed")
	if len(list) != 1 || list[0].ID != "ml_0002" || list[0].Text != nil {
		t.Fatalf("list --platform --status: %+v", list)
	}
	ok(t, home, &list, "message", "log", "list", "--since", "2999-01-01")
	if len(list) != 0 {
		t.Fatalf("list --since future: %+v", list)
	}
	ok(t, home, &list, "message", "log", "list", "--limit", "1")
	if len(list) != 1 {
		t.Fatalf("list --limit: %+v", list)
	}
	var one struct {
		ID, Error string
	}
	ok(t, home, &one, "message", "log", "get", "--id", "ml_0002")
	if one.ID != "ml_0002" || one.Error != "rate limited" {
		t.Fatalf("get: %+v", one)
	}

	// Errors.
	assertError(t, run(t, home, "message", "log", "get", "--id", "ml_0099"), ExitNotFound, "message_not_found")
	assertError(t, run(t, home, "message", "log", "add", "--to", "c_li", "--method", "pigeon", "--status", "sent", "--text", "x"), ExitUsage, "invalid_method")
	assertError(t, run(t, home, "message", "log", "add", "--to", "c_li", "--method", "cli", "--status", "done", "--text", "x"), ExitUsage, "invalid_status")
	assertError(t, run(t, home, "message", "log", "add", "--to", "c_li", "--method", "cli", "--status", "sent"), ExitUsage, "missing_text")
	assertError(t, run(t, home, "message", "log", "add", "--to", "c_nobody", "--method", "cli", "--status", "sent", "--text", "x"), ExitNotFound, "contact_not_found")
	assertError(t, run(t, home, "message", "log", "add", "--check-id", "ck_0042", "--to", "c_li", "--method", "cli", "--status", "sent", "--text", "x"), ExitNotFound, "check_not_found")
	assertError(t, run(t, home, "message", "log", "add", "--to", "c_li", "--platform", "slack", "--account", "wechat.wxid=wxid_li", "--method", "cli", "--status", "sent", "--text", "x"), ExitUsage, "platform_mismatch")
	assertError(t, run(t, home, "message", "log", "list", "--flag", "odd"), ExitUsage, "invalid_flag")
	assertError(t, run(t, home, "message", "log", "list", "--since", "yesterday"), ExitUsage, "invalid_time")
	r := run(t, home, "message", "log", "add", "--to", "c_li", "--method", "pigeon", "--status", "sent", "--text", "secret plan")
	if strings.Contains(r.stderr, "secret plan") {
		t.Fatal("the message text must not be echoed in errors")
	}
	// An --account that is not the recipient's is recorded with a warning.
	out = logAdd(t, home, "--to", "c_li", "--account", "wechat.wxid=wxid_zhang", "--method", "cli", "--status", "cancelled", "--text", "x")
	if !strings.Contains(strings.Join(out.Warnings, ";"), "does not belong") {
		t.Fatalf("foreign account: %v", out.Warnings)
	}

	// Dry runs write nothing.
	r = run(t, home, "message", "log", "add", "--to", "c_li", "--method", "cli", "--status", "sent", "--text", "x", "--dry-run")
	if r.code != ExitDryRun || !strings.Contains(r.stdout, `"unchecked": true`) {
		t.Fatalf("add --dry-run: %d %s", r.code, r.stdout)
	}
	r = run(t, home, "message", "log", "prune", "--before", "2999-01-01", "--dry-run")
	if r.code != ExitDryRun || !strings.Contains(r.stdout, `"deleted": 4`) {
		t.Fatalf("prune --dry-run: %d %s", r.code, r.stdout)
	}
	ok(t, home, &list, "message", "log", "list", "--limit", "0")
	if len(list) != 4 {
		t.Fatalf("dry runs wrote: %+v", list)
	}
	var pr struct{ Deleted int }
	ok(t, home, &pr, "message", "log", "prune", "--before", "2000-01-01")
	if pr.Deleted != 0 {
		t.Fatalf("prune old: %+v", pr)
	}
	ok(t, home, &pr, "message", "log", "prune", "--before", "2999-01-01")
	ok(t, home, &list, "message", "log", "list")
	if pr.Deleted != 4 || len(list) != 0 {
		t.Fatalf("prune: %+v %+v", pr, list)
	}
	assertError(t, run(t, home, "message", "log", "prune", "--before", "soon"), ExitUsage, "invalid_time")
}

// --text matches like GET /api/messages?q=: ignoring case, Chinese
// substrings, combined with the other filters, and --limit counts matches.
func TestMessageLogListText(t *testing.T) {
	home := messageHome(t)
	long := "张总，" + strings.Repeat("支付迁移", 50)
	for _, m := range []struct{ to, text string }{
		{"c_zhang", "Rollback plan is in the doc"},
		{"c_li", "rollback drill done"},
		{"c_zhang", "张总，周五发布"},
		{"c_zhang", long},
		{"c_li", "ROLLBACK again\n\n  tonight"},
	} {
		logAdd(t, home, "--to", m.to, "--method", "human", "--status", "sent", "--text", m.text)
	}
	logAdd(t, home, "--to", "c_zhang", "--method", "human", "--status", "sent", "--text", "rollback hidden", "--no-text")
	type entry struct {
		ID      string
		To      []string
		Preview string
	}
	list := func(args ...string) []entry {
		t.Helper()
		var out []entry
		ok(t, home, &out, append([]string{"message", "log", "list"}, args...)...)
		return out
	}
	if n := len(list("--text", "rollback")); n != 3 {
		t.Errorf("--text rollback: %d, want 3 (no-text entries never match)", n)
	}
	if n := len(list("--text", "RollBack")); n != 3 {
		t.Errorf("--text RollBack: %d, want 3", n)
	}
	if n := len(list("--text", "周五")); n != 1 {
		t.Errorf("--text 周五: %d, want 1", n)
	}
	if n := len(list("--text", "张总")); n != 2 {
		t.Errorf("--text 张总: %d, want 2", n)
	}
	if got := list("--text", "rollback", "--to", "c_li"); len(got) != 2 || got[0].To[0] != "c_li" || got[1].To[0] != "c_li" {
		t.Errorf("--text rollback --to c_li: %+v", got)
	}
	if n := len(list("--text", "rollback", "--to", "c_zhang", "--status", "sent")); n != 1 {
		t.Errorf("--text rollback --to c_zhang: %d, want 1", n)
	}
	// Five entries are newer than the first rollback match; the limit still
	// returns matches, newest first.
	if got := list("--text", "rollback", "--limit", "2"); len(got) != 2 || !strings.HasPrefix(got[0].Preview, "ROLLBACK again") || got[1].Preview != "rollback drill done" {
		t.Errorf("--text rollback --limit 2: %+v", got)
	}
	if n := len(list("--text", "nothing-like-this")); n != 0 {
		t.Errorf("--text nothing-like-this: %d, want 0", n)
	}
	got := list("--text", "迁移")
	if len(got) != 1 {
		t.Fatalf("--text 迁移: %+v", got)
	}
	if p := []rune(got[0].Preview); len(p) != 141 || p[140] != '…' || !strings.HasPrefix(got[0].Preview, "张总，支付迁移") {
		t.Errorf("preview: %d runes: %q", len(p), got[0].Preview)
	}
	all := list()
	if all[1].Preview != "ROLLBACK again tonight" || all[0].Preview != "" {
		t.Errorf("previews without --text: %q, %q", all[0].Preview, all[1].Preview)
	}
}
