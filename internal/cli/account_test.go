package cli

import (
	"strings"
	"testing"
)

type reachOut struct {
	Platform string
	To       []struct {
		ID, Name, Honorific, Locale string
		PrimaryPlatform             string `json:"primary_platform"`
		Platforms                   []string
		Timezone                    string
		QuietHours                  string `json:"quiet_hours"`
		Accounts                    []map[string]any
	}
}

// accountHome has 张总 with a wechat (primary) and a lark account, and 李工
// with a lark account only.
func accountHome(t *testing.T) string {
	t.Helper()
	home := initHome(t)
	ok(t, home, nil, "contact", "add", "--id", "c_zhang", "--name", "张总", "--role", "boss", "--identity", "phone:13800000000")
	ok(t, home, nil, "contact", "account", "set", "--id", "c_zhang", "--platform", "feishu", "--field", "open_id=ou_zhang", "--field", "name=张三")
	ok(t, home, nil, "contact", "account", "set", "--id", "c_zhang", "--platform", "wechat", "--field", "wxid=wxid_zhang", "--field", "remark=张总-示例科技", "--primary")
	ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工", "--role", "peer", "--account", "lark:open_id=ou_li,name=李四")
	return home
}

func TestAccountSetAndRemove(t *testing.T) {
	home := accountHome(t)
	var c contactOut
	ok(t, home, &c, "contact", "get", "--id", "c_zhang")
	if len(c.Accounts) != 2 || c.Accounts[0].Platform != "lark" || c.Accounts[1].Platform != "wechat" || !c.Accounts[1].Primary {
		t.Fatalf("accounts: %+v", c.Accounts)
	}
	// contact get masks identifier fields, not descriptive ones.
	if w := c.Accounts[1]; w.Fields["wxid"] != "wxi***ng" || w.Fields["remark"] != "张总-示例科技" || strings.Join(w.Masked, ",") != "wxid" {
		t.Fatalf("masking: %+v", w)
	}
	ok(t, home, &c, "contact", "get", "--id", "c_zhang", "--reveal")
	if c.Accounts[1].Fields["wxid"] != "wxid_zhang" {
		t.Fatalf("--reveal: %+v", c.Accounts[1])
	}

	// set merges fields into the same account; an empty value removes one;
	// --primary moves the primary.
	var w writeOut
	ok(t, home, &w, "contact", "account", "set", "--id", "c_zhang", "--platform", "lark", "--field", "union_id=on_zhang", "--field", "name=", "--primary")
	if !w.Changed || w.PolicyVersion.Source != "cli:contact account set" {
		t.Fatalf("set: %+v", w)
	}
	c = contactOut{}
	ok(t, home, &c, "contact", "get", "--id", "c_zhang", "--reveal")
	lark := c.Accounts[0]
	if lark.Fields["open_id"] != "ou_zhang" || lark.Fields["union_id"] != "on_zhang" || lark.Fields["name"] != "" || !lark.Primary || c.Accounts[1].Primary {
		t.Fatalf("after set: %+v", c.Accounts)
	}
	// A second account on one platform needs a label.
	ok(t, home, nil, "contact", "account", "set", "--id", "c_zhang", "--platform", "wechat", "--label", "personal", "--field", "wechat_id=zhang_personal")
	ok(t, home, &c, "contact", "get", "--id", "c_zhang")
	if len(c.Accounts) != 3 || c.Accounts[2].Label != "personal" {
		t.Fatalf("labelled account: %+v", c.Accounts)
	}

	// Errors.
	cr := run(t, home, "contact", "account", "set", "--id", "c_li", "--platform", "wechat", "--field", "wxid=wxid_zhang")
	e := assertError(t, cr, ExitConflict, "identity_conflict")
	if !strings.Contains(e["message"].(string), "c_zhang") || strings.Contains(cr.stderr, "wxid_zhang") {
		t.Fatalf("conflict should name the owner and mask the id: %v", e)
	}
	assertError(t, run(t, home, "contact", "account", "set", "--id", "c_nobody", "--platform", "wechat", "--field", "wxid=x"), ExitNotFound, "contact_not_found")
	assertError(t, run(t, home, "contact", "account", "set", "--id", "c_li", "--platform", "wechat", "--field", "wxid"), ExitUsage, "invalid_flag_value")
	assertError(t, run(t, home, "contact", "account", "set", "--id", "c_li", "--platform", "wechat", "--field", "wxid=has space"), ExitUsage, "invalid_account")
	assertError(t, run(t, home, "contact", "account", "set", "--id", "c_li", "--platform", "wechat"), ExitUsage, "missing_flag")

	// Dry run writes nothing.
	r := run(t, home, "contact", "account", "set", "--id", "c_li", "--platform", "wechat", "--field", "wxid=wxid_li", "--dry-run")
	if r.code != ExitDryRun || !strings.Contains(r.stdout, "accounts") {
		t.Fatalf("set --dry-run: %d %s", r.code, r.stdout)
	}
	r = run(t, home, "contact", "account", "remove", "--id", "c_zhang", "--platform", "wechat", "--dry-run")
	if r.code != ExitDryRun {
		t.Fatalf("remove --dry-run: %d %s", r.code, r.stdout)
	}
	ok(t, home, &c, "contact", "get", "--id", "c_li")
	if len(c.Accounts) != 1 {
		t.Fatalf("dry run wrote: %+v", c.Accounts)
	}

	// remove takes the label into account.
	ok(t, home, &w, "contact", "account", "remove", "--id", "c_zhang", "--platform", "wechat", "--label", "personal")
	if !w.Changed || len(w.Contact.Accounts) != 2 {
		t.Fatalf("remove: %+v", w.Contact.Accounts)
	}
	e = assertError(t, run(t, home, "contact", "account", "remove", "--id", "c_zhang", "--platform", "slack"), ExitNotFound, "account_not_found")
	if !strings.Contains(e["suggestion"].(string), "lark, wechat") {
		t.Fatalf("suggestion should list the accounts: %v", e["suggestion"])
	}
}

func TestContactReach(t *testing.T) {
	home := accountHome(t)
	ok(t, home, nil, "contact", "update", "--id", "c_zhang", "--account", "wechat:nickname=老张")
	var r reachOut
	ok(t, home, &r, "contact", "reach", "--to", "c_zhang", "--platform", "wechat")
	if r.Platform != "wechat" || len(r.To) != 1 {
		t.Fatalf("reach: %+v", r)
	}
	z := r.To[0]
	// Unmasked, with the knobs that matter before sending.
	if len(z.Accounts) != 1 || z.Accounts[0]["wxid"] != "wxid_zhang" || z.Accounts[0]["remark"] != "张总-示例科技" || z.Accounts[0]["nickname"] != "老张" {
		t.Fatalf("wechat account: %+v", z.Accounts)
	}
	if z.PrimaryPlatform != "wechat" || strings.Join(z.Platforms, ",") != "wechat,lark" || z.QuietHours != "22:00-09:00" || z.Timezone != "Asia/Shanghai" || z.Locale != "zh-CN" {
		t.Fatalf("reach details: %+v", z)
	}

	// Without --platform: every account, the primary first; feishu is lark.
	ok(t, home, &r, "contact", "reach", "--to", "c_zhang")
	if len(r.To[0].Accounts) != 2 || r.To[0].Accounts[0]["platform"] != "wechat" || r.To[0].Accounts[1]["open_id"] != "ou_zhang" {
		t.Fatalf("all accounts: %+v", r.To[0].Accounts)
	}
	ok(t, home, &r, "contact", "reach", "--to", "c_zhang, c_li", "--platform", "feishu")
	if r.Platform != "lark" || len(r.To) != 2 || r.To[1].Accounts[0]["open_id"] != "ou_li" {
		t.Fatalf("two recipients on lark: %+v", r)
	}

	// No account on the platform: exit 3, listing what the contact has.
	e := assertError(t, run(t, home, "contact", "reach", "--to", "c_zhang,c_li", "--platform", "wechat"), ExitNotFound, "account_not_found")
	if !strings.Contains(e["suggestion"].(string), "lark") {
		t.Fatalf("suggestion should list c_li's platforms: %v", e)
	}
	if d := e["details"].(map[string]any); d["contact_id"] != "c_li" || canonJSON(d["platforms"]) != `["lark"]` {
		t.Fatalf("details: %v", d)
	}
	assertError(t, run(t, home, "contact", "reach", "--to", "c_nobody"), ExitNotFound, "contact_not_found")
	// honorific and primary_platform are always present, empty when unset.
	raw := run(t, home, "contact", "reach", "--to", "c_li").stdout
	if !strings.Contains(raw, `"honorific": ""`) || !strings.Contains(raw, `"primary_platform": ""`) {
		t.Fatalf("empty honorific and primary_platform should still be present:\n%s", raw)
	}
	assertError(t, run(t, home, "contact", "reach"), ExitUsage, "missing_flag")
}

func TestContactFindByAccount(t *testing.T) {
	home := accountHome(t)
	var found []struct {
		ID      string
		Reasons []string
	}
	ok(t, home, &found, "contact", "find", "--account", "feishu.open_id=ou_li")
	if len(found) != 1 || found[0].ID != "c_li" || found[0].Reasons[0] != "account lark.open_id matches" {
		t.Fatalf("find --account: %+v", found)
	}
	ok(t, home, &found, "contact", "find", "--account", "wechat.wxid=wxid_nobody")
	if len(found) != 0 {
		t.Fatalf("unknown account should find nothing: %+v", found)
	}
	// --query also searches descriptive account fields (remark, nickname, ...).
	ok(t, home, &found, "contact", "find", "--query", "示例科技")
	if len(found) != 1 || found[0].ID != "c_zhang" || !strings.Contains(strings.Join(found[0].Reasons, ";"), "wechat.remark") {
		t.Fatalf("find --query remark: %+v", found)
	}
	// Criteria combine.
	ok(t, home, &found, "contact", "find", "--account", "lark.open_id=ou_zhang", "--role", "peer")
	if len(found) != 0 {
		t.Fatalf("--account with a non-matching --role: %+v", found)
	}
	e := assertError(t, run(t, home, "contact", "find", "--account", "wechat.remark=张总"), ExitUsage, "invalid_account")
	if !strings.Contains(e["message"].(string), "descriptive") {
		t.Fatalf("descriptive field: %v", e)
	}
	r := run(t, home, "contact", "find", "--account", "lark.open_id=ou_secret_value")
	if strings.Contains(r.stderr, "ou_secret") {
		t.Fatal("never echo the identifier")
	}
	nr := run(t, home, "contact", "find", "--account", "nonsense")
	assertError(t, nr, ExitUsage, "invalid_account")
	if strings.Contains(nr.stderr, "nonsense") {
		t.Fatalf("argv should be masked: %s", nr.stderr)
	}
}

func TestAccountFlagsAndDeprecatedKinds(t *testing.T) {
	home := initHome(t)
	var w writeOut
	ok(t, home, &w, "contact", "add", "--id", "c_wang", "--name", "王五", "--role", "peer",
		"--account", "wechat:wxid=wxid_wang,remark=王五,primary=true", "--account", "slack:user_id=u0wang,label=client")
	if len(w.Contact.Accounts) != 2 || w.Contact.Accounts[0].Platform != "slack" || w.Contact.Accounts[0].Label != "client" || !w.Contact.Accounts[1].Primary {
		t.Fatalf("add --account: %+v", w.Contact.Accounts)
	}
	assertError(t, run(t, home, "contact", "add", "--id", "c_x", "--name", "X", "--account", "wechat"), ExitUsage, "invalid_account")
	assertError(t, run(t, home, "contact", "add", "--id", "c_x", "--name", "X", "--account", "wechat:wxid=wxid_wang"), ExitConflict, "identity_conflict")

	// The v0.1 identity kinds still work, become accounts, and warn.
	var res struct {
		Warnings []string
		Contact  contactOut
	}
	ok(t, home, &res, "contact", "link", "--id", "c_wang", "--identity", "lark_open_id:ou_wang")
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "deprecated") || !strings.Contains(res.Warnings[0], "--account lark:open_id=") {
		t.Fatalf("link warning: %+v", res.Warnings)
	}
	if got := identities(&res.Contact); !strings.Contains(got, "lark.open_id:") {
		t.Fatalf("legacy kind became an account: %s", got)
	}
	var found []struct{ ID string }
	ok(t, home, &found, "contact", "find", "--account", "lark.open_id=ou_wang")
	if len(found) != 1 || found[0].ID != "c_wang" {
		t.Fatalf("find the legacy-linked account: %+v", found)
	}
	ok(t, home, &res, "contact", "unlink", "--id", "c_wang", "--identity", "lark_open_id:ou_wang")
	if len(res.Warnings) != 1 || strings.Contains(identities(&res.Contact), "lark") {
		t.Fatalf("unlink legacy: %+v", res)
	}
	r := run(t, home, "contact", "add", "--id", "c_zhao", "--name", "赵六", "--identity", "slack_user_id:U0ZHAO")
	if r.code != ExitOK || !strings.Contains(r.stdout, "deprecated") {
		t.Fatalf("add with a legacy kind: %d %s", r.code, r.stdout)
	}
	// Plain kinds give no warning.
	res.Warnings = nil
	ok(t, home, &res, "contact", "link", "--id", "c_wang", "--identity", "email:wang@example.com")
	if len(res.Warnings) != 0 {
		t.Fatalf("unexpected warning: %v", res.Warnings)
	}
}

func TestPlatformList(t *testing.T) {
	home := initHome(t)
	var ps []struct {
		ID       string
		Aliases  []string
		Name     string
		IDFields []struct{ Name, Description string } `json:"id_fields"`
		Fields   []struct{ Name, Description string } `json:"descriptive_fields"`
	}
	ok(t, home, &ps, "platform", "list")
	byID := map[string]int{}
	for i, p := range ps {
		byID[p.ID] = i
	}
	w, has := byID["wechat"]
	if !has || ps[w].Name != "微信" || ps[w].IDFields[0].Name != "wxid" {
		t.Fatalf("platform list (zh default): %+v", ps)
	}
	ok(t, home, &ps, "platform", "list", "--lang", "en")
	if ps[byID["wechat"]].Name != "WeChat" || ps[byID["lark"]].Aliases[0] != "feishu" {
		t.Fatalf("platform list --lang en: %+v", ps[byID["wechat"]])
	}
	assertError(t, run(t, home, "platform", "list", "--lang", "fr"), ExitUsage, "invalid_language")
}

func TestBriefChannelReach(t *testing.T) {
	home := accountHome(t)
	pack := writeFile(t, "ch.yaml", "version: 2\nchannels:\n  - {id: wechat, name: 微信}\n  - {id: email, name: 邮件}\n")
	ok(t, home, nil, "policy", "apply", "--file", pack)
	var b struct {
		To []struct {
			ID    string
			Reach []map[string]any
		}
	}
	ok(t, home, &b, "brief", "get", "--to", "c_zhang", "--scenario", "push_back", "--channel", "wechat")
	if len(b.To) != 1 || len(b.To[0].Reach) != 1 || b.To[0].Reach[0]["wxid"] != "wxid_zhang" {
		t.Fatalf("brief reach on wechat: %+v", b.To)
	}
	r := run(t, home, "brief", "get", "--to", "c_zhang", "--scenario", "push_back", "--channel", "email")
	if strings.Contains(r.stdout, `"reach"`) {
		t.Fatalf("no reach for a channel that is not a platform the contact uses: %s", r.stdout)
	}
}
