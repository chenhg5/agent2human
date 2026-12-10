package cli

import (
	"slices"
	"strings"
	"testing"
)

func TestScenarioListQuery(t *testing.T) {
	home := t.TempDir()
	ok(t, home, nil, "init", "--lang", "en")
	var all []struct{ ID string }
	ok(t, home, &all, "scenario", "list")
	if len(all) != 8 {
		t.Fatalf("expected all eight default scenarios, got %v", all)
	}
	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"PUSH_BACK", []string{"push_back"}},
		{"  PUSH\tDECLINE ReQueST ", []string{"push_back"}},
		{"outage DELIVER", []string{"bad_news"}},
		{"apologize MISTAKE", []string{"apologize"}},
		{"decline outage", []string{}},
		{" \t ", nil}, // same as an omitted query
	} {
		t.Run(tc.query, func(t *testing.T) {
			var scenarios []struct{ ID string }
			ok(t, home, &scenarios, "scenario", "list", "--query", tc.query)
			ids := make([]string, 0, len(scenarios))
			for _, sc := range scenarios {
				ids = append(ids, sc.ID)
			}
			want := tc.want
			if want == nil {
				for _, sc := range all {
					want = append(want, sc.ID)
				}
			}
			if scenarios == nil || !slices.Equal(ids, want) {
				t.Fatalf("query %q returned %v, want %v", tc.query, ids, want)
			}
		})
	}
	zhHome := initHome(t)
	var scenarios []struct{ ID string }
	ok(t, zhHome, &scenarios, "scenario", "list", "--query", "推回 婉拒")
	if len(scenarios) != 1 || scenarios[0].ID != "push_back" {
		t.Fatalf("Chinese query returned %v", scenarios)
	}
	for _, args := range [][]string{{"scenario", "list", "--help"}, {"schema", "scenario", "list"}} {
		r := run(t, home, args...)
		if r.code != ExitOK || !strings.Contains(r.stdout, "query") {
			t.Fatalf("%v did not expose --query: %+v", args, r)
		}
	}
}
