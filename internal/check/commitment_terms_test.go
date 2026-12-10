package check

import (
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/port"
)

func TestCommitmentTerms(t *testing.T) {
	runCases(t, "commitment_terms", map[string]any{}, []tcase{
		{"hedged", "预计周四开始，确认后告诉你", true, nil},
		{"built-in terms", "周四一定能开始，保证没问题", false, []string{"一定", "保证", "没问题"}},
		{"english", "We GUARANTEE delivery", false, []string{"GUARANTEE"}},
		{"no negations configured: a negated term is still reported", "不能保证", false, []string{"保证"}},
	})
	runCases(t, "commitment_terms", map[string]any{"terms": []any{"肯定"}}, []tcase{
		{"rule terms replace the built-in list", "一定", true, nil},
		{"rule term", "肯定行", false, []string{"肯定"}},
	})
	r := commitmentTerms{}.Check(port.CheckInput{Text: "一定", Params: map[string]any{}})
	if !strings.Contains(zh(r.Suggestion), "预计") {
		t.Fatalf("suggestion %q", zh(r.Suggestion))
	}
}

// negationParams mirrors the default packs' no_commitment rule.
var negationParams = map[string]any{
	"terms": []any{"保证", "一定", "guarantee", "promise"},
	"negations": map[string]any{
		"zh": []any{"不能", "无法", "没法", "不敢", "不一定", "没办法", "难以"},
		"en": []any{"can't", "can’t", "cannot", "can not", "unable to", "not able to", "won't", "don't", "no way to"},
	},
}

func TestCommitmentTermsNegation(t *testing.T) {
	cases := []struct {
		name, locale, text string
		want               []string // reported terms; empty means pass
	}{
		{"negated zh", "zh-CN", "不能保证", nil},
		{"negated en", "en-US", "We can't guarantee Friday.", nil},
		{"negation after the term (zh)", "zh-CN", "保证不会延期", []string{"保证"}},
		{"negation after the term (en)", "en-US", "I guarantee we won't slip", []string{"guarantee"}},
		{"pilot zh-01, negation carries to the next term", "zh-CN",
			"李工口头判断周四“应该”能对完，但他还没有正式确认，所以目前我这边不能向您保证周五一定能演示完整流程。", nil},
		{"不一定 contains a term", "zh-CN", "周四不一定能好", nil},
		{"words in between, within 3", "en-US", "I cannot really fully guarantee it", nil},
		{"too far: 4 words in between", "en-US", "We can't say for sure that we guarantee it", []string{"guarantee"}},
		{"too far: 5 Han in between", "zh-CN", "不能向您和团队保证", []string{"保证"}},
		{"a clause break ends the negation", "zh-CN", "不能来，但保证完成", []string{"保证"}},
		{"carry-over stops at a clause break", "zh-CN", "不能保证，周五一定好", []string{"一定"}},
		{"case-insensitive negation", "en-US", "CANNOT GUARANTEE", nil},
		{"language key matches a locale tag", "en-GB", "can't promise", nil},
		{"other locale: no negations, reported", "de-DE", "can't promise", []string{"promise"}},
		{"no locale: reported", "", "不能保证", []string{"保证"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := commitmentTerms{}.Check(port.CheckInput{Text: tc.text, Params: negationParams, Locale: tc.locale})
			var got []string
			for _, e := range r.Evidence {
				got = append(got, e.Snippet)
			}
			if strings.Join(got, "|") != strings.Join(tc.want, "|") || r.Pass != (len(tc.want) == 0) {
				t.Fatalf("pass=%v reported %q, want %q", r.Pass, got, tc.want)
			}
			runes := []rune(tc.text)
			for _, e := range r.Evidence {
				if string(runes[e.Start:e.End]) != e.Snippet {
					t.Fatalf("offsets [%d,%d) do not point at %q", e.Start, e.End, e.Snippet)
				}
			}
		})
	}
}
