package domain

import "testing"

func TestSplitConsent(t *testing.T) {
	text, codes := SplitConsent("identity_as_user: 以后发给「张总」的消息会用你的口吻\nstill_approve: 仍需过目：boss_approval\n一行没有代码")
	if text != "以后发给「张总」的消息会用你的口吻\n仍需过目：boss_approval\n一行没有代码" || codes != "identity_as_user,still_approve" {
		t.Fatalf("%q %q", text, codes)
	}
	if v := (PolicyVersion{Consent: "Turning off: keep it"}).Readable(); v.Consent != "Turning off: keep it" || v.ConsentCode != "" {
		t.Fatalf("plain text kept: %+v", v)
	}
}
