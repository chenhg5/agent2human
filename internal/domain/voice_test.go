package domain

import "testing"

func vc(id, o, t string) VoiceCorrection {
	return VoiceCorrection{ID: id, Original: o, Text: t, Kind: "voice"}
}

func TestVoicePatterns(t *testing.T) {
	cs := []VoiceCorrection{
		vc("vc_1", "您好，李工，接口文档今天下午发您，辛苦了。", "接口文档下午发你。"),
		vc("vc_2", "您好，李工，测试环境明天可以用了，辛苦了！", "测试环境明天能用。"),
		vc("vc_3", "李工，评审改到周四下午三点。", "老李，评审改到周四下午三点。"),
		vc("vc_4", "李工，麻烦帮忙看一下这个报错。", "老李，帮忙看下这个报错。"),
		{ID: "vc_5", Original: "价格是 100 元。", Text: "价格是 120 元。", Kind: "content"},
	}
	got := map[string]VoicePattern{}
	for _, p := range VoicePatterns(cs) {
		got[p.Kind+":"+p.From+">"+p.To] = p
	}
	if p := got["drop_opening:您好>"]; p.Count != 2 {
		t.Errorf("dropped opening: %+v", got)
	}
	if p := got["drop_closing:辛苦了>"]; p.Count != 2 {
		t.Errorf("dropped closing: %+v", got)
	}
	if p := got["address:李工>老李"]; p.Count != 2 || p.Evidence[0] != "vc_3" {
		t.Errorf("address: %+v", got)
	}
	if p := got["address:您>你"]; p.Count != 1 {
		t.Errorf("pronoun: %+v", got)
	}
	if p, ok := got["shorter:>"]; !ok || p.UserAvg >= p.AgentAvg {
		t.Errorf("shorter: %+v", got)
	}
	// Content corrections and same-length versions show nothing.
	if ps := VoicePatterns([]VoiceCorrection{cs[4], vc("vc_6", "好的，明天见", "好的，明天见")}); len(ps) != 0 {
		t.Errorf("no habit: %+v", ps)
	}
	// A form of address the user kept comes first: what they removed after
	// it is the opening (and before a kept sign-off, the closing).
	kept := []VoiceCorrection{
		vc("vc_a", "张总，您好，方案已经发到您邮箱。", "张总，方案发您邮箱了。"),
		vc("vc_b", "张总，您好，下午三点的会改到四点。", "张总，会改到四点。"),
		vc("vc_c", "张总，您好，合同签好了，辛苦了，小王", "张总，合同签好了，小王"),
	}
	got = map[string]VoicePattern{}
	for _, p := range VoicePatterns(kept) {
		got[p.Kind+":"+p.From+">"+p.To] = p
	}
	if got["drop_opening:您好>"].Count != 3 || got["drop_closing:辛苦了>"].Count != 1 {
		t.Errorf("kept address: %+v", got)
	}
	if _, ok := got["drop_opening:张总>"]; ok {
		t.Errorf("the kept address counted as a dropped opening: %+v", got)
	}
	// The same opening removed while the rest is reworded, the closing
	// changed, or only one clause left: all three count.
	reworded := []VoiceCorrection{
		vc("vc_g", "张总，您好，下周的评审改到周三了。", "张总，评审改周三了。"),
		vc("vc_h", "张总，您好，预算表已经更新，请查收。", "张总，预算表更新了，你看下。"),
		vc("vc_i", "张总，您好，客户那边确认了上线时间。", "张总，客户确认上线时间了。"),
	}
	got = map[string]VoicePattern{}
	for _, p := range VoicePatterns(reworded) {
		got[p.Kind+":"+p.From+">"+p.To] = p
	}
	if p := got["drop_opening:您好>"]; p.Count != 3 {
		t.Errorf("reworded: %+v", got)
	}
	if _, ok := got["address:您好>预算表更新了"]; ok {
		t.Errorf("a reworded sentence taken for an address: %+v", got)
	}
	en := []VoiceCorrection{
		vc("vc_d", "Hi Dana, hope you're well. The deck is in your inbox.", "Hi Dana, the deck is in your inbox."),
		vc("vc_e", "Hi Dana, hope you're well. Can we move the call to 4pm?", "Hi Dana, can we move the call to 4pm?"),
		vc("vc_f", "Hi Dana, hope you're well. Contract signed.", "Hi Dana, contract signed."),
	}
	got = map[string]VoicePattern{}
	for _, p := range VoicePatterns(en) {
		got[p.Kind+":"+p.From+">"+p.To] = p
	}
	if got["drop_opening:hope you're well>"].Count != 3 {
		t.Errorf("English opening: %+v", got)
	}
	if VoiceKindFor("content") != "content" || VoiceKindFor("too_formal") != "voice" || VoiceKindFor("") != "voice" {
		t.Error("kinds")
	}
}
