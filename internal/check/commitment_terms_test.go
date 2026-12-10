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
