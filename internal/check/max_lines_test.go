package check

import (
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/port"
)

func inputOf(text string, value int) port.CheckInput {
	return port.CheckInput{Text: text, Params: map[string]any{"value": value}}
}

func TestMaxLines(t *testing.T) {
	runCases(t, "max_lines", map[string]any{"value": 3}, []tcase{
		{"empty", "", true, nil},
		{"three lines", "a\nb\nc", true, nil},
		{"blank lines do not count", "a\n\n  \nb\n\nc\n", true, nil},
		{"four lines", "a\nb\nc\nd", false, []string{"d"}},
		{"crlf", "a\r\nb\r\nc\r\nd\r\n", false, []string{"d"}},
	})
	r := maxLines{}.Check(inputOf("1\n2\n3\n4\n5\n6", 3))
	if r.Suggestion != "压缩到 3 行：结论 + 影响 + 请求，现在 6 行" {
		t.Fatalf("suggestion %q", r.Suggestion)
	}
	if !strings.Contains(r.Evidence[0].Note, "6 lines") {
		t.Fatalf("note %q", r.Evidence[0].Note)
	}
}
