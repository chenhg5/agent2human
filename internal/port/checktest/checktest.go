// Package checktest is the contract test for port.Checker. Each checker's
// test calls checktest.Run with params that make it valid.
package checktest

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/chenhg5/agent2human/internal/port"
)

// Lookup finds a checker by name (normally check.Lookup).
type Lookup func(name string) (port.Checker, error)

// inputs exercise edge cases every checker must survive.
var inputs = []string{
	"",
	" ",
	"\n\n\n",
	"一句中文。",
	"Mixed 中英 text with emoji 😀 and @someone?？",
	strings.Repeat("长", 5000),
	"https://example.com/a?b=c\njavascript:alert(1)",
	"bad utf8: \xff\xfe",
}

// Run checks that c is registered under its name and that, on edge-case
// inputs, it does not panic, reports evidence inside the text, and gives a
// suggestion whenever it fails. It is deterministic: two runs agree.
func Run(t *testing.T, c port.Checker, lookup Lookup, params map[string]any) {
	t.Helper()
	if c.Name() == "" {
		t.Fatal("checker has an empty name")
	}
	got, err := lookup(c.Name())
	if err != nil {
		t.Fatalf("checker %q is not registered: %v", c.Name(), err)
	}
	if got.Name() != c.Name() {
		t.Fatalf("registered under %q but reports name %q", c.Name(), got.Name())
	}
	for _, text := range inputs {
		in := port.CheckInput{Text: text, Facts: []string{text}, Params: params}
		r := c.Check(in)
		n := utf8.RuneCountInString(text)
		for _, e := range r.Evidence {
			if e.Start < 0 || e.End < e.Start || (e.In == "" && e.End > n) {
				t.Errorf("%s on %.20q: evidence %+v outside the text (%d runes)", c.Name(), text, e, n)
			}
		}
		if !r.Pass && r.Suggestion.IsZero() {
			t.Errorf("%s on %.20q: failed without a suggestion", c.Name(), text)
		}
		if again := c.Check(in); again.Pass != r.Pass || len(again.Evidence) != len(r.Evidence) {
			t.Errorf("%s on %.20q: not deterministic", c.Name(), text)
		}
	}
}
