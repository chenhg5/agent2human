package check

import (
	"testing"
)

func TestRunAndVerdict(t *testing.T) {
	specs := []Spec{
		{RuleID: "len", Type: "max_lines", Params: map[string]any{"value": 1}, Strength: "should", From: "global"},
		{RuleID: "promise", Type: "commitment_terms", Params: map[string]any{}, Strength: "must", From: "global"},
		{RuleID: "q", Type: "question_max", Params: map[string]any{"value": 1}, Strength: "avoid", From: "global"},
	}
	cases := []struct {
		text, verdict string
	}{
		{"一行", Pass},
		{"两行\n两行", Revise},
		{"一定", Blocked},
		{"一定\n两行", Blocked},
		{"a？b？", Revise}, // avoid failures revise
	}
	for _, tc := range cases {
		res, err := Run(specs, tc.text, nil, "zh", "zh-CN")
		if err != nil {
			t.Fatal(err)
		}
		if got := Verdict(res); got != tc.verdict {
			t.Errorf("%q: verdict %s, want %s", tc.text, got, tc.verdict)
		}
		for _, r := range res {
			if r.Pass && r.Suggestion != "" {
				t.Errorf("passing check has a suggestion: %+v", r)
			}
			if r.Evidence == nil {
				t.Errorf("evidence must be [] not null: %+v", r)
			}
		}
	}
	if _, err := Run([]Spec{{Type: "nope"}}, "x", nil, "en", "en-US"); err == nil {
		t.Fatal("unknown type must fail")
	}
}
