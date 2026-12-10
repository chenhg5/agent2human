package check

import "testing"

func TestMentionMax(t *testing.T) {
	runCases(t, "mention_max", map[string]any{"value": 1}, []tcase{
		{"none", "大家好", true, nil},
		{"one", "@张总 请看", true, nil},
		{"two", "@张总 @李工 请看", false, []string{"@张总", "@李工"}},
		{"emails are not mentions", "发给 zhang@example.com 和 li@example.com", true, nil},
		{"mention after punctuation", "请(@王经理)和@李工确认", false, []string{"@王经理", "@李工确认"}},
	})
}
