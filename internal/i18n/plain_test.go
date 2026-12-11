package i18n

import (
	"regexp"
	"strings"
	"testing"
)

// The texts a2h shows people (built-in rules and their questions, check
// suggestions and notes, guide lines, ghostwriting reasons, source names)
// carry no internal words or field paths. Agent-facing next steps and CLI
// hints may name commands and fields.
func TestShownTextsSpeakPlainly(t *testing.T) {
	internal := regexp.MustCompile(`(?i)\b(brief|briefs|disclosure|clearance|knobs?|gate|judge|judged|scenarios?|enforcement|rubric)\b`)
	path := regexp.MustCompile(`\b[a-z_]+\.[a-z_]+\b`)
	shown := func(k string) bool {
		for _, suffix := range []string{".rule", ".judge", ".suggest", ".note", ".note_via"} {
			if strings.HasSuffix(k, suffix) {
				return true
			}
		}
		for _, prefix := range []string{"judge.q.", "guide.", "ghostwrite.", "scope.", "familiarity.", "insults.", "agent_denial."} {
			if strings.HasPrefix(k, prefix) {
				return true
			}
		}
		return false
	}
	n := 0
	for _, lang := range []string{"zh", "en"} {
		for _, k := range Keys(lang) {
			if !shown(k) {
				continue
			}
			n++
			v := T(lang, k)
			if m := internal.FindString(v); m != "" {
				t.Errorf("%s %s says %q: %s", lang, k, m, v)
			}
			if m := path.FindString(v); m != "" {
				t.Errorf("%s %s has the field path %q: %s", lang, k, m, v)
			}
		}
	}
	if n < 40 {
		t.Fatalf("only %d texts checked; did the key names change?", n)
	}
}
