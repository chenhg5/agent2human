package check

import "testing"

func TestAckOnly(t *testing.T) {
	cases := []struct {
		text    string
		want    bool
		promise bool
	}{
		// Chinese: bare acknowledgements.
		{"好的", true, false},
		{"好的张总", true, false},
		{"收到～", true, false},
		{"收到，谢谢！", true, false},
		{"好嘞👌", true, false},
		{"明白了哈", true, false},
		{"辛苦了张总", true, false},
		{"嗯嗯，了解", true, false},
		{"谢谢张总！", true, false},
		{"OK", true, false},
		// Chinese: more than an acknowledgement.
		{"好的，周五给你", false, false},
		{"好的，我来处理", false, false},
		{"收到，明天上午回复", false, false},
		{"好的，3 点开会", false, false},
		{"没问题", false, false},
		{"可以", false, false},
		{"好的，保证完成", false, true},
		{"收到收到收到收到收到收到收到", false, false},
		{"谢谢张总，方案我看过了没问题", false, false},
		{"", false, false},
		// English.
		{"Thanks!", true, false},
		{"Got it", true, false},
		{"Got it, thanks Dana", true, false},
		{"Thank you so much!", true, false},
		{"Noted 👍", true, false},
		{"OK, cheers", true, false},
		{"Got it, will send it Friday", false, false},
		{"Thanks, see you tomorrow", false, false},
		{"Sure, I'll do it", false, false},
		{"Sounds good", false, false},
		{"Will do", false, false},
		{"Thanks thanks thanks thanks thanks thanks thanks", false, false},
		{"Ok, call at 3pm", false, false},
	}
	for _, c := range cases {
		if got := AckOnly(AckInput{Text: c.text, Honorifics: []string{"张总", "Dana"}, Promise: c.promise}); got != c.want {
			t.Errorf("AckOnly(%q) = %v, want %v", c.text, got, c.want)
		}
	}
	// A policy list replaces the defaults.
	if AckOnly(AckInput{Text: "好的", Words: []string{"收到"}}) || !AckOnly(AckInput{Text: "收到", Words: []string{"收到"}}) {
		t.Error("custom words")
	}
}
