package check

import (
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
	"github.com/chenhg5/agent2human/internal/port"
	"github.com/chenhg5/agent2human/internal/port/checktest"
)

// tcase is one table row: text in, pass/fail out, evidence snippets expected.
type tcase struct {
	name     string
	text     string
	pass     bool
	snippets []string // expected evidence snippets, in order (nil: not checked)
}

func runCases(t *testing.T, typ string, params map[string]any, cases []tcase) {
	t.Helper()
	c, err := Lookup(typ)
	if err != nil {
		t.Fatal(err)
	}
	checktest.Run(t, c, Lookup, params)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := c.Check(port.CheckInput{Text: tc.text, Params: params})
			if r.Pass != tc.pass {
				t.Fatalf("pass=%v, want %v (evidence %+v)", r.Pass, tc.pass, r.Evidence)
			}
			if tc.snippets != nil {
				var got []string
				for _, e := range r.Evidence {
					got = append(got, e.Snippet)
				}
				if strings.Join(got, "|") != strings.Join(tc.snippets, "|") {
					t.Fatalf("snippets %q, want %q", got, tc.snippets)
				}
			}
			// Evidence offsets point at the snippet in the text.
			runes := []rune(tc.text)
			for _, e := range r.Evidence {
				if e.Snippet != "" && e.End > e.Start && !strings.HasSuffix(e.Snippet, "…") && !strings.Contains(e.Snippet, "****") {
					if got := string(runes[e.Start:e.End]); got != e.Snippet {
						t.Fatalf("offsets [%d,%d) give %q, snippet is %q", e.Start, e.End, got, e.Snippet)
					}
				}
			}
		})
	}
}

// Every check type the policy format accepts has a registered checker, and
// nothing else is registered.
func TestRegistryMatchesPolicyFormat(t *testing.T) {
	if got, want := strings.Join(Checkers.Names(), ","), strings.Join(domain.CheckTypeNames(), ","); got != want {
		t.Fatalf("registered %s, policy format allows %s", got, want)
	}
	if _, err := Lookup("nope"); err == nil || !strings.Contains(err.Error(), "max_chars") {
		t.Fatalf("unknown checker error should list the available ones: %v", err)
	}
}

func zh(m domain.Message) string { return i18n.Render("zh", m) }
func en(m domain.Message) string { return i18n.Render("en", m) }

// Every message a checker can produce exists in both languages, and the
// English rendering has no CJK text of its own (snippets aside).
func TestCheckerMessagesRenderInBothLanguages(t *testing.T) {
	titles := map[string]string{"title_max_chars": "ab"}
	inputs := map[string]struct {
		params map[string]any
		text   string
	}{
		"title_max_chars":   {map[string]any{"value": 1}, ""},
		"max_chars":         {map[string]any{"value": 1}, "abc"},
		"max_lines":         {map[string]any{"value": 1}, "a\nb"},
		"forbid_terms":      {map[string]any{"terms": []any{"x"}}, "x"},
		"require_any":       {map[string]any{"terms": []any{"x"}}, "y"},
		"regex_forbid":      {map[string]any{"patterns": []any{"x"}}, "x"},
		"emoji_max":         {map[string]any{"value": 0}, "😀"},
		"question_max":      {map[string]any{"value": 0}, "a?"},
		"mention_max":       {map[string]any{"value": 0}, "@a"},
		"link_domain_allow": {map[string]any{"domains": []any{"example.com"}}, "http://x.io https://u:p@example.com https://evil.io"},
		"commitment_terms":  {map[string]any{}, "guarantee"},
		"secret_patterns":   {map[string]any{}, "ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789 password=hunter2pass"},
		"language_is":       {map[string]any{"value": "zh"}, "all english"},
		"no_agent_denial":   {map[string]any{}, "I am not a bot"},
		"no_insults":        {map[string]any{}, "you idiot"},
		"agent_style":       {map[string]any{}, "- I hope this helps"},
		"contact_names":     {map[string]any{"names": []any{"Dana"}}, "thanks Dana"},
		"internal_links":    {map[string]any{}, "see http://10.0.0.1/x"},
		"ghostwrite_risk":   {map[string]any{}, "I guarantee it"},
		"voice_match":       {map[string]any{"avg_chars": 1, "emoji": "never", "address": "Dana"}, "hello there 😀"},
		"format_slots":      {map[string]any{"format": map[string]any{"id": "f", "name": "F", "slots": []any{map[string]any{"id": "a", "label": "A", "kind": "line", "required": true, "max_chars": 1}, map[string]any{"id": "b", "label": "B", "kind": "list", "max_items": 1}, map[string]any{"id": "c", "label": "C", "kind": "line"}}}, "mode": "slots", "slots": map[string]any{"b": []any{"x", "y"}, "c": []any{"x"}, "d": "x"}}, ""},
		"card_valid":        {map[string]any{"card": map[string]any{"platform": "slack", "payload": map[string]any{"blocks": []any{map[string]any{"type": "nope"}}}}}, ""},
		"disclosure":        {map[string]any{"clearance": "public", "recipient": "Sam", "categories": []any{map[string]any{"id": "pay", "name": "Pay", "level": "confidential", "terms": []any{"salary"}}}}, "salary"},
	}
	for _, name := range Checkers.Names() {
		in, ok := inputs[name]
		if !ok {
			t.Errorf("%s: add a failing input to this test", name)
			continue
		}
		c, _ := Lookup(name)
		r := c.Check(port.CheckInput{Text: in.text, Title: titles[name], Params: in.params})
		if r.Pass {
			t.Errorf("%s: input should fail", name)
			continue
		}
		msgs := []domain.Message{r.Suggestion}
		for _, e := range r.Evidence {
			msgs = append(msgs, e.Note)
		}
		for _, m := range msgs {
			for _, lang := range []string{"zh", "en"} {
				if s := i18n.Render(lang, m); strings.Contains(s, "[missing:") {
					t.Errorf("%s %s: %s", name, lang, s)
				}
			}
			for _, r := range en(m) {
				if r >= 0x4E00 && r <= 0x9FFF || r == 0x300C {
					t.Errorf("%s: English text contains CJK: %s", name, en(m))
					break
				}
			}
		}
	}
}
