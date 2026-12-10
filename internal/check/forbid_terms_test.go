package check

import "testing"

func TestForbidTerms(t *testing.T) {
	runCases(t, "forbid_terms", map[string]any{"terms": []any{"内部", "TODO"}}, []tcase{
		{"clean", "进展顺利", true, nil},
		{"one", "这是内部计划", false, []string{"内部"}},
		{"case-insensitive, in text order", "todo: 内部 and TODO", false, []string{"todo", "内部", "TODO"}},
		{"substring of a longer word counts", "内部人员", false, []string{"内部"}},
	})
}
