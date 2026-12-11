package cli

import (
	"os"
	"strings"
	"testing"
)

func TestBriefGetEndToEnd(t *testing.T) {
	home := initHome(t)
	people, err := os.ReadFile("../resolve/testdata/people.yaml")
	if err != nil {
		t.Fatal(err)
	}
	apply(t, home, "--file", writeFile(t, "people.yaml", string(people)))

	var b struct {
		To            []struct{ ID string }
		PolicyVersion string `json:"policy_version"`
		Knobs         map[string]struct {
			Value any
			From  string
		}
		Gate struct{ Approval string }
		Must []struct {
			RuleID string `json:"rule_id"`
		}
		Warnings []string
	}
	ok(t, home, &b, "brief", "get", "--to", "c_zhang", "--scenario", "bad_news")
	if b.PolicyVersion != "pv_0002" || b.Gate.Approval != "required" || b.Knobs["emoji"].From != "role:boss" || len(b.Must) == 0 {
		t.Fatalf("brief: %+v", b)
	}
	ok(t, home, &b, "brief", "get", "--to", " c_zhang , c_li ", "--scenario", "status_update")
	if len(b.To) != 2 || !strings.Contains(strings.Join(b.Warnings, ""), "several recipients") {
		t.Fatalf("multi brief: %+v", b)
	}

	e := assertError(t, run(t, home, "brief", "get", "--to", "c_nobody", "--scenario", "bad_news"), ExitNotFound, "contact_not_found")
	if !strings.Contains(e["suggestion"].(string), "a2h contact find") {
		t.Fatalf("suggestion %v", e["suggestion"])
	}
	e = assertError(t, run(t, home, "brief", "get", "--to", "c_zhang", "--scenario", "nope"), ExitNotFound, "scenario_not_found")
	if !strings.Contains(e["suggestion"].(string), "a2h scenario list") || !strings.Contains(e["suggestion"].(string), "bad_news") {
		t.Fatalf("suggestion %v", e["suggestion"])
	}
	assertError(t, run(t, home, "brief", "get", "--to", "c_zhang", "--scenario", "bad_news", "--channel", "fax"), ExitNotFound, "channel_not_found")
	assertError(t, run(t, home, "brief", "get", "--to", ",", "--scenario", "bad_news"), ExitUsage, "missing_flag_value")
	assertError(t, run(t, home, "brief", "get", "--scenario", "bad_news"), ExitUsage, "missing_flag")
}

func TestDisablingMustRuleIsRejectedAtApply(t *testing.T) {
	home := initHome(t)
	pack := "contacts:\n  - id: c_x\n    name: x\n    disable_rules: [no_commitment]\n"
	e := assertError(t, run(t, home, "policy", "apply", "--file", writeFile(t, "p.yaml", pack)), ExitUsage, "invalid_policy")
	if !strings.Contains(e["message"].(string), "not overridable") {
		t.Fatalf("message %v", e["message"])
	}
}

// --if-changed-since was removed in v0.5: it is an unknown flag now.
func TestBriefIfChangedSinceRemoved(t *testing.T) {
	home := initHome(t)
	assertError(t, run(t, home, "brief", "get", "--to", "c_x", "--scenario", "bad_news", "--if-changed-since", "pv_0001"), ExitUsage, "unknown_flag")
}
