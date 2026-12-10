package i18n

// Acknowledgement words: a reply made only of these (plus an honorific or
// a particle) says "received" and nothing else. They are defaults by
// language; a policy's locale layer can replace the list
// (locales.<tag>.acknowledgements). Words that agree to a request (可以,
// 没问题, will do, sounds good) are deliberately missing: agreeing is not
// a bare acknowledgement.
var ackWords = map[string][]string{
	ZH: {"好的", "好嘞", "好滴", "好", "收到", "了解", "明白", "明白了", "知道了", "谢谢", "多谢", "感谢", "谢啦", "辛苦了", "辛苦", "嗯嗯", "嗯", "ok", "okay"},
	EN: {"ok", "okay", "got it", "thanks", "thank you", "thanks a lot", "many thanks", "thx", "noted", "understood", "received", "cheers", "great", "appreciated", "much appreciated"},
}

// ackParticles may surround acknowledgement words without adding content.
var ackParticles = map[string][]string{
	ZH: {"啊", "呀", "哈", "哈哈", "啦", "呢", "哦", "噢", "嘞", "了", "的", "哟", "呐"},
	EN: {"so", "much", "again", "all", "everyone", "very", "a", "lot", "you"},
}

// timeWords mark a reply that carries a date or time, so it is more than
// an acknowledgement.
var timeWords = map[string][]string{
	ZH: {"今天", "明天", "后天", "昨天", "今晚", "明早", "早上", "上午", "中午", "下午", "晚上", "周", "星期", "礼拜", "号", "点", "月", "年", "马上", "稍后", "待会", "一会"},
	EN: {"today", "tomorrow", "tonight", "yesterday", "morning", "afternoon", "evening", "noon", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday", "week", "month", "am", "pm", "eod", "asap", "later", "soon"},
}

// AckWords returns the default acknowledgement words for lang.
func AckWords(lang string) []string { return append([]string{}, ackWords[Lang(lang)]...) }

// AckParticles returns the particles allowed around acknowledgement words.
func AckParticles(lang string) []string { return append([]string{}, ackParticles[Lang(lang)]...) }

// TimeWords returns words that make a reply carry a date or time.
func TimeWords(lang string) []string { return append([]string{}, timeWords[Lang(lang)]...) }
