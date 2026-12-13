package main

import (
	"context"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/chenhg5/agent2human/internal/adapter/httpapi"
	"github.com/chenhg5/agent2human/internal/adapter/remote"
	"github.com/chenhg5/agent2human/internal/adapter/sqlite"
	"github.com/chenhg5/agent2human/internal/app"
)

func TestRemoteWorkbenchRuleEdits(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	assets := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("workbench")}}
	service := &app.Service{Home: t.TempDir(), Stores: sqlite.Factory{}}
	if _, err := service.Init(false, "en"); err != nil {
		t.Fatal(err)
	}
	hub := &remote.Manager{Home: service.Home, Workbench: serveRemoteRules(httpapi.RemoteRules(service, assets))}
	server := httptest.NewServer(hub.Handler())
	defer server.Close()
	localHome := t.TempDir()
	client := &remote.Manager{Home: localHome}
	code, err := hub.CreateToken(ctx, "workbench-test", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Connect(ctx, code, ""); err != nil {
		t.Fatal(err)
	}
	status, err := client.Status(ctx)
	if err != nil || !status.WorkbenchRules {
		t.Fatalf("workbench capability unavailable: %v", err)
	}
	ready, done := make(chan string, 1), make(chan error, 1)
	go func() {
		done <- httpapi.ServeOptions(ctx, &app.Service{Home: localHome}, assets, httpapi.Options{
			RemoteURL: status.URL, RemoteRules: forwardRemoteRules(client, status),
		}, func(entry string, _ int) error { ready <- entry; return nil })
	}()
	defer func() {
		cancel()
		<-done
	}()
	var entry *url.URL
	select {
	case raw := <-ready:
		entry, err = url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("workbench did not start")
	}
	base := entry.Scheme + "://" + entry.Host
	jar, _ := cookiejar.New(nil)
	browser := &http.Client{Jar: jar, Timeout: 5 * time.Second}
	call := func(method, path, body, origin string, want int) string {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, base+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		req.Header.Set("Content-Type", "application/json")
		if path == "/session" {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		res, err := browser.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != want {
			t.Fatalf("%s %s: expected %d, got %d %s (%v)", method, path, want, res.StatusCode, raw, err)
		}
		return string(raw)
	}
	const rule = "Use short sentences in routine updates."
	const body = `{"scope":"global","kind":"should","text":"` + rule + `"}`
	call("POST", "/api/rules", body, base, 401)
	call("POST", "/session", url.Values{"token": {entry.Query().Get("token")}}.Encode(), base, 200)
	call("POST", "/api/rules", body, "http://example.test", 403)
	call("PUT", "/api/judge", `{}`, base, 404)
	call("POST", "/api/rules?dry_run=1", body, base, 200)
	if strings.Contains(call("GET", "/api/rules", "", "", 200), rule) {
		t.Fatal("preview persisted the rule")
	}
	call("POST", "/api/rules", body, base, 200)
	if !strings.Contains(call("GET", "/api/rules", "", "", 200), rule) {
		t.Fatal("rule was not saved to the hub")
	}
	if err := hub.RevokeToken(ctx, "workbench-test"); err != nil {
		t.Fatal(err)
	}
	call("GET", "/api/rules", "", "", 502)
}
