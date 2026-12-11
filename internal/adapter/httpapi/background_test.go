package httpapi

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/chenhg5/agent2human/internal/adapter/sqlite"
	"github.com/chenhg5/agent2human/internal/app"
)

const secret = "control-secret-for-tests"

// fakeClock is a clock tests move forward.
type fakeClock struct{ off atomic.Int64 }

func (c *fakeClock) now() time.Time          { return time.Now().Add(time.Duration(c.off.Load())) }
func (c *fakeClock) advance(d time.Duration) { c.off.Add(int64(d)) }
func newService(t *testing.T) *app.Service {
	t.Helper()
	svc := &app.Service{Home: t.TempDir(), Stores: sqlite.Factory{}}
	if _, err := svc.Init(false, "zh"); err != nil {
		t.Fatal(err)
	}
	return svc
}

// startBackground runs a background workbench on port (0: any) and returns
// its base URL and a channel that receives its exit.
func startBackground(t *testing.T, svc *app.Service, port int, opts Options) (string, chan error) {
	t.Helper()
	l, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", itoa(port)))
	if err != nil {
		t.Fatal(err)
	}
	opts.ControlSecret = secret
	base := make(chan string, 1)
	done := make(chan error, 1)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() {
		done <- serveOptions(ctx, svc, fstest.MapFS{"index.html": {Data: []byte("UI")}}, l, opts, func(u string, _ int) error {
			base <- u
			return nil
		})
	}()
	select {
	case u := <-base:
		return strings.TrimSuffix(u, "/"), done
	case err := <-done:
		t.Fatal(err)
	}
	return "", nil
}

func itoa(n int) string { return strconv.Itoa(n) }

func control(t *testing.T, method, base, path, key string, status int) map[string]any {
	t.Helper()
	req, _ := http.NewRequest(method, base+path, nil)
	if key != "" {
		req.Header.Set(ControlHeader, key)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != status {
		t.Fatalf("%s %s: HTTP %d, want %d", method, path, res.StatusCode, status)
	}
	var out map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	return out
}

func TestBackgroundControlAndDeepLinks(t *testing.T) {
	svc := newService(t)
	base, done := startBackground(t, svc, 0, Options{SessionFile: filepath.Join(t.TempDir(), "s.json")})
	// The control endpoints exist only with the secret.
	control(t, "GET", base, "/_a2h/status", "", 404)
	control(t, "GET", base, "/_a2h/status", "wrong", 404)
	st := control(t, "GET", base, "/_a2h/status", secret, 200)
	if st["url"] != base+"/" || st["pid"] == nil || st["last_request"] == nil {
		t.Fatalf("status %+v", st)
	}
	login := control(t, "POST", base, "/_a2h/login?page=approval/ap_0003", secret, 200)
	if login["url"] != base+"/#todo/ap_0003" || !strings.Contains(login["login_url"].(string), "token=") {
		t.Fatalf("login %+v", login)
	}
	entry := login["login_url"].(string)
	c := testClient(t)
	_, body := do(t, c, "GET", entry, "", "", "", 200)
	if !strings.Contains(body, `name="page" value="approval/ap_0003"`) {
		t.Fatalf("sign-in form: %s", body)
	}
	res, _ := signInTest(t, c, entry, base, base, http.StatusSeeOther)
	if res.Header.Get("Location") != "/#todo/ap_0003" || len(res.Cookies()) != 1 || res.Cookies()[0].MaxAge != int(SessionTTL/time.Second) {
		t.Fatalf("redirect %q cookies %+v", res.Header.Get("Location"), res.Cookies())
	}
	do(t, c, "GET", base+"/api/contacts", "", "", "", 200)
	// One use only: another browser gets the human page.
	other := testClient(t)
	signInTest(t, other, entry, base, base, http.StatusUnauthorized)
	req, _ := http.NewRequest("GET", entry, nil)
	req.Header.Set("Accept-Language", "zh-CN")
	r2, _ := other.Do(req)
	b := make([]byte, 4096)
	n, _ := r2.Body.Read(b)
	r2.Body.Close()
	if r2.StatusCode != 401 || !strings.Contains(string(b[:n]), "请让 agent 给你一个新的登录链接") || strings.Contains(string(b[:n]), "session_required") {
		t.Fatalf("expired link page: %d %s", r2.StatusCode, b[:n])
	}
	// An already signed-in browser opening a new link just goes there; the
	// link stays usable for someone else.
	fresh := control(t, "POST", base, "/_a2h/login?page=people/c_li", secret, 200)["login_url"].(string)
	res, _ = do(t, c, "GET", fresh, "", "", "", http.StatusSeeOther)
	if res.Header.Get("Location") != "/#people/c_li" {
		t.Fatalf("signed-in redirect %q", res.Header.Get("Location"))
	}
	signInTest(t, other, fresh, base, base, http.StatusSeeOther)
	// Unknown pages land on the start page.
	bad := control(t, "POST", base, "/_a2h/login?page=../etc", secret, 200)
	if strings.Contains(bad["login_url"].(string), "etc") || bad["url"] != base+"/" {
		t.Fatalf("bad page kept: %+v", bad)
	}
	control(t, "POST", base, "/_a2h/stop", secret, 200)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("stop did not stop the server")
	}
}

func TestBackgroundLinkAndSessionLifetimes(t *testing.T) {
	svc := newService(t)
	clock := &fakeClock{}
	file := filepath.Join(t.TempDir(), "sessions.json")
	base, _ := startBackground(t, svc, 0, Options{SessionFile: file, Now: clock.now})
	// A sign-in link lasts 15 minutes.
	stale := control(t, "POST", base, "/_a2h/login", secret, 200)["login_url"].(string)
	clock.advance(LoginTTL + time.Second)
	signInTest(t, testClient(t), stale, base, base, http.StatusUnauthorized)
	// A session lasts 30 days.
	entry := control(t, "POST", base, "/_a2h/login", secret, 200)["login_url"].(string)
	c := testClient(t)
	res, _ := signInTest(t, c, entry, base, base, http.StatusSeeOther)
	cookie := res.Cookies()[0]
	raw, err := os.ReadFile(file)
	if err != nil || strings.Contains(string(raw), cookie.Value) || !strings.Contains(string(raw), hash(cookie.Value)) {
		t.Fatalf("session file %s %v", raw, err)
	}
	if fi, _ := os.Stat(file); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 { // POSIX permissions
		t.Fatalf("session file mode %v", fi.Mode())
	}
	clock.advance(29 * 24 * time.Hour)
	do(t, c, "GET", base+"/api/contacts", "", "", "", 200)
	clock.advance(2 * 24 * time.Hour)
	do(t, c, "GET", base+"/api/contacts", "", "", "", 401)
	_, body := do(t, c, "GET", base+"/", "", "", "", 401)
	if !strings.Contains(body, "Ask your agent for a new sign-in link") {
		t.Fatalf("expired session page: %s", body)
	}
}

// A signed-in browser stays signed in when the background workbench is
// restarted on its port (the session file keeps it).
func TestBackgroundSessionsSurviveRestart(t *testing.T) {
	svc := newService(t)
	file := filepath.Join(t.TempDir(), "sessions.json")
	base, done := startBackground(t, svc, 0, Options{SessionFile: file})
	u, _ := url.Parse(base)
	port := u.Port()
	entry := control(t, "POST", base, "/_a2h/login", secret, 200)["login_url"].(string)
	c := testClient(t)
	signInTest(t, c, entry, base, base, http.StatusSeeOther)
	control(t, "POST", base, "/_a2h/stop", secret, 200)
	<-done
	p, _ := strconv.Atoi(port)
	base2, _ := startBackground(t, svc, p, Options{SessionFile: file})
	if base2 != base {
		t.Fatalf("port changed: %s %s", base, base2)
	}
	do(t, c, "GET", base2+"/api/contacts", "", "", "", 200)
}

// Without requests the background workbench exits; while drafts or people
// wait for the user it stays up to the longer limit.
func TestBackgroundIdleExit(t *testing.T) {
	svc := newService(t)
	start := time.Now()
	_, done := startBackground(t, svc, 0, Options{IdleExit: 80 * time.Millisecond, BusyIdleExit: time.Hour, Tick: 10 * time.Millisecond})
	select {
	case err := <-done:
		if err != nil || time.Since(start) > 2*time.Second {
			t.Fatalf("idle exit: %v after %s", err, time.Since(start))
		}
	case <-time.After(3 * time.Second):
		t.Fatal("did not exit when idle")
	}

	busy := newService(t)
	cands, err := os.ReadFile("../../../examples/setup/candidates.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := busy.SetupImport(cands, false, false); err != nil {
		t.Fatal(err)
	}
	if n, _ := busy.WaitingForUser(); n == 0 {
		t.Fatal("setup left nothing to confirm")
	}
	clock := &fakeClock{}
	base, done := startBackground(t, busy, 0, Options{IdleExit: 60 * time.Minute, BusyIdleExit: 24 * time.Hour, Tick: 10 * time.Millisecond, Now: clock.now})
	clock.advance(2 * time.Hour)
	select {
	case <-done:
		t.Fatal("exited while people wait for the user")
	case <-time.After(150 * time.Millisecond):
	}
	if st := control(t, "GET", base, "/_a2h/status", secret, 200); st["waiting"].(float64) == 0 {
		t.Fatalf("status %+v", st)
	}
	clock.advance(23 * time.Hour)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("did not exit after the longer limit")
	}
}
