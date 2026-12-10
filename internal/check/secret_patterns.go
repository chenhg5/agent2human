package check

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("secret_patterns", secretPatterns{}) }

// secretPatterns finds credentials in the text and in the facts. Matches
// are masked in the evidence: only a short prefix stays visible.
type secretPatterns struct{}

func (secretPatterns) Name() string { return "secret_patterns" }

// secretPattern is a credential format; name is the message key of its kind.
type secretPattern struct {
	name string
	re   *regexp.Regexp
}

// DefaultSecretPatterns are always checked; a rule's patterns add to them.
var DefaultSecretPatterns = []secretPattern{
	{"secret.private_key", regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----`)},
	{"secret.aws_key", regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{"secret.github_token", regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{22,})`)},
	{"secret.slack_token", regexp.MustCompile(`\bxox[abposr]-[A-Za-z0-9-]{10,}`)},
	{"secret.api_key", regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{20,}`)},
	{"secret.bearer", regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]{12,}`)},
	{"secret.assignment", regexp.MustCompile(`(?i)\b(?:password|passwd|pwd|secret|token|api[_-]?key)\s*[=:：]\s*[^\s,，;；]{4,}`)},
}

func (secretPatterns) Check(in port.CheckInput) port.CheckResult {
	patterns := append([]secretPattern{}, DefaultSecretPatterns...)
	for _, p := range stringsParam(in.Params, "patterns") {
		if re, err := regexp.Compile(p); err == nil {
			patterns = append(patterns, secretPattern{"secret.custom", re})
		}
	}
	var ev []port.Evidence
	var kinds []string
	scan := func(text, where string) {
		for _, p := range patterns {
			for _, m := range p.re.FindAllStringIndex(text, -1) {
				if m[0] == m[1] {
					continue
				}
				e := evidenceAt(text, m[0], m[1])
				e.Snippet = MaskSecret(e.Snippet)
				e.In = where
				e.Note = domain.Msg(p.name)
				ev = append(ev, e)
				kinds = append(kinds, p.name)
			}
		}
	}
	scan(in.Text, "")
	for i, f := range in.Facts {
		scan(f, fmt.Sprintf("facts[%d]", i))
	}
	if len(ev) == 0 {
		return port.CheckResult{Pass: true}
	}
	sortEvidence(ev)
	return port.CheckResult{Evidence: ev,
		Suggestion: domain.Msg("secret.suggest", kindMessages(uniq(kinds)))}
}

// MaskSecret keeps a short recognizable prefix and replaces the rest:
// ghp_abc… → ghp_****, "password=hunter2" → password=****,
// "token：abc" → token：****, "Bearer abc…" → Bearer ****.
func MaskSecret(s string) string {
	if strings.HasPrefix(s, "-----BEGIN") {
		return s // a header names the key type; it is not the secret
	}
	if i := strings.IndexAny(s, "=:："); i > 0 {
		_, size := utf8.DecodeRuneInString(s[i:])
		return s[:i+size] + "****"
	}
	if i := strings.IndexAny(s, "\t "); i > 0 {
		return s[:i] + " ****"
	}
	if i := strings.IndexAny(s, "_-"); i > 0 && i <= 10 {
		return s[:i+1] + "****"
	}
	keep := utf8.RuneCountInString(s) / 5
	if keep > 4 {
		keep = 4
	}
	return string([]rune(s)[:keep]) + "****"
}

// MaskSecretsInText replaces every secret in text with stars of the same
// length after a short prefix, so rune offsets stay valid.
func MaskSecretsInText(text string, extra []string) string {
	patterns := append([]secretPattern{}, DefaultSecretPatterns...)
	for _, p := range extra {
		if re, err := regexp.Compile(p); err == nil {
			patterns = append(patterns, secretPattern{"custom", re})
		}
	}
	runes := []rune(text)
	for _, p := range patterns {
		for _, m := range p.re.FindAllStringIndex(text, -1) {
			start, end := runeOffset(text, m[0]), runeOffset(text, m[1])
			visible := utf8.RuneCountInString(MaskSecret(text[m[0]:m[1]])) - 4
			if visible < 0 {
				visible = 0
			}
			if strings.HasPrefix(text[m[0]:m[1]], "-----BEGIN") {
				continue
			}
			for i := start + visible; i < end; i++ {
				runes[i] = '*'
			}
		}
	}
	return string(runes)
}

func uniq(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// kindMessages turns kind keys into a message list for the suggestion.
func kindMessages(keys []string) domain.MessageList {
	out := make(domain.MessageList, len(keys))
	for i, k := range keys {
		out[i] = domain.Msg(k)
	}
	return out
}
