package resolve

import (
	"reflect"
	"strings"
	"testing"
)

func TestCombineQuietHours(t *testing.T) {
	cases := []struct {
		name, a, b, want string
		merged           bool
	}{
		{"same interval", "22:00-08:00", "22:00-08:00", "22:00-08:00", false},
		{"containment", "13:00-14:00", "12:00-15:00", "12:00-15:00", true},
		{"contained across midnight", "22:00-08:00", "21:00-09:30", "21:00-09:30", true},
		{"overlap across midnight", "23:30-05:00", "04:00-08:15", "23:30-08:15", true},
		{"disjoint windows", "22:00-08:00", "12:00-13:30", "12:00-13:30, 22:00-08:00", true},
		{"adjacent windows", "22:00-00:00", "00:00-08:00", "22:00-08:00", true},
		{"all day", "22:00-10:00", "10:00-22:00", "00:00-24:00", true},
		{"one setting", "", "22:00-08:00", "22:00-08:00", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			to := []Recipient{{ID: "a"}, {ID: "b"}}
			per := []map[string]Knob{
				{"formality": {Value: 5, From: "role:boss"}},
				{"formality": {Value: 2, From: "role:peer"}},
			}
			if tc.a != "" {
				per[0][quietHoursPath] = Knob{Value: tc.a, From: "global"}
			}
			per[1][quietHoursPath] = Knob{Value: tc.b, From: "contact:b"}

			knobs, warnings := combineKnobs(to, per)
			got := knobs[quietHoursPath]
			if got.Value != tc.want {
				t.Fatalf("got %v, want %s", got.Value, tc.want)
			}
			if !tc.merged {
				want := Knob{Value: tc.want, From: "global", Recipient: "a"}
				if tc.a == "" {
					want.From, want.Recipient = "contact:b", "b"
				}
				if !reflect.DeepEqual(got, want) || len(warnings) != 0 {
					t.Fatalf("got %+v and %v, want %+v without a merge warning", got, warnings, want)
				}
				return
			}
			wantSources := []KnobSource{{From: "global", Recipient: "a"}, {From: "contact:b", Recipient: "b"}}
			if got.From != "merged" || got.Recipient != "" || !reflect.DeepEqual(got.Sources, wantSources) {
				t.Fatalf("unexpected provenance: %+v", got)
			}
			if len(warnings) != 1 || !strings.Contains(warnings[0], "union of clock times: "+tc.want) {
				t.Fatalf("unexpected warnings: %v", warnings)
			}
		})
	}
}
