package cli

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"
)

// migrationVersions counts the policy versions written by upgrades.
func migrationVersions(t *testing.T, home string) int {
	t.Helper()
	var hist []struct {
		Source string `json:"source"`
	}
	if err := json.Unmarshal([]byte(run(t, home, "policy", "history").stdout), &hist); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, h := range hist {
		if h.Source == "migration" {
			n++
		}
	}
	return n
}

// Several processes opening an old database at once (the workbench and
// agents right after an update) take turns upgrading it: none fails, the
// schema is current, and each one-time upgrade is recorded once.
func TestConcurrentFirstOpenUpgradesOnce(t *testing.T) {
	alone := upgradedHome(t, "v0.10.1")
	run(t, alone, "rule", "list")
	want := migrationVersions(t, alone)
	var wantVersion struct {
		SchemaVersion int `json:"schema_version"`
	}
	ok(t, alone, &wantVersion, "version")

	const rounds, procs = 10, 8
	for round := 0; round < rounds; round++ {
		home := upgradedHome(t, "v0.10.1")
		var wg sync.WaitGroup
		results := make([]result, procs)
		for i := 0; i < procs; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				results[i] = run(t, home, "rule", "list")
			}(i)
		}
		wg.Wait()
		for i, r := range results {
			if r.code != 0 {
				t.Fatalf("round %d, opener %d: exit %d\n%s", round, i, r.code, r.stderr)
			}
			if r.stdout != results[0].stdout {
				t.Fatalf("round %d: openers saw different rules:\n%s\n---\n%s", round, results[0].stdout, r.stdout)
			}
		}
		var v struct {
			SchemaVersion int `json:"schema_version"`
		}
		ok(t, home, &v, "version")
		if v.SchemaVersion != wantVersion.SchemaVersion {
			t.Fatalf("round %d: schema %d, want %d", round, v.SchemaVersion, wantVersion.SchemaVersion)
		}
		if got := migrationVersions(t, home); got != want {
			t.Fatalf("round %d: %d migration policy versions, want %d", round, got, want)
		}
	}
	if want == 0 {
		t.Fatal(fmt.Sprint("the fixture needed no one-time upgrade; the test proves nothing"))
	}
}
