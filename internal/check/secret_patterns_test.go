package check

import (
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/port"
)

// Synthetic credentials in the formats the checker knows. None are real.
const (
	fakeGitHub = "ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	fakeAWS    = "AKIAABCDEFGHIJKLMNOP"
	fakeSlack  = "xoxb-1234567890-abcdefghij"
	fakeSK     = "sk-abcdefghijklmnopqrstuvwx"
)

func TestSecretPatterns(t *testing.T) {
	runCases(t, "secret_patterns", map[string]any{}, []tcase{
		{"clean", "token 的问题明天说", true, nil},
		{"github", "用这个 " + fakeGitHub + " 登录", false, []string{"ghp_****"}},
		{"aws", "key " + fakeAWS, false, []string{"AKIA****"}},
		{"slack", fakeSlack, false, []string{"xoxb-****"}},
		{"sk", fakeSK, false, []string{"sk-****"}},
		{"bearer", "Authorization: Bearer abcdef1234567890xyz", false, nil},
		{"password", "密码 password=hunter2pass", false, []string{"password=****"}},
		{"chinese colon", "token：abcd1234efgh", false, []string{"token：****"}},
		{"private key header", "-----BEGIN RSA PRIVATE KEY-----\nMII", false, []string{"-----BEGIN RSA PRIVATE KEY-----"}},
	})
	runCases(t, "secret_patterns", map[string]any{"patterns": []any{`\bACME-[0-9]{6}\b`}}, []tcase{
		{"custom pattern adds to built-ins", "ACME-123456 and " + fakeAWS, false, []string{"ACME-****", "AKIA****"}},
	})
}

func TestSecretsInFactsAndNeverEchoed(t *testing.T) {
	r := secretPatterns{}.Check(port.CheckInput{Text: "正常内容", Facts: []string{"来源 " + fakeGitHub}, Params: map[string]any{}})
	if r.Pass || r.Evidence[0].In != "facts[0]" {
		t.Fatalf("facts not scanned: %+v", r)
	}
	for _, e := range r.Evidence {
		if strings.Contains(e.Snippet, fakeGitHub[4:12]) {
			t.Fatalf("evidence leaks the token: %q", e.Snippet)
		}
	}
	if strings.Contains(zh(r.Suggestion), "ghp_A") {
		t.Fatal("suggestion leaks the token")
	}
}

func TestMaskSecretsInText(t *testing.T) {
	text := "前缀 " + fakeGitHub + " 和 password=hunter2pass 结尾"
	got := MaskSecretsInText(text, nil)
	if len([]rune(got)) != len([]rune(text)) {
		t.Fatal("masking must keep the length so offsets stay valid")
	}
	for _, leak := range []string{fakeGitHub[4:], "hunter2pass"} {
		if strings.Contains(got, leak) {
			t.Fatalf("masked text still contains %q: %s", leak, got)
		}
	}
	if !strings.Contains(got, "ghp_****") || !strings.Contains(got, "password=****") || !strings.HasSuffix(got, " 结尾") {
		t.Fatalf("masked text: %s", got)
	}
}
