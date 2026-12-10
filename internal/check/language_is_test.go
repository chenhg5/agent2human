package check

import "testing"

func TestLanguageIs(t *testing.T) {
	runCases(t, "language_is", map[string]any{"value": "zh"}, []tcase{
		{"chinese", "SDK 联调要延期两天，周四开始", true, nil},
		{"english", "The SDK integration slips by two days", false, nil},
		{"mixed", "请 review 一下 the new API design doc", false, nil},
		{"no letters", "123 ！", true, nil},
	})
	runCases(t, "language_is", map[string]any{"value": "en"}, []tcase{
		{"english", "The SDK integration slips by two days", true, nil},
		{"chinese", "联调延期", false, nil},
	})
	cases := map[string]string{"全部中文内容": "zh", "all english words here": "en", "一半 half 一半 half": "mixed", "": ""}
	for text, want := range cases {
		if got, _ := DetectLanguage(text); got != want {
			t.Errorf("DetectLanguage(%q) = %q, want %q", text, got, want)
		}
	}
}
