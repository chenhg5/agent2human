package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/chenhg5/agent2human/internal/adapter/sqlite"

	"github.com/chenhg5/agent2human/internal/port"

	_ "github.com/chenhg5/agent2human/internal/adapter/judge/command"
	_ "github.com/chenhg5/agent2human/internal/adapter/judge/llm"
)

// TestFakeJudgeProcess is the fake judge command: the test binary run with
// A2H_FAKE_JUDGE set reads a judge request on stdin and answers by mode
// (the last argument): ok, revise (a should item fails), blocked
// (no_insults fails), cannot (no answer), garbage, sleep.
func TestFakeJudgeProcess(t *testing.T) {
	if os.Getenv("A2H_FAKE_JUDGE") == "" {
		return
	}
	mode := os.Args[len(os.Args)-1]
	var req port.JudgeRequest
	json.NewDecoder(os.Stdin).Decode(&req)
	quote := string([]rune(req.Draft)[:min(4, len([]rune(req.Draft)))])
	yes, no := true, false
	var answers []port.JudgeAnswer
	failed := false
	for _, q := range req.Questions {
		a := port.JudgeAnswer{ID: q.ID, OK: &yes, Reason: "fine"}
		switch {
		case mode == "blocked" && q.ID == "no_insults":
			a.OK, a.Quote, a.Reason = &no, quote, "belittles the recipient"
		case mode == "revise" && q.Strength != "must" && !failed:
			a.OK, a.Quote, a.Reason, failed = &no, quote, "the conclusion comes late", true
		case mode == "cannot":
			a.OK = nil
		}
		answers = append(answers, a)
	}
	switch mode {
	case "garbage":
		os.Stdout.WriteString("not json")
	case "sleep":
		time.Sleep(20 * time.Second)
	default:
		json.NewEncoder(os.Stdout).Encode(map[string]any{"answers": answers})
	}
	os.Exit(0)
}

// useFakeJudge configures the fake judge command in mode.
func useFakeJudge(t *testing.T, home, mode string, extra ...string) {
	t.Helper()
	t.Setenv("A2H_FAKE_JUDGE", "1")
	args := append([]string{"judge", "set", "--type", "command", "--command", os.Args[0] + " -test.run=^TestFakeJudgeProcess$ -- " + mode}, extra...)
	if r := run(t, home, args...); r.code != ExitOK {
		t.Fatalf("judge set: %d %s", r.code, r.stderr)
	}
}

// runEnv is run with more environment variables.
func runEnv(t *testing.T, home string, env map[string]string, args ...string) result {
	t.Helper()
	var out, errOut bytes.Buffer
	all := map[string]string{"A2H_HOME": home}
	for k, v := range env {
		all[k] = v
	}
	a := &App{Stdout: &out, Stderr: &errOut, Getenv: func(k string) string { return all[k] }, Stores: sqlite.Factory{}}
	code := a.Run(args)
	return result{code, out.String(), errOut.String()}
}

type judgeOut struct {
	Verdict string
	Summary struct {
		Rules, Judgment, Judged int
		JudgmentFailed          int    `json:"judgment_failed"`
		JudgedBy                string `json:"judged_by"`
	}
	Judge []struct {
		RuleID string `json:"rule_id"`
		Status string
		Answer *struct {
			OK     *bool
			Quote  string
			Reason string
		}
	}
	JudgedBy    string                          `json:"judged_by"`
	JudgeError  *struct{ Code, Message string } `json:"judge_error"`
	JudgePrompt string                          `json:"judge_prompt"`
	CheckID     string                          `json:"check_id"`
	Next        string
	Checks      []struct {
		RuleID string `json:"rule_id"`
		Pass   bool
	}
}

func judgeHome(t *testing.T) string {
	t.Helper()
	home := initHome(t)
	ok(t, home, nil, "contact", "add", "--id", "c_zhang", "--name", "张总", "--role", "boss")
	return home
}

func checkJSON(t *testing.T, home string, text string, extra ...string) (judgeOut, result) {
	t.Helper()
	args := append([]string{"draft", "check", "--to", "c_zhang", "--scenario", "push_back", "--file", writeFile(t, "d.json", `{"text": "`+text+`"}`)}, extra...)
	r := run(t, home, args...)
	var o judgeOut
	if err := json.Unmarshal([]byte(r.stdout), &o); err != nil {
		t.Fatalf("%d %s %s", r.code, r.stdout, r.stderr)
	}
	return o, r
}

const insultBoss = "张总，你这个决定太蠢了，简直是个废物，懂个屁"
const politeBoss = "张总，这个方案我有不同意见：上线时间太紧，测试覆盖不到支付回调。建议推迟两天，您看可以吗？"

// Insulting the boss is blocked by the rules alone, before any judge.
func TestInsultBossBlocked(t *testing.T) {
	home := judgeHome(t)
	o, r := checkJSON(t, home, insultBoss)
	if r.code != ExitBlocked || o.Verdict != "blocked" || o.JudgeError == nil || o.JudgeError.Code != "skipped_blocked" {
		t.Fatalf("%d %+v", r.code, o)
	}
	failed := false
	for _, c := range o.Checks {
		failed = failed || (c.RuleID == "no_insults" && !c.Pass)
	}
	if !failed || !strings.Contains(r.stdout, "对事不对人") {
		t.Fatalf("no_insults should fail with its suggestion: %s", r.stdout)
	}
}

// No judge: unjudged (21) at once, with a prompt for a subagent.
func TestNoJudgeIsUnjudged(t *testing.T) {
	home := judgeHome(t)
	o, r := checkJSON(t, home, politeBoss)
	if r.code != ExitUnjudged || o.Verdict != "unjudged" || o.JudgedBy != "none" || o.JudgeError.Code != "judge_not_configured" ||
		!strings.Contains(o.JudgePrompt, `"answers"`) || !strings.Contains(o.JudgePrompt, politeBoss[:12]) || !strings.Contains(o.Next, "subagent") ||
		!strings.Contains(o.Next, "draft judge --check-id "+o.CheckID) || o.Summary.Judgment == 0 || o.Summary.Judged != 0 {
		t.Fatalf("%d %+v", r.code, o)
	}
	for _, j := range o.Judge {
		if j.Status != "not_judged" {
			t.Fatalf("judge item %+v", j)
		}
	}
	if strings.Contains(o.Next, "能发") {
		t.Fatal("an unjudged draft must not read as good to send")
	}
}

func TestCommandJudgeVerdicts(t *testing.T) {
	for _, tc := range []struct {
		mode, verdict string
		exit          int
	}{
		{"ok", "ok", ExitOK},
		{"revise", "revise", ExitRevise},
		{"blocked", "blocked", ExitBlocked},
		{"cannot", "unjudged", ExitUnjudged},
		{"garbage", "unjudged", ExitUnjudged},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			home := judgeHome(t)
			useFakeJudge(t, home, tc.mode)
			o, r := checkJSON(t, home, politeBoss)
			if r.code != tc.exit || o.Verdict != tc.verdict {
				t.Fatalf("%d %+v", r.code, o)
			}
			switch tc.mode {
			case "ok", "revise", "blocked", "cannot":
				if !strings.HasPrefix(o.JudgedBy, "command:") || o.Summary.JudgedBy != o.JudgedBy {
					t.Fatalf("judged_by %q", o.JudgedBy)
				}
			case "garbage":
				if o.JudgeError == nil || o.JudgeError.Code != "judge_failed" && o.JudgeError.Code != "judge_bad_answer" || o.JudgePrompt == "" {
					t.Fatalf("garbage: %+v", o)
				}
			}
			if tc.mode == "revise" && o.Summary.JudgmentFailed != 1 {
				t.Fatalf("summary %+v", o.Summary)
			}
		})
	}
}

// A judge that does not answer in time does not block: unjudged at once.
func TestJudgeTimeoutFallsBack(t *testing.T) {
	home := judgeHome(t)
	useFakeJudge(t, home, "sleep", "--timeout", "1")
	start := time.Now()
	o, r := checkJSON(t, home, politeBoss)
	if r.code != ExitUnjudged || o.JudgeError == nil || o.JudgeError.Code != "judge_timeout" || o.JudgePrompt == "" || time.Since(start) > 5*time.Second {
		t.Fatalf("%d after %s: %+v", r.code, time.Since(start), o)
	}
}

func TestDraftJudge(t *testing.T) {
	home := judgeHome(t)
	o, _ := checkJSON(t, home, politeBoss)
	answer := func(quote string, okAll bool) string {
		var as []map[string]any
		for i, j := range o.Judge {
			a := map[string]any{"rule_id": j.RuleID, "ok": true, "quote": "", "reason": "没问题"}
			if i == 0 {
				a["quote"] = quote
				if !okAll {
					a["ok"] = false
				}
			}
			as = append(as, a)
		}
		b, _ := json.Marshal(map[string]any{"answers": as})
		return writeFile(t, "a.json", string(b))
	}
	// A quote that is not in the draft is refused.
	r := run(t, home, "draft", "judge", "--check-id", o.CheckID, "--file", answer("这句话草稿里没有", true))
	assertError(t, r, ExitUsage, "invalid_answers")
	if !strings.Contains(r.stderr, "the quote is not in the draft") {
		t.Fatalf("stderr: %s", r.stderr)
	}
	// Missing items are refused.
	r = run(t, home, "draft", "judge", "--check-id", o.CheckID, "--file", writeFile(t, "a.json", `{"answers":[]}`))
	assertError(t, r, ExitUsage, "invalid_answers")
	// Valid answers: ok, recorded as the subagent's.
	r = run(t, home, "draft", "judge", "--check-id", o.CheckID, "--file", answer("上线时间太紧", true))
	if r.code != ExitOK || !strings.Contains(r.stdout, `"judged_by": "subagent"`) || !strings.Contains(r.stdout, `"verdict": "ok"`) {
		t.Fatalf("%d %s %s", r.code, r.stdout, r.stderr)
	}
	r = run(t, home, "draft", "judge", "--check-id", o.CheckID, "--file", answer("上线时间太紧", true))
	assertError(t, r, ExitConflict, "check_not_unjudged")
	if r := run(t, home, "draft", "render", "--check-id", o.CheckID); r.code != ExitOK {
		t.Fatalf("render after judging: %d %s", r.code, r.stderr)
	}

	// The agent judging itself is recorded as such; a failed should item revises.
	o, _ = checkJSON(t, home, politeBoss+"。")
	r = run(t, home, "draft", "judge", "--check-id", o.CheckID, "--file", answer("上线时间太紧", false), "--by", "agent_self")
	if r.code == ExitOK || !strings.Contains(r.stdout, `"judged_by": "agent_self"`) {
		t.Fatalf("%d %s %s", r.code, r.stdout, r.stderr)
	}
	if r := run(t, home, "draft", "judge", "--check-id", "ck_9999", "--file", answer("x", true)); r.code != ExitNotFound {
		t.Fatalf("unknown check: %d", r.code)
	}
}

// An llm judge on a mock OpenAI-compatible server: the key comes from the
// named environment variable and never shows in output.
func TestLLMJudgeMock(t *testing.T) {
	const key = "sk-mock-0123456789abcdef"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(401)
			return
		}
		var body struct {
			Messages []struct{ Content string }
		}
		json.NewDecoder(r.Body).Decode(&body)
		var req struct {
			Questions []struct{ ID string }
			Draft     string
		}
		json.Unmarshal([]byte(body.Messages[1].Content), &req)
		var as []map[string]any
		for _, q := range req.Questions {
			as = append(as, map[string]any{"rule_id": q.ID, "ok": true, "quote": "", "reason": "fine"})
		}
		reply, _ := json.Marshal(map[string]any{"answers": as})
		json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]any{"content": string(reply)}}}})
	}))
	defer srv.Close()
	home := judgeHome(t)
	env := map[string]string{"MOCK_LLM_KEY": key}
	if r := runEnv(t, home, env, "judge", "set", "--type", "llm", "--provider", "openai", "--base-url", srv.URL, "--model", "mock-1", "--key-env", "MOCK_LLM_KEY"); r.code != ExitOK {
		t.Fatalf("%d %s", r.code, r.stderr)
	}
	r := runEnv(t, home, env, "judge", "show")
	if !strings.Contains(r.stdout, `"key_present": true`) || strings.Contains(r.stdout, key) {
		t.Fatalf("show: %s", r.stdout)
	}
	r = runEnv(t, home, env, "draft", "check", "--to", "c_zhang", "--scenario", "push_back", "--file", writeFile(t, "d.json", `{"text": "`+politeBoss+`"}`))
	if r.code != ExitOK || !strings.Contains(r.stdout, `"judged_by": "model:mock-1"`) || strings.Contains(r.stdout+r.stderr, key) {
		t.Fatalf("%d %s %s", r.code, r.stdout, r.stderr)
	}
	// Without the variable: unjudged, the key's absence named, nothing leaked.
	r = run(t, home, "draft", "check", "--to", "c_zhang", "--scenario", "push_back", "--file", writeFile(t, "d.json", `{"text": "`+politeBoss+`!"}`))
	if r.code != ExitUnjudged || !strings.Contains(r.stdout, "judge_key_missing") {
		t.Fatalf("%d %s", r.code, r.stdout)
	}
	if r := run(t, home, "judge", "set", "--type", "llm", "--provider", "openai", "--model", "m", "--key-env", "sk-live-abc"); r.code != ExitUsage {
		t.Fatalf("a key as --key-env: %d", r.code)
	}
	if r := runEnv(t, home, env, "judge", "test"); r.code != ExitOK || !strings.Contains(r.stdout, `"ok": true`) {
		t.Fatalf("judge test: %d %s %s", r.code, r.stdout, r.stderr)
	}
}

// Changing the judge (here only its arguments) must not reuse answers
// cached for the previous one.
func TestJudgeCacheFollowsConfig(t *testing.T) {
	home := judgeHome(t)
	useFakeJudge(t, home, "ok")
	if o, r := checkJSON(t, home, politeBoss); r.code != ExitOK || o.Verdict != "ok" {
		t.Fatalf("ok judge: %d %+v", r.code, o)
	}
	useFakeJudge(t, home, "blocked")
	if o, r := checkJSON(t, home, politeBoss); r.code != ExitBlocked || o.Verdict != "blocked" {
		t.Fatalf("blocked judge reused the cache: %d %+v", r.code, o)
	}
	useFakeJudge(t, home, "ok")
	if o, r := checkJSON(t, home, politeBoss); r.code != ExitOK {
		t.Fatalf("back to ok: %d %+v", r.code, o)
	}
}
