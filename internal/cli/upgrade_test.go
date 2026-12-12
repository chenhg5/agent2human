package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/policy"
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

func upgradedHome(t *testing.T, version ...string) string {
	t.Helper()
	dir := "v0.1.0"
	if len(version) > 0 {
		dir = version[0]
	}
	raw, err := os.ReadFile(filepath.Join("testdata", dir, "a2h.db"))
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
	if t := strings.Index(pack, "\ntags:\n"); t > start && t < end {
		end = t // tag records (format 4) come between contacts and rules
	}
	if start < 0 || end < start {
		t.Fatalf("no contacts section in:\n%s", pack)
	}
	return pack[start+1 : end+1]
}

// withoutTagRecords removes the top-level tags: section (format 4) from an
// export and returns the tag names it listed.
func withoutTagRecords(pack string) (string, []string) {
	var out, names []string
	in := false
	for _, l := range strings.Split(pack, "\n") {
		switch {
		case l == "tags:":
			in = true
			continue
		case in && strings.HasPrefix(l, "  "):
			if name, ok := strings.CutPrefix(l, "  - name: "); ok {
				names = append(names, name)
			}
			continue
		}
		in = false
		out = append(out, l)
	}
	return strings.Join(out, "\n"), names
}

// withoutTagRecordsOnly is withoutTagRecords without the names.
func withoutTagRecordsOnly(t *testing.T, pack string) string {
	t.Helper()
	out, _ := withoutTagRecords(pack)
	return out
}

func TestUpgradeFromV010(t *testing.T) {
	home := upgradedHome(t)
	r := run(t, home, "policy", "export")
	if r.code != ExitOK {
		t.Fatalf("export after upgrade: %d %s", r.code, r.stderr)
	}
	exported := r.stdout
	if !strings.HasPrefix(exported, "version: 8\n") {
		t.Errorf("export should be format 8:\n%.80s", exported)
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
	if got := run(t, fresh, "policy", "export").stdout; canonV06(t, got) != canonV06(t, withoutAddedRules(t, exported)) {
		t.Errorf("fresh apply of the v0.1.0 export differs from the upgraded store:\n%s\n---\n%s", canonV06(t, got), canonV06(t, withoutAddedRules(t, exported)))
	}

	// Re-applying the upgraded export changes nothing, and the history is
	// kept: the added rules were the sixth and seventh policy versions and
	// the move to packs the eighth, the built-in formats the ninth (source
	// "migration"), so the next change is the tenth.
	pack := writeFile(t, "export.yaml", exported)
	var a applyOut
	ok(t, home, &a, "policy", "apply", "--file", pack, "--prune")
	if a.Changed {
		t.Errorf("re-applying the export changed: %+v", a)
	}
	var w writeOut
	ok(t, home, &w, "contact", "update", "--id", "c_zhao", "--org", "示例科技")
	if w.PolicyVersion.ID != "pv_0011" { // pv_0010 retired the scenarios (v0.11)
		t.Errorf("policy history after upgrade: next version %s, want pv_0011", w.PolicyVersion.ID)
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
	if v.SchemaVersion != 24 || v.PolicyFormat != 9 {
		t.Errorf("version after upgrade: %+v", v)
	}
}

// testdata/v0.2.0/a2h.db was written by a2h built from the v0.2.0 tag
// (f2bf432; schema 6, policy format 2):
//
//	a2h init --lang zh
//	a2h contact add --id c_zhang --name 张总 --role boss --identity phone:+8613800000000 --identity email:zhang@example.com \
//	  --tag 只看结论 --account wechat:wxid=wxid_zhang,remark=张总-示例科技,primary=true --account lark:open_id=ou_zhang,name=张三
//	a2h contact add --id c_li --name 李工 --role peer --title 后端负责人 --identity email:li@example.com \
//	  --account lark:open_id=ou_li,name=李四 --account slack:user_id=U0EXAMPLE1
//	a2h contact account set --id c_li --platform slack --label client --field user_id=U0EXAMPLE2 --field workspace=客户工作区
//	a2h contact add --id c_liu --name 刘总 --role customer --locale zh-CN --org 示例客户 --account wecom:external_userid=wmEXAMPLE,name=刘总
//	a2h draft check --to c_zhang --scenario bad_news --file d1.json                      # ck_0001
//	a2h message log add --check-id ck_0001 --to c_zhang --scenario bad_news --platform wechat \
//	  --method computer_use --status sent --text-file t1.txt --approved-by 用户          # ml_0001
//	a2h message log add --to c_li --platform lark --method api --status sent --text 今晚联调，八点开始  # ml_0002
//	a2h policy export > testdata/v0.2.0/export-v0.2.0.yaml
//
// All data is synthetic.
func TestUpgradeFromV020(t *testing.T) {
	home := upgradedHome(t, "v0.2.0")
	before, err := os.ReadFile(filepath.Join("testdata", "v0.2.0", "export-v0.2.0.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	r := run(t, home, "policy", "export")
	if r.code != ExitOK {
		t.Fatalf("export after upgrade: %d %s", r.code, r.stderr)
	}
	// The v0.2.0 export, read as a2h reads it today (format 2 roles get the
	// clearance migration 0008 gives them), apart from what later upgrades
	// add: tag records, the default rules, packs.
	exported, tags := withoutTagRecords(withoutAddedRules(t, r.stdout))
	if len(tags) == 0 {
		t.Errorf("migration 0013 should give the contacts' tags records:\n%s", r.stdout)
	}
	var clearances []string
	for _, l := range strings.Split(exported, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "clearance: ") && strings.HasPrefix(l, "    ") {
			clearances = append(clearances, strings.TrimSpace(l))
		}
	}
	if got := strings.Join(clearances, ","); got != "clearance: restricted,clearance: internal,clearance: public,clearance: confidential,clearance: public,clearance: internal,clearance: internal,clearance: public" {
		t.Errorf("role clearances after upgrade (roles by id: boss, cross_team, customer, manager, partner, peer, report, user): %s", got)
	}
	if got, w := canonV06(t, withoutTagRecordsOnly(t, withoutAddedRules(t, r.stdout))), canonV06(t, string(before)); got != w {
		gl, wl := strings.Split(got, "\n"), strings.Split(w, "\n")
		for i := 0; i < len(gl) && i < len(wl); i++ {
			if gl[i] != wl[i] {
				t.Fatalf("export after upgrade differs at line %d:\n got: %s\nwant: %s", i+1, gl[i], wl[i])
			}
		}
		t.Fatalf("export after upgrade has %d lines, want %d", len(gl), len(wl))
	}

	// The message log and its check survive, text and flags included.
	var logs []struct {
		ID, Text, Platform, Verdict, Status string
		To                                  []string
		CheckID                             string `json:"check_id"`
		ApprovedBy                          string `json:"approved_by"`
		Unchecked                           bool
	}
	ok(t, home, &logs, "message", "log", "list")
	if len(logs) != 2 || logs[1].ID != "ml_0001" || logs[1].CheckID != "ck_0001" || logs[1].Verdict != "unjudged" /* 0013: a pass never judged the semantic items */ || logs[1].ApprovedBy != "用户" ||
		!strings.HasPrefix(logs[1].Text, "张总，接口要延期到周四") || logs[0].ID != "ml_0002" || !logs[0].Unchecked || logs[0].To[0] != "c_li" {
		t.Fatalf("message log after upgrade: %+v", logs)
	}

	// Accounts keep their identifiers; new fields start empty.
	var c factsOut
	ok(t, home, &c, "contact", "get", "--id", "c_li")
	if len(c.Aliases)+len(c.Responsibilities)+len(c.Groups) != 0 || c.Familiarity != "" {
		t.Errorf("new fields after upgrade: %+v", c)
	}
	var found []struct{ ID string }
	ok(t, home, &found, "contact", "find", "--account", "slack.user_id=U0EXAMPLE2")
	if len(found) != 1 || found[0].ID != "c_li" {
		t.Errorf("account lookup after upgrade: %+v", found)
	}

	// v0.3 features work on the upgraded store, and history continues.
	var w writeOut
	ok(t, home, &w, "contact", "update", "--id", "c_li", "--responsibility", "支付接口", "--familiarity", "familiar")
	if w.PolicyVersion.ID != "pv_0011" { // pv_0006 and pv_0007 added the default rules, pv_0008 moved work habits into packs, pv_0009 added formats, pv_0010 retired the scenarios
		t.Errorf("next policy version %s, want pv_0011", w.PolicyVersion.ID)
	}
	ok(t, home, nil, "group", "add", "--id", "g_pay", "--name", "支付项目", "--kind", "project")
	ok(t, home, nil, "group", "member", "add", "--id", "g_pay", "--contact", "c_li", "--role", "后端负责人")
	var about struct{ Candidates []struct{ ID string } }
	ok(t, home, &about, "contact", "find", "--about", "支付项目的后端负责人是谁")
	if len(about.Candidates) == 0 || about.Candidates[0].ID != "c_li" {
		t.Errorf("find --about after upgrade: %+v", about)
	}
	var v struct {
		SchemaVersion int `json:"schema_version"`
		PolicyFormat  int `json:"policy_format"`
	}
	ok(t, home, &v, "version")
	if v.SchemaVersion != 24 || v.PolicyFormat != 9 {
		t.Errorf("version after upgrade: %+v", v)
	}

	// Applying the v0.2.0 export (format 2) to a fresh store gives the same
	// policy as the upgrade did.
	fresh := initHome(t)
	if r := run(t, fresh, "policy", "apply", "--file", filepath.Join("testdata", "v0.2.0", "export-v0.2.0.yaml"), "--prune"); r.code != ExitOK {
		t.Fatalf("apply v0.2.0 export: %d %s", r.code, r.stderr)
	}
	if got := run(t, fresh, "policy", "export").stdout; canonV06(t, got) != canonV06(t, withoutAddedRules(t, r.stdout)) {
		t.Errorf("fresh apply of the v0.2.0 export differs from the upgraded store")
	}
}

// testdata/v0.3.0/a2h.db was written by a2h built from the v0.3.0 tag
// (c367779; schema 10, policy format 3):
//
//	a2h init --lang zh
//	a2h contact add --id c_zhang --name 张总 --role boss --identity email:zhang@example.com \
//	  --account lark:open_id=ou_example_zhang,name=张三 --familiarity familiar
//	a2h contact add --id c_li --name 李工 --role peer --title 后端负责人 --account lark:open_id=ou_example_li --responsibility 支付接口
//	a2h group add --id g_pay_chat --name 支付项目对接群 --kind chat
//	a2h group member add --id g_pay_chat --contact c_li --key
//	a2h sensitivity add --defaults
//	a2h brief get --to c_li --scenario bad_news
//	a2h policy export > testdata/v0.3.0/export-v0.3.0.yaml
//
// All data is synthetic.
func TestUpgradeFromV030(t *testing.T) {
	home := upgradedHome(t, "v0.3.0")
	before, err := os.ReadFile(filepath.Join("testdata", "v0.3.0", "export-v0.3.0.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	// The same export, plus the default rules opening added and the move of
	// work habits into packs.
	if r := run(t, home, "policy", "export"); r.code != ExitOK || canonV06(t, withoutAddedRules(t, r.stdout)) != canonV06(t, string(before)) {
		t.Fatalf("export after upgrade differs from the v0.3.0 export: %d %s", r.code, r.stderr)
	}
	var v struct {
		SchemaVersion int `json:"schema_version"`
	}
	ok(t, home, &v, "version")
	if v.SchemaVersion != 24 {
		t.Fatalf("schema after upgrade: %d", v.SchemaVersion)
	}
	// Setup runs on the upgraded store: the existing contacts are matched
	// (c_zhang by its Lark account), their values kept, and nothing of
	// theirs is marked as a guess.
	f := writeFile(t, "c.json", `{"version":1,"sources":["lark"],"people":[
 {"name":"张总","accounts":[{"platform":"lark","field":"open_id","value":"ou_example_zhang"}],"dm_count_in":40,"dm_count_out":30},
 {"name":"王五","accounts":[{"platform":"lark","field":"open_id","value":"ou_example_wang5"}],"department":"研发部","dm_count_in":3}],
 "me":{"department":"研发部"}}`)
	var imp setupImportOut
	ok(t, home, &imp, "setup", "import", "--file", f)
	if imp.Stats.Matched != 1 || imp.Plan.Guessed != 1 {
		t.Fatalf("import after upgrade: %+v %+v", imp.Stats, imp.Plan)
	}
	ok(t, home, nil, "setup", "apply")
	var c setupContactOut
	ok(t, home, &c, "contact", "get", "--id", "c_zhang")
	if c.Familiarity != "familiar" || c.Roles[0].Role != "boss" || !c.ConfirmedByUser {
		t.Fatalf("existing contact after setup: %+v", c)
	}
	var brief struct{ Warnings []string }
	ok(t, home, &brief, "brief", "get", "--to", "c_li")
	for _, w := range brief.Warnings {
		if strings.HasPrefix(w, "guessed_values") {
			t.Errorf("a contact setup did not touch is reported as guessed: %s", w)
		}
	}
}

var addedRuleIDs = map[string]bool{"no_insults": true, "no_denying_agent": true, "no_disclosure_above_clearance": true,
	"as_user_high_risk": true, "as_user_sounds_like_you": true, "as_user_no_agent_style": true}

// withoutAddedRules removes from an export the rules that opening an old
// database adds once (no_insults, no_denying_agent,
// no_disclosure_above_clearance), failing when one is missing.
func withoutAddedRules(t *testing.T, export string) string {
	t.Helper()
	lines := strings.Split(export, "\n")
	var out []string
	found := map[string]bool{}
	skip := false
	for _, l := range lines {
		if strings.HasPrefix(l, "  - id: ") || !strings.HasPrefix(l, "    ") {
			skip = false
		}
		if id, ok := strings.CutPrefix(l, "  - id: "); ok && addedRuleIDs[id] {
			found[id], skip = true, true
		}
		if !skip {
			out = append(out, l)
		}
	}
	if len(found) != len(addedRuleIDs) {
		t.Fatalf("the upgrade should add the default rules once; found %v", found)
	}
	return strings.Join(out, "\n")
}

// canonV06 turns an export into what it said before v0.7 moved work
// habits into packs: pack work's rules and knobs back at global, and
// without pack public_post and the audience layers the upgrade adds
// (channels without settings are no longer kept: v0.8). It compares old exports with upgraded stores.
func canonV06(t *testing.T, export string) string {
	t.Helper()
	pk, err := policy.Parse([]byte(export))
	if err != nil {
		t.Fatalf("parse export: %v\n%s", err, export)
	}
	p := pk.Policy
	p.Formats = nil // added by the v0.10 upgrade; unused until a layer picks one
	if work := p.Pack("work"); work != nil && work.Knobs != nil {
		if p.Knobs == nil {
			p.Knobs = &domain.Knobs{}
		}
		k := work.Knobs
		if k.Length != nil {
			p.Knobs.Length = k.Length
		}
		if k.Structure != nil {
			p.Knobs.Structure = k.Structure
		}
		if k.AskStyle != nil {
			p.Knobs.AskStyle = k.AskStyle
		}
		if k.Timing != nil && k.Timing.QuietHours != nil {
			if p.Knobs.Timing == nil {
				p.Knobs.Timing = &domain.Timing{}
			}
			p.Knobs.Timing.QuietHours = k.Timing.QuietHours
		}
	}
	var rules []domain.Rule
	for _, r := range p.Rules {
		switch r.Scope {
		case "pack:work":
			r.Scope = "global"
		case "pack:public_post":
			continue
		}
		rules = append(rules, r)
	}
	p.Rules, p.Packs, p.Audiences = rules, nil, nil
	p.Normalize()
	out, err := policy.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
