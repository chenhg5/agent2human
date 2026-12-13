package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

type approvalOut struct {
	ID           string
	CheckID      string `json:"check_id"`
	Status       string
	Note, Text   string
	Reason       string
	DecidedBy    string `json:"decided_by"`
	DecidedAt    string `json:"decided_at"`
	Edited       bool
	FinalText    string `json:"final_text"`
	FinalCheckID string `json:"final_check_id"`
	SendText     string `json:"send_text"`
	SendCheckID  string `json:"send_check_id"`
	To           []struct{ ID string }
	Reasons      []struct {
		RuleID string `json:"rule_id"`
	}
}

func okCheck(t *testing.T, home, text string) string {
	t.Helper()
	o, r := checkJSON(t, home, text)
	if r.code != ExitOK || o.CheckID == "" {
		t.Fatalf("check: %d %+v", r.code, o)
	}
	return o.CheckID
}

func TestApprovalFlow(t *testing.T) {
	home := judgeHome(t)
	ok(t, home, nil, "review", "set", "--scope", "global", "--level", "after")
	ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工", "--role", "peer")
	// Unjudged checks do not go to the user.
	o, _ := checkJSON(t, home, politeBoss)
	assertError(t, run(t, home, "approval", "request", "--check-id", o.CheckID), ExitConflict, "check_not_ok")

	useFakeJudge(t, home, "ok")
	ck := okCheck(t, home, politeBoss)
	var a approvalOut
	ok(t, home, &a, "approval", "request", "--check-id", ck, "--note", "张总今天要日期")
	if a.ID != "ap_0001" || a.Status != "pending" || a.Text != politeBoss || len(a.To) != 1 || a.To[0].ID != "c_zhang" || len(a.Reasons) == 0 || a.Note != "张总今天要日期" {
		t.Fatalf("request: %+v", a)
	}
	var again approvalOut
	ok(t, home, &again, "approval", "request", "--check-id", ck)
	if again.ID != a.ID {
		t.Fatalf("second request made %s", again.ID)
	}
	var list []approvalOut
	ok(t, home, &list, "approval", "list", "--status", "pending")
	if len(list) != 1 {
		t.Fatalf("pending: %+v", list)
	}

	// Waiting ends with exit 11 while the user has not decided.
	start := time.Now()
	r := run(t, home, "approval", "wait", "--id", a.ID, "--timeout", "1s")
	if r.code != ExitPending || !strings.Contains(r.stdout, `"status": "pending"`) || time.Since(start) > 5*time.Second {
		t.Fatalf("wait: %d %s", r.code, r.stdout)
	}

	// An edited text that breaks a must rule is refused; a good one is checked and kept.
	bad := writeFile(t, "bad.txt", "张总，周四一定上线。")
	assertError(t, run(t, home, "approval", "approve", "--id", a.ID, "--text-file", bad), ExitConflict, "edited_text_fails")
	edited := "张总，上线时间太紧，测试覆盖不到支付回调。建议推迟两天，您看可以吗？"
	var ap struct {
		approvalOut
		Recheck *struct {
			Verdict string
			CheckID string `json:"check_id"`
		}
	}
	ok(t, home, &ap, "approval", "approve", "--id", a.ID, "--text-file", writeFile(t, "e.txt", edited), "--by", "张三")
	if ap.Status != "approved" || !ap.Edited || ap.FinalText != edited || ap.SendText != edited || ap.FinalCheckID == "" || ap.SendCheckID != ap.FinalCheckID ||
		ap.DecidedBy != "张三" || ap.Recheck == nil || ap.Recheck.CheckID != ap.FinalCheckID {
		t.Fatalf("approve: %+v", ap)
	}
	assertError(t, run(t, home, "approval", "reject", "--id", a.ID, "--reason", "x"), ExitConflict, "approval_decided")
	r = run(t, home, "approval", "wait", "--id", a.ID, "--timeout", "1s")
	if r.code != ExitOK {
		t.Fatalf("wait after decision: %d", r.code)
	}
	if r := run(t, home, "draft", "render", "--check-id", ap.FinalCheckID); r.code != ExitOK {
		t.Fatalf("render the edited text: %d %s", r.code, r.stderr)
	}

	// The message log links the approval: who approved and when.
	var m struct {
		Entry struct {
			ApprovalID string `json:"approval_id"`
			ApprovedBy string `json:"approved_by"`
			ApprovedAt string `json:"approved_at"`
			Flags      []string
		} `json:"message"`
	}
	r = run(t, home, "message", "log", "add", "--check-id", ap.FinalCheckID, "--to", "c_zhang", "--platform", "lark", "--method", "api", "--status", "sent", "--text-file", writeFile(t, "f.txt", edited))
	if r.code != ExitOK {
		t.Fatalf("log: %d %s", r.code, r.stderr)
	}
	json.Unmarshal([]byte(r.stdout), &m)
	if m.Entry.ApprovalID != a.ID || m.Entry.ApprovedBy != "张三" || m.Entry.ApprovedAt == "" || len(m.Entry.Flags) != 0 {
		t.Fatalf("log entry: %s", r.stdout)
	}

	// Reject, with a reason; sending anyway is flagged in the log.
	ck2 := okCheck(t, home, politeBoss+"谢谢。")
	ok(t, home, &a, "approval", "request", "--check-id", ck2)
	assertError(t, run(t, home, "approval", "reject", "--id", a.ID, "--reason", " "), ExitUsage, "missing_reason")
	ok(t, home, &a, "approval", "reject", "--id", a.ID, "--reason", "先别提推迟")
	if a.Status != "rejected" || a.Reason != "先别提推迟" || a.DecidedBy != "user" {
		t.Fatalf("reject: %+v", a)
	}
	r = run(t, home, "message", "log", "add", "--check-id", ck2, "--to", "c_zhang", "--platform", "lark", "--method", "api", "--status", "sent", "--text-file", writeFile(t, "f2.txt", politeBoss+"谢谢。"))
	if !strings.Contains(r.stdout, "is rejected, but the message was sent") {
		t.Fatalf("rejected but sent: %s", r.stdout)
	}

	// A check that needs no approval is not queued.
	r = run(t, home, "draft", "check", "--to", "c_li", "--file", writeFile(t, "l.json", `{"text": "李工，变更记录在哪个文档？"}`))
	var lo judgeOut
	json.Unmarshal([]byte(r.stdout), &lo)
	assertError(t, run(t, home, "approval", "request", "--check-id", lo.CheckID), ExitConflict, "approval_not_required")
	assertError(t, run(t, home, "approval", "get", "--id", "ap_0099"), ExitNotFound, "approval_not_found")
	assertError(t, run(t, home, "approval", "wait", "--id", "ap_0001", "--timeout", "2h"), ExitUsage, "invalid_flag_value")
}
