package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/chenhg5/agent2human/internal/adapter/sqlite"
	"github.com/chenhg5/agent2human/internal/app"
)

func startTestServer(t *testing.T) (string, string, *app.Service) {
	t.Helper()
	svc := &app.Service{Home: t.TempDir(), Stores: sqlite.Factory{}}
	if _, err := svc.Init(false, "zh"); err != nil {
		t.Fatal(err)
	}
	pack, err := os.ReadFile("../../../examples/people.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplyPack(pack, "people.yaml", app.ApplyOptions{}); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	entry := make(chan string, 1)
	done := make(chan error, 1)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		_ = listener.Close()
	})
	go func() {
		done <- serve(ctx, svc, fstest.MapFS{"index.html": {Data: []byte("UI")}}, listener, "",
			func(url string, pid int) error { entry <- url; return nil })
	}()
	select {
	case url := <-entry:
		return url, "http://" + listener.Addr().String(), svc
	case err := <-done:
		t.Fatal(err)
		return "", "", nil
	}
}

func testClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
}

func do(t *testing.T, client *http.Client, method, url, origin, host, payload string, status int) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	if host != "" {
		req.Host = host
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if payload != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != status {
		t.Fatalf("%s status %d, want %d: %s", method, res.StatusCode, status, body)
	}
	return res, string(body)
}

func signInTest(t *testing.T, client *http.Client, entry, base, origin string, status int) (*http.Response, string) {
	t.Helper()
	u, err := url.Parse(entry)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, base+"/session", strings.NewReader(u.Query().Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", origin)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != status {
		t.Fatalf("sign-in HTTP %d, want %d: %v", res.StatusCode, status, err)
	}
	return res, string(body)
}

func TestSessionAndOrigin(t *testing.T) {
	entry, base, _ := startTestServer(t)
	client := testClient(t)
	do(t, client, "GET", base+"/api/contacts", "", "", "", 401)
	do(t, client, "GET", entry, "", "evil.example", "", 403)
	preview := testClient(t)
	for _, method := range []string{"HEAD", "GET", "GET"} {
		res, body := do(t, preview, method, entry, "", "", "", http.StatusOK)
		if len(res.Cookies()) != 0 || res.Header.Get("Location") != "" || res.Header.Get("Cache-Control") != "no-store" {
			t.Fatal("a preview must leave the one-time entry unused")
		}
		if method == "GET" && !strings.Contains(body, `action="/session"`) {
			t.Fatal("entry page is missing the sign-in form")
		}
	}
	signInTest(t, preview, entry, base, "https://elsewhere.example", http.StatusForbidden)
	signInTest(t, preview, entry, base, "", http.StatusForbidden)
	response, body := signInTest(t, client, entry, base, base, http.StatusSeeOther)
	cookies := response.Cookies()
	if response.Header.Get("Location") != "/" || len(cookies) != 1 || !cookies[0].HttpOnly ||
		cookies[0].SameSite != http.SameSiteStrictMode || strings.Contains(entry, cookies[0].Value) ||
		strings.Contains(body, "token=") || response.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("startup capability was not exchanged for a separate HttpOnly session")
	}
	for _, location := range []string{entry, base + "/"} {
		res, body := do(t, preview, "GET", location, "", "", "", http.StatusUnauthorized)
		if !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") || !strings.Contains(body, "fresh URL") {
			t.Fatal("the browser should get a recovery page")
		}
	}
	signInTest(t, preview, entry, base, base, http.StatusUnauthorized)
	do(t, client, "GET", entry, "", "", "", http.StatusSeeOther)
	do(t, client, "GET", base+"/", "", "", "", 200)
	for _, origin := range []string{"", "https://elsewhere.example", "null", base + ".evil.example", base + "/"} {
		do(t, client, "POST", base+"/api/draft/check", origin, "", "{}", 403)
	}
	_, e := do(t, client, "POST", base+"/api/draft/check", base, "", "{}", 400)
	var parsed map[string]any
	if json.Unmarshal([]byte(e), &parsed) != nil || parsed["error"] != "missing_selection" || parsed["input"] == nil || parsed["retryable"] != false {
		t.Fatalf("bad structured error: %s", e)
	}
	do(t, client, "PUT", base+"/api/contacts", base, "", "{}", 405)
	do(t, client, "POST", base+"/api/people/c_zhang/rules", base, "", "{}", 405)
	do(t, client, "GET", base+"/api/unknown", "", "", "", 404)
}

func TestReadAndCheckEndpoints(t *testing.T) {
	entry, base, _ := startTestServer(t)
	client := testClient(t)
	signInTest(t, client, entry, base, base, http.StatusSeeOther)
	for _, item := range []struct{ path, contains string }{
		{"contacts", "c_zhang"}, {"contacts/c_zhang", "masked"}, {"roles", "boss"},
		{"scenarios", "[]"}, {"rules", "no_commitment"},
		{"policy/version", "pv_0002"}, {"brief?to=c_zhang,c_li&scenario=bad_news", `"recipient":"c_zhang"`},
	} {
		_, result := do(t, client, "GET", base+"/api/"+item.path, "", "", "", 200)
		if !strings.Contains(result, item.contains) {
			t.Errorf("%s missing %s", item.path, item.contains)
		}
		if strings.Contains(result, "on_example_zhang") {
			t.Error("raw identity returned without explicit reveal")
		}
	}
	response, reveal := do(t, client, "GET", base+"/api/contacts/c_zhang?reveal=true", "", "", "", 200)
	if !strings.Contains(reveal, "+8613800000000") || strings.Contains(reveal, "on_example_zhang") || response.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("explicit identity reveal failed or permitted caching")
	}
	for _, sample := range []struct{ file, scenario, to, verdict string }{
		{"blocked", "bad_news", "c_zhang", "blocked"}, {"pass", "ask_info", "c_li", "unjudged"}, {"revise", "status_update", "c_zhang", "revise"},
	} {
		draft, err := os.ReadFile("../../../examples/drafts/" + sample.file + ".json")
		if err != nil {
			t.Fatal(err)
		}
		body := `{"to":["` + sample.to + `"],"scenario":"` + sample.scenario + `","draft":` + string(draft) + "}"
		_, result := do(t, client, "POST", base+"/api/draft/check", base, "", body, 200)
		// An older client's scenario is ignored: same verdict, a warning.
		if !strings.Contains(result, `"verdict":"`+sample.verdict+`"`) || !strings.Contains(result, "scenario_ignored") {
			t.Errorf("%s: unexpected verdict %s", sample.file, result)
		}
	}
	_, noScenario := do(t, client, "POST", base+"/api/draft/check", base, "", `{"to":["c_zhang"],"draft":{"text":"好的张总"}}`, 200)
	if !strings.Contains(noScenario, `"scenario":null`) || !strings.Contains(noScenario, `"ack_only":true`) || strings.Contains(noScenario, "scenario_ignored") {
		t.Errorf("draft check without a scenario: %s", noScenario)
	}
	_, fullBrief := do(t, client, "GET", base+"/api/brief?to=c_zhang&scenario=bad_news", "", "", "", 200)
	var fb struct {
		BriefEtag string `json:"brief_etag"`
	}
	json.Unmarshal([]byte(fullBrief), &fb)
	if _, same := do(t, client, "GET", base+"/api/brief?to=c_zhang&scenario=bad_news&if_none_match="+fb.BriefEtag, "", "", "", 200); !strings.Contains(same, `"unchanged":true`) {
		t.Errorf("if_none_match: %s", same)
	}
	if _, short := do(t, client, "GET", base+"/api/brief?to=c_zhang&scenario=bad_news&compact=1", "", "", "", 200); len(short)*2 > len(fullBrief) {
		t.Errorf("compact %d vs %d bytes", len(short), len(fullBrief))
	}
	if _, stale := do(t, client, "POST", base+"/api/draft/check", base, "", `{"to":["c_zhang"],"brief":"be_0000000000000000","draft":{"text":"收到"}}`, 200); !strings.Contains(stale, "brief_stale") {
		t.Errorf("brief stale: %s", stale)
	}
	do(t, client, "GET", base+"/api/brief?to=missing&scenario=bad_news", "", "", "", 404)
	do(t, client, "POST", base+"/api/draft/check", base, "", `{"to":["c_zhang"],"scenario":"bad_news","draft":{"text":"`+strings.Repeat("x", 1<<20)+`"}}`, 413)
	_, after := do(t, client, "GET", base+"/api/policy/version", "", "", "", 200)
	if !strings.Contains(after, "pv_0002") {
		t.Fatal("draft check changed the policy version")
	}
}

func TestDraftRenderEndpoint(t *testing.T) {
	entry, base, svc := startTestServer(t)
	client := testClient(t)
	render := base + "/api/draft/render"
	do(t, client, "POST", render, base, "", "{}", 401)
	signInTest(t, client, entry, base, base, http.StatusSeeOther)
	do(t, client, "POST", render, "https://elsewhere.example", "", "{}", 403)
	do(t, client, "POST", render, base, "", "{}", 400)
	do(t, client, "POST", render, base, "", `{"check_id":"missing"}`, 404)
	_, err := svc.ApplyPack([]byte("version: 3\nknobs:\n  format: {layout: layered}\n"), "format.yaml", app.ApplyOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		summary string
		status  int
		want    string
	}{
		{"验收已完成。", 200, `"collapsible_panel"`},
		{"一定周四完成。", 409, `"check_not_passed"`},
	} {
		payload := `{"to":["c_zhang"],"scenario":"status_update","record":true,"draft":{"summary":"` + tc.summary + `","points":["覆盖了两种配置。"]}}`
		_, body := do(t, client, "POST", base+"/api/draft/check", base, "", payload, 200)
		var report struct {
			ID string `json:"check_id"`
		}
		if err := json.Unmarshal([]byte(body), &report); err != nil || report.ID == "" {
			t.Fatalf("missing recorded check: %v: %s", err, body)
		}
		if tc.status == 200 {
			// Unjudged until a subagent's answers are recorded.
			do(t, client, "POST", render, base, "", `{"check_id":"`+report.ID+`","channel":"lark"}`, 409)
			judgeAllOK(t, svc, report.ID)
		}
		out, body := do(t, client, "POST", render, base, "", `{"check_id":"`+report.ID+`","channel":"lark"}`, tc.status)
		if !strings.Contains(body, tc.want) || out.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected render: %s %v", body, out.Header)
		}
	}
}

// judgeAllOK records a subagent's answers that pass every item of a check.
func judgeAllOK(t *testing.T, svc *app.Service, checkID string) {
	t.Helper()
	ck, err := svc.CheckItems(checkID)
	if err != nil {
		t.Fatal(err)
	}
	var answers []map[string]any
	for _, id := range ck {
		answers = append(answers, map[string]any{"rule_id": id, "ok": true, "quote": "", "reason": "fine"})
	}
	raw, _ := json.Marshal(map[string]any{"answers": answers})
	if r, err := svc.DraftJudge(checkID, raw, "subagent"); err != nil || r.Verdict != "ok" {
		t.Fatalf("judge: %+v %v", r, err)
	}
}

func TestSignInPreservesSetupDestination(t *testing.T) {
	entry, base, _ := startTestServer(t)
	client := testClient(t)
	entry += "&page=setup"
	_, body := do(t, client, "GET", entry, "", "", "", http.StatusOK)
	if !strings.Contains(body, `name="page" value="setup"`) {
		t.Fatal("sign-in form dropped the setup destination")
	}
	res, _ := signInTest(t, client, entry, base, base, http.StatusSeeOther)
	if got := res.Header.Get("Location"); got != "/?page=setup#setup" {
		t.Fatalf("sign-in redirected to %q", got)
	}
}
