package httpapi

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/app"
)

func TestDirectoryEndpointsRequireSession(t *testing.T) {
	_, base, _ := startTestServer(t)
	client := testClient(t)
	for _, path := range []string{"/api/groups", "/api/groups/g_pay_chat/accounts",
		"/api/groups/g_pay_chat/accounts?reveal=1", "/api/attributes", "/api/find?about=payments"} {
		res, body := do(t, client, "GET", base+path, "", "", "", http.StatusUnauthorized)
		if res.Header.Get("Cache-Control") != "no-store" || !strings.Contains(body, "session_required") {
			t.Fatalf("%s returned unexpected response: %s", path, body)
		}
	}
}

func TestDirectoryGroupsAndChatBrief(t *testing.T) {
	entry, base, _ := startTestServer(t)
	client := testClient(t)
	signInTest(t, client, entry, base, base, http.StatusSeeOther)

	_, body := do(t, client, "GET", base+"/api/groups?kind=chat", "", "", "", http.StatusOK)
	var groups []app.GroupView
	if err := json.Unmarshal([]byte(body), &groups); err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || groups[0].ID != "g_pay_chat" || len(groups[0].Members) != 3 ||
		len(groups[0].LinkedFrom) != 1 || strings.Contains(body, "oc_example_pay") ||
		!strings.Contains(body, "oc_***ay") {
		t.Fatalf("unexpected groups: %s", body)
	}
	path := base + "/api/groups/g_pay_chat/accounts"
	for _, tc := range []struct {
		query string
		want  string
	}{
		{"", "oc_***ay"},
		{"?reveal=1&platform=lark", "oc_example_pay"},
		{"?reveal=1&platform=slack", "[]"},
	} {
		res, body := do(t, client, "GET", path+tc.query, "", "", "", http.StatusOK)
		if res.Header.Get("Cache-Control") != "no-store" || !strings.Contains(body, tc.want) ||
			(tc.query == "" && strings.Contains(body, "oc_example_pay")) {
			t.Fatalf("unexpected account response for %q: %s", tc.query, body)
		}
	}
	do(t, client, "GET", base+"/api/groups/missing/accounts", "", "", "", http.StatusNotFound)

	_, body = do(t, client, "GET", base+"/api/brief?to=g_pay_chat&scenario=status_update&channel=lark", "", "", "", http.StatusOK)
	for _, token := range []string{`"kind":"chat"`, `"mention":true`, `"via":"g_pay_chat"`, `"id":"c_zhang"`} {
		if !strings.Contains(body, token) {
			t.Fatalf("chat brief missing %s: %s", token, body)
		}
	}
	if strings.Contains(body, `"reach"`) || strings.Contains(body, "oc_example_pay") {
		t.Fatal("chat brief included unmasked reach")
	}
}

func TestDirectoryAttributesAndFind(t *testing.T) {
	entry, base, _ := startTestServer(t)
	client := testClient(t)
	signInTest(t, client, entry, base, base, http.StatusSeeOther)
	res, body := do(t, client, "GET", base+"/api/attributes", "", "", "", http.StatusOK)
	if res.Header.Get("Cache-Control") != "no-store" || !strings.Contains(body, "客户等级") {
		t.Fatalf("unexpected attributes: %s", body)
	}
	res, body = do(t, client, "GET", base+"/api/find?about="+url.QueryEscape("支付项目运维"), "", "", "", http.StatusOK)
	var result app.AboutResult
	if err := json.Unmarshal([]byte(body), &result); err != nil {
		t.Fatal(err)
	}
	if res.Header.Get("Cache-Control") != "no-store" || len(result.Candidates) == 0 ||
		result.Candidates[0].ID != "c_zhou" || result.Candidates[0].Score <= 0 ||
		len(result.Candidates[0].Reasons) == 0 || len(result.Candidates[0].Fallback) == 0 || len(result.Groups) == 0 {
		t.Fatalf("unexpected find response: %s", body)
	}
	for _, candidate := range result.Candidates {
		if len(candidate.Accounts)+len(candidate.Identities) != 0 {
			t.Fatal("find returned account data")
		}
	}
	_, body = do(t, client, "GET", base+"/api/find?about=zzzzzzzzzz", "", "", "", http.StatusOK)
	if !strings.Contains(body, `"candidates":[]`) || !strings.Contains(body, `"suggestion":`) {
		t.Fatalf("unexpected empty find result: %s", body)
	}
	do(t, client, "GET", base+"/api/find?about=", "", "", "", http.StatusBadRequest)
}

func TestSensitivityEndpoint(t *testing.T) {
	entry, base, svc := startTestServer(t)
	client := testClient(t)
	path := base + "/api/sensitivity"
	do(t, client, "GET", path, "", "", "", http.StatusUnauthorized)
	signInTest(t, client, entry, base, base, http.StatusSeeOther)
	res, body := do(t, client, "GET", path, "", "", "", http.StatusOK)
	expected, err := svc.ListSensitivity()
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(expected)
	if err != nil {
		t.Fatal(err)
	}
	if len(expected) == 0 || strings.TrimSpace(body) != string(want) || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected sensitivity response: %s", body)
	}
}
