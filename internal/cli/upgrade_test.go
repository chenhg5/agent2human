package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testdata/v0.1.0/a2h.db was written by the a2h v0.1.0 binary (schema 4,
// policy format 1):
//
//	a2h init --lang zh
//	a2h contact add --id c_zhang --name 张总 --role boss --identity phone:+8613800000000 \
//	  --identity email:zhang@example.com --identity lark_open_id:ou_zhang --identity lark_union_id:on_zhang --tag 只看结论
//	a2h contact add --id c_li --name 李工 --role peer --identity email:li@example.com --identity slack_user_id:U0EXAMPLE1
//	a2h contact add --id c_wang --name 王五 --role peer --identity lark_open_id:ou_wang_a --identity lark_open_id:ou_wang_b
//	a2h contact add --id c_zhao --name 赵六 --role peer --identity phone:+8613800000001
//	a2h policy export > testdata/v0.1.0/export-v0.1.0.yaml
//
// All data is synthetic.

func upgradedHome(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "v0.1.0", "a2h.db"))
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "a2h.db"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

// contactsSection returns the contacts: block of an exported pack.
func contactsSection(t *testing.T, pack string) string {
	t.Helper()
	start := strings.Index(pack, "\ncontacts:\n")
	end := strings.Index(pack, "\nrules:\n")
	if start < 0 || end < start {
		t.Fatalf("no contacts section in:\n%s", pack)
	}
	return pack[start+1 : end+1]
}

func TestUpgradeFromV010(t *testing.T) {
	home := upgradedHome(t)
	r := run(t, home, "policy", "export")
	if r.code != ExitOK {
		t.Fatalf("export after upgrade: %d %s", r.code, r.stderr)
	}
	exported := r.stdout
	if !strings.HasPrefix(exported, "version: 2\n") {
		t.Errorf("export should be format 2:\n%.80s", exported)
	}
	// Legacy platform identities became accounts; phone and email stayed.
	// c_wang's second open_id got its own lark account.
	want := `contacts:
  - id: c_li
    name: 李工
    roles:
      - role: peer
        primary: true
    identities:
      - email:li@example.com
    accounts:
      - platform: slack
        user_id: U0EXAMPLE1
  - id: c_wang
    name: 王五
    roles:
      - role: peer
        primary: true
    accounts:
      - platform: lark
        open_id: ou_wang_a
      - platform: lark
        label: migrated_2
        open_id: ou_wang_b
  - id: c_zhang
    name: 张总
    roles:
      - role: boss
        primary: true
    identities:
      - email:zhang@example.com
      - phone:+8613800000000
    accounts:
      - platform: lark
        open_id: ou_zhang
        union_id: on_zhang
    tags:
      - 只看结论
  - id: c_zhao
    name: 赵六
    roles:
      - role: peer
        primary: true
    identities:
      - phone:+8613800000001
`
	if got := contactsSection(t, exported); got != want {
		t.Errorf("contacts after upgrade:\n%s\nwant:\n%s", got, want)
	}

	// The upgraded store equals a fresh store that applied v0.1.0's own
	// export (format 1): the database migration and the pack reader agree.
	fresh := initHome(t)
	if r := run(t, fresh, "policy", "apply", "--file", filepath.Join("testdata", "v0.1.0", "export-v0.1.0.yaml"), "--prune"); r.code != ExitOK {
		t.Fatalf("apply v0.1.0 export: %d %s", r.code, r.stderr)
	}
	if got := run(t, fresh, "policy", "export").stdout; got != exported {
		t.Errorf("fresh apply of the v0.1.0 export differs from the upgraded store:\n%s\n---\n%s", got, exported)
	}

	// Re-applying the upgraded export changes nothing, and the history is
	// kept: the next change is the sixth policy version.
	pack := writeFile(t, "export.yaml", exported)
	var a applyOut
	ok(t, home, &a, "policy", "apply", "--file", pack, "--prune")
	if a.Changed {
		t.Errorf("re-applying the export changed: %+v", a)
	}
	var w writeOut
	ok(t, home, &w, "contact", "update", "--id", "c_zhao", "--org", "示例科技")
	if w.PolicyVersion.ID != "pv_0006" {
		t.Errorf("policy history after upgrade: next version %s, want pv_0006", w.PolicyVersion.ID)
	}

	// Lookups by the old identity kinds still find the contact.
	var c contactOut
	ok(t, home, &c, "contact", "get", "--id", "c_zhang", "--reveal")
	if got := identities(&c); got != "email:zhang@example.com lark.open_id:ou_zhang lark.union_id:on_zhang phone:+8613800000000" {
		t.Errorf("c_zhang after upgrade: %s", got)
	}
	var v struct {
		SchemaVersion int `json:"schema_version"`
		PolicyFormat  int `json:"policy_format"`
	}
	ok(t, home, &v, "version")
	if v.SchemaVersion != 6 || v.PolicyFormat != 2 {
		t.Errorf("version after upgrade: %+v", v)
	}
}
