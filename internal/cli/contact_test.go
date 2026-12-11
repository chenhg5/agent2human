package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/adapter/sqlite"
	"github.com/chenhg5/agent2human/internal/app"
)

// ok runs a command that must succeed and decodes its JSON output into v.
func ok(t *testing.T, home string, v any, args ...string) {
	t.Helper()
	r := run(t, home, args...)
	if r.code != ExitOK {
		t.Fatalf("%v: exit %d\n%s", args, r.code, r.stderr)
	}
	if v != nil {
		if err := json.Unmarshal([]byte(r.stdout), v); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, r.stdout)
		}
	}
}

type contactOut struct {
	ID          string
	Name        string
	Org         string
	PrimaryRole string `json:"primary_role"`
	Roles       []struct {
		Role    string
		Primary bool
	}
	Identities []struct {
		Kind, Value string
		Masked      bool
	}
	Accounts []struct {
		Platform, Label string
		Primary         bool
		Fields          map[string]string
		Masked          []string
	}
	Tags     []string
	Rules    []string
	Warnings []string
	Reasons  []string
}

type writeOut struct {
	Changed       bool
	Changes       []Change
	PolicyVersion *struct{ ID, Source string } `json:"policy_version"`
	Contact       *contactOut
	Conflicts     []struct {
		Field         string
		Kept, Dropped any
	}
	MovedRules []string `json:"moved_rules"`
	Event      string
}

// identities lists a contact's identities and account identifier fields as
// kind:value, accounts written platform.field:value, sorted.
func identities(c *contactOut) string {
	var out []string
	for _, i := range c.Identities {
		out = append(out, i.Kind+":"+i.Value)
	}
	for _, a := range c.Accounts {
		for k, v := range a.Fields {
			out = append(out, a.Platform+"."+k+":"+v)
		}
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

func TestContactAddGetMasking(t *testing.T) {
	home := initHome(t)
	var w writeOut
	ok(t, home, &w, "contact", "add", "--id", "c_zhang", "--name", "张总", "--role", "boss",
		"--identity", "phone:138 0000 0000", "--identity", "email:Zhang@Example.com", "--identity", "lark_union_id:on_zhang", "--tag", "只看结论")
	if !w.Changed || w.PolicyVersion.ID != "pv_0002" || w.PolicyVersion.Source != "cli:contact add" {
		t.Fatalf("add: %+v", w)
	}
	if w.Contact.PrimaryRole != "boss" {
		t.Fatalf("a single role should become primary: %+v", w.Contact.Roles)
	}
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"contact", "get", "--id", "c_zhang"}, "email:z***@example.com lark.union_id:on_***ng phone:+86138****0000"},
		{[]string{"contact", "get", "--id", "c_zhang", "--reveal"}, "email:zhang@example.com lark.union_id:on_zhang phone:+8613800000000"},
	}
	for _, tc := range cases {
		var c contactOut
		ok(t, home, &c, tc.args...)
		if got := identities(&c); got != tc.want {
			t.Errorf("%v: %s, want %s", tc.args, got, tc.want)
		}
	}
	var list []contactOut
	ok(t, home, &list, "contact", "list")
	if len(list) != 1 || identities(&list[0]) != cases[0].want {
		t.Fatalf("list should mask: %+v", list)
	}
	ok(t, home, &list, "contact", "list", "--reveal")
	if identities(&list[0]) != cases[1].want {
		t.Fatalf("list --reveal: %+v", list)
	}
	// Errors never echo revealed values; masked contact data stays out of errors too.
	r := run(t, home, "contact", "get", "--id", "c_nobody", "--reveal")
	if r.code != ExitNotFound || strings.Contains(r.stderr, "13800000000") {
		t.Fatalf("get missing: %d %s", r.code, r.stderr)
	}

	assertError(t, run(t, home, "contact", "add", "--id", "c_zhang", "--name", "x"), ExitConflict, "contact_exists")
	assertError(t, run(t, home, "contact", "add", "--id", "c_x", "--name", "x", "--role", "ceo"), ExitNotFound, "role_not_found")
	assertError(t, run(t, home, "contact", "add", "--id", "c_x", "--name", "x", "--identity", "fax:1"), ExitUsage, "invalid_identity")
	assertError(t, run(t, home, "contact", "add", "--id", "Bad Id", "--name", "x"), ExitUsage, "invalid_input")
	assertError(t, run(t, home, "contact", "add", "--id", "c_x", "--name", "x", "--role", "boss:main"), ExitUsage, "invalid_flag_value")
	assertError(t, run(t, home, "contact", "add", "--id", "c_x"), ExitUsage, "missing_flag")
}

func TestContactIdentityConflictsAndLinks(t *testing.T) {
	home := initHome(t)
	ok(t, home, nil, "contact", "add", "--id", "c_zhang", "--name", "张总", "--identity", "phone:+8613800000000")
	ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工", "--identity", "email:li@example.com")
	conflicting := []struct{ name, identity string }{
		{"same", "phone:+8613800000000"},
		{"spaces", "phone:138 0000 0000"},
		{"00 prefix", "phone:0086-138-0000-0000"},
	}
	for _, tc := range conflicting {
		t.Run(tc.name, func(t *testing.T) {
			for _, args := range [][]string{
				{"contact", "link", "--id", "c_li", "--identity", tc.identity},
				{"contact", "add", "--id", "c_wang", "--name", "王", "--identity", tc.identity},
			} {
				e := assertError(t, run(t, home, args...), ExitConflict, "identity_conflict")
				d := e["details"].(map[string]any)
				if canonJSON(d["contact_ids"]) != `["c_zhang"]` || d["identity"] != "phone:+86138****0000" {
					t.Fatalf("%v details: %v", args, d)
				}
				if strings.Contains(e["message"].(string), "13800000000") {
					t.Fatalf("conflict message leaks the number: %v", e["message"])
				}
			}
		})
	}
	// Linking an identity the contact already has changes nothing.
	var w writeOut
	ok(t, home, &w, "contact", "link", "--id", "c_zhang", "--identity", "phone:13800000000")
	if w.Changed {
		t.Fatalf("relink changed: %+v", w.Changes)
	}
	// Link, then unlink every identity, including the last one.
	ok(t, home, &w, "contact", "link", "--id", "c_li", "--identity", "slack_user_id:u0001")
	if !w.Changed || w.PolicyVersion.Source != "cli:contact link" || !strings.Contains(identities(w.Contact), "slack.user_id:***") {
		t.Fatalf("link: %+v", w)
	}
	ok(t, home, nil, "contact", "unlink", "--id", "c_li", "--identity", "slack_user_id:U0001")
	ok(t, home, &w, "contact", "unlink", "--id", "c_li", "--identity", "email:LI@example.com")
	if len(w.Contact.Identities) != 0 || len(w.Contact.Accounts) != 0 {
		t.Fatalf("last identity not removed: %+v", w.Contact)
	}
	assertError(t, run(t, home, "contact", "unlink", "--id", "c_li", "--identity", "email:li@example.com"), ExitNotFound, "identity_not_linked")
	assertError(t, run(t, home, "contact", "link", "--id", "c_nobody", "--identity", "email:x@example.com"), ExitNotFound, "contact_not_found")

	// Dry run writes nothing.
	r := run(t, home, "contact", "link", "--id", "c_li", "--identity", "email:li2@example.com", "--dry-run")
	if r.code != ExitDryRun {
		t.Fatalf("dry-run exit %d", r.code)
	}
	var c contactOut
	ok(t, home, &c, "contact", "get", "--id", "c_li")
	if len(c.Identities) != 0 {
		t.Fatal("dry-run linked the identity")
	}
	// link and unlink are recorded as events.
	if evs := events(t, home); len(evs) != 3 || evs[0] != "link" || evs[2] != "unlink" {
		t.Fatalf("events %v", evs)
	}
}

func events(t *testing.T, home string) []string {
	t.Helper()
	s, err := sqlite.Open(filepath.Join(home, app.DBFile))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	evs, err := s.MergeEvents(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, e := range evs {
		kinds = append(kinds, e.Kind)
	}
	return kinds
}

const mergePack = `
contacts:
  - id: c_zhang
    name: 张总
    roles: [{role: boss, primary: true}]
    identities: ["email:zhang@example.com"]
    tags: [只看结论]
    knobs: {formality: 4, length: {max_lines: 3}}
  - id: c_zhang_lark
    name: 张总
    org: 示例科技
    roles: [{role: partner, primary: true}]
    identities: ["lark_union_id:on_zhang", "phone:+8613800000000"]
    tags: [飞书]
    knobs: {formality: 5, emoji: none}
rules:
  - id: zhang_no_weekend
    scope: contact:c_zhang_lark
    category: timing
    statement: 周末不发非紧急消息
    strength: should
`

func TestContactMerge(t *testing.T) {
	home := initHome(t)
	apply(t, home, "--file", writeFile(t, "m.yaml", mergePack))

	r := run(t, home, "contact", "merge", "--id", "c_zhang_lark", "--into", "c_zhang", "--dry-run")
	if r.code != ExitDryRun || !strings.Contains(r.stdout, "knobs.formality") {
		t.Fatalf("merge dry-run: %d\n%s", r.code, r.stdout)
	}
	var w writeOut
	ok(t, home, &w, "contact", "merge", "--id", "c_zhang_lark", "--into", "c_zhang")
	if w.Event != "me_0001" || w.PolicyVersion.Source != "cli:contact merge" || canonJSON(w.MovedRules) != `["zhang_no_weekend"]` {
		t.Fatalf("merge: %+v", w)
	}
	conflicts := map[string]string{}
	for _, c := range w.Conflicts {
		conflicts[c.Field] = canonJSON(c.Kept) + "<" + canonJSON(c.Dropped)
	}
	if conflicts["knobs.formality"] != "4<5" || conflicts["primary_role"] != `"boss"<"partner"` {
		t.Fatalf("conflicts: %v", conflicts)
	}
	c := w.Contact
	if c.Org != "示例科技" || c.PrimaryRole != "boss" || len(c.Roles) != 2 || len(c.Identities)+len(c.Accounts) != 3 || canonJSON(c.Tags) != `["只看结论","飞书"]` ||
		canonJSON(c.Rules) != `["zhang_no_weekend"]` {
		t.Fatalf("merged contact: %+v", c)
	}
	assertError(t, run(t, home, "contact", "get", "--id", "c_zhang_lark"), ExitNotFound, "contact_not_found")

	// The export reflects the merge, and re-applying it changes nothing.
	exp := run(t, home, "policy", "export").stdout
	if strings.Contains(exp, "c_zhang_lark") || !strings.Contains(exp, "scope: contact:c_zhang") || !strings.Contains(exp, "emoji: none") {
		t.Fatalf("export after merge:\n%s", exp)
	}
	if a := apply(t, home, "--file", writeFile(t, "e.yaml", exp), "--prune"); a.Changed {
		t.Fatalf("export not stable after merge: %+v", a.Changes)
	}
	if evs := events(t, home); canonJSON(evs) != `["merge"]` {
		t.Fatalf("events %v", evs)
	}
	assertError(t, run(t, home, "contact", "merge", "--id", "c_zhang", "--into", "c_zhang"), ExitUsage, "same_contact")
	assertError(t, run(t, home, "contact", "merge", "--id", "c_nobody", "--into", "c_zhang"), ExitNotFound, "contact_not_found")
}

func TestContactMergeSnapshot(t *testing.T) {
	home := initHome(t)
	apply(t, home, "--file", writeFile(t, "m.yaml", mergePack))
	ok(t, home, nil, "contact", "merge", "--id", "c_zhang_lark", "--into", "c_zhang")
	s, _ := sqlite.Open(filepath.Join(home, app.DBFile))
	defer s.Close()
	evs, _ := s.MergeEvents(context.Background())
	var snap struct {
		From, Into struct{ ID string }
		Rules      []struct{ ID, Scope string }
	}
	if err := json.Unmarshal(evs[0].Snapshot, &snap); err != nil {
		t.Fatal(err)
	}
	if snap.From.ID != "c_zhang_lark" || snap.Into.ID != "c_zhang" || len(snap.Rules) != 1 || snap.Rules[0].Scope != "contact:c_zhang_lark" {
		t.Fatalf("snapshot must hold the state before the merge: %+v", snap)
	}
}

func TestContactUpdate(t *testing.T) {
	home := initHome(t)
	ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工", "--role", "peer", "--tag", "sdk", "--tag", "后端")
	var w writeOut
	ok(t, home, &w, "contact", "update", "--id", "c_li", "--title", "后端负责人", "--add-role", "manager:primary", "--remove-tag", "sdk", "--add-tag", "值班")
	c := w.Contact
	if c.PrimaryRole != "manager" || len(c.Roles) != 2 || canonJSON(c.Tags) != `["后端","值班"]` {
		t.Fatalf("update: %+v", c)
	}
	w = writeOut{}
	ok(t, home, &w, "contact", "update", "--id", "c_li", "--remove-role", "manager")
	if w.Contact.PrimaryRole != "" || len(w.Contact.Warnings) == 0 {
		t.Fatalf("removing the primary role should warn: %+v", w.Contact)
	}
	// Setting the same values again is not a change.
	w = writeOut{}
	ok(t, home, &w, "contact", "update", "--id", "c_li", "--title", "后端负责人")
	if w.Changed {
		t.Fatalf("no-op update changed: %+v", w.Changes)
	}
	assertError(t, run(t, home, "contact", "update", "--id", "c_li"), ExitUsage, "nothing_to_update")
	assertError(t, run(t, home, "contact", "update", "--id", "c_li", "--remove-role", "boss"), ExitNotFound, "role_not_on_contact")
	assertError(t, run(t, home, "contact", "update", "--id", "c_nobody", "--title", "x"), ExitNotFound, "contact_not_found")
}

func TestContactFind(t *testing.T) {
	home := initHome(t)
	apply(t, home, "--file", writeFile(t, "team.yaml", teamPack))
	ok(t, home, nil, "contact", "add", "--id", "c_wang", "--name", "王经理", "--role", "manager", "--title", "SDK 负责人")
	cases := []struct {
		args    []string
		want    string // ids in order
		reasons string // reasons of the first result
	}{
		{[]string{"--role", "boss"}, "c_zhang", `["role boss"]`},
		{[]string{"--role", "manager"}, "c_wang c_zhang", `["role manager"]`},
		{[]string{"--query", "张"}, "c_zhang", `["name contains \"张\""]`},
		{[]string{"--query", "结论"}, "c_zhang", `["tag 只看结论 contains \"结论\""]`},
		{[]string{"--query", "sdk"}, "c_wang", `["title contains \"sdk\""]`},
		{[]string{"--role", "manager", "--query", "sdk"}, "c_wang", `["role manager","title contains \"sdk\""]`},
		{[]string{"--query", "nobody"}, "", ""},
	}
	for _, tc := range cases {
		var got []contactOut
		ok(t, home, &got, append([]string{"contact", "find"}, tc.args...)...)
		var ids []string
		for _, c := range got {
			ids = append(ids, c.ID)
		}
		if strings.Join(ids, " ") != tc.want {
			t.Errorf("%v: ids %v, want %s", tc.args, ids, tc.want)
			continue
		}
		if len(got) > 0 && canonJSON(got[0].Reasons) != tc.reasons {
			t.Errorf("%v: reasons %s, want %s", tc.args, canonJSON(got[0].Reasons), tc.reasons)
		}
	}
	// c_zhang (boss) counts as manager because boss extends manager.
	var got []contactOut
	ok(t, home, &got, "contact", "find", "--role", "manager")
	if canonJSON(got[1].Reasons) != `["role boss extends manager"]` {
		t.Fatalf("inherited role reason: %v", got[1].Reasons)
	}
	assertError(t, run(t, home, "contact", "find"), ExitUsage, "missing_criteria")
	assertError(t, run(t, home, "contact", "find", "--role", "ceo"), ExitNotFound, "role_not_found")
}

func TestContactDeleteConfirmation(t *testing.T) {
	cases := []struct {
		name  string
		tty   bool
		flags []string
		exit  int
	}{
		{"agent without --yes", false, nil, ExitUsage},
		{"agent with --force only", false, []string{"--force"}, ExitUsage},
		{"agent with --yes", false, []string{"--yes"}, ExitOK},
		{"terminal without --force", true, nil, ExitUsage},
		{"terminal with --yes only", true, []string{"--yes"}, ExitUsage},
		{"terminal with --force", true, []string{"--force"}, ExitOK},
		{"dry run needs no confirmation", false, []string{"--dry-run"}, ExitDryRun},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := initHome(t)
			ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工")
			var out, errOut bytes.Buffer
			env := map[string]string{"A2H_HOME": home}
			a := &App{Stdout: &out, Stderr: &errOut, Getenv: func(k string) string { return env[k] }, Stores: sqlite.Factory{}, IsTTY: tc.tty}
			code := a.Run(append([]string{"contact", "delete", "--id", "c_li", "--format", "json"}, tc.flags...))
			if code != tc.exit {
				t.Fatalf("exit %d, want %d: %s", code, tc.exit, errOut.String())
			}
			if code == ExitUsage && !strings.Contains(errOut.String(), "confirmation_required") {
				t.Fatalf("error: %s", errOut.String())
			}
			r := run(t, home, "contact", "get", "--id", "c_li")
			if deleted := r.code == ExitNotFound; deleted != (tc.exit == ExitOK) {
				t.Fatalf("deleted=%v after exit %d", deleted, code)
			}
		})
	}
}

func TestContactDeleteRemovesContactRules(t *testing.T) {
	home := initHome(t)
	apply(t, home, "--file", writeFile(t, "team.yaml", teamPack))
	var w writeOut
	ok(t, home, &w, "contact", "delete", "--id", "c_zhang", "--yes")
	if canonJSON(w.Changes) != `[{"op":"delete","kind":"contact","target":"c_zhang"},{"op":"delete","kind":"rule","target":"zhang_no_weekend"}]` {
		t.Fatalf("changes %s", canonJSON(w.Changes))
	}
	assertError(t, run(t, home, "contact", "delete", "--id", "c_zhang", "--yes"), ExitNotFound, "contact_not_found")
}

func TestCatalogCommands(t *testing.T) {
	home := initHome(t)
	var role struct {
		ID    string
		Chain []string
		Rules []string
	}
	ok(t, home, &role, "role", "get", "--id", "boss")
	if canonJSON(role.Chain) != `["manager","boss"]` || canonJSON(role.Rules) != `["boss_approval","boss_no_emoji"]` {
		t.Fatalf("role get: %+v", role)
	}
	var roles []map[string]any
	ok(t, home, &roles, "role", "list")
	if len(roles) != 9 {
		t.Fatalf("%d roles", len(roles))
	}
	var sc struct {
		Template []string
		Rules    []string
	}
	ok(t, home, &sc, "scenario", "get", "--id", "bad_news")
	if canonJSON(sc.Template) != `["summary","impact","plan","ask"]` || canonJSON(sc.Rules) != `["bad_news_early"]` {
		t.Fatalf("scenario get: %+v", sc)
	}
	var scs []map[string]any
	ok(t, home, &scs, "scenario", "list")
	if len(scs) != 8 {
		t.Fatalf("%d scenarios", len(scs))
	}
	ruleCases := []struct {
		args []string
		n    int
	}{
		{nil, 37},
		{[]string{"--scope", "group_kind:chat"}, 2},
		{[]string{"--scope", "locale:zh-CN"}, 1},
		{[]string{"--scope", "global"}, 10},
		{[]string{"--scope", "role:boss"}, 2},
		{[]string{"--strength", "must", "--enforcement", "check"}, 8},
		{[]string{"--scope", "contact:c_nobody"}, 0},
	}
	for _, tc := range ruleCases {
		var rules []map[string]any
		ok(t, home, &rules, append([]string{"rule", "list"}, tc.args...)...)
		if len(rules) != tc.n {
			t.Errorf("rule list %v: %d rules, want %d", tc.args, len(rules), tc.n)
		}
	}
	var rule struct {
		ID      string
		Version int
	}
	ok(t, home, &rule, "rule", "get", "--id", "no_commitment")
	if rule.Version != 1 {
		t.Fatalf("rule get: %+v", rule)
	}
	assertError(t, run(t, home, "role", "get", "--id", "ceo"), ExitNotFound, "role_not_found")
	assertError(t, run(t, home, "scenario", "get", "--id", "x"), ExitNotFound, "scenario_not_found")
	assertError(t, run(t, home, "rule", "get", "--id", "x"), ExitNotFound, "rule_not_found")
	assertError(t, run(t, home, "rule", "list", "--scope", "team:x"), ExitUsage, "invalid_scope")
	assertError(t, run(t, home, "rule", "list", "--strength", "may"), ExitUsage, "invalid_flag_value")
}

func TestSchemaHasT3Commands(t *testing.T) {
	r := run(t, t.TempDir(), "schema")
	for _, name := range []string{"role list", "role get", "scenario list", "scenario get", "rule list", "rule get",
		"contact list", "contact get", "contact find", "contact add", "contact update", "contact delete",
		"contact link", "contact unlink", "contact merge"} {
		if !strings.Contains(r.stdout, `"name": "`+name+`"`) {
			t.Errorf("schema lacks %q", name)
		}
	}
	if !strings.Contains(r.stdout, `"repeatable": true`) {
		t.Error("schema should mark repeatable flags")
	}
}

// No error path may echo a phone number: stderr must not contain 7 or more
// consecutive digits of the test numbers, whatever form they were given in.
func TestErrorsNeverEchoPhoneNumbers(t *testing.T) {
	home := initHome(t)
	ok(t, home, nil, "contact", "add", "--id", "c_zhang", "--name", "张总", "--identity", "phone:+8613800000000", "--identity", "email:zhang@example.com")
	ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工")
	numbers := []string{"phone:+86 138-0000-0000", "phone:13800000000", "phone:0086 13800000000", "phone:1380000000x", "phone:13900001111", "phone:+0139000011112"}
	// Any run of 7+ digits taken from the test numbers counts as a leak.
	var runs []string
	for _, n := range append(numbers, "phone:+8613800000000") {
		d := regexp.MustCompile(`\D`).ReplaceAllString(n, "")
		for i := 0; i+7 <= len(d); i++ {
			runs = append(runs, regexp.QuoteMeta(d[i:i+7]))
		}
	}
	digits := regexp.MustCompile(strings.Join(runs, "|"))
	for _, n := range numbers {
		cases := [][]string{
			{"contact", "link", "--id", "c_li", "--identity", n},
			{"contact", "link", "--id", "c_li", "--identity=" + n},
			{"contact", "add", "--id", "c_wang", "--name", "王", "--identity", n},
			{"contact", "add", "--id", "c_zhang", "--name", "王", "--identity", n}, // contact_exists
			{"contact", "unlink", "--id", "c_li", "--identity", n},
			{"contact", "link", "--id", "c_nobody", "--identity", n},
			{"contact", "link", "--id", "c_li", "--identity", n, "--bogus"},
		}
		for _, args := range cases {
			r := run(t, home, args...)
			if r.code == ExitOK {
				// A valid new number can succeed; undo it so the next case starts clean.
				run(t, home, "contact", "unlink", "--id", "c_li", "--identity", n)
				run(t, home, "contact", "delete", "--id", "c_wang", "--yes")
				continue
			}
			if m := digits.FindString(r.stderr); m != "" {
				t.Errorf("%v: stderr echoes %q:\n%s", args, m, r.stderr)
			}
		}
	}
	// Policy packs: conflicts and invalid numbers are masked too.
	pack := "contacts:\n  - id: c_dup\n    name: dup\n    identities: [\"phone:138 0000 0000\"]\n"
	r := run(t, home, "policy", "apply", "--file", writeFile(t, "p.yaml", pack))
	if r.code != ExitConflict || digits.MatchString(r.stderr) {
		t.Errorf("apply conflict: %d %s", r.code, r.stderr)
	}
	bad := "contacts:\n  - id: c_bad\n    name: bad\n    identities: [\"phone:0013800000000x\"]\n"
	r = run(t, home, "policy", "validate", "--file", writeFile(t, "b.yaml", bad))
	if r.code != ExitUsage || digits.MatchString(r.stderr) {
		t.Errorf("validate invalid phone: %d %s", r.code, r.stderr)
	}
}

func jsonUnmarshal(s string, v any) error { return json.Unmarshal([]byte(s), v) }

// A contact's locale picks the brief's locale layer and the language of
// check messages; two locales in one brief warn.
func TestContactLocale(t *testing.T) {
	home := initHome(t) // Chinese pack, default locale zh-CN
	ok(t, home, nil, "contact", "add", "--id", "c_dana", "--name", "Dana", "--role", "boss", "--locale", "en_us")
	ok(t, home, nil, "contact", "add", "--id", "c_zhang", "--name", "张总", "--role", "boss")
	r := run(t, home, "contact", "get", "--id", "c_dana")
	if !strings.Contains(r.stdout, `"locale": "en-US"`) {
		t.Fatalf("locale should be canonical en-US:\n%s", r.stdout)
	}
	var b struct {
		Locale string
		To     []struct{ Locale string }
		Should []struct {
			RuleID string `json:"rule_id"`
			From   string
		}
		Warnings []string
	}
	ok(t, home, &b, "brief", "get", "--to", "c_zhang", "--scenario", "bad_news")
	found := false
	for _, it := range b.Should {
		found = found || (it.RuleID == "zh_title_address" && it.From == "locale:zh-CN")
	}
	if b.Locale != "zh-CN" || !found {
		t.Fatalf("zh-CN brief: %+v", b)
	}
	ok(t, home, &b, "brief", "get", "--to", "c_zhang,c_dana", "--scenario", "bad_news")
	if b.To[1].Locale != "en-US" || !strings.Contains(strings.Join(b.Warnings, "\n"), "recipients use different locales (zh-CN, en-US)") {
		t.Fatalf("mixed locales: %+v", b)
	}
	r = run(t, home, "draft", "check", "--to", "c_dana", "--scenario", "bad_news", "--file", writeFile(t, "d.json", `{"text": "Dana 🙂"}`))
	if r.code != ExitRevise || !strings.Contains(r.stdout, "Remove all emoji (now 1)") {
		t.Fatalf("an en-US recipient gets English check messages: %d\n%s", r.code, r.stdout)
	}
	assertError(t, run(t, home, "contact", "update", "--id", "c_dana", "--locale", "english"), ExitUsage, "invalid_input")
	ok(t, home, nil, "contact", "update", "--id", "c_dana", "--locale", "")
	ok(t, home, &b, "brief", "get", "--to", "c_dana", "--scenario", "bad_news")
	if b.Locale != "zh-CN" {
		t.Fatalf("empty locale falls back to the policy default: %q", b.Locale)
	}
}
