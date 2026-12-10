package check

import (
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/port"
)

func TestLinkDomainAllow(t *testing.T) {
	runCases(t, "link_domain_allow", map[string]any{"domains": []any{"example.com", "docs.example.org"}}, []tcase{
		{"no links", "没有链接", true, nil},
		{"allowed", "见 https://example.com/a?b=1", true, nil},
		{"subdomain", "https://wiki.example.com/x", true, nil},
		{"exact sub-listed", "https://docs.example.org/p", true, nil},
		{"parent of a listed subdomain is not allowed", "https://example.org/p", false, []string{"https://example.org/p"}},
		{"look-alike domain", "https://example.com.evil.io/", false, []string{"https://example.com.evil.io/"}},
		{"suffix trick", "https://badexample.com/", false, []string{"https://badexample.com/"}},
		{"http", "http://example.com/a", false, []string{"http://example.com/a"}},
		{"javascript", "点 javascript:alert(1)", false, []string{"javascript:alert(1)"}},
		{"file", "file:///etc/passwd", false, []string{"file:///etc/passwd"}},
		{"credentials", "https://user:pw@example.com/", false, []string{"https://user:pw@example.com/"}},
		{"stops at CJK punctuation", "见https://example.com/a，谢谢", true, nil},
	})
	r := linkDomainAllow{}.Check(port.CheckInput{Text: "http://x.io", Params: map[string]any{"domains": []any{"example.com"}}})
	if !strings.Contains(en(r.Evidence[0].Note), "the http scheme is not allowed") || !strings.Contains(en(r.Suggestion), `"example.com"`) || !strings.Contains(zh(r.Suggestion), "「example.com」") {
		t.Fatalf("%+v", r)
	}
}
