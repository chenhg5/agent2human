package check

import (
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/domain"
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
