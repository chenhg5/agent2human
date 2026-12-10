package check

import "testing"

func TestRegexForbid(t *testing.T) {
	runCases(t, "regex_forbid", map[string]any{"patterns": []any{`\d{2}:\d{2}`, `(?i)internal-\w+`}}, []tcase{
		{"clean", "明天下午", true, nil},
		{"time", "明天 14:30 开会", false, []string{"14:30"}},
		{"two patterns, text order", "see Internal-wiki at 09:00", false, []string{"Internal-wiki", "09:00"}},
		{"empty matches ignored", "", true, nil},
	})
	runCases(t, "regex_forbid", map[string]any{"patterns": []any{`x*`}}, []tcase{
		{"pattern matching empty strings only reports real matches", "abc", true, nil},
	})
}
