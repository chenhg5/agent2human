package relationship

import (
	"encoding/json"
	"os"
	"testing"
)

func TestSyntheticCases(t *testing.T) {
	data, err := os.ReadFile("cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		ID, Group, Lang, Out, In string
		Expect                   struct {
			Memories []struct {
				Kind, Owes string
				Due        bool
			}
			ExpectsReply bool `json:"expects_reply"`
			Result       string
			Tone         string
		}
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	groups := map[string]int{}
	ids := map[string]bool{}
	validKinds := map[string]bool{"need": true, "interest": true, "promise": true, "awaiting": true, "date": true, "preference": true}
	validResults := map[string]bool{"answered": true, "agreed": true, "declined": true, "partial": true}
	validTones := map[string]bool{"warmer": true, "same": true, "colder": true}
	for _, c := range cases {
		if c.ID == "" || ids[c.ID] || c.Out == "" || c.In == "" || !validResults[c.Expect.Result] || !validTones[c.Expect.Tone] {
			t.Errorf("invalid or duplicate case %q", c.ID)
		}
		ids[c.ID] = true
		groups[c.Group]++
		if c.Lang != "en" && c.Lang != "zh" {
			t.Errorf("%s: unsupported prompt language %q", c.ID, c.Lang)
		}
		for _, m := range c.Expect.Memories {
			if !validKinds[m.Kind] || m.Owes != "" && m.Owes != "me" && m.Owes != "them" {
				t.Errorf("%s: invalid memory label %+v", c.ID, m)
			}
		}
	}
	for _, group := range []string{"zh-office", "en-customer", "ja-keigo", "family-friends"} {
		if groups[group] < 3 {
			t.Errorf("%s: want at least three cases, got %d", group, groups[group])
		}
	}
	if len(groups) != 4 {
		t.Errorf("want four groups, got %v", groups)
	}
}
