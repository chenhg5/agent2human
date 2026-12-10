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

func TestBriefIfChangedSince(t *testing.T) {
	home := initHome(t) // pv_0001
	var full struct {
		PolicyVersion string `json:"policy_version"`
		Unchanged     bool
		To            []any
	}
	ok(t, home, &full, "brief", "get", "--to", "c_x", "--scenario", "bad_news", "--if-changed-since", "pv_0001")
	// c_x does not exist, but nothing changed, so the cached brief is still valid.
	ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工", "--role", "peer") // pv_0002
	ok(t, home, &full, "brief", "get", "--to", "c_li", "--scenario", "ask_info")
	if full.PolicyVersion != "pv_0002" || len(full.To) != 1 {
		t.Fatalf("full brief: %+v", full)
	}
	r := run(t, home, "brief", "get", "--to", "c_li", "--scenario", "ask_info", "--if-changed-since", "pv_0002")
	if r.code != ExitOK || strings.TrimSpace(r.stdout) != "{\n  \"unchanged\": true,\n  \"policy_version\": \"pv_0002\"\n}" {
		t.Fatalf("unchanged: %d %s", r.code, r.stdout)
	}
	full = struct {
		PolicyVersion string `json:"policy_version"`
		Unchanged     bool
		To            []any
	}{}
	ok(t, home, &full, "brief", "get", "--to", "c_li", "--scenario", "ask_info", "--if-changed-since", "pv_0001")
	if full.Unchanged || full.PolicyVersion != "pv_0002" || len(full.To) != 1 {
		t.Fatalf("changed since pv_0001 should return the full brief: %+v", full)
	}
	assertError(t, run(t, home, "brief", "get", "--to", "c_li", "--scenario", "ask_info", "--if-changed-since", "pv_0099"), ExitNotFound, "policy_version_not_found")
	assertError(t, run(t, home, "brief", "get", "--to", "c_li", "--scenario", "ask_info", "--if-changed-since", "latest"), ExitNotFound, "policy_version_not_found")
}
