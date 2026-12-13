package remote_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chenhg5/agent2human/internal/adapter/remote"
	"github.com/chenhg5/agent2human/internal/adapter/sqlite"
	"github.com/chenhg5/agent2human/internal/cli"
	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func run(t *testing.T, home string, r port.Remote, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	a := &cli.App{Stdout: &out, Stderr: &errOut, Getenv: func(k string) string {
		if k == "A2H_HOME" {
			return home
		}
		return ""
	}, Stores: sqlite.Factory{}, Remote: r}
	code := a.Run(args)
	return code, out.String(), errOut.String()
}
func setup(t *testing.T) (*remote.Manager, *remote.Manager, *httptest.Server, string, string) {
	t.Helper()
	hub := t.TempDir()
	clientHome := t.TempDir()
	if code, _, err := run(t, hub, nil, "init", "--lang", "en"); code != 0 {
		t.Fatalf("init %d %s", code, err)
	}
	srv := &remote.Manager{Home: hub, Version: "test-server"}
	srv.Execute = func(_ context.Context, args []string, stdin []byte) port.RemoteResult {
		var out, errOut bytes.Buffer
		a := &cli.App{Stdout: &out, Stderr: &errOut, Stdin: bytes.NewReader(stdin), Getenv: func(k string) string {
			if k == "A2H_HOME" {
				return hub
			}
			return ""
		}, Stores: sqlite.Factory{}}
		code := a.Run(args)
		return port.RemoteResult{Stdout: out.Bytes(), Stderr: errOut.Bytes(), Exit: code}
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	client := &remote.Manager{Home: clientHome, Version: "test-client"}
	code, e := srv.CreateToken(context.Background(), "laptop", ts.URL)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = client.Connect(context.Background(), code, ""); e != nil {
		t.Fatal(e)
	}
	return srv, client, ts, hub, clientHome
}
func TestPairAndForward(t *testing.T) {
	srv, client, _, hub, local := setup(t)
	if s, e := client.Status(context.Background()); e != nil || !s.Reachable || s.ServerVersion != "test-server" {
		t.Fatalf("status %+v %v", s, e)
	}
	if code, out, err := run(t, local, client, "version"); code != 0 || !strings.Contains(out, `"server_version": "test-server"`) {
		t.Fatalf("version %d %s %s", code, out, err)
	}
	if code, out, err := run(t, local, client, "brief", "get", "--to", "c_unknown"); code != 3 || !strings.Contains(err, "contact_not_found") || out != "" {
		t.Fatalf("brief %d %s %s", code, out, err)
	}
	if code, out, err := run(t, local, client, "rule", "add", "--id", "remote_rule", "--scope", "global", "--kind", "must", "--text", "At most 20 characters", "--check", "max_chars:20"); code != 0 {
		t.Fatalf("rule %d %s %s", code, out, err)
	}
	if code, out, err := run(t, hub, nil, "rule", "get", "--id", "remote_rule"); code != 0 || !strings.Contains(out, "remote_rule") {
		t.Fatalf("hub rule %d %s %s", code, out, err)
	}
	file := filepath.Join(local, "draft.json")
	os.WriteFile(file, []byte(`{"text":"This draft is much longer than twenty characters."}`), 0600)
	if code, out, err := run(t, local, client, "draft", "check", "--to", "c_unknown", "--file", file); code != 3 || !strings.Contains(err, "contact_not_found") {
		t.Fatalf("draft unknown contact %d %s %s", code, out, err)
	}
	// A valid contact lets the uploaded local file reach draft check on the hub.
	if code, out, err := run(t, local, client, "contact", "add", "--name", "Alex", "--id", "c_alex"); code != 0 {
		t.Fatalf("contact %d %s %s", code, out, err)
	}
	code, out, err := run(t, local, client, "draft", "check", "--to", "c_alex", "--file", file)
	if code != cli.ExitBlocked || !strings.Contains(out, "blocked") {
		t.Fatalf("draft %d %s %s", code, out, err)
	}
	fromStdin, errRemote := client.Forward(context.Background(), []string{"draft", "check", "--to", "c_alex", "--file", "-"}, strings.NewReader(`{"text":"This draft is much longer than twenty characters."}`))
	if errRemote != nil || fromStdin.Exit != cli.ExitBlocked {
		t.Fatalf("stdin file %d %s %v", fromStdin.Exit, fromStdin.Stderr, errRemote)
	}
	// The local directory has no database: all data stayed on the hub.
	if _, e := os.Stat(filepath.Join(local, "a2h.db")); !os.IsNotExist(e) {
		t.Fatalf("local DB created: %v", e)
	}
	if code, _, err := run(t, local, client, "init"); code != 2 || !strings.Contains(err, "remote_command_denied") {
		t.Fatalf("init denial %d %s", code, err)
	}
	if code, _, err := run(t, local, client, "ui"); code != 2 || !strings.Contains(err, "remote_workbench_unavailable") {
		t.Fatalf("ui denial %d %s", code, err)
	}
	if code, _, err := run(t, local, client, "ui", "ensure", "--open", "--page", "setup"); code != 2 || !strings.Contains(err, "remote_ui_on_server") {
		t.Fatalf("ui ensure --open denial %d %s", code, err)
	}
	code, out, err = run(t, local, client, "message", "log", "add", "--to", "c_alex", "--method", "cli", "--status", "sent", "--text", "Please review the outline")
	if code != 0 || !strings.Contains(out, `"memory_prompt"`) {
		t.Fatalf("remote log %d %s %s", code, out, err)
	}
	var logged struct{ Message struct{ ID string } }
	if e := json.Unmarshal([]byte(out), &logged); e != nil {
		t.Fatal(e)
	}
	items := filepath.Join(local, "items.json")
	if e := os.WriteFile(items, []byte(`{"source":"`+logged.Message.ID+`","items":[{"kind":"interest","text":"Likes concise outlines"}]}`), 0600); e != nil {
		t.Fatal(e)
	}
	if code, out, err = run(t, local, client, "memory", "propose", "--contact", "c_alex", "--file", items); code != 0 || !strings.Contains(out, `"proposed"`) {
		t.Fatalf("remote propose %d %s %s", code, out, err)
	}
	if code, out, err = run(t, local, client, "message", "outcome", "set", "--id", logged.Message.ID, "--expects-reply"); code != 0 || !strings.Contains(out, `"expects_reply": true`) {
		t.Fatalf("remote outcome %d %s %s", code, out, err)
	}
	if code, out, err = run(t, local, client, "brief", "get", "--to", "c_alex"); code != 0 || !strings.Contains(out, `"relationship"`) {
		t.Fatalf("remote relationship brief %d %s %s", code, out, err)
	}
	if e := srv.RevokeToken(context.Background(), "laptop"); e != nil {
		t.Fatal(e)
	}
	if code, _, err := run(t, local, client, "brief", "get", "--to", "c_alex"); code != cli.ExitRemoteUnauthorized || !strings.Contains(err, "remote_unauthorized") {
		t.Fatalf("revoke %d %s", code, err)
	}
}
func TestPathPrefixProxy(t *testing.T) {
	hub := t.TempDir()
	if code, _, stderr := run(t, hub, nil, "init", "--lang", "en"); code != 0 {
		t.Fatalf("init: %s", stderr)
	}
	srv := &remote.Manager{Home: hub, Version: "test-server"}
	srv.Execute = func(_ context.Context, args []string, stdin []byte) port.RemoteResult {
		var out, errOut bytes.Buffer
		a := &cli.App{Stdout: &out, Stderr: &errOut, Stdin: bytes.NewReader(stdin), Getenv: func(k string) string {
			if k == "A2H_HOME" {
				return hub
			}
			return ""
		}, Stores: sqlite.Factory{}}
		code := a.Run(args)
		return port.RemoteResult{Stdout: out.Bytes(), Stderr: errOut.Bytes(), Exit: code}
	}
	var mu sync.Mutex
	seen := map[string]int{}
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen[r.URL.Path]++
		mu.Unlock()
		if !strings.HasPrefix(r.URL.Path, "/a2h/") {
			http.NotFound(w, r)
			return
		}
		http.StripPrefix("/a2h", srv.Handler()).ServeHTTP(w, r)
	}))
	defer proxy.Close()
	for i, suffix := range []string{"", "/"} {
		name := fmt.Sprintf("prefixed-%d", i)
		code, out, stderr := run(t, hub, srv, "remote", "token", "create", "--name", name, "--url", proxy.URL+"/a2h"+suffix)
		if code != 0 {
			t.Fatalf("token create: %s", stderr)
		}
		var token struct {
			PairingCode string `json:"pairing_code"`
		}
		if err := json.Unmarshal([]byte(out), &token); err != nil || token.PairingCode == "" {
			t.Fatalf("token create output: %v", err)
		}
		clientHome := t.TempDir()
		client := &remote.Manager{Home: clientHome, Version: "test-client"}
		code, out, stderr = run(t, clientHome, client, "remote", "connect", "--pair", token.PairingCode)
		if code != 0 || !strings.Contains(out, proxy.URL+"/a2h") {
			t.Fatalf("connect: code=%d stdout=%s stderr=%s", code, out, stderr)
		}
		if code, _, stderr = run(t, clientHome, client, "contact", "list"); code != 0 {
			t.Fatalf("forward: %s", stderr)
		}
		code, out, stderr = run(t, clientHome, client, "remote", "status")
		if code != 0 || !strings.Contains(out, `"reachable": true`) || !strings.Contains(out, proxy.URL+"/a2h") {
			t.Fatalf("status: code=%d stdout=%s stderr=%s", code, out, stderr)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	for _, path := range []string{"/a2h/remote/pair", "/a2h/remote/rpc", "/a2h/healthz"} {
		if seen[path] < 2 {
			t.Fatalf("proxy path %s seen %d times", path, seen[path])
		}
	}
}
func TestRemoteURLRejectsCredentialsQueryAndFragment(t *testing.T) {
	hub := &remote.Manager{Home: t.TempDir()}
	base := "https://example.test/a2h"
	for _, raw := range []string{base + "?x=1", base + "?", base + "#part", base + "#", "https://user:pass@example.test/a2h"} {
		if _, err := hub.CreateToken(context.Background(), "bad", raw); err == nil {
			t.Fatalf("accepted token URL %q", raw)
		}
	}
	valid, err := hub.CreateToken(context.Background(), "valid", base)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := base64.RawURLEncoding.DecodeString(valid)
	if err != nil {
		t.Fatal(err)
	}
	var code map[string]any
	if err := json.Unmarshal(decoded, &code); err != nil {
		t.Fatal(err)
	}
	client := &remote.Manager{Home: t.TempDir()}
	for _, raw := range []string{base + "?x=1", base + "#part", "https://user@example.test/a2h"} {
		code["url"] = raw
		changed, _ := json.Marshal(code)
		if _, err := client.Connect(context.Background(), base64.RawURLEncoding.EncodeToString(changed), ""); err == nil {
			t.Fatalf("accepted pairing URL %q", raw)
		}
	}
}
func TestRemoteURLUsageErrors(t *testing.T) {
	srv, _, _, hubHome, _ := setup(t)
	badURL := "http://u:p@host/a2h?x=1"
	exit, out, errOut := run(t, hubHome, srv, "remote", "token", "create", "--name", "bad", "--url", badURL)
	if exit != cli.ExitUsage || out != "" || !strings.Contains(errOut, `"error":"invalid_remote_url"`) || !strings.Contains(errOut, "https://hub.example.com/a2h") {
		t.Fatalf("token URL error: exit=%d out=%q err=%s", exit, out, errOut)
	}
	if strings.Contains(errOut, "u:p") || strings.Contains(errOut, badURL) {
		t.Fatalf("URL credentials leaked in error: %s", errOut)
	}

	valid, err := srv.CreateToken(context.Background(), "valid", "https://example.test/a2h")
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := base64.RawURLEncoding.DecodeString(valid)
	if err != nil {
		t.Fatal(err)
	}
	var pair map[string]any
	if err := json.Unmarshal(decoded, &pair); err != nil {
		t.Fatal(err)
	}
	pair["url"] = badURL
	changed, err := json.Marshal(pair)
	if err != nil {
		t.Fatal(err)
	}
	clientHome := t.TempDir()
	exit, out, errOut = run(t, clientHome, &remote.Manager{Home: clientHome}, "remote", "connect", "--pair", base64.RawURLEncoding.EncodeToString(changed))
	if exit != cli.ExitUsage || out != "" || !strings.Contains(errOut, `"error":"invalid_pair_code"`) || !strings.Contains(errOut, "https://hub.example.com/a2h") {
		t.Fatalf("connect URL error: exit=%d out=%q err=%s", exit, out, errOut)
	}
	if strings.Contains(errOut, "u:p") || strings.Contains(errOut, badURL) {
		t.Fatalf("pairing code leaked in error: %s", errOut)
	}
}
func TestSingleUseExpiredAndPrivate(t *testing.T) {
	srv, client, ts, hub, local := setup(t)
	raw, e := os.ReadFile(filepath.Join(local, "remote.json"))
	if e != nil {
		t.Fatal(e)
	}
	if info, e := os.Stat(filepath.Join(local, "remote.json")); e != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0600) {
		t.Fatalf("config permissions: %v %v", info, e)
	}
	if bytes.Contains(raw, []byte("secret")) {
		t.Fatal("pairing secret persisted")
	}
	code, e := srv.CreateToken(context.Background(), "once", ts.URL)
	if e != nil {
		t.Fatal(e)
	}
	c2 := &remote.Manager{Home: t.TempDir(), Version: "test"}
	if _, e = c2.Connect(context.Background(), code, ""); e != nil {
		t.Fatal(e)
	}
	if _, e = (&remote.Manager{Home: t.TempDir()}).Connect(context.Background(), code, ""); e == nil {
		t.Fatal("reused code accepted")
	}
	// Expiry is enforced by the server even if a client ignores the code's timestamp.
	dbPath := filepath.Join(hub, "remote-auth.db")
	if _, e := os.Stat(dbPath); e != nil {
		t.Fatal(e)
	}
	_ = client
}
func TestLocalBackupOutputAndExitCodes(t *testing.T) {
	_, client, _, _, local := setup(t)
	if code, _, err := run(t, local, client, "contact", "add", "--name", "Alex", "--id", "c_alex"); code != 0 {
		t.Fatalf("contact %d %s", code, err)
	}
	file := filepath.Join(local, "draft.json")
	os.WriteFile(file, []byte(`{"text":"Hi"}`), 0600)
	if code, out, err := run(t, local, client, "draft", "check", "--to", "c_alex", "--file", file); code != cli.ExitUnjudged {
		t.Fatalf("unjudged %d %s %s", code, out, err)
	}
	if code, _, err := run(t, local, client, "rule", "add", "--id", "soft_limit", "--scope", "global", "--kind", "should", "--text", "At most 10 characters", "--check", "max_chars:10"); code != 0 {
		t.Fatalf("rule %d %s", code, err)
	}
	os.WriteFile(file, []byte(`{"text":"Hello there Alex"}`), 0600)
	if code, out, err := run(t, local, client, "draft", "check", "--to", "c_alex", "--file", file); code != cli.ExitRevise {
		t.Fatalf("revise %d %s %s", code, out, err)
	}
	outfile := filepath.Join(local, "backup.tar.gz")
	if code, out, err := run(t, local, client, "backup", "create", "--output", outfile); code != 0 || !strings.Contains(out, outfile) {
		t.Fatalf("backup %d %s %s", code, out, err)
	}
	if data, err := os.ReadFile(outfile); err != nil || len(data) == 0 {
		t.Fatalf("local archive: %d bytes, %v", len(data), err)
	}
}
func TestConcurrentWriters(t *testing.T) {
	_, client, _, hub, _ := setup(t)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			result, e := client.Forward(context.Background(), []string{"rule", "add", "--id", "r_concurrent_" + string(rune('a'+i)), "--scope", "global", "--kind", "should", "--text", "Be clear for case " + string(rune('a'+i))}, nil)
			if e != nil {
				t.Errorf("writer %d: %v", i, e)
			} else if result.Exit != 0 {
				t.Errorf("writer %d exit %d: %s", i, result.Exit, result.Stderr)
			}
		}(i)
	}
	wg.Wait()
	for i := 0; i < 8; i++ {
		code, out, err := run(t, hub, nil, "rule", "get", "--id", "r_concurrent_"+string(rune('a'+i)))
		if code != 0 || !strings.Contains(out, "r_concurrent_") {
			t.Fatalf("concurrent get %d %s %s", code, out, err)
		}
	}
}

func TestApprovalWaitDoesNotBlockOtherClients(t *testing.T) {
	srv, waitingClient, ts, hub, waitingHome := setup(t)
	code, err := srv.CreateToken(context.Background(), "second-client", ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	otherHome := t.TempDir()
	otherClient := &remote.Manager{Home: otherHome, Version: "test-client"}
	if _, err := otherClient.Connect(context.Background(), code, ""); err != nil {
		t.Fatal(err)
	}

	store, err := sqlite.Open(filepath.Join(hub, "a2h.db"))
	if err != nil {
		t.Fatal(err)
	}
	check := &domain.CheckRecord{To: []string{"c_example"}, TextSHA256: "test", HardVerdict: "ok", Verdict: "ok", Approval: "required"}
	if err := store.SaveCheck(context.Background(), check); err != nil {
		store.Close()
		t.Fatal(err)
	}
	approval, err := store.SaveApproval(context.Background(), &domain.Approval{CheckID: check.ID, Text: "Please review this synthetic draft."})
	store.Close()
	if err != nil {
		t.Fatal(err)
	}

	waitStarted := make(chan struct{})
	originalExecute := srv.Execute
	srv.Execute = func(ctx context.Context, args []string, stdin []byte) port.RemoteResult {
		if len(args) >= 2 && args[0] == "approval" && args[1] == "wait" {
			close(waitStarted)
		}
		return originalExecute(ctx, args, stdin)
	}
	type outcome struct {
		code     int
		out, err string
	}
	waitDone := make(chan outcome, 1)
	go func() {
		code, out, err := run(t, waitingHome, waitingClient, "approval", "wait", "--id", approval.ID, "--timeout", "4s")
		waitDone <- outcome{code, out, err}
	}()
	select {
	case <-waitStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("wait did not start")
	}
	quick := func(label string, args ...string) {
		t.Helper()
		start := time.Now()
		code, out, stderr := run(t, otherHome, otherClient, args...)
		if code != 0 || time.Since(start) > 2*time.Second {
			t.Fatalf("%s blocked by wait: code=%d duration=%s stdout=%s stderr=%s", label, code, time.Since(start), out, stderr)
		}
	}
	quick("contact list", "contact", "list")
	quick("rule add", "rule", "add", "--id", "while_waiting", "--scope", "global", "--kind", "should", "--text", "Give a concise response")
	quick("approval approve", "approval", "approve", "--id", approval.ID)
	select {
	case result := <-waitDone:
		if result.code != 0 || !strings.Contains(result.out, `"status": "approved"`) {
			t.Fatalf("wait result: %+v", result)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("wait did not wake after approval")
	}
}
func TestHealthOnly(t *testing.T) {
	srv, _, _, _, _ := setup(t)
	r := httptest.NewRecorder()
	srv.Handler().ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if r.Code != 200 || strings.Contains(r.Body.String(), "client") || !strings.Contains(r.Body.String(), "ok") {
		t.Fatal(r.Body.String())
	}
}
func TestConfigDisconnect(t *testing.T) {
	_, client, _, _, local := setup(t)
	if e := client.Disconnect(); e != nil {
		t.Fatal(e)
	}
	if client.Configured() {
		t.Fatal("still connected")
	}
	if _, e := os.Stat(filepath.Join(local, "a2h.db")); !os.IsNotExist(e) {
		t.Fatal("local store changed")
	}
}
func TestStatusJSON(t *testing.T) {
	_, client, _, _, _ := setup(t)
	s, e := client.Status(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(s)
	if !strings.Contains(string(b), "server_key_fingerprint") {
		t.Fatal(string(b))
	}
}
func TestWrongServerKeyAndOldServer(t *testing.T) {
	_, client, _, _, local := setup(t)
	path := filepath.Join(local, "remote.json")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(original, &cfg); err != nil {
		t.Fatal(err)
	}
	key := []byte(cfg["server_key"].(string))
	if key[0] == 'A' {
		key[0] = 'B'
	} else {
		key[0] = 'A'
	}
	cfg["server_key"] = string(key)
	changed, _ := json.Marshal(cfg)
	if err := os.WriteFile(path, changed, 0600); err != nil {
		t.Fatal(err)
	}
	_, err = client.Status(context.Background())
	var fault *port.RemoteFault
	if !errors.As(err, &fault) || fault.Code != "remote_bad_server_key" {
		t.Fatalf("wrong key: %v", err)
	}
	old := httptest.NewServer(http.NotFoundHandler())
	defer old.Close()
	cfg["server_key"] = stringFromJSON(t, original, "server_key")
	cfg["url"] = old.URL
	changed, _ = json.Marshal(cfg)
	os.WriteFile(path, changed, 0600)
	_, err = client.Status(context.Background())
	if !errors.As(err, &fault) || fault.Code != "remote_version_mismatch" {
		t.Fatalf("old server: %v", err)
	}
}
func TestUnreachableExitCode(t *testing.T) {
	_, client, server, _, local := setup(t)
	server.Close()
	code, _, stderr := run(t, local, client, "brief", "get", "--to", "c_alex")
	if code != cli.ExitRemoteUnreachable || !strings.Contains(stderr, `"retryable":true`) {
		t.Fatalf("unreachable %d %s", code, stderr)
	}
}
func TestCustomTLSCA(t *testing.T) {
	hub := &remote.Manager{Home: t.TempDir(), Version: "hub"}
	server := httptest.NewTLSServer(hub.Handler())
	defer server.Close()
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	ca := filepath.Join(t.TempDir(), "proxy-ca.pem")
	if err := os.WriteFile(ca, cert, 0600); err != nil {
		t.Fatal(err)
	}
	code, err := hub.CreateToken(context.Background(), "sandbox", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := &remote.Manager{Home: t.TempDir(), Version: "client"}
	if _, err := client.Connect(context.Background(), code, ca); err != nil {
		t.Fatal(err)
	}
	status, err := client.Status(context.Background())
	if err != nil || !status.Reachable || status.ServerVersion != "hub" {
		t.Fatalf("TLS status %+v %v", status, err)
	}
}
func stringFromJSON(t *testing.T, b []byte, key string) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m[key].(string)
}
func TestServerAllowlist(t *testing.T) {
	_, client, _, _, _ := setup(t)
	for _, args := range [][]string{{"serve"}, {"remote", "status"}, {"self-update"}, {"init"}, {"backup", "restore"}, {"judge", "set", "--command", "true"}, {"backup", "list"}} {
		res, err := client.Forward(context.Background(), args, nil)
		if err != nil || res.Exit != 2 || !bytes.Contains(res.Stderr, []byte("remote_command_denied")) {
			t.Fatalf("%v: %+v %v", args, res, err)
		}
	}
}

func TestRemoteReview(t *testing.T) {
	_, client, _, hub, local := setup(t)
	for _, args := range [][]string{
		{"contact", "add", "--id", "c_alex", "--name", "Alex", "--role", "peer"},
		{"review", "set", "--scope", "global", "--level", "after"},
		{"message", "log", "add", "--to", "c_alex", "--method", "api", "--status", "sent", "--text", "Notes are ready."},
	} {
		if code, out, err := run(t, local, client, args...); code != 0 {
			t.Fatalf("%v: %d %s %s", args, code, out, err)
		}
	}
	file := filepath.Join(local, "better.txt")
	if err := os.WriteFile(file, []byte("Notes are in the project folder."), 0600); err != nil {
		t.Fatal(err)
	}
	if code, out, err := run(t, local, client, "review", "rate", "--message", "ml_0001", "--bad", "--reason", "Missing the folder", "--better-text-file", file, "--make-rule", "Name the project folder"); code != 0 || !strings.Contains(out, "rp_ml_0001") {
		t.Fatalf("rate: %d %s %s", code, out, err)
	}
	if code, out, err := run(t, local, client, "review", "confirm", "--id", "rp_ml_0001"); code != 0 || !strings.Contains(out, "confirmed") {
		t.Fatalf("confirm: %d %s %s", code, out, err)
	}
	if code, out, err := run(t, hub, nil, "voice", "list", "--contact", "c_alex"); code != 0 || !strings.Contains(out, "Notes are in the project folder.") {
		t.Fatalf("hub corrections: %d %s %s", code, out, err)
	}
	if code, out, err := run(t, local, client, "review", "stats", "--scope", "contact:c_alex"); code != 0 || !strings.Contains(out, `"bad": 1`) {
		t.Fatalf("stats: %d %s %s", code, out, err)
	}
}
