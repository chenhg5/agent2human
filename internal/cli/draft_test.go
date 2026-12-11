package cli

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

func draftHome(t *testing.T) string {
	t.Helper()
	home := initHome(t)
	people, err := os.ReadFile("../resolve/testdata/people.yaml")
	if err != nil {
		t.Fatal(err)
	}
	apply(t, home, "--file", writeFile(t, "people.yaml", string(people)))
	return home
}

type draftOut struct {
	Verdict string
	Checks  []struct {
		RuleID   string `json:"rule_id"`
		Type     string
		Strength string
		Pass     bool
		Evidence []struct {
			Snippet    string
			Start, End int
			In         string
		}
		Suggestion string
	}
	Gate struct{ Approval string }
	Next string
	Text string
}

func (d draftOut) failed() string {
	var out []string
	for _, c := range d.Checks {
		if !c.Pass {
			out = append(out, c.RuleID)
		}
	}
	return strings.Join(out, ",")
}

func decodeDraft(t *testing.T, r result) draftOut {
	t.Helper()
	var d draftOut
	if err := jsonUnmarshal(r.stdout, &d); err != nil {
		t.Fatalf("%v\n%s\n%s", err, r.stdout, r.stderr)
	}
	return d
}

// Golden: 张总 (boss) × bad news, a 6-line draft with 一定 and an emoji.
func TestDraftCheckGoldenZhangBadNews(t *testing.T) {
	home := draftHome(t)
	r := run(t, home, "draft", "check", "--to", "c_zhang", "--scenario", "bad_news", "--file", "testdata/draft_zhang_bad_news.json")
	if r.code != ExitBlocked {
		t.Fatalf("exit %d, want 22\n%s%s", r.code, r.stdout, r.stderr)
	}
	d := decodeDraft(t, r)
	if d.Verdict != "blocked" || d.failed() != "no_commitment,boss_no_emoji,knob:length.max_lines" {
		t.Fatalf("verdict %s, failed %s", d.Verdict, d.failed())
	}
	evidence := 0
	runes := []rune(d.Text)
	for _, c := range d.Checks {
		if c.Pass {
			continue
		}
		evidence += len(c.Evidence)
		for _, e := range c.Evidence {
			if string(runes[e.Start:e.End]) != e.Snippet {
				t.Errorf("%s: offsets [%d,%d) do not point at %q", c.RuleID, e.Start, e.End, e.Snippet)
			}
		}
		if c.Suggestion == "" {
			t.Errorf("%s: no suggestion", c.RuleID)
		}
	}
	if evidence != 3 {
		t.Fatalf("want three pieces of evidence (一定, 😀, the 4th line), got %d", evidence)
	}
	if !strings.Contains(d.Next, "被 must 规则拦截（no_commitment）") || !strings.Contains(d.Next, "a2h draft check --to c_zhang") {
		t.Fatalf("next %q", d.Next)
	}
	path := filepath.Join("testdata", "golden", "draft_zhang_bad_news.json")
	if *update {
		os.WriteFile(path, []byte(r.stdout), 0o644)
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/cli -run Golden -update)", err)
	}
	if r.stdout != string(want) {
		t.Fatalf("output differs from %s (run with -update if intended):\n%s", path, r.stdout)
	}
}

func TestDraftCheckVerdictsAndExitCodes(t *testing.T) {
	home := draftHome(t)
	// Without a judge, a clean draft is unjudged (21) with a prompt for a subagent.
	r := run(t, home, "draft", "check", "--to", "c_li", "--scenario", "ask_info", "--file", writeFile(t, "d.json", `{"text": "李工，变更记录在哪里？"}`))
	if d := decodeDraft(t, r); r.code != ExitUnjudged || d.Verdict != "unjudged" {
		t.Fatalf("no judge: %d %+v", r.code, d)
	}
	useFakeJudge(t, home, "ok")
	cases := []struct {
		name, to, scenario, draft string
		exit                      int
		verdict, failed           string
	}{
		{"pass", "c_li", "ask_info", `{"summary": "李工，支付回调字段的变更记录在哪个文档？", "ask": {"question": "周三前能发我链接吗？", "deadline": "周三 18:00"}}`, ExitOK, "ok", ""},
		{"plain text pass", "c_li", "ask_info", `{"text": "李工，变更记录在哪里？"}`, ExitOK, "ok", ""},
		{"revise: too many questions", "c_li", "ask_info", `{"text": "文档在哪？谁负责？什么时候改的？"}`, ExitRevise, "revise", "one_core_ask"},
		{"blocked: promise", "c_li", "status_update", `{"summary": "周四保证完成"}`, ExitBlocked, "blocked", "no_commitment"},
		{"multi recipient takes the strictest", "c_zhang,c_li", "status_update", `{"summary": "进展顺利 😀"}`, ExitRevise, "revise", "boss_no_emoji"},
		{"channel limit", "c_wang", "request_decision", `{"text": "` + strings.Repeat("长", 301) + `"}`, ExitRevise, "revise", "knob:length.max_chars"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"draft", "check", "--to", tc.to, "--scenario", tc.scenario, "--file", writeFile(t, "d.json", tc.draft)}
			if tc.to == "c_wang" {
				args = append(args, "--channel", "lark")
			}
			r := run(t, home, args...)
			if r.code != tc.exit {
				t.Fatalf("exit %d, want %d\n%s%s", r.code, tc.exit, r.stdout, r.stderr)
			}
			d := decodeDraft(t, r)
			if d.Verdict != tc.verdict || d.failed() != tc.failed {
				t.Fatalf("verdict %s failed %q, want %s %q", d.Verdict, d.failed(), tc.verdict, tc.failed)
			}
		})
	}
	// Passing for a boss still needs approval.
	r = run(t, home, "draft", "check", "--to", "c_zhang", "--scenario", "bad_news", "--file", writeFile(t, "d.json", `{"summary": "支付推迟到周二。"}`))
	d := decodeDraft(t, r)
	if r.code != ExitOK || d.Gate.Approval != "required" || !strings.Contains(d.Next, "本人先过目") {
		t.Fatalf("boss pass: %d %+v", r.code, d)
	}
}

func TestDraftCheckErrors(t *testing.T) {
	home := draftHome(t)
	e := assertError(t, run(t, home, "draft", "check", "--to", "c_li", "--scenario", "ask_info", "--file", writeFile(t, "d.json", `{"body": "x"}`)), ExitUsage, "invalid_draft")
	if e["details"] == nil {
		t.Fatal("invalid draft should list problems")
	}
	assertError(t, run(t, home, "draft", "check", "--to", "c_li", "--scenario", "ask_info", "--file", writeFile(t, "d.json", `{"text": "a", "summary": "b"}`)), ExitUsage, "invalid_draft")
	assertError(t, run(t, home, "draft", "check", "--to", "c_nobody", "--scenario", "ask_info", "--file", writeFile(t, "d.json", `{"text": "a"}`)), ExitNotFound, "contact_not_found")
	assertError(t, run(t, home, "draft", "check", "--to", "c_li", "--scenario", "nope", "--file", writeFile(t, "d.json", `{"text": "a"}`)), ExitNotFound, "scenario_not_found")
	assertError(t, run(t, home, "draft", "check", "--to", "c_li", "--scenario", "ask_info", "--file", "/nonexistent.json"), ExitNotFound, "file_not_found")
	assertError(t, run(t, home, "draft", "check", "--to", "c_li", "--scenario", "ask_info"), ExitUsage, "missing_flag")
}

// Synthetic tokens; neither stdout nor stderr may contain them whole.
func TestDraftCheckNeverEchoesSecrets(t *testing.T) {
	home := draftHome(t)
	tokens := []string{"ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", "AKIAABCDEFGHIJKLMNOP", "hunter2pass"}
	drafts := []string{
		`{"text": "登录用 ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789 就行"}`,
		`{"summary": "已修复", "facts": [{"text": "key AKIAABCDEFGHIJKLMNOP", "source": "vault"}]}`,
		`{"summary": "临时账号 password=hunter2pass", "points": ["` + strings.Repeat("长", 700) + `"]}`,
		`{"text": "a\nb\nc\nd ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"}`,       // the extra line is evidence for max_lines too
		`{"summary": "ok", "body": "ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"}`, // invalid draft error path
	}
	for i, draft := range drafts {
		r := run(t, home, "draft", "check", "--to", "c_zhang", "--scenario", "bad_news", "--file", writeFile(t, "d.json", draft))
		for _, tok := range tokens {
			if strings.Contains(r.stdout, tok) || strings.Contains(r.stderr, tok) {
				t.Errorf("draft %d: output contains %s\n%s%s", i, tok, r.stdout, r.stderr)
			}
		}
		if i < 4 {
			d := decodeDraft(t, r)
			if r.code != ExitBlocked || !strings.Contains(d.failed(), "no_secrets") {
				t.Errorf("draft %d: secrets must block: %d %s", i, r.code, d.failed())
			}
		}
	}
}
