package cli

import (
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/domain"
)

func TestRuleUpdateCheckCLI(t *testing.T) {
	home := initHome(t)
	ok(t, home, nil, "rule", "add", "--id", "custom_limit", "--scope", "global", "--kind", "must", "--text", "Keep this concise")
	var out app.RuleResult
	ok(t, home, &out, "rule", "update", "--id", "custom_limit", "--check", "max_chars:280", "--via", "chat", "--said", "Use 280 characters")
	if !out.Rule.AutoCheck || out.Rule.ID != "custom_limit" || out.PolicyVersion.Via != "chat" || out.PolicyVersion.Said != "Use 280 characters" {
		t.Fatalf("set check: %+v", out)
	}
	var rule struct {
		Check map[string]any
	}
	ok(t, home, &rule, "rule", "get", "--id", "custom_limit")
	if rule.Check["type"] != "max_chars" || rule.Check["value"] != float64(280) {
		t.Fatalf("stored check: %+v", rule.Check)
	}
	r := run(t, home, "rule", "update", "--id", "custom_limit", "--check", "question_max:2", "--dry-run")
	if r.code != ExitDryRun || !strings.Contains(r.stdout, `"check"`) {
		t.Fatalf("dry run: %+v", r)
	}
	ok(t, home, &rule, "rule", "get", "--id", "custom_limit")
	if rule.Check["type"] != "max_chars" {
		t.Fatalf("dry run wrote check: %+v", rule.Check)
	}
	ok(t, home, &out, "rule", "update", "--id", "custom_limit", "--check", "question_max:2")
	ok(t, home, &rule, "rule", "get", "--id", "custom_limit")
	if rule.Check["type"] != "question_max" {
		t.Fatalf("replace check: %+v", rule.Check)
	}
	ok(t, home, &out, "rule", "update", "--id", "custom_limit", "--text", "At most 3 lines", "--check", "max_chars:280")
	ok(t, home, &rule, "rule", "get", "--id", "custom_limit")
	if rule.Check["type"] != "max_chars" {
		t.Fatalf("explicit check should win: %+v", rule.Check)
	}
	ok(t, home, &out, "rule", "update", "--id", "custom_limit", "--text", "Keep it concise")
	ok(t, home, &rule, "rule", "get", "--id", "custom_limit")
	if rule.Check["type"] != "max_chars" {
		t.Fatalf("manual check should survive text edit: %+v", rule.Check)
	}
	ok(t, home, &out, "rule", "update", "--id", "custom_limit", "--check", "none")
	if out.Rule.AutoCheck || out.Rule.ID != "custom_limit" {
		t.Fatalf("remove check without --yes: %+v", out)
	}
	var stored domain.Rule
	ok(t, home, &stored, "rule", "get", "--id", "custom_limit")
	if stored.Check != nil || stored.Has("check") || !stored.Has("judge") || !stored.IsEnabled() {
		t.Fatalf("must rule after check removal: %+v", stored)
	}
	var history []struct {
		versionOut
		Changes []app.Change
	}
	ok(t, home, &history, "policy", "history", "--limit", "1")
	if len(history) != 1 || history[0].Action != "rule_update" || history[0].RuleID != "custom_limit" || len(history[0].Changes) != 1 || !domain.Contains(history[0].Changes[0].Fields, "check") {
		t.Fatalf("history: %+v", history)
	}
	assertError(t, run(t, home, "rule", "update", "--id", "custom_limit", "--check", "unknown:1"), ExitUsage, "invalid_check")
	assertError(t, run(t, home, "rule", "update", "--id", "custom_limit", "--check", "max_chars:bad"), ExitUsage, "invalid_check")
	assertError(t, run(t, home, "rule", "update", "--id", "custom_limit", "--check", ""), ExitUsage, "invalid_check")

	ok(t, home, nil, "rule", "add", "--id", "strict_limit", "--scope", "global", "--kind", "must", "--text", "At most 100 characters", "--check", "max_chars:100")
	ok(t, home, nil, "rule", "add", "--id", "platform_limit", "--scope", "platform:example", "--kind", "must", "--text", "At most 90 characters", "--check", "max_chars:90")
	ok(t, home, &out, "rule", "update", "--id", "platform_limit", "--check", "max_chars:280")
	found := false
	for _, c := range out.MaybeConflicts {
		found = found || c.RuleID == "strict_limit" && c.Reason == "looser_limit:max_chars"
	}
	if !found {
		t.Fatalf("missing looser_limit hint: %+v", out.MaybeConflicts)
	}
}

func TestRuleCheckExportFormat(t *testing.T) {
	home := initHome(t)
	export := func(format string) string {
		t.Helper()
		args := []string{"policy", "export"}
		if format != "" {
			args = append(args, "--format", format)
		}
		r := run(t, home, args...)
		if r.code != ExitOK {
			t.Fatalf("export: %d %s", r.code, r.stderr)
		}
		return r.stdout
	}
	if got := export(""); !strings.HasPrefix(got, "version: 8\n") {
		t.Fatalf("compatible export: %.80s", got)
	}
	ok(t, home, nil, "rule", "add", "--id", "demo_limit", "--scope", "global", "--kind", "must", "--text", "At most 280 characters", "--check", "max_chars:280")
	yaml := export("")
	if !strings.HasPrefix(yaml, "version: 9\n") || !strings.Contains(yaml, "check_explicit: true") {
		t.Fatalf("explicit check export: %.160s", yaml)
	}
	json := decode(t, export("json"))
	if json["version"] != float64(9) {
		t.Fatalf("JSON export version: %+v", json["version"])
	}
	r := run(t, home, "policy", "apply", "--file", writeFile(t, "format9.yaml", yaml), "--prune", "--dry-run")
	if r.code != ExitDryRun || len(decode(t, r.stdout)["changes"].([]any)) != 0 {
		t.Fatalf("export/apply should be empty: %d %s %s", r.code, r.stdout, r.stderr)
	}
	ok(t, home, nil, "rule", "update", "--id", "demo_limit", "--check", "none")
	if got := export(""); !strings.HasPrefix(got, "version: 8\n") || strings.Contains(got, "check_explicit:") {
		t.Fatalf("export after check removal: %.160s", got)
	}
}
