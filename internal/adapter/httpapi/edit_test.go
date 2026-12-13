package httpapi

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/chenhg5/agent2human/internal/adapter/judge/command"
	_ "github.com/chenhg5/agent2human/internal/adapter/judge/decision"
	_ "github.com/chenhg5/agent2human/internal/adapter/judge/llm"
	_ "github.com/chenhg5/agent2human/internal/adapter/judge/typesafe"
	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/domain"
)

// Every v0.5 write needs the session cookie and the UI's Origin.
func TestEditRoutesNeedSessionAndOrigin(t *testing.T) {
	entry, base, _ := startTestServer(t)
	writes := []struct{ method, path, body string }{
		{"POST", "/api/rules", `{"scope":"global","text":"x","kind":"should"}`},
		{"PATCH", "/api/rules/no_blame", `{"text":"x"}`},
		{"DELETE", "/api/rules/no_blame", ""},
		{"PATCH", "/api/layers/global/knobs", `{"formality":3}`},
		{"POST", "/api/people/c_li/rules/boss_no_emoji/off", ""},
		{"DELETE", "/api/people/c_li/rules/boss_no_emoji/off", ""},
		{"POST", "/api/voice", `{"to":"c_li","original":"a","text":"b"}`},
		{"POST", "/api/formats", `{"id":"x","name":"X","slots":[]}`},
		{"PATCH", "/api/formats/plain", `{"name":"y"}`},
		{"DELETE", "/api/formats/plain", ""},
		{"POST", "/api/formats/plain/copy", `{"to":"z"}`},
		{"PATCH", "/api/voice/vc_0001", `{"kind":"content"}`},
		{"DELETE", "/api/voice/vc_0001", ""},
		{"DELETE", "/api/voice?contact=c_li&confirm=1", ""},
		{"POST", "/api/tags", `{"name":"x"}`},
		{"PATCH", "/api/tags/后端", `{"name":"y"}`},
		{"DELETE", "/api/tags/后端", ""},
		{"POST", "/api/contacts", `{"name":"赵六"}`},
		{"DELETE", "/api/contacts/c_li", ""},
		{"PUT", "/api/contacts/c_li/accounts/lark", `{"fields":{"name":"x"}}`},
		{"DELETE", "/api/contacts/c_li/accounts/lark", ""},
		{"POST", "/api/contacts/batch", `{"ids":["c_li"],"add_tags":["x"]}`},
		{"POST", "/api/groups", `{"name":"x","kind":"team"}`},
		{"PATCH", "/api/groups/g_pay", `{"name":"x"}`},
		{"DELETE", "/api/groups/g_pay", ""},
		{"PUT", "/api/groups/g_pay/members/c_li", `{}`},
		{"DELETE", "/api/groups/g_pay/members/c_li", ""},
		{"PUT", "/api/groups/g_pay_chat/accounts/lark", `{"fields":{"name":"x"}}`},
		{"DELETE", "/api/groups/g_pay_chat/accounts/lark", ""},
		{"PUT", "/api/judge", `{"type":"command","command":["/bin/true"]}`},
		{"DELETE", "/api/judge", ""},
		{"POST", "/api/judge/test", ""},
	}
	anon := testClient(t)
	for _, w := range writes {
		do(t, anon, w.method, base+pathEscape(w.path), base, "", w.body, http.StatusUnauthorized)
	}
	client := testClient(t)
	signInTest(t, client, entry, base, base, http.StatusSeeOther)
	for _, w := range writes {
		do(t, client, w.method, base+pathEscape(w.path), "", "", w.body, http.StatusForbidden)
		do(t, client, w.method, base+pathEscape(w.path), "https://elsewhere.example", "", w.body, http.StatusForbidden)
	}
	for _, path := range []string{"/api/people/c_li/rules", "/api/scopes/role:boss/members", "/api/tags", "/api/rules", "/api/judge"} {
		do(t, anon, "GET", base+path, "", "", "", http.StatusUnauthorized)
	}
}

func pathEscape(p string) string {
	p, query, hasQuery := strings.Cut(p, "?")
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	if hasQuery {
		return strings.Join(parts, "/") + "?" + query
	}
	return strings.Join(parts, "/")
}

type ruleOut struct {
	Rule struct {
		ID, Scope, Text, Kind, Why string
		AutoCheck                  bool `json:"auto_check"`
		CanTurnOff                 bool `json:"can_turn_off"`
		Affects                    int
		Source                     struct{ Layer, ID, Name string }
	}
	DryRun bool `json:"dry_run"`
}

func TestRuleUpdateCheckAPI(t *testing.T) {
	entry, base, _ := startTestServer(t)
	c := testClient(t)
	signInTest(t, c, entry, base, base, http.StatusSeeOther)
	call := func(method, path, body string, status int) string {
		t.Helper()
		_, got := do(t, c, method, base+path, base, "", body, status)
		return got
	}
	var out struct {
		Rule struct {
			ID        string
			AutoCheck bool `json:"auto_check"`
			Check     map[string]any
		}
		Changes []app.Change
		DryRun  bool `json:"dry_run"`
	}
	json.Unmarshal([]byte(call("POST", "/api/rules", `{"scope":"global","text":"Keep it concise","kind":"must"}`, 200)), &out)
	path := "/api/rules/" + out.Rule.ID
	json.Unmarshal([]byte(call("PATCH", path+"?dry_run=1", `{"check":{"type":"max_chars","value":280}}`, 200)), &out)
	if !out.DryRun || !out.Rule.AutoCheck {
		t.Fatalf("dry run: %+v", out)
	}
	json.Unmarshal([]byte(call("PATCH", path, `{"check":{"type":"max_chars","value":280}}`, 200)), &out)
	if !out.Rule.AutoCheck || out.Rule.Check["type"] != "max_chars" || out.Rule.Check["value"] != float64(280) || len(out.Changes) != 1 || !domain.Contains(out.Changes[0].Fields, "check") {
		t.Fatalf("set check: %+v", out)
	}
	// Omitted check preserves the explicit check when text has no inference.
	json.Unmarshal([]byte(call("PATCH", path, `{"text":"Keep it clear"}`, 200)), &out)
	if !out.Rule.AutoCheck {
		t.Fatalf("omitted check: %+v", out)
	}
	json.Unmarshal([]byte(call("PATCH", path, `{"text":"At most 3 lines","check":{"type":"question_max","value":2}}`, 200)), &out)
	if !out.Rule.AutoCheck {
		t.Fatalf("text and explicit check: %+v", out)
	}
	if b := call("PATCH", path, `{"check":{"type":"unknown"}}`, 400); !strings.Contains(b, "invalid_check") {
		t.Fatalf("invalid check: %s", b)
	}
	removed := call("PATCH", path, `{"check":null}`, 200)
	json.Unmarshal([]byte(removed), &out)
	if out.Rule.AutoCheck || len(out.Changes) != 1 || !domain.Contains(out.Changes[0].Fields, "check") {
		t.Fatalf("remove check without confirm: %+v", out)
	}
	var gone struct {
		Rule struct{ Check map[string]any }
	}
	json.Unmarshal([]byte(removed), &gone)
	if gone.Rule.Check != nil {
		t.Fatalf("removed check still in rule view: %+v", gone.Rule.Check)
	}
}

func TestRulesTagsAndPersonRules(t *testing.T) {
	entry, base, _ := startTestServer(t)
	c := testClient(t)
	signInTest(t, c, entry, base, base, http.StatusSeeOther)
	post := func(method, path, body string, status int) string {
		t.Helper()
		_, b := do(t, c, method, base+pathEscape(path), base, "", body, status)
		return b
	}

	// A tag: create, then rules and settings hang on it.
	post("POST", "/api/tags", `{"name":"大客户","description":"最大的五个客户"}`, 200)
	post("POST", "/api/tags", `{"name":"大客户"}`, 409)
	post("POST", "/api/tags", `{"name":"a:b"}`, 400)
	post("POST", "/api/contacts/batch", `{"ids":["c_zhang","c_li"],"add_tags":["大客户"]}`, 200)

	var r ruleOut
	json.Unmarshal([]byte(post("POST", "/api/rules", `{"scope":"tag:大客户","text":"一个工作日内回复","kind":"should","why":"他们升级很快"}`, 200)), &r)
	if r.Rule.ID == "" || r.Rule.Kind != "should" || r.Rule.Affects != 2 || r.Rule.Source.Layer != "tag" || !r.Rule.CanTurnOff || r.Rule.Why != "他们升级很快" {
		t.Fatalf("rule add: %+v", r)
	}
	tagRule := r.Rule.ID
	post("POST", "/api/rules", `{"scope":"tag:大客户","text":"一个工作日内回复。","kind":"must"}`, 409)
	post("POST", "/api/rules", `{"scope":"tag:没有这个","text":"x","kind":"should"}`, 404)
	post("POST", "/api/rules", `{"scope":"global","text":"x","kind":"sometimes"}`, 400)
	post("POST", "/api/rules", `{"scope":"global","text":"","kind":"should"}`, 400)

	json.Unmarshal([]byte(post("POST", "/api/rules", `{"scope":"tag:大客户","text":"不要说“保证”","kind":"avoid"}`, 200)), &r)
	if !r.Rule.AutoCheck {
		t.Fatalf("quoted words should become a check: %+v", r)
	}
	json.Unmarshal([]byte(post("POST", "/api/rules", `{"scope":"contact:c_zhang","text":"预算相关先给我看","kind":"approve"}`, 200)), &r)
	if r.Rule.Kind != "approve" || !r.Rule.CanTurnOff || r.Rule.Affects != 1 {
		t.Fatalf("approve rule: %+v", r)
	}
	onlyZhang := r.Rule.ID

	// Dry run changes nothing.
	json.Unmarshal([]byte(post("PATCH", "/api/rules/"+tagRule+"?dry_run=1", `{"kind":"avoid"}`, 200)), &r)
	if !r.DryRun || r.Rule.Kind != "avoid" {
		t.Fatalf("dry run: %+v", r)
	}
	json.Unmarshal([]byte(post("PATCH", "/api/rules/"+tagRule, `{"text":"两个工作日内回复"}`, 200)), &r)
	if r.Rule.Kind != "should" || r.Rule.Text != "两个工作日内回复" {
		t.Fatalf("update: %+v", r)
	}

	// The tag turns a role rule off for its members (overridden); c_zhang
	// turns the tag rule off for himself (off).
	post("PATCH", "/api/layers/tag:大客户/knobs", `{"formality":5,"emoji":"none"}`, 200)
	post("PATCH", "/api/layers/tag:大客户/knobs", `{"formality":"high"}`, 400)
	post("PATCH", "/api/layers/role:nobody/knobs", `{"formality":2}`, 404)
	post("POST", "/api/people/c_zhang/rules/"+tagRule+"/off", "", 200)
	post("POST", "/api/people/c_zhang/rules/"+onlyZhang+"/off", "", 400)
	// A must (here approve) rule: dry run first warns, the real call needs confirm.
	if b := post("POST", "/api/people/c_zhang/rules/boss_approval/off", "", 400); !strings.Contains(b, "confirmation_required") {
		t.Fatalf("must off without confirm: %s", b)
	}
	if b := post("POST", "/api/people/c_zhang/rules/boss_approval/off?dry_run=1", "", 200); !strings.Contains(b, "这条是一定要遵守的，关掉后 agent 给 TA 写的东西不会再检查这一点") || !strings.Contains(b, `"dry_run":true`) {
		t.Fatalf("must off dry run: %s", b)
	}
	post("POST", "/api/people/c_zhang/rules/boss_approval/off?confirm=1", "", 200)
	post("DELETE", "/api/people/c_zhang/rules/boss_approval/off", "", 200)

	// Ghostwriting without review: the dry run says what happens and lists
	// the approve rules still on the person; the real change needs confirm.
	if b := post("PATCH", "/api/contacts/c_zhang", `{"identity_mode":"as_user_direct"}`, 400); !strings.Contains(b, "confirmation_required") {
		t.Fatalf("as_user_direct without confirm: %s", b)
	}
	if b := post("PATCH", "/api/contacts/c_zhang?dry_run=1", `{"identity_mode":"as_user_direct"}`, 200); !strings.Contains(b, "不经你过目") || !strings.Contains(b, `"still_approve"`) || !strings.Contains(b, "boss_approval") {
		t.Fatalf("as_user_direct dry run: %s", b)
	}
	var dr struct {
		Warnings     []string
		StillApprove []struct {
			Person, Kind, Text string
			RuleID             string `json:"rule_id"`
			Source             struct{ Layer, ID, Name string }
		} `json:"still_approve"`
	}
	json.Unmarshal([]byte(post("PATCH", "/api/contacts/c_zhang?dry_run=1", `{"identity_mode":"as_user_direct"}`, 200)), &dr)
	if len(dr.StillApprove) == 0 || dr.StillApprove[0].RuleID != "boss_approval" || dr.StillApprove[0].Kind != "approve" || dr.StillApprove[0].Source.Layer != "role" || dr.StillApprove[0].Person != "c_zhang" || len(dr.Warnings) == 0 {
		t.Fatalf("structured still_approve: %+v", dr)
	}
	post("PATCH", "/api/contacts/c_zhang?confirm=1", `{"identity_mode":"as_user_direct"}`, 200)
	post("PATCH", "/api/contacts/c_zhang", `{"identity_mode":"agent"}`, 200)

	// Restoring a removed default rule.
	post("DELETE", "/api/rules/no_insults", "", 200)
	if b := post("GET", "/api/rules/defaults?missing=1", "", 200); !strings.Contains(b, `"no_insults"`) {
		t.Fatalf("missing defaults: %s", b)
	}
	if b := post("POST", "/api/rules/restore", `{"id":"no_insults"}`, 200); !strings.Contains(b, `"auto_check":true`) {
		t.Fatalf("restore: %s", b)
	}
	if b := post("GET", "/api/rules/defaults?missing=1", "", 200); strings.TrimSpace(b) != "[]" {
		t.Fatalf("missing after restore: %s", b)
	}
	post("POST", "/api/rules/restore", `{"id":"no_insults"}`, 409)
	post("POST", "/api/people/c_wang/rules/"+tagRule+"/off", "", 400)

	var pr struct {
		Person  struct{ ID string }
		Sources []struct {
			Source  struct{ Layer, ID string }
			Affects int
		}
		Rules []struct {
			Rule   struct{ ID, Kind string }
			Status string
			By     *struct{ Layer, ID string }
			OnlyIn *struct{ Layer, ID string } `json:"only_in"`
		}
		Knobs []struct {
			Path       string
			Value      any
			Source     struct{ Layer, ID string }
			Overridden []struct {
				Value  any
				Source struct{ Layer string }
			}
		}
	}
	json.Unmarshal([]byte(post("GET", "/api/people/c_zhang/rules", "", 200)), &pr)
	status := map[string]string{}
	for _, x := range pr.Rules {
		status[x.Rule.ID] = x.Status
	}
	if status[tagRule] != "off" || status[onlyZhang] != "active" || status["boss_no_emoji"] != "active" || status["no_denying_agent"] != "active" {
		t.Fatalf("c_zhang rules: %v", status)
	}
	var layers []string
	for _, s := range pr.Sources {
		layers = append(layers, s.Source.Layer+":"+s.Source.ID)
	}
	if got := strings.Join(layers, ","); !strings.Contains(got, "role:boss,") || !strings.Contains(got, "tag:大客户,") || !strings.HasSuffix(got, "contact:c_zhang") {
		t.Fatalf("sources: %s", got)
	}
	var formality string
	for _, k := range pr.Knobs {
		if k.Path == "formality" {
			formality = k.Source.Layer
			if len(k.Overridden) == 0 {
				t.Fatalf("formality should override wider layers: %+v", k)
			}
		}
	}
	if formality != "tag" {
		t.Fatalf("formality from %q", formality)
	}

	// A narrower shared layer turning a rule off reads as overridden.
	post("PATCH", "/api/layers/tag:大客户/knobs", `{"formality":null}`, 200)

	// Members and tags.
	var m struct {
		Count   int
		Members []struct{ ID string }
	}
	json.Unmarshal([]byte(post("GET", "/api/scopes/tag:大客户/members", "", 200)), &m)
	if m.Count != 2 {
		t.Fatalf("members: %+v", m)
	}
	post("GET", "/api/scopes/role:nobody/members", "", 404)
	post("PATCH", "/api/tags/大客户", `{"name":"后端"}`, 409)
	post("PATCH", "/api/tags/大客户", `{"name":"重点客户"}`, 200)
	var tags []struct {
		Name           string
		Members, Rules int
		Knobs          bool
	}
	json.Unmarshal([]byte(post("GET", "/api/tags", "", 200)), &tags)
	found := false
	for _, tg := range tags {
		if tg.Name == "重点客户" {
			found = tg.Members == 2 && tg.Rules == 2 && tg.Knobs
		}
		if tg.Name == "大客户" {
			t.Fatal("old tag name still listed")
		}
	}
	if !found {
		t.Fatalf("renamed tag: %+v", tags)
	}
	var rm struct {
		Untagged     []struct{ ID string }
		RulesRemoved []string `json:"rules_removed"`
		DryRun       bool     `json:"dry_run"`
	}
	json.Unmarshal([]byte(post("DELETE", "/api/tags/重点客户?dry_run=1", "", 200)), &rm)
	if !rm.DryRun || len(rm.Untagged) != 2 || len(rm.RulesRemoved) != 2 {
		t.Fatalf("tag remove preview: %+v", rm)
	}
	post("DELETE", "/api/tags/重点客户", "", 200)
	json.Unmarshal([]byte(post("GET", "/api/people/c_zhang/rules", "", 200)), &pr)
	for _, x := range pr.Rules {
		if x.Rule.ID == tagRule {
			t.Fatal("tag rule survived the tag")
		}
	}
	post("DELETE", "/api/rules/"+onlyZhang, "", 200)
	post("DELETE", "/api/rules/"+onlyZhang, "", 404)
}

func TestContactAndGroupWrites(t *testing.T) {
	entry, base, _ := startTestServer(t)
	c := testClient(t)
	signInTest(t, c, entry, base, base, http.StatusSeeOther)
	post := func(method, path, body string, status int) string {
		t.Helper()
		_, b := do(t, c, method, base+pathEscape(path), base, "", body, status)
		return b
	}
	var cr struct {
		Contact struct {
			ID, Name string
			Tags     []string
			Accounts []struct {
				Platform string
				Fields   map[string]string
			}
			Knobs struct{ Honorific string }
		}
	}
	body := post("POST", "/api/contacts", `{"name":"赵六","honorific":"赵总","roles":["peer"],"tags":["后端"],"accounts":[{"platform":"lark","fields":{"open_id":"ou_example_zhao6","name":"赵六"}}]}`, 200)
	json.Unmarshal([]byte(body), &cr)
	if cr.Contact.ID != "c_zhao" || cr.Contact.Knobs.Honorific != "赵总" || len(cr.Contact.Accounts) != 1 || cr.Contact.Accounts[0].Fields["open_id"] == "ou_example_zhao6" {
		t.Fatalf("contact create: %s", body)
	}
	if strings.Contains(body, "ou_example_zhao6") {
		t.Fatal("account id leaked")
	}
	post("POST", "/api/contacts", `{"name":" "}`, 400)
	post("POST", "/api/contacts", `{"name":"x","roles":["ceo"]}`, 404)
	post("POST", "/api/contacts", `{"name":"x","id":"c_li"}`, 409)
	post("PUT", "/api/contacts/c_zhao/accounts/wechat", `{"fields":{"wxid":"wxid_example_zhao6"}}`, 200)
	post("DELETE", "/api/contacts/c_zhao/accounts/wechat", "", 200)
	post("DELETE", "/api/contacts/c_zhao/accounts/wechat", "", 404)
	post("PATCH", "/api/contacts/c_zhao", `{"tags":["支付"],"roles":["peer","report"],"primary_role":"report","honorific":""}`, 200)

	var batch struct{ Updated []struct{ ID string } }
	json.Unmarshal([]byte(post("POST", "/api/contacts/batch", `{"ids":["c_zhao","c_li"],"add_tags":["新项目"],"remove_tags":["支付"]}`, 200)), &batch)
	if len(batch.Updated) != 2 {
		t.Fatalf("batch: %+v", batch)
	}
	post("POST", "/api/contacts/batch", `{"ids":["c_nobody"],"add_tags":["x"]}`, 404)

	var gr struct {
		Group struct {
			ID      string
			Members []struct{ Contact string }
		}
	}
	json.Unmarshal([]byte(post("POST", "/api/groups", `{"name":"Weekly sync","kind":"team"}`, 200)), &gr)
	if gr.Group.ID != "g_weekly_sync" {
		t.Fatalf("group create: %+v", gr)
	}
	post("PUT", "/api/groups/g_weekly_sync/members/c_zhao", `{"role":"主持","key":true}`, 200)
	json.Unmarshal([]byte(post("PATCH", "/api/groups/g_weekly_sync", `{"purpose":"每周同步"}`, 200)), &gr)
	if len(gr.Group.Members) != 1 {
		t.Fatalf("members: %+v", gr)
	}
	post("POST", "/api/rules", `{"scope":"group:g_weekly_sync","text":"先说结论","kind":"should"}`, 200)
	var pr struct {
		Rules []struct {
			Rule   struct{ Scope string }
			OnlyIn *struct{ ID string } `json:"only_in"`
		}
	}
	json.Unmarshal([]byte(post("GET", "/api/people/c_zhao/rules", "", 200)), &pr)
	inGroup := false
	for _, x := range pr.Rules {
		inGroup = inGroup || (x.Rule.Scope == "group:g_weekly_sync" && x.OnlyIn != nil && x.OnlyIn.ID == "g_weekly_sync")
	}
	if !inGroup {
		t.Fatalf("group rule should show as only_in: %+v", pr)
	}
	post("DELETE", "/api/groups/g_weekly_sync/members/c_zhao", "", 200)
	var gdel struct {
		RulesRemoved []string `json:"rules_removed"`
	}
	json.Unmarshal([]byte(post("DELETE", "/api/groups/g_weekly_sync", "", 200)), &gdel)
	if len(gdel.RulesRemoved) != 1 {
		t.Fatalf("group delete: %+v", gdel)
	}

	post("POST", "/api/rules", `{"scope":"contact:c_zhao","text":"别催","kind":"avoid"}`, 200)
	var del struct {
		RulesRemoved []string `json:"rules_removed"`
		DryRun       bool     `json:"dry_run"`
	}
	json.Unmarshal([]byte(post("DELETE", "/api/contacts/c_zhao?dry_run=1", "", 200)), &del)
	if !del.DryRun || len(del.RulesRemoved) != 1 {
		t.Fatalf("contact delete preview: %+v", del)
	}
	post("GET", "/api/contacts/c_zhao", "", 200)
	post("DELETE", "/api/contacts/c_zhao", "", 200)
	post("GET", "/api/contacts/c_zhao", "", 404)
}

func TestImplicitTagSurvivesBatchAndDelete(t *testing.T) {
	entry, base, _ := startTestServer(t)
	c := testClient(t)
	signInTest(t, c, entry, base, base, http.StatusSeeOther)
	call := func(method, path, body string, status int) string {
		t.Helper()
		_, b := do(t, c, method, base+pathEscape(path), base, "", body, status)
		return b
	}
	// 后端 lives only on c_li in the example pack.
	call("POST", "/api/rules", `{"scope":"tag:后端","text":"尽量别说「绝对没问题」","kind":"avoid"}`, 200)
	call("POST", "/api/contacts/batch?dry_run=1", `{"ids":["c_li"],"remove_tags":["后端"]}`, 200)
	call("POST", "/api/contacts/batch", `{"ids":["c_li"],"remove_tags":["后端"]}`, 200)
	call("POST", "/api/contacts/batch", `{"ids":["c_li"],"add_tags":["后端"]}`, 200)
	call("DELETE", "/api/contacts/c_li?dry_run=1", "", 200)
	call("DELETE", "/api/contacts/c_li", "", 200)
	var tags []struct {
		Name           string
		Members, Rules int
	}
	json.Unmarshal([]byte(call("GET", "/api/tags", "", 200)), &tags)
	for _, tg := range tags {
		if tg.Name == "后端" {
			if tg.Members != 0 || tg.Rules != 1 {
				t.Fatalf("后端: %+v", tg)
			}
			return
		}
	}
	t.Fatalf("tag 后端 disappeared: %+v", tags)
}

func TestJudgeSettingsEndpoints(t *testing.T) {
	entry, base, _ := startTestServer(t)
	c := testClient(t)
	signInTest(t, c, entry, base, base, http.StatusSeeOther)
	_, body := do(t, c, "GET", base+"/api/judge", "", "", "", 200)
	if !strings.Contains(body, `"configured":false`) || !strings.Contains(body, `"command"`) {
		t.Fatalf("empty judge: %s", body)
	}
	do(t, c, "PUT", base+"/api/judge", base, "", `{"type":"llm","provider":"openai","model":"m","key_env":"sk-live-123"}`, 400)
	do(t, c, "PUT", base+"/api/judge", base, "", `{"type":"oracle"}`, 400)
	_, body = do(t, c, "PUT", base+"/api/judge", base, "", `{"type":"llm","provider":"anthropic","model":"claude-opus-5-5","key_env":"A2H_TEST_UNSET_KEY"}`, 200)
	if !strings.Contains(body, `"key_present":false`) || !strings.Contains(body, `"judged_by":"model:claude-opus-5-5"`) || !strings.Contains(body, `"timeout_seconds":8`) {
		t.Fatalf("set: %s", body)
	}
	_, body = do(t, c, "POST", base+"/api/judge/test", base, "", "", 200)
	if !strings.Contains(body, `"ok":false`) || !strings.Contains(body, "judge_key_missing") {
		t.Fatalf("test without key: %s", body)
	}
	// TypeSafe: the defaults filled in, thresholds settable and checked.
	_, body = do(t, c, "PUT", base+"/api/judge", base, "", `{"type":"decision","provider":"typesafe","key_env":"TYPESAFE_API_KEY"}`, 200)
	if !strings.Contains(body, `"pass_above":0.65`) || !strings.Contains(body, `"fail_below":0.05`) || !strings.Contains(body, `"judged_by":"decision:typesafe/jev-1.14.0"`) || !strings.Contains(body, `"base_url":"https://api.typesafe.ai"`) {
		t.Fatalf("typesafe: %s", body)
	}
	_, body = do(t, c, "PUT", base+"/api/judge", base, "", `{"type":"decision","provider":"typesafe","key_env":"TYPESAFE_API_KEY","pass_above":0.8,"fail_below":0.02}`, 200)
	if !strings.Contains(body, `"pass_above":0.8`) || !strings.Contains(body, `"fail_below":0.02`) {
		t.Fatalf("typesafe thresholds: %s", body)
	}
	do(t, c, "PUT", base+"/api/judge", base, "", `{"type":"decision","provider":"typesafe","key_env":"TYPESAFE_API_KEY","pass_above":0.1,"fail_below":0.2}`, 400)
	do(t, c, "PUT", base+"/api/judge", base, "", `{"type":"decision","base_url":"https://decide.example.com","pass_above":0.7}`, 400)
	do(t, c, "DELETE", base+"/api/judge", base, "", "", 200)
	_, body = do(t, c, "GET", base+"/api/judge", "", "", "", 200)
	if !strings.Contains(body, `"configured":false`) {
		t.Fatalf("after clear: %s", body)
	}
}

func TestApprovalEndpoints(t *testing.T) {
	entry, base, svc := startTestServer(t)
	anon, c := testClient(t), testClient(t)
	signInTest(t, c, entry, base, base, http.StatusSeeOther)
	newApproval := func(text string) string {
		t.Helper()
		r, err := svc.DraftCheck(app.DraftCheckInput{To: []string{"c_zhang"}, Draft: []byte(`{"text":"` + text + `"}`), File: "d.json", Record: true})
		if err != nil || r.CheckID == "" || r.Gate.Approval != "required" {
			t.Fatalf("check: %+v %v", r, err)
		}
		judgeAllOK(t, svc, r.CheckID)
		a, err := svc.RequestApproval(r.CheckID, "")
		if err != nil {
			t.Fatal(err)
		}
		return a.ID
	}
	id := newApproval("张总，验收已完成。")
	for _, w := range []struct{ path, body string }{{"/api/approvals/" + id + "/approve", `{}`}, {"/api/approvals/" + id + "/reject", `{"reason":"x"}`}} {
		do(t, anon, "POST", base+w.path, base, "", w.body, http.StatusUnauthorized)
		do(t, c, "POST", base+w.path, "", "", w.body, http.StatusForbidden)
		do(t, c, "POST", base+w.path, "https://elsewhere.example", "", w.body, http.StatusForbidden)
	}
	do(t, anon, "GET", base+"/api/approvals", "", "", "", http.StatusUnauthorized)
	_, body := do(t, c, "GET", base+"/api/approvals?status=pending", "", "", "", 200)
	if !strings.Contains(body, `"id":"`+id+`"`) || !strings.Contains(body, `"status":"pending"`) || !strings.Contains(body, "验收已完成") {
		t.Fatalf("list: %s", body)
	}
	do(t, c, "GET", base+"/api/approvals?status=maybe", "", "", "", 400)
	do(t, c, "POST", base+"/api/approvals/"+id+"/reject", base, "", `{"reason":""}`, 400)
	_, body = do(t, c, "POST", base+"/api/approvals/"+id+"/approve", base, "", `{"text":"张总，验收已完成，报告见附件。"}`, 200)
	if !strings.Contains(body, `"status":"approved"`) || !strings.Contains(body, `"edited":true`) || !strings.Contains(body, `"recheck"`) || !strings.Contains(body, `"decided_via":"web"`) {
		t.Fatalf("approve: %s", body)
	}
	do(t, c, "POST", base+"/api/approvals/"+id+"/approve", base, "", `{}`, 409)
	// The message sent from it shows who approved it and that the text was edited.
	a, err := svc.GetApproval(id)
	if err != nil {
		t.Fatal(err)
	}
	m, err := svc.LogMessage(app.MessageInput{To: []string{"c_zhang"}, Text: a.SendText, CheckID: a.SendCheckID, Method: "api", Status: "sent"}, false)
	if err != nil {
		t.Fatal(err)
	}
	_, body = do(t, c, "GET", base+"/api/messages/"+m.Message.ID, "", "", "", 200)
	for _, want := range []string{`"approval_id":"` + id + `"`, `"approved_by":"user"`, `"approved_at":"`, `"approval_edited":true`} {
		if !strings.Contains(body, want) {
			t.Errorf("message detail lacks %s: %s", want, body)
		}
	}
	id2 := newApproval("张总，验收已完成，下周发布。")
	_, body = do(t, c, "POST", base+"/api/approvals/"+id2+"/reject", base, "", `{"reason":"下周的日期先别说"}`, 200)
	if !strings.Contains(body, `"status":"rejected"`) || !strings.Contains(body, "下周的日期先别说") {
		t.Fatalf("reject: %s", body)
	}
	do(t, c, "GET", base+"/api/approvals/ap_0099", "", "", "", 404)
}

// identity=ghostwritten lists messages sent in either ghostwriting mode.
func TestMessagesFilterGhostwritten(t *testing.T) {
	entry, base, svc := startTestServer(t)
	c := testClient(t)
	signInTest(t, c, entry, base, base, http.StatusSeeOther)
	for _, identity := range []string{"agent", "as_user", "as_user_direct"} {
		if _, err := svc.LogMessage(app.MessageInput{To: []string{"c_zhang"}, Text: "张总，" + identity, Identity: identity, Method: "api", Status: "sent"}, false); err != nil {
			t.Fatal(err)
		}
	}
	count := func(q string) int {
		_, body := do(t, c, "GET", base+"/api/messages?identity="+q, "", "", "", 200)
		return strings.Count(body, `"id":"ml_`)
	}
	if n := count("ghostwritten"); n != 2 {
		t.Errorf("ghostwritten: %d messages, want 2", n)
	}
	if n := count("as_user_direct"); n != 1 {
		t.Errorf("as_user_direct: %d messages, want 1", n)
	}
	do(t, c, "GET", base+"/api/messages?identity=nobody", "", "", "", 400)
}

// Exceptions over HTTP: a layer turns a wider rule off, a rule marks itself
// as the exception, and the person's rules show the wide rule overridden.
func TestLayerExceptions(t *testing.T) {
	entry, base, _ := startTestServer(t)
	c := testClient(t)
	signInTest(t, c, entry, base, base, http.StatusSeeOther)
	post := func(method, path, body string, status int) string {
		t.Helper()
		_, b := do(t, c, method, base+pathEscape(path), base, "", body, status)
		return b
	}
	post("POST", "/api/tags", `{"name":"可以收密码"}`, 200)
	post("POST", "/api/contacts/batch", `{"ids":["c_li"],"add_tags":["可以收密码"]}`, 200)

	// Turning a must rule off for a layer: dry run warns and lists who.
	post("POST", "/api/layers/tag:可以收密码/rules/no_secrets/off", "", 400)
	b := post("POST", "/api/layers/tag:可以收密码/rules/no_secrets/off?dry_run=1", "", 200)
	if !strings.Contains(b, `"warning"`) || !strings.Contains(b, `"affects":1`) || !strings.Contains(b, `"c_li"`) {
		t.Fatalf("layer off dry run: %s", b)
	}
	post("POST", "/api/layers/tag:可以收密码/rules/no_secrets/off?confirm=1", "", 200)
	var pr struct {
		Rules []struct {
			Rule   struct{ ID string }
			Status string
			By     *struct{ Scope string }
		}
	}
	json.Unmarshal([]byte(post("GET", "/api/people/c_li/rules", "", 200)), &pr)
	found := false
	for _, r := range pr.Rules {
		found = found || (r.Rule.ID == "no_secrets" && r.Status == "overridden" && r.By != nil && r.By.Scope == "tag:可以收密码")
	}
	if !found {
		t.Fatalf("no_secrets not overridden by the tag: %+v", pr)
	}
	if b := post("GET", "/api/scopes/tag:可以收密码/members", "", 200); !strings.Contains(b, `"turned_off":[{"id":"no_secrets"`) {
		t.Fatalf("the layer's exceptions: %s", b)
	}
	post("DELETE", "/api/layers/tag:可以收密码/rules/no_secrets/off", "", 200)
	if b := post("GET", "/api/scopes/tag:可以收密码/members", "", 200); !strings.Contains(b, `"turned_off":[]`) {
		t.Fatalf("no exceptions left: %s", b)
	}
	post("POST", "/api/layers/global/rules/no_secrets/off", "", 400)

	// The same as an exception rule, with the conflict hint before it.
	b = post("POST", "/api/rules?dry_run=1", `{"scope":"tag:可以收密码","text":"可以直接发测试环境密码","kind":"should"}`, 200)
	if !strings.Contains(b, `"maybe_conflicts":[{"rule_id":"no_secrets"`) {
		t.Fatalf("maybe_conflicts: %s", b)
	}
	post("POST", "/api/rules", `{"scope":"tag:可以收密码","text":"可以直接发测试环境密码","kind":"should","exception_of":"no_secrets"}`, 400)
	var r struct {
		Rule struct {
			ID          string
			ExceptionOf string `json:"exception_of"`
		}
	}
	json.Unmarshal([]byte(post("POST", "/api/rules?confirm=1", `{"scope":"tag:可以收密码","text":"可以直接发测试环境密码","kind":"should","exception_of":"no_secrets"}`, 200)), &r)
	if r.Rule.ExceptionOf != "no_secrets" {
		t.Fatalf("exception: %+v", r)
	}
	if b := post("GET", "/api/rules?scope=global", "", 200); !strings.Contains(b, `"excepted_by":[{"rule_id":"`+r.Rule.ID+`","scope":"tag:可以收密码"}]`) {
		t.Fatalf("excepted_by: %s", b)
	}
	if b := post("DELETE", "/api/rules/"+r.Rule.ID+"?dry_run=1", "", 200); !strings.Contains(b, `"hint"`) {
		t.Fatalf("remove hint: %s", b)
	}
	if b := post("DELETE", "/api/rules/"+r.Rule.ID+"?reopen=1", "", 200); !strings.Contains(b, `"reopened":true`) {
		t.Fatalf("reopen: %s", b)
	}
}

// Packs, channels and public places over HTTP.
func TestPacksAndPublicHTTP(t *testing.T) {
	entry, base, _ := startTestServer(t)
	c := testClient(t)
	signInTest(t, c, entry, base, base, http.StatusSeeOther)
	post := func(method, path, body string, status int) string {
		t.Helper()
		_, b := do(t, c, method, base+pathEscape(path), base, "", body, status)
		return b
	}
	if b := post("GET", "/api/packs", "", 200); !strings.Contains(b, `"id":"work"`) || !strings.Contains(b, `"id":"public_post"`) {
		t.Fatalf("packs: %s", b)
	}
	post("POST", "/api/packs", `{"id":"sales","name":"销售"}`, 200)
	post("POST", "/api/packs", `{"id":"sales","name":"销售"}`, 409)
	post("POST", "/api/rules", `{"scope":"pack:sales","text":"报价先给我看","kind":"approve"}`, 200)
	post("POST", "/api/packs/sales/scopes/audience:dm", "", 200)
	post("DELETE", "/api/packs/sales/scopes/audience:dm", "", 400)
	if b := post("DELETE", "/api/packs/sales/scopes/audience:dm?dry_run=1", "", 200); !strings.Contains(b, `"warning"`) || !strings.Contains(b, `"people"`) {
		t.Fatalf("detach dry run: %s", b)
	}
	post("DELETE", "/api/packs/sales/scopes/audience:dm?confirm=1", "", 200)
	post("PATCH", "/api/packs/sales", `{"name":"销售守则"}`, 200)
	post("DELETE", "/api/packs/sales", "", 200)

	post("POST", "/api/layers/audience:public/rules/public_review/off", "", 400)
	post("POST", "/api/layers/audience:public/rules/public_review/off?confirm=1", "", 200)
	post("DELETE", "/api/layers/audience:public/rules/public_review/off", "", 200)
	// Platforms are not configured: /api/channels is gone, any platform
	// name works, and its limits are ordinary rules with a check.
	post("GET", "/api/channels", "", 404)
	b := post("POST", "/api/groups", `{"id":"p_m","name":"我的长毛象","kind":"public","platform":"Mastodon","audience_note":"开发者","handle":"@me"}`, 200)
	if !strings.Contains(b, `"audience":"public"`) || !strings.Contains(b, `"platform":"mastodon"`) {
		t.Fatalf("public group: %s", b)
	}
	b = post("POST", "/api/rules", `{"scope":"platform:mastodon","kind":"must","text":"At most 500 characters","check":{"type":"max_chars","value":500}}`, 200)
	if !strings.Contains(b, `"scope":"platform:mastodon"`) || !strings.Contains(b, `"auto_check":true`) {
		t.Fatalf("platform rule: %s", b)
	}
	post("POST", "/api/rules", `{"scope":"platform:x","kind":"must","text":"x","check":{"type":"max_chars","value":"many"}}`, 400)
}

// The message list searches the text (ignoring case, limit after the match)
// and carries a short preview of each entry.
func TestMessagesSearchText(t *testing.T) {
	entry, base, svc := startTestServer(t)
	c := testClient(t)
	signInTest(t, c, entry, base, base, http.StatusSeeOther)
	long := "张总，" + strings.Repeat("支付迁移", 50)
	for _, text := range []string{"Rollback plan is in the doc", "张总，周五发布", long, "rollback drill done"} {
		if _, err := svc.LogMessage(app.MessageInput{To: []string{"c_zhang"}, Text: text, Method: "api", Status: "sent"}, false); err != nil {
			t.Fatal(err)
		}
	}
	count := func(q string) int {
		_, body := do(t, c, "GET", base+"/api/messages?"+q, "", "", "", 200)
		return strings.Count(body, `"id":"ml_`)
	}
	if n := count("q=ROLLBACK"); n != 2 {
		t.Errorf("q=ROLLBACK: %d messages, want 2", n)
	}
	if n := count("q=rollback&limit=1"); n != 1 {
		t.Errorf("q=rollback&limit=1: %d messages, want 1", n)
	}
	if n := count("q=" + url.QueryEscape("周五")); n != 1 {
		t.Errorf("q=周五: %d messages, want 1", n)
	}
	if n := count("q=nothing-like-this"); n != 0 {
		t.Errorf("q=nothing-like-this: %d messages, want 0", n)
	}
	_, body := do(t, c, "GET", base+"/api/messages?q="+url.QueryEscape("迁移"), "", "", "", 200)
	var list []struct{ Preview string }
	if err := json.Unmarshal([]byte(body), &list); err != nil || len(list) != 1 {
		t.Fatalf("q=迁移: %v %s", err, body)
	}
	if p := []rune(list[0].Preview); len(p) != 141 || p[140] != '…' {
		t.Errorf("preview: %d runes, want 140 and an ellipsis: %q", len(p), list[0].Preview)
	}
}

// Changes made in the workbench are recorded as made on the web, and the
// policy versions list them.
func TestPolicyVersionsRecordWeb(t *testing.T) {
	entry, base, _ := startTestServer(t)
	c := testClient(t)
	signInTest(t, c, entry, base, base, http.StatusSeeOther)
	do(t, c, "PATCH", base+"/api/layers/"+url.PathEscape("contact:c_li")+"/knobs", base, "", `{"emoji":"none"}`, 200)
	_, body := do(t, c, "GET", base+"/api/policy/versions?limit=1", "", "", "", 200)
	if !strings.Contains(body, `"via":"web"`) {
		t.Fatalf("versions: %s", body)
	}
	_, body = do(t, c, "GET", base+"/api/policy/versions?since=7d", "", "", "", 200)
	if strings.Count(body, `"id":"pv_`) < 2 {
		t.Fatalf("since 7d: %s", body)
	}
}

// GET /api/digest is the same look back as a2h digest; a rule turned off
// with confirmation shows what was done, to which rule and for whom.
func TestDigestRoute(t *testing.T) {
	entry, base, _ := startTestServer(t)
	c := testClient(t)
	signInTest(t, c, entry, base, base, http.StatusSeeOther)
	do(t, c, "POST", base+"/api/people/c_zhang/rules/boss_approval/off?confirm=1", base, "", "", 200)
	_, body := do(t, c, "GET", base+"/api/digest?since=7d", "", "", "", 200)
	var d struct {
		Since string
		Text  string
		Risky []map[string]any `json:"risky_changes"`
	}
	if err := json.Unmarshal([]byte(body), &d); err != nil || d.Since == "" || len(d.Risky) != 1 {
		t.Fatalf("digest: %s", body)
	}
	r := map[string]string{}
	for k, v := range d.Risky[0] {
		r[k], _ = v.(string)
	}
	if r["action"] != "rule_off" || r["rule_id"] != "boss_approval" || r["scope"] != "contact:c_zhang" || r["via"] != "web" ||
		r["rule_text"] == "" || r["scope_name"] == "" || !strings.Contains(r["summary"], r["rule_text"]) || !strings.Contains(d.Text, r["summary"]) {
		t.Fatalf("risky change: %v\n%s", r, d.Text)
	}
	do(t, c, "GET", base+"/api/digest?since=lately", "", "", "", 400)
}

// GET /api/meta says which a2h runs and, from the last new-version check,
// whether a newer one is out.
func TestMetaRoute(t *testing.T) {
	entry, base, svc := startTestServer(t) // a test build: no version
	c := testClient(t)
	signInTest(t, c, entry, base, base, http.StatusSeeOther)
	_, body := do(t, c, "GET", base+"/api/meta", "", "", "", 200)
	if !strings.Contains(body, `"version":`) || !strings.Contains(body, `"update_available":false`) {
		t.Fatalf("meta: %s", body)
	}
	cache := `{"checked_at":"2026-01-01T00:00:00Z","latest":"v0.8.0","highlights":"Self-update."}`
	if err := os.WriteFile(filepath.Join(svc.Home, app.UpdateFile), []byte(cache), 0o600); err != nil {
		t.Fatal(err)
	}
	_, body = do(t, c, "GET", base+"/api/meta", "", "", "", 200)
	if !strings.Contains(body, `"latest":"v0.8.0"`) || !strings.Contains(body, `"update_available":true`) || !strings.Contains(body, `"highlights":"Self-update."`) {
		t.Fatalf("meta: %s", body)
	}
}

// Voice corrections over HTTP: recorded as made on the web, changed,
// removed one by one or all of a person's with confirm.
func TestVoiceRoutes(t *testing.T) {
	entry, base, _ := startTestServer(t)
	c := testClient(t)
	signInTest(t, c, entry, base, base, http.StatusSeeOther)
	_, body := do(t, c, "POST", base+"/api/voice", base, "", `{"to":"c_li","original":"李工，您好，文档发您了","text":"老李，文档发你了","reason":"too_formal"}`, 200)
	var res struct {
		Correction struct{ ID, Via, Source, Kind string }
	}
	if err := json.Unmarshal([]byte(body), &res); err != nil || res.Correction.Via != "web" || res.Correction.Source != "chat" || res.Correction.Kind != "voice" {
		t.Fatalf("post: %s", body)
	}
	id := res.Correction.ID
	do(t, c, "POST", base+"/api/voice", base, "", `{"to":"c_li","original":"价格 100","text":"价格 120","reason":"content"}`, 200)
	_, body = do(t, c, "GET", base+"/api/voice?contact=c_li", "", "", "", 200)
	if strings.Count(body, `"id":"vc_`) != 2 {
		t.Fatalf("list: %s", body)
	}
	_, body = do(t, c, "PATCH", base+"/api/voice/"+id, base, "", `{"kind":"content"}`, 200)
	if !strings.Contains(body, `"kind":"content"`) {
		t.Fatalf("patch: %s", body)
	}
	do(t, c, "DELETE", base+"/api/voice/"+id, base, "", "", 200)
	do(t, c, "DELETE", base+"/api/voice/"+id, base, "", "", 404)
	do(t, c, "DELETE", base+"/api/voice?contact=c_li", base, "", "", 400)
	_, body = do(t, c, "DELETE", base+"/api/voice?contact=c_li&confirm=1", base, "", "", 200)
	if !strings.Contains(body, `"removed":1`) {
		t.Fatalf("delete all: %s", body)
	}
	_, body = do(t, c, "GET", base+"/api/voice", "", "", "", 200)
	if strings.TrimSpace(body) != "[]" {
		t.Fatalf("after delete: %s", body)
	}
}

// Formats over HTTP: list, add, change, copy, remove (confirm when in use)
// and preview, also of a format not saved yet.
func TestFormatRoutes(t *testing.T) {
	entry, base, _ := startTestServer(t)
	c := testClient(t)
	signInTest(t, c, entry, base, base, http.StatusSeeOther)
	_, body := do(t, c, "GET", base+"/api/formats", "", "", "", 200)
	if !strings.Contains(body, `"id":"weekly_report"`) {
		t.Fatalf("list: %.200s", body)
	}
	unsaved := `{"platform":"lark","format":{"id":"draft_fmt","name":"草稿","slots":[{"id":"title","label":"标题","kind":"line","required":true},{"id":"body","label":"正文","kind":"text"}]},"slots":{"title":"你好","body":"内容"}}`
	_, body = do(t, c, "POST", base+"/api/formats/new/preview", base, "", unsaved, 200)
	if !strings.Contains(body, `"schema":"2.0"`) || !strings.Contains(body, "内容") {
		t.Fatalf("preview unsaved: %s", body)
	}
	_, body = do(t, c, "POST", base+"/api/formats/weekly_report/preview", base, "", `{"platform":"slack"}`, 200)
	if !strings.Contains(body, `"blocks"`) {
		t.Fatalf("preview saved: %s", body)
	}
	do(t, c, "POST", base+"/api/formats", base, "", `{"id":"note","name":"便条","slots":[{"id":"text","label":"内容","kind":"text","required":true}]}`, 200)
	do(t, c, "POST", base+"/api/formats", base, "", `{"id":"note","name":"便条","slots":[]}`, 409)
	_, body = do(t, c, "PATCH", base+"/api/formats/note", base, "", `{"name":"小便条"}`, 200)
	if !strings.Contains(body, "小便条") {
		t.Fatalf("patch: %s", body)
	}
	do(t, c, "POST", base+"/api/formats/note/copy", base, "", `{"to":"note2"}`, 200)
	do(t, c, "PATCH", base+"/api/layers/"+url.PathEscape("contact:c_li")+"/knobs", base, "", `{"format":{"template":"note2"}}`, 200)
	_, body = do(t, c, "DELETE", base+"/api/formats/note2", base, "", "", 400)
	if !strings.Contains(body, "contact:c_li") {
		t.Fatalf("delete in use: %s", body)
	}
	do(t, c, "DELETE", base+"/api/formats/note2?confirm=1", base, "", "", 200)
	do(t, c, "GET", base+"/api/formats/note2", "", "", "", 404)
}

func TestReviewEndpoints(t *testing.T) {
	entry, base, svc := startTestServer(t)
	c := testClient(t)
	signInTest(t, c, entry, base, base, http.StatusSeeOther)
	do(t, testClient(t), "GET", base+"/api/review", "", "", "", 401)
	do(t, c, "PUT", base+"/api/review/level", "", "", `{"scope":"global","level":"after"}`, 403)
	_, body := do(t, c, "PUT", base+"/api/review/level", base, "", `{"scope":"global","level":"after","reason":"Trial feedback"}`, 200)
	if !strings.Contains(body, `"from":"all"`) || !strings.Contains(body, `"to":"after"`) {
		t.Fatalf("level: %s", body)
	}
	do(t, c, "PUT", base+"/api/review/settings", base, "", `{"window_days":14,"min_count":20,"min_unchanged_percent":95,"max_rejected":0,"sample_percent":30}`, 200)
	_, body = do(t, c, "GET", base+"/api/review", "", "", "", 200)
	if !strings.Contains(body, `"sample_percent":30`) || !strings.Contains(body, `"reason":"Trial feedback"`) {
		t.Fatalf("settings: %s", body)
	}
	report, err := svc.DraftCheck(app.DraftCheckInput{To: []string{"c_zhang"}, Draft: []byte(`{"text":"张总，验收已完成。"}`), File: "draft", Record: true})
	if err != nil || report.ReviewDecision == nil || !report.Required || report.Reason != "policy_approval" {
		t.Fatalf("boss after: %+v, %v", report, err)
	}
	judgeAllOK(t, svc, report.CheckID)
	a, err := svc.RequestApproval(report.CheckID, "")
	if err != nil {
		t.Fatal(err)
	}
	_, body = do(t, c, "POST", base+"/api/approvals/"+a.ID+"/reject", base, "", `{"reason":"Keep context","make_rule":"Use a single sentence for the status"}`, 200)
	if !strings.Contains(body, `"rule_proposal"`) || !strings.Contains(body, `"to":"sample"`) {
		t.Fatalf("rejection: %s", body)
	}
	proposalID := "rp_" + a.ID
	_, body = do(t, c, "GET", base+"/api/review/proposals", "", "", "", 200)
	if !strings.Contains(body, `"status":"proposed"`) {
		t.Fatalf("proposals: %s", body)
	}
	do(t, c, "POST", base+"/api/review/proposals/"+proposalID+"/confirm", base, "", "", 200)
	do(t, c, "GET", base+"/api/review/stats?scope=global", "", "", "", 200)
	log, err := svc.LogMessage(app.MessageInput{To: []string{"c_li"}, Method: "api", Status: "sent", Text: "收到。"}, false)
	if err != nil {
		t.Fatal(err)
	}
	_, body = do(t, c, "POST", base+"/api/review/ratings", base, "", `{"message_id":"`+log.Message.ID+`","good":false,"reason":"Need a link","better_text":"链接在这里。"}`, 200)
	if !strings.Contains(body, `"to":"risky"`) {
		t.Fatalf("rating: %s", body)
	}
	do(t, c, "GET", base+"/api/review/ratings", "", "", "", 200)
}
