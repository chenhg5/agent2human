package app

import (
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/domain"
)

// A signature the user picked on the web page has no words: the digest
// says where it was chosen instead of quoting them.
func TestDigestOverrideChosenOnTheWeb(t *testing.T) {
	p := &domain.Policy{Contacts: []domain.Contact{{ID: "c_li", Name: "李工"}}}
	m := domain.MessageRecord{CreatedAt: "2026-12-11T10:00:00Z", To: []string{"c_li"},
		IdentityOverride: &domain.IdentityOverride{Mode: "as_user", Configured: "agent", Via: domain.ViaWeb}}
	o := digestOverride(p, m, "zh")
	if !strings.Contains(o.Summary, "你在网页上选的") || strings.Contains(o.Summary, "你说") {
		t.Fatalf("zh: %s", o.Summary)
	}
	if o := digestOverride(p, m, "en"); !strings.Contains(o.Summary, "chosen by you on the web") {
		t.Fatalf("en: %s", o.Summary)
	}
	m.IdentityOverride.Via, m.IdentityOverride.Said = domain.ViaChat, "这条用我的口吻发"
	if o := digestOverride(p, m, "zh"); !strings.Contains(o.Summary, "你说：「这条用我的口吻发」") {
		t.Fatalf("said: %s", o.Summary)
	}
}
