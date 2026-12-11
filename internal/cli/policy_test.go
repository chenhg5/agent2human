package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func initHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	if r := run(t, home, "init"); r.code != ExitOK {
		t.Fatalf("init: %d %s", r.code, r.stderr)
	}
	return home
}

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

type applyOut struct {
	Changed       bool
	Changes       []Change
	Summary       map[string]int
	PolicyVersion *struct{ ID string } `json:"policy_version"`
}

func apply(t *testing.T, home string, args ...string) applyOut {
	t.Helper()
	r := run(t, home, append([]string{"policy", "apply"}, args...)...)
	if r.code != ExitOK {
		t.Fatalf("apply %v: exit %d\n%s", args, r.code, r.stderr)
	}
	var out applyOut
	if err := json.Unmarshal([]byte(r.stdout), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

const teamPack = `
roles:
  - id: vip
    name: 大客户
    extends: customer
    knobs: {length: {max_lines: 5}}
contacts:
  - id: c_zhang
    name: 张总
    roles: [{role: boss, primary: true}]
    identities: ["phone:138 0000 0000", "email:Zhang@Example.com", "lark_union_id:on_zhang"]
    knobs: {length: {max_lines: 3}}
    tags: [只看结论]
  - id: c_li
    name: 李工
    roles: [{role: peer, primary: true}]
    identities: ["slack_user_id:u0000li"]
rules:
  - id: zhang_no_weekend
    scope: contact:c_zhang
    category: timing
    statement: 周末不发非紧急消息
    strength: should
    enforcement: [guide]
`

func TestInitLoadsDefaultPack(t *testing.T) {
	home := t.TempDir()
	r := run(t, home, "init")
	out := decode(t, r.stdout)
	counts := out["policy_pack"].(map[string]any)["counts"].(map[string]any)
	if counts["roles"].(float64) != 9 || counts["scenarios"].(float64) != 8 || counts["rules"].(float64) < 12 {
		t.Fatalf("counts %v", counts)
	}
	// The stored policy equals the default pack: applying it again changes nothing.
	exp := run(t, home, "policy", "export")
	if a := apply(t, home, "--file", writeFile(t, "p.yaml", exp.stdout)); a.Changed || a.PolicyVersion == nil || a.PolicyVersion.ID != "pv_0001" {
		t.Fatalf("re-applying the default pack: %+v", a)
	}
}

func TestApplyIsIdempotent(t *testing.T) {
	home := initHome(t)
	file := writeFile(t, "team.yaml", teamPack)
	first := apply(t, home, "--file", file)
	if !first.Changed || first.Summary["create"] != 5 || /* 4 objects and the tag 只看结论 */ first.PolicyVersion.ID != "pv_0002" {
		t.Fatalf("first apply: %+v", first)
	}
	second := apply(t, home, "--file", file)
	if second.Changed || len(second.Changes) != 0 || second.PolicyVersion.ID != "pv_0002" {
		t.Fatalf("second apply should be empty and keep pv_0002: %+v", second)
	}
}

func TestExportApplyRoundTrip(t *testing.T) {
	home := initHome(t)
	apply(t, home, "--file", writeFile(t, "team.yaml", teamPack))
	for _, format := range []string{"yaml", "json"} {
		exp := run(t, home, "policy", "export", "--format", format)
		if exp.code != ExitOK {
			t.Fatalf("export %s: %s", format, exp.stderr)
		}
		if format == "yaml" && !strings.Contains(exp.stdout, "phone:+8613800000000") {
			t.Fatalf("export should hold normalized identities:\n%s", exp.stdout)
		}
		a := apply(t, home, "--file", writeFile(t, "exp."+format, exp.stdout), "--prune")
		if a.Changed {
			t.Fatalf("%s round trip changed: %+v", format, a.Changes)
		}
		if again := run(t, home, "policy", "export", "--format", format); again.stdout != exp.stdout {
			t.Fatalf("%s export not stable", format)
		}
	}
}

func TestApplyDryRunWritesNothing(t *testing.T) {
	home := initHome(t)
	file := writeFile(t, "team.yaml", teamPack)
	before := run(t, home, "policy", "export").stdout
	r := run(t, home, "policy", "apply", "--file", file, "--dry-run")
	if r.code != ExitDryRun {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	plan := decode(t, r.stdout)
	if len(plan["changes"].([]any)) != 5 {
		t.Fatalf("dry-run changes: %v", plan["changes"])
	}
	if after := run(t, home, "policy", "export").stdout; after != before {
		t.Fatal("dry-run changed the stored policy")
	}
}

func TestApplyUpdateAndPrune(t *testing.T) {
	home := initHome(t)
	apply(t, home, "--file", writeFile(t, "team.yaml", teamPack))
	edited := strings.Replace(teamPack, "周末不发非紧急消息", "周末和节假日不发非紧急消息", 1)
	a := apply(t, home, "--file", writeFile(t, "team.yaml", edited))
	if len(a.Changes) != 1 || a.Changes[0].Op != "update" || a.Changes[0].Fields[0] != "statement" {
		t.Fatalf("update: %+v", a.Changes)
	}
	// Without --prune, objects missing from a partial pack are kept.
	partial := writeFile(t, "partial.yaml", "contacts:\n  - id: c_wang\n    name: 王经理\n    roles: [{role: manager, primary: true}]\n")
	if a := apply(t, home, "--file", partial); a.Summary["create"] != 1 || a.Summary["delete"] != 0 {
		t.Fatalf("partial apply: %+v", a)
	}
	// With --prune, everything the pack omits goes.
	full := writeFile(t, "full.yaml", "roles:\n  - {id: manager, name: 上级}\ncontacts:\n  - id: c_wang\n    name: 王经理\n    roles: [{role: manager, primary: true}]\n")
	a = apply(t, home, "--file", full, "--prune")
	if a.Summary["delete"] < 10 || a.Summary["create"] != 0 {
		t.Fatalf("prune: %+v", a.Summary)
	}
}

func TestApplyRejectsDanglingRefsOnPrune(t *testing.T) {
	home := initHome(t)
	// Pruning would delete role "manager" while the pack's contact still uses it.
	partial := writeFile(t, "p.yaml", "contacts:\n  - id: c_wang\n    name: 王经理\n    roles: [{role: manager}]\n")
	e := assertError(t, run(t, home, "policy", "apply", "--file", partial, "--prune"), ExitUsage, "invalid_policy")
	if !strings.Contains(e["message"].(string), "unknown role") {
		t.Fatalf("message: %v", e["message"])
	}
}

func TestInvalidPackReportsLines(t *testing.T) {
	home := initHome(t)
	file := writeFile(t, "bad.yaml", "roles:\n  - id: vip\n    name: 大客户\n    knobs: {formality: 9}\nrules:\n  - id: r\n    scope: role:vip\n    category: tone\n    statement: s\n    strength: must\n    overridable: true\n")
	for _, cmd := range [][]string{{"policy", "validate"}, {"policy", "apply"}} {
		e := assertError(t, run(t, home, append(cmd, "--file", file)...), ExitUsage, "invalid_policy")
		problems := e["details"].(map[string]any)["problems"].([]any)
		if len(problems) != 2 {
			t.Fatalf("%v: problems %v", cmd, problems)
		}
		first := problems[0].(map[string]any)
		if first["line"].(float64) != 4 || first["path"] != "roles[0].knobs.formality" {
			t.Fatalf("%v: first problem %v", cmd, first)
		}
	}
	syntax := writeFile(t, "syn.yaml", "roles:\n  - id: a\n    name: b\n    extends: : x\n")
	e := assertError(t, run(t, home, "policy", "validate", "--file", syntax), ExitUsage, "invalid_policy")
	if !strings.Contains(e["message"].(string), "line 4") {
		t.Fatalf("syntax error message: %v", e["message"])
	}
}

func TestIdentityConflictIsExit5(t *testing.T) {
	home := initHome(t)
	apply(t, home, "--file", writeFile(t, "team.yaml", teamPack))
	other := writeFile(t, "o.yaml", "contacts:\n  - id: c_other\n    name: 王五\n    identities: [\"email:ZHANG@example.com\"]\n")
	e := assertError(t, run(t, home, "policy", "apply", "--file", other), ExitConflict, "identity_conflict")
	d := e["details"].(map[string]any)
	if canonJSON(d["contact_ids"]) != `["c_other","c_zhang"]` || d["identity"] != "email:z***@example.com" {
		t.Fatalf("conflict should name both contacts and mask the identity: %v", d)
	}
}

func TestPolicyCommandsNeedInit(t *testing.T) {
	file := writeFile(t, "team.yaml", teamPack)
	assertError(t, run(t, t.TempDir(), "policy", "apply", "--file", file), ExitNotFound, "not_initialized")
	assertError(t, run(t, t.TempDir(), "policy", "export"), ExitNotFound, "not_initialized")
	assertError(t, run(t, initHome(t), "policy", "apply", "--file", "/nonexistent.yaml"), ExitNotFound, "file_not_found")
	assertError(t, run(t, initHome(t), "policy", "apply"), ExitUsage, "missing_flag")
	// validate works without a database: it checks the pack on its own.
	if r := run(t, t.TempDir(), "policy", "validate", "--file", writeFile(t, "p.yaml", "roles:\n  - {id: a, name: A}\n")); r.code != ExitOK {
		t.Fatalf("validate without init: %d %s", r.code, r.stderr)
	}
}

func canonJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestValidateWarnsWhenTemplateCannotFit(t *testing.T) {
	home := initHome(t)
	pack := "roles:\n  - id: boss\n    name: 老板\n    extends: manager\n    knobs: {length: {max_lines: 4}, emoji: none}\n"
	r := run(t, home, "policy", "validate", "--file", writeFile(t, "p.yaml", pack))
	if r.code != ExitOK {
		t.Fatalf("warnings must not fail validation: %d %s", r.code, r.stderr)
	}
	out := decode(t, r.stdout)
	w := canonJSON(out["warnings"])
	if !strings.Contains(w, "scenario bad_news needs at least 6 lines") || !strings.Contains(w, "role boss allows 4") {
		t.Fatalf("warnings %s", w)
	}
	// The default pack itself is consistent.
	exp := run(t, home, "policy", "export").stdout
	out = decode(t, run(t, home, "policy", "validate", "--file", writeFile(t, "d.yaml", exp)).stdout)
	if canonJSON(out["warnings"]) != "[]" {
		t.Fatalf("default pack warnings: %v", out["warnings"])
	}
}

func TestInitEnglish(t *testing.T) {
	home := t.TempDir()
	r := run(t, home, "init", "--lang", "en")
	out := decode(t, r.stdout)
	pp := out["policy_pack"].(map[string]any)
	if r.code != ExitOK || pp["name"] != "default.en" || pp["language"] != "en" {
		t.Fatalf("init --lang en: %d %v", r.code, pp)
	}
	var role struct{ Name string }
	ok(t, home, &role, "role", "get", "--id", "boss")
	if role.Name != "Executive" {
		t.Fatalf("English roles expected, got %q", role.Name)
	}
	ok(t, home, nil, "contact", "add", "--id", "c_dana", "--name", "Dana Chen", "--role", "boss")
	r = run(t, home, "draft", "check", "--to", "c_dana", "--scenario", "bad_news", "--file",
		writeFile(t, "d.json", `{"text": "Hi Dana! 🙂 We'll definitely ship Thursday."}`))
	if r.code != ExitBlocked {
		t.Fatalf("exit %d: %s", r.code, r.stdout)
	}
	for _, ch := range r.stdout {
		if ch >= 0x4E00 && ch <= 0x9FFF {
			t.Fatalf("English check output contains CJK:\n%s", r.stdout)
		}
	}
	if !strings.Contains(r.stdout, `Remove the promise \"definitely\"`) || !strings.Contains(r.stdout, "Blocked by must rules (no_commitment)") {
		t.Fatalf("English messages expected:\n%s", r.stdout)
	}
	assertError(t, run(t, t.TempDir(), "init", "--lang", "fr"), ExitUsage, "invalid_flag_value")
}
