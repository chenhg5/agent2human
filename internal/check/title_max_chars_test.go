package check

import (
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/port"
	"github.com/chenhg5/agent2human/internal/port/checktest"
)

func TestTitleMaxChars(t *testing.T) {
	c := titleMaxChars{}
	params := map[string]any{"value": 20}
	checktest.Run(t, c, Lookup, params)
	for _, tc := range []struct {
		title string
		pass  bool
	}{
		{"", true},
		{"接口上线了", true},
		{strings.Repeat("长", 20), true},
		{"  " + strings.Repeat("长", 20) + "  ", true},
		{strings.Repeat("长", 21), false},
		{"A title that is a bit too long", false},
	} {
		r := c.Check(port.CheckInput{Text: "正文很长很长很长很长很长很长很长很长很长很长很长很长", Title: tc.title, Params: params})
		if r.Pass != tc.pass {
			t.Errorf("%q: pass=%v", tc.title, r.Pass)
		}
		if !r.Pass && (len(r.Evidence) != 1 || r.Evidence[0].In != "title" || zh(r.Suggestion) == "" || en(r.Suggestion) == "") {
			t.Errorf("%q: evidence %+v", tc.title, r.Evidence)
		}
	}
}
