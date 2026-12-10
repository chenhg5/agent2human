package check

import (
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/port"
)

func TestRequireAny(t *testing.T) {
	runCases(t, "require_any", map[string]any{"terms": []any{"截止", "deadline"}}, []tcase{
		{"has one", "周三截止", true, nil},
		{"case-insensitive", "Deadline: Fri", true, nil},
		{"missing", "请尽快", false, nil},
		{"empty", "", false, nil},
	})
	r := requireAny{}.Check(port.CheckInput{Text: "x", Params: map[string]any{"terms": []any{"截止"}}})
	if !strings.Contains(zh(r.Suggestion), "「截止」") {
		t.Fatalf("suggestion %q", zh(r.Suggestion))
	}
}
