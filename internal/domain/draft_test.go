package domain

import (
	"strings"
	"testing"
)

func TestParseDraft(t *testing.T) {
	cases := []struct {
		name, json, want string // want: substring of a problem, "" = valid
	}{
		{"text", `{"text": "hi"}`, ""},
		{"structured", `{"summary": "s", "points": ["a"], "ask": {"question": "q?", "options": ["x"]}, "links": [{"url": "https://e.com"}], "facts": [{"text": "f"}]}`, ""},
		{"both", `{"text": "t", "summary": "s"}`, "not both"},
		{"empty", `{}`, "summary: is required"},
		{"unknown field", `{"summary": "s", "body": "x"}`, "unknown field"},
		{"not json", `summary: s`, "not a valid draft"},
		{"two values", `{"text":"a"} {"text":"b"}`, "more than one"},
		{"blank point", `{"summary": "s", "points": [" "]}`, "points[0]"},
		{"ask without question", `{"summary": "s", "ask": {"options": ["a"]}}`, "ask.question"},
		{"link without url", `{"summary": "s", "links": [{"title": "t"}]}`, "links[0].url"},
		{"fact without text", `{"summary": "s", "facts": [{"source": "x"}]}`, "facts[0].text"},
	}
	for _, tc := range cases {
		_, ps := ParseDraft([]byte(tc.json))
		got := ""
		for _, p := range ps {
			got += p.Error() + "\n"
		}
		if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestRender(t *testing.T) {
	d := Draft{Summary: " 结论：上线推迟到周二 ", Points: []string{"原因：回调有问题", "影响：demo 改期"},
		Ask:   &Ask{Question: "可以吗？", Options: []string{"可以", "保留周五"}, Deadline: "周三 18:00"},
		Links: []Link{{Title: "记录", URL: "https://example.com/a"}, {URL: "https://example.com/b"}},
		Facts: []Fact{{Text: "回调字段变更", Source: "task-42"}}}
	want := "结论：上线推迟到周二\n\n- 原因：回调有问题\n- 影响：demo 改期\n\n可以吗？（截止：周三 18:00）\n1. 可以\n2. 保留周五\n\n记录: https://example.com/a\nhttps://example.com/b"
	if got := d.Render("zh"); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	if en := d.Render("en"); !strings.Contains(en, "可以吗？ (due: 周三 18:00)") {
		t.Fatalf("en deadline: %s", en)
	}
	if strings.Contains(d.Render("zh"), "task-42") {
		t.Fatal("facts must not be rendered")
	}
	if got := (&Draft{Summary: "只有结论"}).Render("zh"); got != "只有结论" {
		t.Fatalf("summary only: %q", got)
	}
	if got := (&Draft{Text: " 原样\n保留 "}).Render("en"); got != " 原样\n保留 " {
		t.Fatalf("text: %q", got)
	}
	if got := d.FactTexts(); len(got) != 1 || got[0] != "回调字段变更 (task-42)" {
		t.Fatalf("facts %v", got)
	}
}

func TestCanonicalDraft(t *testing.T) {
	cases := []struct {
		template []string
		lines    int
	}{
		{[]string{"summary", "impact", "plan", "ask"}, 6},                 // 1 + 2 points + question + 2 options
		{[]string{"summary", "options", "recommendation", "deadline"}, 5}, // deadline joins the ask
		{[]string{"summary", "progress", "risks", "next_steps"}, 4},       // no ask
		{[]string{"context", "question", "deadline"}, 4},
		{[]string{"reference", "ask", "deadline"}, 4},
		{nil, 1},
	}
	for _, tc := range cases {
		d := CanonicalDraft(tc.template, "zh")
		if ps := d.Validate(); len(ps) > 0 {
			t.Fatalf("%v: canonical draft invalid: %v", tc.template, ps)
		}
		if got := TemplateMinLines(tc.template); got != tc.lines {
			t.Errorf("%v: %d lines, want %d\n%s", tc.template, got, tc.lines, d.Render("zh"))
		}
	}
}
