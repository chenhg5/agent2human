package domain

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestPlatformRegistry(t *testing.T) {
	seen := map[string]bool{}
	for i, p := range KnownPlatforms {
		if i > 0 && KnownPlatforms[i-1].ID >= p.ID {
			t.Errorf("Platforms not sorted by id at %s", p.ID)
		}
		if ValidatePlatformName(p.ID) != nil || CanonicalPlatform(p.ID) != p.ID || p.Name["en"] == "" || p.Name["zh"] == "" {
			t.Errorf("platform %q: bad id or missing name", p.ID)
		}
		ids := 0
		for _, fs := range p.Fields {
			if !fieldRE.MatchString(fs.Name) || Contains(accountKeys, fs.Name) {
				t.Errorf("%s.%s: bad field name", p.ID, fs.Name)
			}
			if fs.Desc["en"] == "" || fs.Desc["zh"] == "" {
				t.Errorf("%s.%s: description needs en and zh", p.ID, fs.Name)
			}
			if seen[p.ID+"."+fs.Name] {
				t.Errorf("%s.%s listed twice", p.ID, fs.Name)
			}
			seen[p.ID+"."+fs.Name] = true
			if fs.ID {
				ids++
			}
		}
		if ids == 0 {
			t.Errorf("%s has no identifier field", p.ID)
		}
	}
	for _, want := range []string{"lark", "slack", "wechat", "wecom", "dingtalk", "teams", "telegram", "whatsapp", "discord"} {
		if LookupPlatform(want) == nil {
			t.Errorf("platform %s missing", want)
		}
	}
	if CanonicalPlatform(" Feishu ") != "lark" || LookupPlatform("feishu").ID != "lark" {
		t.Error("feishu should be an alias of lark")
	}
}

func TestIsIDField(t *testing.T) {
	cases := []struct {
		platform, field string
		want            bool
	}{
		{"lark", "open_id", true},
		{"feishu", "union_id", true},
		{"lark", "name", false},
		{"wechat", "wxid", true}, // registry, not the _id rule
		{"wechat", "remark", false},
		{"wechat", "nickname", false},
		{"slack", "email", true},
		{"slack", "workspace", false},
		{"line", "id", true}, // unregistered platform: generic rule
		{"line", "user_id", true},
		{"line", "email", true},
		{"line", "phone", true},
		{"line", "display_name", false},
		{"line", "uid", false},
	}
	for _, c := range cases {
		if got := IsIDField(c.platform, c.field); got != c.want {
			t.Errorf("IsIDField(%s, %s) = %v, want %v", c.platform, c.field, got, c.want)
		}
	}
}

func TestNormalizeAccount(t *testing.T) {
	cases := []struct {
		name    string
		in      Account
		want    Account
		wantErr string
	}{
		{"alias and trim", Account{Platform: "Feishu", Fields: map[string]string{"open_id": " ou_1 ", "name": " 张三 "}},
			Account{Platform: "lark", Fields: map[string]string{"open_id": "ou_1", "name": "张三"}}, ""},
		{"email and phone", Account{Platform: "lark", Fields: map[string]string{"email": "Zhang@Corp.Example.com", "phone": "138 0000 0000"}},
			Account{Platform: "lark", Fields: map[string]string{"email": "zhang@corp.example.com", "phone": "+8613800000000"}}, ""},
		{"slack upper", Account{Platform: "slack", Fields: map[string]string{"user_id": "u0example1"}},
			Account{Platform: "slack", Fields: map[string]string{"user_id": "U0EXAMPLE1"}}, ""},
		{"descriptive may have spaces", Account{Platform: "wechat", Label: " 工作 ", Primary: true, Fields: map[string]string{"remark": "张总 示例科技", "wxid": "wxid_x"}},
			Account{Platform: "wechat", Label: "工作", Primary: true, Fields: map[string]string{"remark": "张总 示例科技", "wxid": "wxid_x"}}, ""},
		{"empty dropped", Account{Platform: "wechat", Fields: map[string]string{"remark": "", "wxid": "wxid_x"}},
			Account{Platform: "wechat", Fields: map[string]string{"wxid": "wxid_x"}}, ""},
		{"no platform", Account{Fields: map[string]string{"id": "1"}}, Account{}, "platform is required"},
		{"bad platform", Account{Platform: "We Chat", Fields: map[string]string{"id": "1"}}, Account{}, "has a space"},
		{"no fields", Account{Platform: "wechat"}, Account{}, "no fields"},
		{"id with space", Account{Platform: "wechat", Fields: map[string]string{"wxid": "wxid x"}}, Account{}, "wechat.wxid: must not contain spaces"},
		{"bad phone hides value", Account{Platform: "wechat", Fields: map[string]string{"phone": "0138000000"}}, Account{}, "country code"},
		{"reserved key", Account{Platform: "wechat", Fields: map[string]string{"primary": "x"}}, Account{}, "not a platform field"},
		{"bad field name", Account{Platform: "wechat", Fields: map[string]string{"Wx-ID": "x"}}, Account{}, "must be lowercase"},
	}
	for _, c := range cases {
		got, err := NormalizeAccount(c.in)
		if c.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Errorf("%s: err = %v, want %q", c.name, err, c.wantErr)
			}
			if err != nil && strings.Contains(err.Error(), "0138000000") {
				t.Errorf("%s: error repeats the value: %v", c.name, err)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %+v, %v; want %+v", c.name, got, err, c.want)
		}
	}
}

func TestParseAccountRefAndSpec(t *testing.T) {
	ref, err := ParseAccountRef("feishu.open_id=ou_example")
	if err != nil || ref != (AccountRef{"lark", "open_id", "ou_example"}) || ref.String() != "lark.open_id=ou_example" {
		t.Errorf("ref = %+v, %v", ref, err)
	}
	if ref, err := ParseAccountRef("lark.email=Zhang@Example.com"); err != nil || ref.Value != "zhang@example.com" {
		t.Errorf("email ref = %+v, %v", ref, err)
	}
	for _, bad := range []string{"lark.open_id", "open_id=ou_x", "lark.=x", "lark.open_id= "} {
		if _, err := ParseAccountRef(bad); err == nil || !strings.Contains(err.Error(), "platform.field=value") {
			t.Errorf("ParseAccountRef(%q) err = %v", bad, err)
		}
	}
	if _, err := ParseAccountRef("wechat.remark=张总"); err == nil || !strings.Contains(err.Error(), "descriptive") || !strings.Contains(err.Error(), "wxid") {
		t.Errorf("descriptive ref err = %v", err)
	}

	a, err := ParseAccountSpec("wechat:wxid=wxid_x, remark=张总,label=work,primary=true")
	want := Account{Platform: "wechat", Label: "work", Primary: true, Fields: map[string]string{"wxid": "wxid_x", "remark": "张总"}}
	if err != nil || !reflect.DeepEqual(a, want) {
		t.Errorf("spec = %+v, %v", a, err)
	}
	for _, bad := range []string{"wechat", "wechat:", ":wxid=x", "wechat:wxid", "wechat:primary=maybe"} {
		if _, err := ParseAccountSpec(bad); err == nil {
			t.Errorf("ParseAccountSpec(%q) should fail", bad)
		}
	}
}

func TestMaskField(t *testing.T) {
	cases := []struct{ platform, field, in, want string }{
		{"lark", "open_id", "ou_example", "ou_***le"},
		{"wechat", "wxid", "wxid_example", "wxi***le"},
		{"lark", "email", "zhang@example.com", "z***@example.com"},
		{"wechat", "phone", "+8613800000000", "+86138****0000"},
		{"slack", "user_id", "U01", "***"},
		{"wechat", "remark", "张总-示例科技", "张总-示例科技"},
	}
	for _, c := range cases {
		if got := MaskField(c.platform, c.field, c.in); got != c.want {
			t.Errorf("MaskField(%s.%s, %s) = %s, want %s", c.platform, c.field, c.in, got, c.want)
		}
	}
	if got := MaskValue("lark.open_id", "ou_example"); got != "ou_***le" {
		t.Errorf("MaskValue(lark.open_id) = %s", got)
	}
}

func TestAccountYAMLAndJSON(t *testing.T) {
	src := `
- id: c_zhang
  name: 张总
  accounts:
    - platform: wechat
      remark: 张总-示例科技
      wxid: wxid_example
      primary: true
    - platform: telegram
      user_id: 12345678
- id: c_li
  name: 李工
  accounts:
    lark: {open_id: ou_li, name: 李四}
`
	var cs []Contact
	if err := yaml.Unmarshal([]byte(src), &cs); err != nil {
		t.Fatal(err)
	}
	if len(cs[0].Accounts) != 2 || !cs[0].Accounts[0].Primary || cs[0].Accounts[1].Fields["user_id"] != "12345678" {
		t.Errorf("list form: %+v", cs[0].Accounts)
	}
	if len(cs[1].Accounts) != 1 || cs[1].Accounts[0].Platform != "lark" || cs[1].Accounts[0].Fields["open_id"] != "ou_li" {
		t.Errorf("map form: %+v", cs[1].Accounts)
	}

	out, err := yaml.Marshal(cs[0].Accounts[0])
	if err != nil {
		t.Fatal(err)
	}
	if want := "platform: wechat\nprimary: true\nwxid: wxid_example\nremark: 张总-示例科技\n"; string(out) != want {
		t.Errorf("yaml order:\n%s\nwant:\n%s", out, want)
	}
	raw, _ := json.Marshal(cs[0].Accounts[0])
	if want := `{"platform":"wechat","primary":true,"wxid":"wxid_example","remark":"张总-示例科技"}`; string(raw) != want {
		t.Errorf("json = %s", raw)
	}
	var back Account
	if err := json.Unmarshal(raw, &back); err != nil || !reflect.DeepEqual(back, cs[0].Accounts[0]) {
		t.Errorf("json round trip: %+v, %v", back, err)
	}

	bad := "accounts:\n  lark: {platform: slack, user_id: U1}\n"
	var c Contact
	if err := yaml.Unmarshal([]byte(bad), &c); err == nil || !strings.Contains(err.Error(), "says platform slack") {
		t.Errorf("mismatched map key: %v", err)
	}
	if err := yaml.Unmarshal([]byte("accounts:\n  - {platform: lark, open_id: [a]}\n"), &c); err == nil {
		t.Error("a list value should fail")
	}
}

func TestValidateAccounts(t *testing.T) {
	acc := func(platform, label string, primary bool, kv ...string) Account {
		a := Account{Platform: platform, Label: label, Primary: primary, Fields: map[string]string{}}
		for i := 0; i+1 < len(kv); i += 2 {
			a.Fields[kv[i]] = kv[i+1]
		}
		return a
	}
	p := &Policy{Contacts: []Contact{
		{ID: "c_zhang", Name: "张总", Accounts: Accounts{
			acc("wechat", "", true, "wxid", "wxid_z"),
			acc("wechat", "", false, "wxid", "wxid_z2"), // second wechat without label
			acc("lark", "", true, "open_id", "ou_z"),    // second primary
			acc("slack", "a", false, "user_id", "U1"),
			acc("slack", "a", false, "user_id", "U2"), // label twice
			acc("Bad Platform", "", false, "id", "1"),
		}},
		{ID: "c_li", Name: "李工", Accounts: Accounts{
			acc("feishu", "", false, "open_id", "ou_z"), // same id as 张总 via alias
			acc("wechat", "", false, "remark", "张总"),    // descriptive fields may repeat
		}},
	}}
	got := map[string]string{}
	for _, pr := range p.Validate() {
		got[pr.Path] = pr.Message
	}
	want := map[string]string{
		"contacts[0].accounts[1]":         "needs a label",
		"contacts[0].accounts[4].label":   "listed twice",
		"contacts[0].accounts[5]":         "has a space",
		"contacts[0].accounts":            "at most one account can be primary",
		"contacts[1].accounts[0].open_id": `also belongs to contact "c_zhang"`,
	}
	for path, msg := range want {
		if !strings.Contains(got[path], msg) {
			t.Errorf("%s: got %q, want %q", path, got[path], msg)
		}
	}
	if len(got) != len(want) {
		t.Errorf("problems: %v", got)
	}
	if strings.Contains(got["contacts[1].accounts[0].open_id"], "ou_z") && !strings.Contains(got["contacts[1].accounts[0].open_id"], "***") {
		t.Errorf("conflict message should mask the id: %s", got["contacts[1].accounts[0].open_id"])
	}

	ok := &Policy{Contacts: []Contact{{ID: "c_zhang", Name: "张总", Accounts: Accounts{
		acc("Feishu", "", false, "open_id", " ou_z ", "name", "张三"),
		acc("wechat", "work", true, "wxid", "wxid_z"),
		acc("wechat", "", false, "wxid", "wxid_z2"),
	}}}}
	if ps := ok.Validate(); len(ps) > 0 {
		t.Fatalf("valid policy: %v", ps)
	}
	ok.Normalize()
	as := ok.Contacts[0].Accounts
	if as[0].Platform != "lark" || as[0].Fields["open_id"] != "ou_z" || as[1].Key() != "wechat" || as[2].Key() != "wechat/work" {
		t.Errorf("normalized accounts: %+v", as)
	}
	if pref := ByPreference(as); pref[0].Key() != "wechat/work" || pref[1].Key() != "lark" {
		t.Errorf("ByPreference: %+v", pref)
	}
	if ok.AccountOwner(AccountRef{"lark", "open_id", "ou_z"}) != "c_zhang" || ok.AccountOwner(AccountRef{"lark", "name", "张三"}) != "" {
		t.Error("AccountOwner should match identifier fields only")
	}
}

func TestAccountConflictsAndMerge(t *testing.T) {
	p := &Policy{Contacts: []Contact{
		{ID: "a", Name: "A", Accounts: Accounts{{Platform: "wechat", Fields: map[string]string{"wxid": "wxid_1", "remark": "同名"}}}},
		{ID: "b", Name: "B", Accounts: Accounts{{Platform: "wechat", Fields: map[string]string{"wxid": "wxid_1", "remark": "同名"}}}},
	}}
	cs := p.IdentityConflicts()
	if len(cs) != 1 || cs[0].Identity.Kind != "wechat.wxid" || !reflect.DeepEqual(cs[0].Contacts, []string{"a", "b"}) {
		t.Errorf("conflicts = %+v", cs)
	}

	into := Contact{ID: "a", Name: "A", Accounts: Accounts{
		{Platform: "wechat", Primary: true, Fields: map[string]string{"wxid": "wxid_a", "remark": "A"}},
	}}
	from := Contact{ID: "b", Name: "A", Accounts: Accounts{
		{Platform: "wechat", Fields: map[string]string{"wxid": "wxid_b", "nickname": "小A"}},
		{Platform: "lark", Primary: true, Fields: map[string]string{"open_id": "ou_b"}},
	}}
	out, conflicts := MergeContacts(from, into)
	if len(out.Accounts) != 2 || out.Accounts[0].Platform != "lark" || out.Accounts[0].Primary {
		t.Errorf("merged accounts: %+v", out.Accounts)
	}
	w := out.Accounts[1]
	if w.Fields["wxid"] != "wxid_a" || w.Fields["nickname"] != "小A" || !w.Primary {
		t.Errorf("merged wechat: %+v", w)
	}
	if len(conflicts) != 1 || conflicts[0].Field != "accounts.wechat.wxid" || conflicts[0].Kept != "***" {
		t.Errorf("conflicts: %+v", conflicts)
	}
	if into.Accounts[0].Fields["nickname"] != "" {
		t.Error("merge must not modify its input")
	}
}

func TestMigrateLegacyIdentities(t *testing.T) {
	c := Contact{ID: "c", Name: "C",
		Identities: []Identity{
			{KindEmail, "c@example.com"},
			{KindLarkOpenID, "ou_1"}, {KindLarkUnionID, "on_1"},
			{KindLarkOpenID, "ou_2"},
			{KindSlackUserID, "U1"},
		},
		Accounts: Accounts{{Platform: "slack", Fields: map[string]string{"user_id": "U0", "name": "c"}}},
	}
	c.migrateLegacyIdentities()
	if !reflect.DeepEqual(c.Identities, []Identity{{KindEmail, "c@example.com"}}) {
		t.Errorf("identities kept: %v", c.Identities)
	}
	got := map[string]map[string]string{}
	for _, a := range c.Accounts {
		got[a.Key()] = a.Fields
	}
	want := map[string]map[string]string{
		"lark":                     {"open_id": "ou_1", "union_id": "on_1"},
		"lark/migrated_2":          {"open_id": "ou_2"},
		"slack":                    {"user_id": "U0", "name": "c"},
		"slack/migrated_user_id_2": {"user_id": "U1"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("accounts:\n got %v\nwant %v", got, want)
	}
}
