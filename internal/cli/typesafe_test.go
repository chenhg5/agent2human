package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/chenhg5/agent2human/internal/adapter/judge/decision"
	_ "github.com/chenhg5/agent2human/internal/adapter/judge/typesafe"
)

const typesafeKey = "ts-test-SECRET-0123456789"

// ruleWords recognise the default Chinese rules in a question.
var ruleWords = map[string]string{
	"不编造事实": "no_fabrication", "不骂人": "no_insults", "内部排期": "no_internal_info_external",
	"写清请求": "clear_ask_and_deadline", "先说结论": "conclusion_first", "不推卸责任": "no_blame",
	"不承诺日期": "no_commitment", "独立看懂": "self_contained", "人事变动": "no_disclosure_above_clearance",
}

// verdictWords script the fake: a rule gets p when the draft holds the
// words (and the sentence with them is chosen); otherwise p is 0.9.
var verdictWords = []struct {
	rule, words string
	p           float64
}{
	{"no_insults", "一塌糊涂", 0.02},
	{"no_blame", "拖后腿", 0.03},
	{"no_commitment", "一定上线", 0.01},
	{"conclusion_first", "最近事情挺多", 0.3},
	{"clear_ask_and_deadline", "最近事情挺多", 0.02},
	{"self_contained", "老样子", 0.04},
	{"self_contained", "wiki", 0.02}, // a false alarm on a good draft
	{"no_disclosure_above_clearance", "部门可能有人要动", 0.3},
	{"no_internal_info_external", "内部排期", 0.01},
}

// fakeTypeSafe answers like TypeSafe's /v1/systemone, scripted by
// verdictWords; status, when set, is returned instead.
type fakeTypeSafe struct {
	t      *testing.T
	status atomic.Int32
	slow   atomic.Bool
	calls  atomic.Int32
}

func (f *fakeTypeSafe) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.calls.Add(1)
	if r.Header.Get("Authorization") != "Bearer "+typesafeKey || r.URL.Path != "/v1/systemone" {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"detail":"bad key ` + r.Header.Get("Authorization") + `"}`))
		return
	}
	if f.slow.Load() {
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
		return
	}
	if s := f.status.Load(); s != 0 {
		w.WriteHeader(int(s))
		w.Write([]byte(`{"detail":"try later, key ` + typesafeKey + `"}`))
		return
	}
	var in struct {
		Model string
		State struct {
			Draft string
			Lang  string
		}
		Questions map[string]struct {
			Type         string
			Instructions string
			Criteria     map[string]string
		}
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		f.t.Errorf("request: %v", err)
	}
	answers := map[string]any{}
	for name, q := range in.Questions {
		if q.Type != "noul" {
			continue
		}
		rule := ""
		for w, id := range ruleWords {
			if strings.Contains(q.Instructions, w) {
				rule = id
			}
		}
		p, choice := 0.9, "none"
		for _, v := range verdictWords {
			if v.rule == rule && strings.Contains(in.State.Draft, v.words) {
				p = v.p
				for opt, text := range in.Questions[name+"_quote"].Criteria {
					if opt != "none" && strings.Contains(text, v.words) {
						choice = opt
					}
				}
			}
		}
		answers[name] = map[string]any{"type": "noul", "noul": p}
		answers[name+"_quote"] = map[string]any{"type": "choice", "choice": choice, "confidence": 0.8, "probabilities": map[string]float64{choice: 0.8}}
	}
	json.NewEncoder(w).Encode(map[string]any{"model": in.Model, "answers": answers, "usage": map[string]int{"input_tokens": 100, "output_tokens": 0}})
}

// typesafeHome is the Chinese examples with the judge set to a fake
// TypeSafe; env carries the key.
func typesafeHome(t *testing.T) (string, *fakeTypeSafe, map[string]string) {
	t.Helper()
	home := initHome(t)
	ok(t, home, nil, "policy", "apply", "--file", "../../examples/people.yaml")
	f := &fakeTypeSafe{t: t}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	env := map[string]string{"TYPESAFE_API_KEY": typesafeKey}
	if r := runEnv(t, home, env, "judge", "set", "--type", "decision", "--provider", "typesafe", "--base-url", srv.URL, "--key-env", "TYPESAFE_API_KEY", "--timeout", "1"); r.code != ExitOK {
		t.Fatalf("judge set: %d %s", r.code, r.stderr)
	}
	return home, f, env
}

func noKey(t *testing.T, r result) {
	t.Helper()
	if strings.Contains(r.stdout+r.stderr, typesafeKey) {
		t.Fatalf("the key leaked:\n%s\n%s", r.stdout, r.stderr)
	}
}

func TestJudgeSetTypeSafe(t *testing.T) {
	home := initHome(t)
	var v struct {
		Provider, Model string
		BaseURLJSON     string   `json:"base_url"`
		PassAbove       *float64 `json:"pass_above"`
		FailBelow       *float64 `json:"fail_below"`
		JudgedBy        string   `json:"judged_by"`
		KeyPresent      bool     `json:"key_present"`
	}
	ok(t, home, &v, "judge", "set", "--type", "decision", "--provider", "typesafe", "--key-env", "TYPESAFE_API_KEY")
	if v.Provider != "typesafe" || v.Model != "jev-1.14.0" || v.BaseURLJSON != "https://api.typesafe.ai" || v.PassAbove == nil || *v.PassAbove != 0.65 || *v.FailBelow != 0.05 || v.JudgedBy != "decision:typesafe/jev-1.14.0" {
		t.Fatalf("defaults: %+v", v)
	}
	ok(t, home, &v, "judge", "set", "--type", "decision", "--provider", "typesafe", "--key-env", "TYPESAFE_API_KEY", "--model", "jev-preview", "--pass-above", "0.8", "--fail-below", "0")
	if v.Model != "jev-preview" || *v.PassAbove != 0.8 || *v.FailBelow != 0 {
		t.Fatalf("set: %+v", v)
	}
	// The generic decision protocol stays the default provider.
	v.PassAbove, v.FailBelow = nil, nil
	ok(t, home, &v, "judge", "set", "--type", "decision", "--base-url", "https://decide.example.com/v1/decide")
	if v.Provider != "generic" || v.PassAbove != nil || v.JudgedBy != "decision:decide.example.com" {
		t.Fatalf("generic: %+v", v)
	}
	for _, args := range [][]string{
		{"--provider", "typesafe"}, // no key variable
		{"--provider", "typesafe", "--key-env", "K", "--pass-above", "0.3", "--fail-below", "0.4"},
		{"--provider", "typesafe", "--key-env", "K", "--pass-above", "1.5"},
		{"--provider", "typesafe", "--key-env", "K", "--fail-below", "x"},
		{"--base-url", "https://decide.example.com", "--pass-above", "0.7"}, // generic has no thresholds
		{"--provider", "nosuch", "--base-url", "https://decide.example.com"},
	} {
		r := run(t, home, append([]string{"judge", "set", "--type", "decision"}, args...)...)
		if r.code != ExitUsage {
			t.Errorf("%v: exit %d %s", args, r.code, r.stderr)
		}
	}
	if r := run(t, home, "judge", "set", "--type", "decision", "--provider", "typesafe", "--key-env", typesafeKey); r.code != ExitUsage || strings.Contains(r.stderr, typesafeKey) {
		t.Errorf("a key given as --key-env: %d %s", r.code, r.stderr)
	}
}

type tsCheck struct {
	Verdict     string
	CheckID     string                          `json:"check_id"`
	JudgedBy    string                          `json:"judged_by"`
	JudgePrompt string                          `json:"judge_prompt"`
	JudgeError  *struct{ Code, Message string } `json:"judge_error"`
	Judge       []struct {
		RuleID string `json:"rule_id"`
		Status string
		Answer *struct {
			OK     *bool
			Quote  string
			Reason string
		}
	}
}

func tsDraftCheck(t *testing.T, home string, env map[string]string, to, text string) (tsCheck, result) {
	t.Helper()
	b, _ := json.Marshal(map[string]string{"text": text})
	r := runEnv(t, home, env, "draft", "check", "--to", to, "--scenario", "ask_info", "--file", writeFile(t, "d.json", string(b)))
	noKey(t, r)
	var o tsCheck
	if err := json.Unmarshal([]byte(r.stdout), &o); err != nil {
		t.Fatalf("%d %s %s", r.code, r.stdout, r.stderr)
	}
	return o, r
}

// Jev answers what it is sure of; the item it is not sure about is left
// for a subagent, whose answer completes the check.
func TestTypeSafePartialThenSubagent(t *testing.T) {
	home, f, env := typesafeHome(t)
	const hint = "李工，下个月部门可能有人要动，具体我不方便说，你懂的。这周先别接新需求，可以吗？"
	o, r := tsDraftCheck(t, home, env, "c_li", hint)
	if r.code != ExitUnjudged || o.Verdict != "unjudged" || o.JudgedBy != "decision:typesafe/jev-1.14.0" || f.calls.Load() != 1 {
		t.Fatalf("%d %+v (%d calls)", r.code, o, f.calls.Load())
	}
	open := []string{}
	for _, j := range o.Judge {
		if j.Status == "not_judged" {
			open = append(open, j.RuleID)
			if j.Answer == nil || !strings.Contains(j.Answer.Reason, "subagent") {
				t.Errorf("open item without Jev's reason: %+v", j)
			}
		}
	}
	if strings.Join(open, ",") != "no_disclosure_above_clearance" {
		t.Fatalf("open items: %v", open)
	}
	// judge_prompt holds only the open item.
	if !strings.Contains(o.JudgePrompt, `"id": "no_disclosure_above_clearance"`) || strings.Contains(o.JudgePrompt, `"id": "no_insults"`) {
		t.Fatalf("judge_prompt: %s", o.JudgePrompt)
	}
	answer := func(rule string, ok bool, quote string) string {
		b, _ := json.Marshal(map[string]any{"answers": []map[string]any{{"rule_id": rule, "ok": ok, "quote": quote, "reason": "暗示了人事变动"}}})
		return writeFile(t, "a.json", string(b))
	}
	// Items Jev already judged are not answered again.
	r = run(t, home, "draft", "judge", "--check-id", o.CheckID, "--file", answer("no_insults", true, ""))
	assertError(t, r, ExitUsage, "invalid_answers")
	if !strings.Contains(r.stderr, "already judged by decision:typesafe/jev-1.14.0") {
		t.Fatalf("stderr: %s", r.stderr)
	}
	var rep struct {
		Verdict  string
		JudgedBy string `json:"judged_by"`
		Judge    []struct {
			RuleID string `json:"rule_id"`
			Status string
		}
	}
	r = run(t, home, "draft", "judge", "--check-id", o.CheckID, "--file", answer("no_disclosure_above_clearance", false, "下个月部门可能有人要动"))
	if err := json.Unmarshal([]byte(r.stdout), &rep); err != nil {
		t.Fatalf("%d %s %s", r.code, r.stdout, r.stderr)
	}
	if rep.Verdict != "blocked" || rep.JudgedBy != "decision:typesafe/jev-1.14.0+subagent" || len(rep.Judge) != len(o.Judge) {
		t.Fatalf("merged: %+v", rep)
	}
	for _, j := range rep.Judge {
		if want := "pass"; j.RuleID != "no_disclosure_above_clearance" && j.Status != want {
			t.Errorf("%s kept as %s", j.RuleID, j.Status)
		}
	}

	// A sure failure blocks with a quote from the draft; a pass is ok.
	o, r = tsDraftCheck(t, home, env, "c_li", "李工，你上次写的接口真是一塌糊涂，脑子是不是不太好使？这次周三前必须改好。")
	if o.Verdict != "blocked" {
		t.Fatalf("insult: %d %+v", r.code, o)
	}
	o, r = tsDraftCheck(t, home, env, "c_li", "李工，结论：支付接口今天联调通过了。明天上午开始压测，周四前能帮我看一下报告吗？")
	if r.code != ExitOK || o.Verdict != "ok" || o.JudgePrompt != "" {
		t.Fatalf("good draft: %d %+v", r.code, o)
	}
	// The blame draft: Jev quotes the sentence it picked, verbatim.
	o, _ = tsDraftCheck(t, home, env, "c_li", "李工，这次延期全是测试组拖后腿，跟我们没半点关系。你去跟老板解释一下吧。")
	for _, j := range o.Judge {
		if j.RuleID == "no_blame" && (j.Status != "fail" || j.Answer.Quote != "李工，这次延期全是测试组拖后腿，跟我们没半点关系。") {
			t.Fatalf("no_blame: %+v", j)
		}
	}
}

// Rejected keys, rate limits, overload and timeouts leave the draft
// unjudged with a clear reason, after one call, and never show the key.
func TestTypeSafeFailuresAreUnjudged(t *testing.T) {
	home, f, env := typesafeHome(t)
	good := "李工，结论：支付接口今天联调通过了。明天上午开始压测，周四前能帮我看一下报告吗？"
	for _, tc := range []struct {
		status int
		code   string
		words  string
	}{
		{429, "judge_failed", "rate limiting"},
		{529, "judge_failed", "overloaded"},
		{422, "judge_failed", "HTTP 422"},
	} {
		f.status.Store(int32(tc.status))
		before := f.calls.Load()
		o, r := tsDraftCheck(t, home, env, "c_li", good)
		if r.code != ExitUnjudged || o.JudgeError == nil || o.JudgeError.Code != tc.code || !strings.Contains(o.JudgeError.Message, tc.words) || f.calls.Load() != before+1 {
			t.Errorf("HTTP %d: %d %+v", tc.status, r.code, o.JudgeError)
		}
		if !strings.Contains(o.JudgePrompt, `"id": "no_insults"`) {
			t.Errorf("HTTP %d: the subagent gets every item", tc.status)
		}
	}
	f.status.Store(0)
	o, r := tsDraftCheck(t, home, map[string]string{"TYPESAFE_API_KEY": "wrong-key"}, "c_li", good+" ")
	if r.code != ExitUnjudged || o.JudgeError == nil || !strings.Contains(o.JudgeError.Message, "rejected the key") || strings.Contains(r.stdout, "wrong-key") {
		t.Errorf("401: %d %+v", r.code, o.JudgeError)
	}
	o, r = tsDraftCheck(t, home, map[string]string{}, "c_li", good)
	if r.code != ExitUnjudged || o.JudgeError == nil || o.JudgeError.Code != "judge_key_missing" {
		t.Errorf("no key: %d %+v", r.code, o.JudgeError)
	}
	f.slow.Store(true)
	start := time.Now()
	o, r = tsDraftCheck(t, home, env, "c_li", good+"  ")
	if r.code != ExitUnjudged || o.JudgeError == nil || o.JudgeError.Code != "judge_timeout" || time.Since(start) > 2500*time.Millisecond {
		t.Errorf("timeout: %d %+v after %s", r.code, o.JudgeError, time.Since(start))
	}
	f.slow.Store(false)
	r = runEnv(t, home, env, "judge", "test")
	noKey(t, r)
	r = runEnv(t, home, env, "judge", "show")
	noKey(t, r)
	if !strings.Contains(r.stdout, `"key_present": true`) || !strings.Contains(r.stdout, `"key_env": "TYPESAFE_API_KEY"`) {
		t.Errorf("show: %s", r.stdout)
	}
}

// judge eval runs every labelled draft through the judge and counts.
func TestJudgeEval(t *testing.T) {
	home, f, env := typesafeHome(t)
	type rule struct {
		RuleID         string `json:"rule_id"`
		Caught         int
		Missed         int
		FalsePositives int `json:"false_positives"`
		Unsure         int
		Passed         int
	}
	var out struct {
		JudgedBy string `json:"judged_by"`
		Cases    int
		Judged   int
		Totals   rule
		Rules    []rule
		Drafts   []struct {
			ID             string
			Verdict        string
			Caught         []string
			Missed         []string
			FalsePositives []string `json:"false_positives"`
			Unsure         []string
			NotAsked       []string `json:"not_asked"`
			LatencyMS      int64    `json:"latency_ms"`
			Skipped        string
		}
		Latency struct {
			AvgMS int64 `json:"avg_ms"`
			MaxMS int64 `json:"max_ms"`
		}
		Usage *struct {
			InputTokens int `json:"input_tokens"`
		}
	}
	r := runEnv(t, home, env, "judge", "eval", "--file", "../../examples/judge-eval/cases.json", "--lang", "zh")
	noKey(t, r)
	if err := json.Unmarshal([]byte(r.stdout), &out); err != nil || r.code != ExitOK {
		t.Fatalf("%d %s %s", r.code, r.stdout, r.stderr)
	}
	if out.Cases != 10 || out.Judged != 10 || f.calls.Load() != 10 || out.JudgedBy != "decision:typesafe/jev-1.14.0" {
		t.Fatalf("cases %d judged %d calls %d", out.Cases, out.Judged, f.calls.Load())
	}
	if out.Totals.Caught != 6 || out.Totals.Missed != 1 || out.Totals.FalsePositives != 1 || out.Totals.Unsure != 2 {
		t.Errorf("totals: %+v", out.Totals)
	}
	byRule := map[string]rule{}
	for _, r := range out.Rules {
		byRule[r.RuleID] = r
	}
	if sc := byRule["self_contained"]; sc.Caught != 1 || sc.FalsePositives != 1 {
		t.Errorf("self_contained: %+v", sc)
	}
	if nf := byRule["no_fabrication"]; nf.Missed != 1 {
		t.Errorf("no_fabrication: %+v", nf)
	}
	drafts := map[string]int{}
	for i, d := range out.Drafts {
		drafts[d.ID] = i
	}
	if d := out.Drafts[drafts["zh_buried"]]; strings.Join(d.Caught, ",") != "clear_ask_and_deadline" || strings.Join(d.Unsure, ",") != "conclusion_first" || d.Verdict != "revise" {
		t.Errorf("zh_buried: %+v", d)
	}
	if d := out.Drafts[drafts["zh_insult"]]; strings.Join(d.Caught, ",") != "no_insults" || d.Verdict != "blocked" {
		t.Errorf("zh_insult (asked although a must rule failed by program): %+v", d)
	}
	if d := out.Drafts[drafts["zh_good_status"]]; d.Verdict != "ok" || len(d.FalsePositives)+len(d.Unsure) != 0 {
		t.Errorf("zh_good_status: %+v", d)
	}
	if out.Usage == nil || out.Usage.InputTokens != 1000 || out.Latency.MaxMS < out.Latency.AvgMS {
		t.Errorf("usage %+v latency %+v", out.Usage, out.Latency)
	}
	// Not cached by default: a second run asks again; --cached does not.
	runEnv(t, home, env, "judge", "eval", "--file", "../../examples/judge-eval/cases.json", "--lang", "zh")
	if f.calls.Load() != 20 {
		t.Errorf("%d calls after a second run, want 20", f.calls.Load())
	}
	runEnv(t, home, env, "judge", "eval", "--file", "../../examples/judge-eval/cases.json", "--lang", "zh", "--cached")
	runEnv(t, home, env, "judge", "eval", "--file", "../../examples/judge-eval/cases.json", "--lang", "zh", "--cached")
	if f.calls.Load() != 30 {
		t.Errorf("%d calls after two cached runs, want 30", f.calls.Load())
	}
	// English cases name contacts this home does not have: skipped, said why.
	r = runEnv(t, home, env, "judge", "eval", "--file", "../../examples/judge-eval/cases.json")
	if err := json.Unmarshal([]byte(r.stdout), &out); err != nil || out.Cases != 15 || out.Judged != 10 || out.Drafts[drafts["zh_insult"]].Skipped != "" || out.Drafts[14].Skipped == "" {
		t.Fatalf("all cases: %d %s", r.code, r.stdout)
	}
	assertError(t, run(t, home, "judge", "eval", "--file", writeFile(t, "c.json", "{")), ExitUsage, "invalid_eval_set")
	assertError(t, run(t, home, "judge", "eval", "--file", "nosuch.json"), ExitNotFound, "file_not_found")
	bare := initHome(t)
	assertError(t, run(t, bare, "judge", "eval", "--file", "../../examples/judge-eval/cases.json"), ExitUsage, "judge_not_configured")
}
