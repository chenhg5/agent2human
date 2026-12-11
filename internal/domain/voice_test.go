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
	if VoiceKindFor("content") != "content" || VoiceKindFor("too_formal") != "voice" || VoiceKindFor("") != "voice" {
		t.Error("kinds")
	}
}
