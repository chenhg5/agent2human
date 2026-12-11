package check

import "testing"

func TestVoiceMatch(t *testing.T) {
	params := map[string]any{"avg_chars": 10, "emoji": "never", "address": "王总"}
	runCases(t, "voice_match", params, []tcase{
		{"like the user", "王总，好的，今天给您", true, nil},
		{"exactly twice as long passes", "王总好的我今天下班前给您发", true, nil},
		{"too long", "王总，好的，我今天下班之前一定会把完整的方案整理好发给您过目", false, []string{"王总，好的，我今天下班之前一定会把完整的…"}},
		{"emoji from someone who never uses them", "王总好的👍", false, []string{"👍"}},
		{"another address", "张哥，好的", false, []string{"张哥，好的"}},
	})
	runCases(t, "voice_match", map[string]any{"address": "Dana"}, []tcase{
		{"address, any case", "dana, sure", true, nil},
	})
	// Habits from the user's corrections.
	habits := map[string]any{"replaced": []any{"李工=>老李", "您=>你"}, "dropped": []any{"您好", "辛苦了"}, "user_avg_chars": 10}
	runCases(t, "voice_match", habits, []tcase{
		{"the user's way", "老李，文档下午发你", true, nil},
		{"an address they changed", "李工，文档下午发你", false, []string{"李工"}},
		{"an opening they removed", "您好老李文档下午发", false, []string{"您", "您好"}},
		{"a closing they removed", "老李，文档发你了，辛苦了！", false, []string{"辛苦了"}},
		{"a word they removed, mid-sentence, is fine", "老李，辛苦了这周的事我来", true, nil},
		{"an opening after the address", "老李，您好，文档下午发", false, []string{"您", "您好"}},
		{"longer than their own versions", "老李，文档我今天下午整理好以后再发你", false, []string{"老李，文档我今天下午整理好以后再发你"}},
	})
}
