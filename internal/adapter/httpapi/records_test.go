package httpapi

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/app"
)

func TestContactAccounts(t *testing.T) {
	entry, base, _ := startTestServer(t)
	path := base + "/api/contacts/c_zhang/accounts"
	client := testClient(t)
	public, _ := do(t, client, "GET", path+"?reveal=1", "", "", "", 401)
	assertNoStore(t, public)
	signInTest(t, client, entry, base, base, http.StatusSeeOther)

	masked, content := do(t, client, "GET", path, "", "", "", 200)
	assertNoStore(t, masked)
	for _, raw := range []string{"ou_example_zhang", "wxid_example_zhang", "U0EXAMPLE1"} {
		if strings.Contains(content, raw) {
			t.Fatalf("default response exposed %s", raw)
		}
	}
	if !strings.Contains(content, "张总-示例科技") || !strings.Contains(content, `"masked":["wxid"]`) {
		t.Fatalf("missing descriptive fields or masking metadata: %s", content)
	}

	revealed, content := do(t, client, "GET", path+"?reveal=1&platform=wechat", "", "", "", 200)
	assertNoStore(t, revealed)
	var accounts []app.AccountView
	if err := json.Unmarshal([]byte(content), &accounts); err != nil {
		t.Fatal(err)
	}
	if len(accounts) != 1 || accounts[0].Fields["wxid"] != "wxid_example_zhang" || !accounts[0].Primary {
		t.Fatalf("expected only the revealed preferred WeChat account: %+v", accounts)
	}
	_, brief := do(t, client, "GET", base+"/api/brief?to=c_zhang&scenario=bad_news&channel=lark", "", "", "", 200)
	if strings.Contains(brief, "ou_example_zhang") {
		t.Fatal("the brief returned an implicit account reveal")
	}
	do(t, client, "GET", base+"/api/contacts/missing/accounts", "", "", "", 404)
	for _, lang := range []struct{ key, name string }{{"en", "Lark / Feishu"}, {"zh", "飞书"}} {
		_, catalog := do(t, client, "GET", base+"/api/platforms?lang="+lang.key, "", "", "", 200)
		if !strings.Contains(catalog, lang.name) {
			t.Fatalf("platform catalog does not contain %s", lang.name)
		}
	}
}

func TestMessageRecords(t *testing.T) {
	entry, base, svc := startTestServer(t)
	checked, err := svc.DraftCheck(app.DraftCheckInput{
		To: []string{"c_zhang"}, Scenario: "bad_news", Channel: "lark",
		Draft: []byte(`{"text":"这里是原来的版本。"}`), File: "test.json", Record: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	inputs := []app.MessageInput{
		{To: []string{"c_zhang"}, Platform: "lark", Account: "lark.open_id=ou_example_zhang", Text: "这是实际发出的版本。", CheckID: checked.CheckID, Method: "api", Status: "sent"},
		{To: []string{"c_li"}, Platform: "wechat", Text: "这里的内容不入库。", NoText: true, Method: "human", Status: "sent"},
		{To: []string{"c_zhang", "c_li"}, Platform: "slack", Text: "这条发给两个人。", Method: "cli", Status: "scheduled"},
	}
	ids := make([]string, len(inputs))
	for i, input := range inputs {
		record, err := svc.LogMessage(input, false)
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = record.Message.ID
	}

	client := testClient(t)
	do(t, client, "GET", base+"/api/messages", "", "", "", 401)
	do(t, client, "GET", base+"/api/messages/"+ids[0], "", "", "", 401)
	signInTest(t, client, entry, base, base, http.StatusSeeOther)
	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"", []string{ids[2], ids[1], ids[0]}},
		{"?to=c_li", []string{ids[2], ids[1]}},
		{"?platform=feishu", []string{ids[0]}},
		{"?flag=text_changed_after_check", []string{ids[0]}},
		{"?flag=approval_missing", []string{ids[0]}},
		{"?to=c_li&platform=wechat&flag=unchecked", []string{ids[1]}},
		{"?limit=1", []string{ids[2]}},
		{"?platform=discord", []string{}},
	} {
		res, body := do(t, client, "GET", base+"/api/messages"+tc.query, "", "", "", 200)
		assertNoStore(t, res)
		var list []messageSummary
		if err := json.Unmarshal([]byte(body), &list); err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0, len(list))
		for _, row := range list {
			got = append(got, row.ID)
		}
		if list == nil || !reflect.DeepEqual(got, tc.want) || strings.Contains(body, `"text":`) {
			t.Fatalf("%s: got %s, want ids %v and metadata only", tc.query, body, tc.want)
		}
	}
	do(t, client, "GET", base+"/api/messages?limit=bogus", "", "", "", 400)
	do(t, client, "GET", base+"/api/messages?flag=bogus", "", "", "", 400)
	res, detail := do(t, client, "GET", base+"/api/messages/"+ids[0], "", "", "", 200)
	assertNoStore(t, res)
	for _, value := range []string{inputs[0].Text, checked.CheckID, checked.Verdict, checked.PolicyVersion} {
		if !strings.Contains(detail, value) {
			t.Fatalf("detail missing %q: %s", value, detail)
		}
	}
	if strings.Contains(detail, "ou_example_zhang") {
		t.Fatal("message detail exposed a platform account identifier")
	}
	_, detail = do(t, client, "GET", base+"/api/messages/"+ids[1], "", "", "", 200)
	if !strings.Contains(detail, `"text":null`) || strings.Contains(detail, inputs[1].Text) {
		t.Fatalf("text omitted at logging should stay omitted: %s", detail)
	}
	do(t, client, "GET", base+"/api/messages/ml_9999", "", "", "", 404)
}

func assertNoStore(t *testing.T, res *http.Response) {
	t.Helper()
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("expected no-store, got %q", res.Header.Get("Cache-Control"))
	}
}
