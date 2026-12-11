package cli

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

// The rules that used to be built in are ordinary rules in both default
// packs: listed, global, must, each with its check.
func TestDefaultRulesInBothPacks(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		home := t.TempDir()
		ok(t, home, nil, "init", "--lang", lang)
		var rules []struct {
			ID, Scope, Strength string
			Check               map[string]any
		}
		ok(t, home, &rules, "rule", "list", "--scope", "global")
		got := map[string]string{}
		for _, r := range rules {
			if r.Check != nil {
				got[r.ID], _ = r.Check["type"].(string)
			}
		}
		want := map[string]string{"no_insults": "no_insults", "no_denying_agent": "no_agent_denial", "no_disclosure_above_clearance": "disclosure"}
		for id, typ := range want {
			if got[id] != typ {
				t.Errorf("%s pack: rule %s check %q, want %q", lang, id, got[id], typ)
			}
		}
	}
}

// Removing no_insults stops insults being checked; adding it back (here
// from a pack) checks them again.
func TestRemovingInsultsRule(t *testing.T) {
	home := judgeHome(t)
	ok(t, home, nil, "rule", "remove", "--id", "no_insults")
	o, r := checkJSON(t, home, insultBoss)
	if r.code == ExitBlocked || o.Verdict == "blocked" {
		t.Fatalf("still blocked without the rule: %d %s", r.code, r.stdout)
	}
	for _, c := range o.Checks {
		if c.RuleID == "no_insults" {
			t.Fatalf("no_insults still checked: %s", r.stdout)
		}
	}
	if strings.Contains(r.stdout, "no_insults") {
		t.Fatalf("no_insults still asked about: %s", r.stdout)
	}

	pack := "rules:\n  - id: no_insults\n    scope: global\n    category: tone\n    statement: 不骂人、不贬低人，对事不对人\n    strength: must\n" +
		"    enforcement: [check, judge]\n    check: {type: no_insults}\n"
	ok(t, home, nil, "policy", "apply", "--file", writeFile(t, "p.yaml", pack))
	o, r = checkJSON(t, home, insultBoss)
	if r.code != ExitBlocked || o.Verdict != "blocked" {
		t.Fatalf("not blocked after adding the rule back: %d %s", r.code, r.stdout)
	}
}

// Opening a database from before these rules were in the packs adds them
// once, as a policy version with source "migration"; ids already taken
// are kept as they are.
func TestOldDatabaseGetsDefaultRulesOnce(t *testing.T) {
	home := upgradedHome(t, "v0.3.0")
	var rules []struct{ ID, Statement string }
	ok(t, home, &rules, "rule", "list", "--scope", "global")
	n := 0
	for _, r := range rules {
		if r.ID == "no_insults" || r.ID == "no_denying_agent" || r.ID == "no_disclosure_above_clearance" {
			n++
		}
	}
	if n != 3 {
		t.Fatalf("%d of the three default rules after upgrade: %+v", n, rules)
	}
	db := filepath.Join(home, "a2h.db")
	src := sqlValue(t, db, "SELECT source FROM policy_versions ORDER BY id DESC LIMIT 1")
	if src != "migration" {
		t.Fatalf("latest policy version source %q, want migration", src)
	}
	versions := sqlValue(t, db, "SELECT count(*) FROM policy_versions")

	// Removing one and opening again does not bring it back.
	ok(t, home, nil, "rule", "remove", "--id", "no_insults")
	ok(t, home, &rules, "rule", "list", "--scope", "global")
	for _, r := range rules {
		if r.ID == "no_insults" {
			t.Fatal("no_insults came back after removal")
		}
	}
	if got := sqlValue(t, db, "SELECT count(*) FROM policy_versions"); got == versions {
		t.Fatalf("removal should be one more version: %s", got)
	}
	before := sqlValue(t, db, "SELECT count(*) FROM policy_versions")
	ok(t, home, nil, "rule", "list")
	if got := sqlValue(t, db, "SELECT count(*) FROM policy_versions"); got != before {
		t.Fatalf("reopening wrote a policy version: %s -> %s", before, got)
	}
}

// sqlValue reads one value from the database as text.
func sqlValue(t *testing.T, path, query string) string {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var v string
	if err := db.QueryRow(query).Scan(&v); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return v
}

// The upgrade skips ids the policy already has.
func TestDefaultRulesUpgradeKeepsExistingIDs(t *testing.T) {
	home := upgradedHome(t, "v0.3.0")
	ok(t, home, nil, "rule", "update", "--id", "no_insults", "--why", "我自己写的理由")
	ok(t, home, nil, "rule", "remove", "--id", "no_denying_agent")
	// As if this database had never been upgraded.
	db, err := sql.Open("sqlite", filepath.Join(home, "a2h.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DELETE FROM meta WHERE key = 'default_rules_added'"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	var rules []struct{ ID, Why string }
	ok(t, home, &rules, "rule", "list", "--scope", "global")
	got := map[string]string{}
	for _, r := range rules {
		got[r.ID] = r.Why
	}
	if _, back := got["no_denying_agent"]; !back || got["no_insults"] != "我自己写的理由" {
		t.Fatalf("after the upgrade ran again: %+v", got)
	}
}

// A removed default rule shows in restore --list and comes back exactly as
// the default pack has it, check and why included.
func TestRestoreDefaultRule(t *testing.T) {
	home := judgeHome(t)
	var missing []struct{ ID string }
	ok(t, home, &missing, "rule", "restore", "--list")
	if len(missing) != 0 {
		t.Fatalf("nothing removed yet: %+v", missing)
	}
	ok(t, home, nil, "rule", "remove", "--id", "no_insults")
	ok(t, home, &missing, "rule", "restore", "--list")
	if len(missing) != 1 || missing[0].ID != "no_insults" {
		t.Fatalf("restore --list: %+v", missing)
	}
	if r := run(t, home, "rule", "restore", "--id", "no_insults", "--dry-run"); r.code != ExitDryRun {
		t.Fatalf("dry run: %d %s", r.code, r.stderr)
	}
	ok(t, home, nil, "rule", "restore", "--id", "no_insults")
	var rules []struct {
		ID, Why string
		Check   map[string]any
	}
	ok(t, home, &rules, "rule", "list", "--scope", "global")
	found := false
	for _, r := range rules {
		found = found || (r.ID == "no_insults" && r.Check["type"] == "no_insults" && r.Why != "")
	}
	if !found {
		t.Fatalf("no_insults not restored with its check and why: %+v", rules)
	}
	if o, r := checkJSON(t, home, insultBoss); r.code != ExitBlocked || o.Verdict != "blocked" {
		t.Fatalf("insult not blocked after restore: %d %s", r.code, r.stdout)
	}
	assertError(t, run(t, home, "rule", "restore", "--id", "no_insults"), ExitConflict, "rule_exists")
	assertError(t, run(t, home, "rule", "restore", "--id", "nope"), ExitNotFound, "default_rule_not_found")
	assertError(t, run(t, home, "rule", "restore"), ExitUsage, "missing_flag")
}
