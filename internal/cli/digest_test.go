package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/adapter/sqlite"
	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/port"
)

// fakeUI is a background workbench controller for tests.
type fakeUI struct {
	pages   []string
	running bool
}

func (f *fakeUI) Ensure(home, page string) (*port.UIInfo, error) {
	f.pages = append(f.pages, page)
	started := !f.running
	f.running = true
	frag, _ := app.UIFragment(page)
	return &port.UIInfo{Running: true, URL: "http://127.0.0.1:4321/#" + frag, LoginURL: "http://127.0.0.1:4321/?token=once&page=" + page, PID: 99, Port: 4321, Started: started}, nil
}
func (f *fakeUI) Status(string) (*port.UIInfo, error) {
	return &port.UIInfo{Running: f.running, Port: 4321}, nil
}
func (f *fakeUI) Stop(string) (*port.UIInfo, error) {
	f.running = false
	return &port.UIInfo{Running: false, Port: 4321}, nil
}

// runUICtl runs a command with a fake workbench controller.
func runUICtl(t *testing.T, home string, ui port.UIControl, args ...string) result {
	t.Helper()
	var out, errOut bytes.Buffer
	a := &App{Stdout: &out, Stderr: &errOut, Stores: sqlite.Factory{}, UICtl: ui,
		Getenv: func(k string) string {
			if k == "A2H_HOME" {
				return home
			}
			return ""
		}}
	code := a.Run(args)
	return result{code, out.String(), errOut.String()}
}

func TestUIEnsureStatusStop(t *testing.T) {
	home := initHome(t)
	ui := &fakeUI{}
	r := runUICtl(t, home, ui, "ui", "ensure", "--page", "approval/ap_0003")
	var v port.UIInfo
	if err := json.Unmarshal([]byte(r.stdout), &v); err != nil || r.code != ExitOK || !v.Started || v.Port != 4321 || !strings.HasSuffix(v.URL, "#todo/ap_0003") || v.LoginURL == "" {
		t.Fatalf("ensure: %d %s %s", r.code, r.stdout, r.stderr)
	}
	r = runUICtl(t, home, ui, "ui", "ensure", "--page", "setup", "--format", "text")
	if r.code != ExitOK || !strings.HasPrefix(r.stdout, "http://127.0.0.1:4321/?token=") {
		t.Fatalf("ensure text: %q", r.stdout)
	}
	assertError(t, runUICtl(t, home, ui, "ui", "ensure", "--page", "nowhere"), ExitUsage, "invalid_page")
	r = runUICtl(t, home, ui, "ui", "status")
	if !strings.Contains(r.stdout, `"running": true`) {
		t.Fatalf("status: %s", r.stdout)
	}
	r = runUICtl(t, home, ui, "ui", "stop")
	if r.code != ExitOK || !strings.Contains(r.stdout, `"running": false`) || ui.running {
		t.Fatalf("stop: %s", r.stdout)
	}
	// Without a controller (not the a2h executable) it says so.
	assertError(t, run(t, home, "ui", "status"), ExitError, "ui_unavailable")
	// The background server needs its control secret.
	assertError(t, run(t, home, "ui", "--background", "--port", "9"), ExitUsage, "missing_control")
}

func TestDigest(t *testing.T) {
	home := judgeHome(t)
	ui := &fakeUI{}
	r := runUICtl(t, home, ui, "digest", "--format", "text")
	if r.code != ExitOK || !strings.Contains(r.stdout, "这周一切正常") || !strings.Contains(r.stdout, "替你发了 0 条消息") || !strings.Contains(r.stdout, "?token=once&page=todo") {
		t.Fatalf("quiet week: %d %q %s", r.code, r.stdout, r.stderr)
	}
	if len(ui.pages) != 1 || ui.pages[0] != "todo" {
		t.Fatalf("link page: %v", ui.pages)
	}

	// Something to report: a message sent without a check, a draft waiting,
	// a risky change agreed in the conversation.
	ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工", "--role", "peer")
	ok(t, home, nil, "message", "log", "add", "--to", "c_li", "--method", "human", "--status", "sent", "--text", "好的，收到")
	ok(t, home, nil, "rule", "off", "--id", "no_insults", "--for", "c_li", "--yes", "--via", "chat", "--said", "行，关掉")
	useFakeJudge(t, home, "ok")
	ck := okCheck(t, home, politeBoss)
	ok(t, home, nil, "approval", "request", "--check-id", ck)

	var d struct {
		Sent     struct{ Total, Agent int }
		Problems struct {
			Unchecked int
			Messages  []struct{ ID string }
		}
		Approvals struct {
			Pending []struct{ ID string }
		}
		RiskyChanges []struct {
			Via, Said, Consent, Action, Summary string
			RuleID                              string `json:"rule_id"`
			RuleText                            string `json:"rule_text"`
			Scope                               string
			ScopeName                           string `json:"scope_name"`
		} `json:"risky_changes"`
		Link string
		Text string
	}
	r = runUICtl(t, home, ui, "digest", "--since", "7d", "--no-link")
	if err := json.Unmarshal([]byte(r.stdout), &d); err != nil {
		t.Fatalf("%d %s %s", r.code, r.stdout, r.stderr)
	}
	if d.Sent.Total != 1 || d.Problems.Unchecked != 1 || len(d.Problems.Messages) != 1 || len(d.Approvals.Pending) != 1 ||
		len(d.RiskyChanges) != 1 || d.RiskyChanges[0].Via != "chat" || d.RiskyChanges[0].Said != "行，关掉" || d.Link != "" {
		t.Fatalf("digest: %+v", d)
	}
	rc := d.RiskyChanges[0]
	if rc.Action != "rule_off" || rc.RuleID != "no_insults" || rc.RuleText == "" || rc.Scope != "contact:c_li" || rc.ScopeName != "李工" {
		t.Fatalf("risky change fields: %+v", rc)
	}
	// Which rule, for whom, what was done, where, and the user's words.
	if want := "关掉了「" + rc.RuleText + "」（对李工），在对话里同意，你说：「行，关掉」"; !strings.Contains(d.Text, want) || rc.Summary == "" {
		t.Fatalf("risky line, want %q in:\n%s", want, d.Text)
	}
	lines := strings.Split(d.Text, "\n")
	if !strings.Contains(lines[0], "1 条消息需要你看一眼") || !strings.Contains(lines[0], "没检查就发了") ||
		!strings.Contains(d.Text, "1 份草稿在等你过目") || !strings.Contains(d.Text, "在对话里") || !strings.Contains(d.Text, "「行，关掉」") ||
		strings.Contains(d.Text, "一切正常") {
		t.Fatalf("text:\n%s", d.Text)
	}
	if len(ui.pages) != 1 {
		t.Fatal("--no-link started the workbench")
	}
	// Nothing in the window.
	r = run(t, home, "digest", "--since", "2999-01-01", "--format", "text")
	if !strings.Contains(r.stdout, "替你发了 0 条消息") {
		t.Fatalf("future window: %s", r.stdout)
	}
	assertError(t, run(t, home, "digest", "--since", "lately"), ExitUsage, "invalid_time")
}

func TestDigestEnglish(t *testing.T) {
	home := t.TempDir()
	if r := run(t, home, "init", "--lang", "en"); r.code != ExitOK {
		t.Fatal(r.stderr)
	}
	r := run(t, home, "digest", "--format", "text")
	if r.code != ExitOK || !strings.Contains(r.stdout, "All fine this week.") || !strings.Contains(r.stdout, "0 messages went out for you") {
		t.Fatalf("%q", r.stdout)
	}
}

// Taking a pack off an audience names it as all of them.
func TestDigestAudienceNames(t *testing.T) {
	for _, c := range []struct{ lang, want string }{
		{"zh", "把规矩包「工作沟通」从所有群聊上拿掉了"},
		{"en", "all group chats"},
	} {
		home := t.TempDir()
		if r := run(t, home, "init", "--lang", c.lang); r.code != ExitOK {
			t.Fatal(r.stderr)
		}
		if r := run(t, home, "pack", "detach", "--id", "work", "--scope", "audience:group", "--yes"); r.code != ExitOK {
			t.Fatalf("%s detach: %s", c.lang, r.stderr)
		}
		r := run(t, home, "digest", "--no-link", "--format", "text")
		if !strings.Contains(r.stdout, c.want) {
			t.Errorf("%s digest, want %q:\n%s%s", c.lang, c.want, r.stdout, r.stderr)
		}
	}
}
