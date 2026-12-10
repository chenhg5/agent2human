package check

import "testing"

func TestQuestionMax(t *testing.T) {
	runCases(t, "question_max", map[string]any{"value": 1}, []tcase{
		{"none", "进展顺利。", true, nil},
		{"one", "可以吗？", true, nil},
		{"repeated marks are one", "真的吗？？?", true, nil},
		{"spaced marks are one", "what ? ?", true, nil},
		{"two", "可以吗？周五行吗?", false, []string{"可以吗？", "周五行吗?"}},
		{"sentences split by newline", "第一？\n第二？", false, []string{"第一？", "第二？"}},
		{"full-width and ascii", "A? B？", false, []string{"A?", "B？"}},
	})
}
