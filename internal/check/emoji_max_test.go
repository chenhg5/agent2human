package check

import "testing"

func TestEmojiMax(t *testing.T) {
	runCases(t, "emoji_max", map[string]any{"value": 0}, []tcase{
		{"none", "进展顺利！", true, nil},
		{"one", "进展顺利😀", false, []string{"😀"}},
		{"symbols", "好的👍✅", false, []string{"👍", "✅"}},
		{"skin tone and variation selector are one", "👍🏽❤️", false, []string{"👍🏽", "❤️"}},
		{"zwj family is one", "👨‍👩‍👧", false, []string{"👨‍👩‍👧"}},
		{"flag is one", "🇨🇳", false, []string{"🇨🇳"}},
		{"CJK punctuation is not emoji", "【通知】「好」，。", true, nil},
	})
	runCases(t, "emoji_max", map[string]any{"value": 2}, []tcase{
		{"at limit", "😀😀", true, nil},
		{"over", "😀😀😀", false, nil},
	})
}
