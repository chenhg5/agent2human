package check

import (
	"strings"
	"testing"
)

func TestMaxChars(t *testing.T) {
	runCases(t, "max_chars", map[string]any{"value": 5}, []tcase{
		{"empty", "", true, nil},
		{"at limit", "一二三四五", true, nil},
		{"line breaks do not count", "一二\n三四\r\n五", true, nil},
		{"one over", "一二三四五六", false, []string{"六"}},
		{"long overflow is truncated", "12345" + strings.Repeat("x", 30), false, []string{strings.Repeat("x", 20) + "…"}},
	})
	r := maxChars{}.Check(inputOf("一二三四五六七", 5))
	if !strings.Contains(zh(r.Suggestion), "5 字以内（现在 7 字）") || r.Evidence[0].Start != 5 {
		t.Fatalf("%+v", r)
	}
}
