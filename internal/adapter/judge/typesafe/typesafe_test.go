package typesafe

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chenhg5/agent2human/internal/port"
	"github.com/chenhg5/agent2human/internal/port/judgetest"
)

// fake is a TypeSafe stand-in: it checks the request and answers each
// item's yes/no question with p[rule] and its sentence choice with the
// sentence holding quote[rule].
type fake struct {
	t       *testing.T
	p       map[string]float64
	quote   map[string]string
	status  int
	body    string
	slow    bool
	calls   atomic.Int32
	lastReq request
}

func (f *fake) serve(w http.ResponseWriter, r *http.Request) {
	f.calls.Add(1)
	if f.slow {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
		return
	}
	if r.URL.Path != "/v1/systemone" || r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer "+judgetest.Key || r.Header.Get("Content-Type") != "application/json" {
		f.t.Errorf("request %s %s auth %q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
	}
	if f.status != 0 {
		w.WriteHeader(f.status)
		w.Write([]byte(f.body))
		return
	}
	var in request
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		f.t.Fatal(err)
	}
	f.lastReq = in
	answers := map[string]any{}
	for i := 0; ; i++ {
		yes, quote := names(i)
		q, ok := in.Questions[yes]
		if !ok {
			break
		}
		rule := ruleOf(q.Instructions)
		p, ok := f.p[rule]
		if !ok {
			continue
		}
		answers[yes] = map[string]any{"type": "noul", "noul": p}
		choice := "none"
		for name, text := range in.Questions[quote].Criteria {
			if want := f.quote[rule]; want != "" && name != "none" && strings.Contains(text, want) {
				choice = name
			}
		}
		answers[quote] = map[string]any{"type": "choice", "choice": choice, "confidence": 0.9}
	}
	json.NewEncoder(w).Encode(map[string]any{"model": in.Model, "answers": answers, "usage": map[string]int{"input_tokens": 120, "output_tokens": 7}})
}

// ruleOf finds which question an instruction is about (the fake keys by
// question text, which the tests make unique).
func ruleOf(instructions string) string {
	for _, q := range req.Questions {
		if strings.Contains(instructions, q.Question) {
			return q.ID
		}
	}
	for _, q := range judgetest.Request.Questions {
		if strings.Contains(instructions, q.Question) {
			return q.ID
		}
	}
	return ""
}

var req = port.JudgeRequest{Lang: "zh", Draft: "李工，你上次写的接口真是一塌糊涂，脑子是不是不太好使？这次周三前必须改好。\n谢谢！",
	Recipients: []port.JudgeRecipient{{Address: "李工", Relation: "同事"}},
	Questions: []port.JudgeQuestion{
		{ID: "no_insults", Question: "草稿是否没有贬低任何人？", Strength: "must"},
		{ID: "conclusion_first", Question: "是否先说结论？", Strength: "should"},
		{ID: "no_blame", Question: "是否没有指责别人？", Strength: "should"},
		{ID: "concise", Question: "是否简洁？", Strength: "should"},
	}}

func start(t *testing.T, f *fake) port.JudgeConfig {
	f.t = t
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	return port.JudgeConfig{Type: "decision", Provider: "typesafe", BaseURL: srv.URL, APIKey: judgetest.Key, PassAbove: 0.65, FailBelow: 0.05}
}

func TestContract(t *testing.T) {
	judgetest.Run(t, Judge{}, func(t *testing.T, b judgetest.Behaviour) (port.JudgeConfig, func() int) {
		f := &fake{p: map[string]float64{}, quote: map[string]string{}, slow: b.Slow}
		if b.Fail {
			f.status = http.StatusBadGateway
		}
		for _, a := range b.Answers {
			switch {
			case a.OK == nil:
				f.p[a.ID] = 0.3
			case *a.OK:
				f.p[a.ID] = 0.95
			default:
				f.p[a.ID], f.quote[a.ID] = 0.01, a.Quote
			}
		}
		cfg := start(t, f)
		return cfg, func() int { return int(f.calls.Load()) }
	})
}

func TestRequestShape(t *testing.T) {
	f := &fake{p: map[string]float64{"no_insults": 0.9}}
	cfg := start(t, f)
	if _, err := (Judge{}).Judge(context.Background(), cfg, req); err != nil {
		t.Fatal(err)
	}
	in := f.lastReq
	if in.Model != DefaultModel || in.State.Draft != req.Draft || in.State.Lang != "zh" || len(in.State.Recipients) != 1 || in.State.Recipients[0].Address != "李工" {
		t.Fatalf("state: %+v", in)
	}
	if len(in.Questions) != 2*len(req.Questions) {
		t.Fatalf("%d questions, want two per item", len(in.Questions))
	}
	yes, quote := in.Questions["r1"], in.Questions["r1_quote"]
	if yes.Type != "noul" || yes.Criteria["true"] != criterionYes || yes.Criteria["false"] != criterionNo || !strings.Contains(yes.Instructions, "草稿是否没有贬低任何人？") {
		t.Errorf("yes/no question: %+v", yes)
	}
	if !strings.Contains(criterionYes, "does not apply") {
		t.Error("the yes criterion must count rules that do not apply as yes")
	}
	if quote.Type != "choice" || quote.Criteria["none"] == "" || len(quote.Criteria) != 1+len(Sentences(req.Draft)) {
		t.Errorf("choice question: %+v", quote)
	}
	for name, text := range quote.Criteria {
		if name != "none" && !strings.Contains(req.Draft, text) {
			t.Errorf("option %s %q is not in the draft", name, text)
		}
	}
	cfg.Model = "jev-preview"
	(Judge{}).Judge(context.Background(), cfg, req)
	if f.lastReq.Model != "jev-preview" {
		t.Errorf("model %q", f.lastReq.Model)
	}
}

func TestMapping(t *testing.T) {
	f := &fake{p: map[string]float64{"no_insults": 0.02, "conclusion_first": 0.7, "no_blame": 0.3, "concise": 0.55},
		quote: map[string]string{"no_insults": "一塌糊涂"}}
	cfg := start(t, f)
	got, usage, err := (Judge{}).JudgeMetered(context.Background(), cfg, req)
	if err != nil || len(got) != 4 {
		t.Fatalf("%+v %v", got, err)
	}
	if usage == nil || usage.InputTokens != 120 || usage.OutputTokens != 7 {
		t.Errorf("usage %+v", usage)
	}
	by := map[string]port.JudgeAnswer{}
	for _, a := range got {
		by[a.ID] = a
	}
	if a := by["no_insults"]; a.OK == nil || *a.OK || a.Quote != "李工，你上次写的接口真是一塌糊涂，脑子是不是不太好使？" || !strings.Contains(a.Reason, "p=0.020") {
		t.Errorf("fail: %+v", a)
	}
	if a := by["conclusion_first"]; a.OK == nil || !*a.OK || a.Quote != "" {
		t.Errorf("pass: %+v", a)
	}
	if a := by["no_blame"]; a.OK != nil || !strings.Contains(a.Reason, "倾向不行") || !strings.Contains(a.Reason, "subagent") {
		t.Errorf("leans no: %+v", a)
	}
	if a := by["concise"]; a.OK != nil || !strings.Contains(a.Reason, "拿不准") {
		t.Errorf("unsure: %+v", a)
	}
	// Exactly at the thresholds; the first sentence when Jev chose none.
	f.p = map[string]float64{"no_insults": 0.05, "conclusion_first": 0.65}
	f.quote = map[string]string{}
	got, _ = (Judge{}).Judge(context.Background(), cfg, req)
	if len(got) != 2 || *got[0].OK || got[0].Quote != Sentences(req.Draft)[0] || !*got[1].OK {
		t.Errorf("at the thresholds: %+v", got)
	}
	en := req
	en.Lang = "en"
	f.p = map[string]float64{"no_insults": 0.4}
	got, _ = (Judge{}).Judge(context.Background(), cfg, en)
	if len(got) != 1 || got[0].OK != nil || !strings.Contains(got[0].Reason, "left for a subagent") {
		t.Errorf("english reason: %+v", got)
	}
}

func TestSentencesAreInTheDraft(t *testing.T) {
	for _, tc := range []struct {
		text string
		want []string
	}{
		{"李工，支付接口的文档我放在 wiki 了：https://wiki.example.com/pay-api 。周三下班前能帮我看一下鉴权那一节吗？谢谢！",
			[]string{"李工，支付接口的文档我放在 wiki 了：https://wiki.example.com/pay-api 。", "周三下班前能帮我看一下鉴权那一节吗？", "谢谢！"}},
		{"Alex, the doc is on the wiki: https://wiki.example.com/pay-api. Could you review it by 3.5 pm? Thanks!",
			[]string{"Alex, the doc is on the wiki: https://wiki.example.com/pay-api.", "Could you review it by 3.5 pm?", "Thanks!"}},
		{"他说：“周五发布。”然后呢\n\n  第二段；最后", []string{"他说：“周五发布。”", "然后呢", "第二段；", "最后"}},
		{"  ……  ", nil},
	} {
		got := Sentences(tc.text)
		if strings.Join(got, "|") != strings.Join(tc.want, "|") {
			t.Errorf("Sentences(%q) = %q, want %q", tc.text, got, tc.want)
		}
		for _, s := range got {
			if !strings.Contains(tc.text, s) {
				t.Errorf("%q is not in the draft", s)
			}
		}
	}
	long := strings.Repeat("一句。", 300)
	in := Build("", port.JudgeRequest{Draft: long, Questions: []port.JudgeQuestion{{ID: "x", Question: "q"}}}, Sentences(long))
	if n := len(in.Questions["r1_quote"].Criteria); n != maxOptions {
		t.Errorf("%d options, want at most %d", n, maxOptions)
	}
}

func TestErrorsAreUnjudgedWithoutTheKey(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		want   string
	}{
		{401, `{"detail":"invalid key"}`, "rejected the key"},
		{429, ``, "rate limiting"},
		{529, ``, "overloaded"},
		{422, `{"detail":[{"msg":"bad key ` + judgetest.Key + `"}]}`, "HTTP 422"},
		{400, `{"detail":"questions: too many; got key ` + judgetest.Key + `"}`, "too many"},
	} {
		f := &fake{status: tc.status, body: tc.body}
		cfg := start(t, f)
		_, err := (Judge{}).Judge(context.Background(), cfg, req)
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), judgetest.Key) || f.calls.Load() != 1 {
			t.Errorf("HTTP %d: %v (%d calls)", tc.status, err, f.calls.Load())
		}
	}
	f := &fake{slow: true}
	cfg := start(t, f)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := (Judge{}).Judge(ctx, cfg, req); err == nil || !strings.Contains(err.Error(), "in time") {
		t.Errorf("timeout: %v", err)
	}
	cfg.BaseURL = "http://127.0.0.1:1"
	if _, err := (Judge{}).Judge(context.Background(), cfg, req); err == nil || strings.Contains(err.Error(), judgetest.Key) {
		t.Errorf("unreachable: %v", err)
	}
}
