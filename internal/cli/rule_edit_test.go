package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRuleTagKnobCommands(t *testing.T) {
	home := initHome(t)
	ok(t, home, nil, "review", "set", "--scope", "global", "--level", "after")
	ok(t, home, nil, "contact", "add", "--id", "c_zhang", "--name", "张总", "--role", "boss", "--tag", "大客户")
	ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工", "--role", "peer")

	var rule struct {
		Rule struct{ ID, Kind, Scope string }
	}
	ok(t, home, &rule, "rule", "add", "--scope", "tag:大客户", "--kind", "should", "--text", "一个工作日内回复", "--why", "升级很快")
	if rule.Rule.ID != "r_0029" && !strings.HasPrefix(rule.Rule.ID, "r_") {
		t.Fatalf("rule add: %+v", rule)
	}
	id := rule.Rule.ID
	if r := run(t, home, "rule", "add", "--scope", "tag:大客户", "--kind", "should", "--text", "一个工作日内回复。"); r.code != ExitConflict || !strings.Contains(r.stderr, "duplicate_rule") {
		t.Fatalf("duplicate: %d %s", r.code, r.stderr)
	}
	if r := run(t, home, "rule", "add", "--scope", "tag:nope", "--kind", "should", "--text", "x"); r.code != ExitNotFound {
		t.Fatalf("unknown tag: %d %s", r.code, r.stderr)
	}
	if r := run(t, home, "rule", "add", "--scope", "global", "--kind", "often", "--text", "x"); r.code != ExitUsage {
		t.Fatalf("bad kind: %d %s", r.code, r.stderr)
	}
	if r := run(t, home, "rule", "update", "--id", id, "--kind", "must", "--dry-run"); r.code != ExitDryRun || !strings.Contains(r.stdout, `"kind": "must"`) {
		t.Fatalf("update dry run: %d %s", r.code, r.stdout)
	}
	ok(t, home, nil, "rule", "off", "--id", id, "--for", "c_zhang")
	var pr struct {
		Rules []struct {
			Rule   struct{ ID string }
			Status string
		}
	}
	ok(t, home, &pr, "contact", "rules", "--id", "c_zhang")
	off := false
	for _, r := range pr.Rules {
		off = off || (r.Rule.ID == id && r.Status == "off")
	}
	if !off {
		t.Fatalf("rule off: %+v", pr)
	}
	// A must (here approve) rule can be turned off too, once confirmed.
	if r := run(t, home, "rule", "off", "--id", "boss_approval", "--for", "c_zhang"); r.code != ExitUsage || !strings.Contains(r.stderr, "confirmation_required") {
		t.Fatalf("must rule off without --yes: %d %s", r.code, r.stderr)
	}
	if r := run(t, home, "rule", "off", "--id", "boss_approval", "--for", "c_zhang", "--dry-run"); r.code != ExitDryRun || !strings.Contains(r.stdout, "关掉后 agent 给 TA 写的东西不会再检查这一点") {
		t.Fatalf("must rule off dry run: %d %s", r.code, r.stdout)
	}
	ok(t, home, nil, "rule", "off", "--id", "boss_approval", "--for", "c_zhang", "--yes")
	var b struct{ Gate struct{ Approval string } }
	ok(t, home, &b, "brief", "get", "--to", "c_zhang")
	if b.Gate.Approval == "required" {
		t.Fatalf("boss_approval still gates c_zhang after rule off --yes: %+v", b)
	}
	ok(t, home, nil, "rule", "on", "--id", "boss_approval", "--for", "c_zhang")
	ok(t, home, nil, "rule", "on", "--id", id, "--for", "c_zhang")

	var k struct {
		Knobs map[string]any
	}
	ok(t, home, &k, "knob", "set", "--scope", "tag:大客户", "--set", "formality=5", "--set", "length.max_lines=3", "--set", "emoji=none")
	if k.Knobs["formality"] != float64(5) || k.Knobs["emoji"] != "none" {
		t.Fatalf("knob set: %+v", k)
	}
	k.Knobs = nil
	ok(t, home, &k, "knob", "set", "--scope", "tag:大客户", "--unset", "length.max_lines")
	if _, has := k.Knobs["length"]; has {
		t.Fatalf("unset: %+v", k)
	}
	if r := run(t, home, "knob", "set", "--scope", "tag:大客户", "--set", "formality=loud"); r.code != ExitUsage {
		t.Fatalf("bad knob: %d %s", r.code, r.stderr)
	}
	if r := run(t, home, "knob", "set", "--scope", "role:boss"); r.code != ExitUsage {
		t.Fatalf("no change: %d %s", r.code, r.stderr)
	}

	// Tags survive export → apply --prune unchanged.
	exp := run(t, home, "policy", "export")
	if !strings.Contains(exp.stdout, "tags:\n  - name: 大客户") || !strings.Contains(exp.stdout, "why: 升级很快") || !strings.Contains(exp.stdout, "scope: tag:大客户") {
		t.Fatalf("export lacks tags:\n%s", exp.stdout)
	}
	if a := apply(t, home, "--file", writeFile(t, "exp.yaml", exp.stdout), "--prune"); a.Changed {
		t.Fatalf("round trip changed: %+v", a.Changes)
	}

	var tag struct{ Tag struct{ Name string } }
	ok(t, home, &tag, "tag", "update", "--name", "大客户", "--to", "重点客户")
	var members struct{ Count int }
	ok(t, home, &members, "rule", "scope", "--scope", "tag:重点客户")
	if members.Count != 1 {
		t.Fatalf("members after rename: %+v", members)
	}
	r := run(t, home, "tag", "remove", "--name", "重点客户", "--dry-run")
	if r.code != ExitDryRun || !strings.Contains(r.stdout, id) {
		t.Fatalf("tag remove dry run: %d %s", r.code, r.stdout)
	}
	ok(t, home, nil, "tag", "remove", "--name", "重点客户")
	var tags []json.RawMessage
	ok(t, home, &tags, "tag", "list")
	if len(tags) != 0 {
		t.Fatalf("tags left: %s", tags)
	}
	if r := run(t, home, "rule", "remove", "--id", id); r.code != ExitNotFound {
		t.Fatalf("rule went with its tag: %d %s", r.code, r.stderr)
	}
}

// A tag that only lived on a contact keeps its record (and its rules) when
// the last member loses it or is deleted; only tag remove deletes it.
func TestImplicitTagOutlivesLastMember(t *testing.T) {
	home := initHome(t)
	ok(t, home, nil, "contact", "add", "--id", "c_zhang", "--name", "张总", "--tag", "大客户")
	ok(t, home, nil, "rule", "add", "--scope", "tag:大客户", "--text", "尽量别说「绝对没问题」", "--kind", "avoid")
	if r := run(t, home, "contact", "update", "--id", "c_zhang", "--remove-tag", "大客户", "--dry-run"); r.code != ExitDryRun {
		t.Fatalf("remove tag dry run: %d %s", r.code, r.stderr)
	}
	if r := run(t, home, "contact", "delete", "--id", "c_zhang", "--dry-run"); r.code != ExitDryRun {
		t.Fatalf("delete dry run: %d %s", r.code, r.stderr)
	}
	ok(t, home, nil, "contact", "update", "--id", "c_zhang", "--remove-tag", "大客户")
	var tags []struct {
		Name           string
		Members, Rules int
	}
	ok(t, home, &tags, "tag", "list")
	if len(tags) != 1 || tags[0].Members != 0 || tags[0].Rules != 1 {
		t.Fatalf("tag after its last member left: %+v", tags)
	}
	// Renamed tags behave the same.
	ok(t, home, nil, "contact", "update", "--id", "c_zhang", "--add-tag", "大客户")
	ok(t, home, nil, "tag", "update", "--name", "大客户", "--to", "重点客户")
	if r := run(t, home, "contact", "delete", "--id", "c_zhang", "--yes"); r.code != ExitOK {
		t.Fatalf("delete after rename: %d %s", r.code, r.stderr)
	}
	ok(t, home, &tags, "tag", "list")
	if len(tags) != 1 || tags[0].Name != "重点客户" || tags[0].Rules != 1 {
		t.Fatalf("tag after its last member was deleted: %+v", tags)
	}
}
