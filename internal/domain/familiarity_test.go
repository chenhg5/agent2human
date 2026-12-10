package domain

import (
	"fmt"
	"strings"
	"testing"
)

func TestSuggestFamiliarity(t *testing.T) {
	now := "2026-12-10T00:00:00Z"
	daily := func(n int, startDay int) []string {
		var out []string
		for i := 0; i < n; i++ {
			out = append(out, fmt.Sprintf("2026-%02d-%02dT09:00:00Z", 10+(startDay+i*4)/28, 1+(startDay+i*4)%28))
		}
		return out
	}
	cases := []struct {
		name, current string
		sent          []string
		want          string
		change        bool
		reason        string
	}{
		{"no history", "", nil, "", false, "ask the user"},
		{"first messages", "", []string{"2026-12-01T09:00:00Z"}, "acquaintance", true, "no longer a first contact"},
		{"stranger with history", "stranger", []string{"2026-12-01T09:00:00Z"}, "acquaintance", true, ""},
		{"regular contact", "acquaintance", daily(12, 0), "familiar", true, "12 messages sent over"},
		{"many but long ago", "acquaintance", []string{"2025-01-01T00:00:00Z", "2025-01-02T00:00:00Z", "2025-01-03T00:00:00Z", "2025-01-04T00:00:00Z", "2025-01-05T00:00:00Z",
			"2025-01-06T00:00:00Z", "2025-01-07T00:00:00Z", "2025-01-08T00:00:00Z", "2025-01-09T00:00:00Z", "2025-03-01T00:00:00Z"}, "acquaintance", false, ""},
		{"close stays close", "close", daily(12, 0), "close", false, ""},
		{"stale familiar", "familiar", []string{"2025-01-01T00:00:00Z"}, "familiar", false, "still holds"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := SuggestFamiliarity(c.current, c.sent, now)
			if s.Suggestion != c.want || s.Change != c.change || s.Sent != len(c.sent) {
				t.Fatalf("%+v", s)
			}
			if c.reason != "" && !strings.Contains(strings.Join(s.Reasons, "; "), c.reason) {
				t.Errorf("reasons %v lack %q", s.Reasons, c.reason)
			}
		})
	}
}
