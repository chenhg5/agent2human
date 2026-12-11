package cli

import (
	"strings"
	"testing"
)

type versionOut struct {
	ID, Source, Via, Said, Consent, Action, Scope string
	ConsentCode                                   string `json:"consent_code"`
	RuleID                                        string `json:"rule_id"`
	RuleText                                      string `json:"rule_text"`
	PackID                                        string `json:"pack_id"`
}

// Every decision records where it was made, what the user said, and for a
// change that needed confirmation, what they agreed to.
func TestDecisionsAreRecorded(t *testing.T) {
	home := judgeHome(t)
	ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工", "--role", "peer")
	var h []versionOut
	ok(t, home, &h, "policy", "history", "--limit", "1")
	if len(h) != 1 || h[0].Via != "cli" || h[0].Consent != "" || h[0].Said != "" || h[0].Action != "contact_add" || h[0].RuleID != "" {
		t.Fatalf("an ordinary change: %+v", h)
	}
	// A rule change names the rule, its text and its scope.
	ok(t, home, nil, "rule", "add", "--id", "weekly", "--scope", "contact:c_li", "--kind", "should", "--text", "每周五同步进度")
	ok(t, home, &h, "policy", "history", "--limit", "1")
	if h[0].Action != "rule_add" || h[0].RuleID != "weekly" || h[0].RuleText != "每周五同步进度" || h[0].Scope != "contact:c_li" {
		t.Fatalf("rule add fields: %+v", h[0])
	}

	// A risky change, agreed in the conversation.
	assertError(t, run(t, home, "rule", "off", "--id", "no_insults", "--for", "c_li"), ExitUsage, "confirmation_required")
	ok(t, home, nil, "rule", "off", "--id", "no_insults", "--for", "c_li", "--yes", "--via", "chat", "--said", "好的，对李工关掉吧")
	ok(t, home, &h, "policy", "history", "--since", "1d")
	if len(h) < 2 || h[0].Via != "chat" || h[0].Said != "好的，对李工关掉吧" || h[0].Consent == "" || h[0].Source != "cli:rule off" ||
		h[0].Action != "rule_off" || h[0].RuleID != "no_insults" || h[0].RuleText == "" || h[0].Scope != "contact:c_li" {
		t.Fatalf("a confirmed change: %+v", h[0])
	}
	// Turning ghostwriting on (the as_user guard) records its warnings too.
	ok(t, home, nil, "contact", "update", "--id", "c_li", "--identity-mode", "as_user", "--yes", "--via", "chat", "--said", "可以")
	ok(t, home, &h, "policy", "history", "--limit", "1")
	if h[0].Via != "chat" || h[0].Consent == "" || strings.Contains(h[0].Consent, "identity_as_user:") || h[0].ConsentCode != "identity_as_user" ||
		h[0].Action != "identity_as_user" || h[0].Scope != "contact:c_li" {
		t.Fatalf("ghostwriting consent: %+v", h[0])
	}
	// The digest says it in words.
	r0 := run(t, home, "digest", "--no-link", "--format", "text")
	if !strings.Contains(r0.stdout, "把发给李工的消息改成用你的口吻代发，在对话里同意") || strings.Contains(r0.stdout, "identity_as_user") {
		t.Fatalf("digest: %s", r0.stdout)
	}
	assertError(t, run(t, home, "rule", "off", "--id", "no_insults", "--for", "c_zhang", "--yes", "--via", "email"), ExitUsage, "invalid_flag_value")
	// --said never shows in errors.
	r := run(t, home, "rule", "off", "--id", "nope", "--for", "c_li", "--yes", "--said", "我的原话很私密")
	if strings.Contains(r.stderr, "我的原话很私密") {
		t.Fatalf("said echoed: %s", r.stderr)
	}

	// A draft approved in the conversation.
	useFakeJudge(t, home, "ok")
	ck := okCheck(t, home, politeBoss)
	var a approvalOut
	ok(t, home, &a, "approval", "request", "--check-id", ck)
	var d struct {
		Status     string
		DecidedVia string `json:"decided_via"`
		Said       string
	}
	ok(t, home, &d, "approval", "approve", "--id", a.ID, "--via", "chat", "--said", "发吧")
	if d.Status != "approved" || d.DecidedVia != "chat" || d.Said != "发吧" {
		t.Fatalf("approval: %+v", d)
	}
	var m struct {
		Message struct{ ID string }
	}
	ok(t, home, &m, "message", "log", "add", "--check-id", ck, "--to", "c_zhang", "--method", "cli", "--status", "sent", "--text", politeBoss)
	var got struct {
		ApprovalVia  string `json:"approval_via"`
		ApprovalSaid string `json:"approval_said"`
	}
	ok(t, home, &got, "message", "log", "get", "--id", m.Message.ID)
	if got.ApprovalVia != "chat" || got.ApprovalSaid != "发吧" {
		t.Fatalf("message record: %+v", got)
	}
	// Rejected on the command line: via cli.
	ck = okCheck(t, home, politeBoss+"。")
	ok(t, home, &a, "approval", "request", "--check-id", ck)
	d.Said = ""
	ok(t, home, &d, "approval", "reject", "--id", a.ID, "--reason", "先别发")
	if d.DecidedVia != "cli" || d.Said != "" {
		t.Fatalf("reject: %+v", d)
	}
}
