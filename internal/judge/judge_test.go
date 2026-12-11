package judge

import (
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/port"
)

func b(v bool) *bool { return &v }

var qs = []port.JudgeQuestion{{ID: "must1", Strength: "must"}, {ID: "should1", Strength: "should"}}

func TestVerdict(t *testing.T) {
	cases := []struct {
		hard    string
		answers []port.JudgeAnswer
		want    string
	}{
		{OK, nil, Unjudged},
		{OK, []port.JudgeAnswer{{ID: "must1", OK: b(true)}, {ID: "should1", OK: b(true)}}, OK},
		{OK, []port.JudgeAnswer{{ID: "must1", OK: b(true)}, {ID: "should1", OK: b(false)}}, Revise},
		{OK, []port.JudgeAnswer{{ID: "must1", OK: b(false)}, {ID: "should1", OK: b(true)}}, Blocked},
		{OK, []port.JudgeAnswer{{ID: "must1", OK: b(true)}}, Unjudged},
		{OK, []port.JudgeAnswer{{ID: "must1", OK: b(true)}, {ID: "should1"}}, Unjudged},
		{OK, []port.JudgeAnswer{{ID: "must1"}, {ID: "should1", OK: b(false)}}, Revise}, // a failure outranks unjudged
		{Revise, nil, Revise},
		{Revise, []port.JudgeAnswer{{ID: "must1", OK: b(false)}}, Blocked},
		{Blocked, []port.JudgeAnswer{{ID: "must1", OK: b(true)}, {ID: "should1", OK: b(true)}}, Blocked},
	}
	for i, c := range cases {
		if got := Verdict(c.hard, qs, c.answers); got != c.want {
			t.Errorf("%d: %s, want %s", i, got, c.want)
		}
	}
	if Verdict(OK, nil, nil) != OK {
		t.Error("no items and no failures is ok")
	}
}

func TestCheck(t *testing.T) {
	draft := "张总，上线时间太紧，建议推迟“两天”。"
	ok := []port.JudgeAnswer{{ID: "must1", OK: b(true), Reason: "r"}, {ID: "should1", OK: b(false), Quote: "上线时间  太紧", Reason: "r"}}
	if ps := Check(ok, qs, draft, false); len(ps) != 0 {
		t.Fatalf("valid answers: %v", ps)
	}
	if ps := Check([]port.JudgeAnswer{{ID: "must1", OK: b(true), Quote: `推迟"两天"`, Reason: "r"}, {ID: "should1", OK: b(true), Reason: "r"}}, qs, draft, false); len(ps) != 0 {
		t.Fatalf("quote marks fold: %v", ps)
	}
	bad := []struct {
		answers []port.JudgeAnswer
		want    string
	}{
		{[]port.JudgeAnswer{{ID: "must1", OK: b(true), Reason: "r"}}, "not answered"},
		{[]port.JudgeAnswer{{ID: "must1", OK: b(true), Reason: "r", Quote: "编的"}, {ID: "should1", OK: b(true), Reason: "r"}}, "not in the draft"},
		{[]port.JudgeAnswer{{ID: "must1", OK: b(false), Reason: "r"}, {ID: "should1", OK: b(true), Reason: "r"}}, "must quote"},
		{[]port.JudgeAnswer{{ID: "must1", OK: b(true)}, {ID: "should1", OK: b(true), Reason: "r"}}, "reason"},
		{[]port.JudgeAnswer{{ID: "must1", Reason: "r"}, {ID: "should1", OK: b(true), Reason: "r"}}, "true or false"},
		{[]port.JudgeAnswer{{ID: "must1", OK: b(true), Reason: "r"}, {ID: "must1", OK: b(true), Reason: "r"}, {ID: "should1", OK: b(true), Reason: "r"}}, "twice"},
		{[]port.JudgeAnswer{{ID: "x", OK: b(true), Reason: "r"}, {ID: "must1", OK: b(true), Reason: "r"}, {ID: "should1", OK: b(true), Reason: "r"}}, "no such question"},
	}
	for _, c := range bad {
		ps := Check(c.answers, qs, draft, false)
		if len(ps) == 0 || !strings.Contains(ps[0].Message, c.want) {
			t.Errorf("want %q, got %v", c.want, ps)
		}
	}
	if ps := Check([]port.JudgeAnswer{{ID: "must1", Reason: "r"}, {ID: "should1", OK: b(true), Reason: "r"}}, qs, draft, true); len(ps) != 0 {
		t.Errorf("a model may say it cannot tell: %v", ps)
	}
}

func TestParseAndPrompt(t *testing.T) {
	for _, reply := range []string{`{"answers":[{"rule_id":"a","ok":true,"quote":"","reason":"r"}]}`,
		"```json\n{\"answers\":[{\"rule_id\":\"a\",\"ok\":true,\"quote\":\"\",\"reason\":\"r\"}]}\n```", "Here: {\"answers\":[{\"rule_id\":\"a\",\"ok\":true}]}"} {
		as, err := Parse(reply)
		if err != nil || len(as) != 1 || as[0].ID != "a" || as[0].OK == nil {
			t.Errorf("%q: %+v %v", reply, as, err)
		}
	}
	if _, err := Parse("no"); err == nil {
		t.Error("garbage parsed")
	}
	req := port.JudgeRequest{Lang: "zh", Draft: "草稿", Recipients: []port.JudgeRecipient{{Address: "张总", Relation: "老板"}}, Questions: qs}
	p := Prompt(req)
	for _, want := range []string{"honestly", "Chinese", `"answers"`, "草稿", "张总", "must1"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
}
