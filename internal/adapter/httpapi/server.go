// Package httpapi exposes local, session-scoped HTTP access to a2h use cases.
package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chenhg5/agent2human/internal/app"
)

// Lifetimes of a sign-in link and of the browser session it opens.
const (
	LoginTTL   = 15 * time.Minute
	SessionTTL = 30 * 24 * time.Hour
)

// ControlHeader carries the control secret on /_a2h/ requests (a2h ui
// ensure, status and stop talk to the background workbench this way).
const ControlHeader = "X-A2H-Control"

// Options configure a workbench server. The zero value is the foreground
// a2h ui: one sign-in link printed at start, sessions in memory, no idle
// exit.
type Options struct {
	RemoteRules http.Handler
	RemoteURL   string
	Port        int
	Page        string // workbench page the startup link opens ("" or app.UIPages)
	// ControlSecret turns on the control endpoints /_a2h/status, /_a2h/login
	// and /_a2h/stop (background mode); requests must carry it in
	// ControlHeader.
	ControlSecret string
	// SessionFile keeps signed-in browser sessions across restarts (only
	// hashes and expiry times; mode 0600). "" keeps them in memory.
	SessionFile string
	// IdleExit stops the server after this long without a request (0:
	// never); while drafts or people wait for the user, BusyIdleExit is the
	// limit instead.
	IdleExit, BusyIdleExit time.Duration
	// Tick is how often idleness is checked (default one minute).
	Tick time.Duration
	// Now is the clock (default time.Now).
	Now func() time.Time
}

type session struct {
	host, cookie string
	opts         Options
	svc          *app.Service
	now          func() time.Time
	mu           sync.Mutex
	logins       map[string]time.Time // hash of a sign-in token → expiry
	cookies      map[string]time.Time // hash of a session cookie → expiry
	started      time.Time
	last         atomic.Int64 // unix nanoseconds of the last request
	stop         chan struct{}
	stopOnce     sync.Once
}

func newSession(host string, opts Options, svc *app.Service) *session {
	_, port, _ := net.SplitHostPort(host)
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	s := &session{host: host, cookie: "a2h_ui_" + port, opts: opts, svc: svc, now: now,
		logins: map[string]time.Time{}, cookies: map[string]time.Time{}, started: now(), stop: make(chan struct{})}
	s.last.Store(s.started.UnixNano())
	s.loadSessions()
	return s
}

func hash(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}

// mintLogin makes a one-time sign-in token valid for ttl.
func (s *session) mintLogin(ttl time.Duration) string {
	token := rand.Text()
	s.mu.Lock()
	s.logins[hash(token)] = s.now().Add(ttl)
	s.mu.Unlock()
	return token
}

// loginValid reports whether token is an unused, unexpired sign-in token;
// redeem uses it up.
func (s *session) loginValid(token string, redeem bool) bool {
	if token == "" {
		return false
	}
	h := hash(token)
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.logins[h]
	if !ok || !s.now().Before(exp) {
		delete(s.logins, h)
		return false
	}
	if redeem {
		delete(s.logins, h)
	}
	return true
}

// Serve binds an IPv4 loopback listener and announces the one-time entry URL.
// It serves until cancellation or a listener error.
// page ("" or a workbench page) is added to the entry URL and kept through
// the redirect that redeems it.
func Serve(ctx context.Context, svc *app.Service, assets fs.FS, port int, page string, announce func(string, int) error) error {
	return ServeOptions(ctx, svc, assets, Options{Port: port, Page: page}, announce)
}

// ServeOptions is Serve with options: the background workbench (a2h ui
// ensure) runs with a control secret, a session file and an idle exit. In
// that mode announce gets the base URL; sign-in links come from
// /_a2h/login.
func ServeOptions(ctx context.Context, svc *app.Service, assets fs.FS, opts Options, announce func(string, int) error) error {
	listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(opts.Port)))
	if err != nil {
		return err
	}
	defer listener.Close()
	return serveOptions(ctx, svc, assets, listener, opts, announce)
}

func serve(ctx context.Context, svc *app.Service, assets fs.FS, listener net.Listener, page string, announce func(string, int) error) error {
	return serveOptions(ctx, svc, assets, listener, Options{Page: page}, announce)
}

func serveOptions(ctx context.Context, svc *app.Service, assets fs.FS, listener net.Listener, opts Options, announce func(string, int) error) error {
	s := newSession(listener.Addr().String(), opts, svc)
	local := routes(svc.As("web"), assets)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/workbench" {
			writeJSON(w, http.StatusOK, map[string]string{"remote_url": opts.RemoteURL})
			return
		}
		if opts.RemoteRules != nil && strings.HasPrefix(r.URL.Path, "/api/") {
			opts.RemoteRules.ServeHTTP(w, r)
			return
		}
		local.ServeHTTP(w, r)
	})
	server := &http.Server{
		Handler: s.protect(handler), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second,
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	entry := s.baseURL()
	if opts.ControlSecret == "" {
		// The foreground workbench prints one sign-in link, valid until used.
		entry = s.loginURL(s.mintLogin(100*365*24*time.Hour), opts.Page)
	}
	if err := announce(entry, os.Getpid()); err != nil {
		_ = server.Close()
		return err
	}
	if opts.IdleExit > 0 {
		go s.watchIdle()
	}
	shutdown := func() error {
		stop, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := server.Shutdown(stop); err != nil {
			_ = server.Close()
			return fmt.Errorf("stop UI: %w", err)
		}
		if err := <-done; err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return shutdown()
	case <-s.stop:
		return shutdown()
	}
}

func (s *session) baseURL() string { return "http://" + s.host + "/" }

// loginURL is a sign-in link: the token and the page to land on.
func (s *session) loginURL(token, page string) string {
	q := url.Values{"token": {token}}
	if page != "" {
		q.Set("page", page)
	}
	u := url.URL{Scheme: "http", Host: s.host, Path: "/", RawQuery: q.Encode()}
	return u.String()
}

// PageURL is the workbench address of a page: the base URL with the
// page's fragment (#todo/ap_0003).
func PageURL(base, page string) string {
	if frag, ok := app.UIFragment(page); ok {
		return strings.TrimSuffix(base, "/") + "/#" + frag
	}
	return base
}

func (s *session) stopNow() { s.stopOnce.Do(func() { close(s.stop) }) }

// watchIdle stops the server after IdleExit without a request, or, while
// something waits for the user, after BusyIdleExit.
func (s *session) watchIdle() {
	tick := s.opts.Tick
	if tick <= 0 {
		tick = time.Minute
	}
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-t.C:
		}
		idle := s.now().Sub(time.Unix(0, s.last.Load()))
		if idle < s.opts.IdleExit {
			continue
		}
		if s.opts.BusyIdleExit > idle {
			if n, err := s.svc.WaitingForUser(); err == nil && n > 0 {
				continue
			}
		}
		s.stopNow()
		return
	}
}

func (s *session) protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		if r.Host != s.host {
			problem(w, r, http.StatusForbidden, "invalid_host", "The UI only accepts its loopback address.", "Open the URL printed by a2h ui.")
			return
		}
		if strings.HasPrefix(r.URL.Path, "/_a2h/") {
			s.control(w, r)
			return
		}
		s.last.Store(s.now().UnixNano())
		expectedOrigin := "http://" + s.host
		origin := r.Header.Get("Origin")
		if (origin != "" && origin != expectedOrigin) ||
			(r.Method != http.MethodGet && r.Method != http.MethodHead && origin != expectedOrigin) {
			problem(w, r, http.StatusForbidden, "invalid_origin", "This request did not originate from the a2h UI.", "Run the check from the open a2h tab.")
			return
		}

		if r.Method == http.MethodPost && r.URL.Path == "/session" {
			s.signIn(w, r)
			return
		}
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && r.URL.Path == "/" {
			token := r.URL.Query().Get("token")
			if !s.authorized(r) {
				s.renderSignIn(w, r, token, s.loginValid(token, false))
				return
			}
			if r.URL.Query().Has("token") {
				// Already signed in here: the link's token is not needed.
				http.Redirect(w, r, landing(r.URL.Query().Get("page")), http.StatusSeeOther)
				return
			}
		}
		if !s.authorized(r) {
			problem(w, r, http.StatusUnauthorized, "session_required", "This tab has no active a2h session.", "Ask your agent for a new sign-in link (a2h ui ensure).")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// control serves the background workbench's control endpoints, for a2h ui
// ensure, status and stop on the same machine. Without the secret they do
// not exist.
func (s *session) control(w http.ResponseWriter, r *http.Request) {
	secret := s.opts.ControlSecret
	if secret == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get(ControlHeader)), []byte(secret)) != 1 {
		problem(w, r, http.StatusNotFound, "not_found", "Unknown API endpoint.", "Open the a2h UI at /.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/_a2h/status":
		waiting, _ := s.svc.WaitingForUser()
		_ = json.NewEncoder(w).Encode(map[string]any{"pid": os.Getpid(), "url": s.baseURL(),
			"started_at": s.started.UTC().Format(time.RFC3339), "last_request": time.Unix(0, s.last.Load()).UTC().Format(time.RFC3339),
			"waiting": waiting})
	case r.Method == http.MethodPost && r.URL.Path == "/_a2h/login":
		// The user is about to come: a sign-in link counts as activity.
		s.last.Store(s.now().UnixNano())
		page := r.URL.Query().Get("page")
		if _, ok := app.UIFragment(page); !ok {
			page = ""
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"pid": os.Getpid(), "url": PageURL(s.baseURL(), page),
			"login_url": s.loginURL(s.mintLogin(LoginTTL), page)})
	case r.Method == http.MethodPost && r.URL.Path == "/_a2h/stop":
		_ = json.NewEncoder(w).Encode(map[string]any{"stopped": true, "pid": os.Getpid()})
		go s.stopNow()
	default:
		problem(w, r, http.StatusNotFound, "not_found", "Unknown API endpoint.", "Open the a2h UI at /.")
	}
}

func (s *session) authorized(r *http.Request) bool {
	cookie, err := r.Cookie(s.cookie)
	if err != nil || cookie.Value == "" {
		return false
	}
	h := hash(cookie.Value)
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.cookies[h]
	if ok && !s.now().Before(exp) {
		delete(s.cookies, h)
		return false
	}
	return ok
}

func (s *session) signIn(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	if err := r.ParseForm(); err != nil || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		s.renderSignIn(w, r, "", false)
		return
	}
	if !s.authorized(r) {
		if !s.loginValid(r.PostForm.Get("token"), true) {
			s.renderSignIn(w, r, "", false)
			return
		}
		secret := rand.Text()
		exp := s.now().Add(SessionTTL)
		s.mu.Lock()
		s.cookies[hash(secret)] = exp
		s.mu.Unlock()
		s.saveSessions()
		c := &http.Cookie{Name: s.cookie, Value: secret, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode}
		if s.opts.SessionFile != "" {
			c.Expires, c.MaxAge = exp, int(SessionTTL/time.Second)
		}
		http.SetCookie(w, c)
	}
	http.Redirect(w, r, landing(r.PostForm.Get("page")), http.StatusSeeOther)
}

type sessionFile struct {
	Sessions map[string]string `json:"sessions"` // hash → expiry (RFC 3339)
}

// loadSessions reads the signed-in browser sessions kept across restarts.
func (s *session) loadSessions() {
	if s.opts.SessionFile == "" {
		return
	}
	raw, err := os.ReadFile(s.opts.SessionFile)
	if err != nil {
		return
	}
	var f sessionFile
	if json.Unmarshal(raw, &f) != nil {
		return
	}
	now := s.now()
	for h, exp := range f.Sessions {
		if t, err := time.Parse(time.RFC3339, exp); err == nil && now.Before(t) {
			s.cookies[h] = t
		}
	}
}

// saveSessions writes the unexpired sessions (hashes only), atomically.
func (s *session) saveSessions() {
	if s.opts.SessionFile == "" {
		return
	}
	s.mu.Lock()
	f := sessionFile{Sessions: map[string]string{}}
	now := s.now()
	for h, exp := range s.cookies {
		if now.Before(exp) {
			f.Sessions[h] = exp.UTC().Format(time.RFC3339)
		}
	}
	s.mu.Unlock()
	raw, _ := json.Marshal(f)
	tmp := s.opts.SessionFile + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, s.opts.SessionFile)
}

func (s *session) renderSignIn(w http.ResponseWriter, r *http.Request, token string, valid bool) {
	lang, title := "en", "Open the a2h workbench"
	action, info := "Open workbench", "Click to start a session in this browser."
	recover := "This link has expired or was already used. Ask your agent for a new sign-in link (a fresh URL from <code>a2h ui ensure</code>), or go back to the browser where you already signed in."
	if strings.HasPrefix(strings.ToLower(r.Header.Get("Accept-Language")), "zh") {
		lang, title = "zh-CN", "打开 a2h 工作台"
		action, info = "进入工作台", "点击按钮，在当前浏览器登录。"
		recover = "这个链接已经过期或用过了。请让 agent 给你一个新的登录链接，或者回到已经登录过的浏览器。"
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Vary", "Accept-Language")
	if valid {
		// The form POST needs a same-origin Origin header. Send just the origin
		// as the referrer so the token in the entry URL stays out of it.
		h.Set("Referrer-Policy", "origin")
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	} else {
		w.WriteHeader(http.StatusUnauthorized)
	}
	if r.Method == http.MethodHead {
		return
	}
	// A card on the window colour, like the workbench's own signed-out page; light and dark follow the system.
	fmt.Fprintf(w, `<!doctype html><html lang="%s"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>%s</title>
<style>:root{color-scheme:light dark;--chrome:#e9e9ee;--bg:#f5f5f7;--text:#1c1c21;--muted:#6b6b73;--ring:0 0 0 .5px rgb(0 0 0/9%%),0 8px 24px rgb(0 0 0/6%%);--btn:#26262c;--btn-text:#fff}
@media (prefers-color-scheme:dark){:root{--chrome:#09090a;--bg:#111113;--text:#f2f2f4;--muted:#a3a3aa;--ring:0 0 0 .5px rgb(255 255 255/10%%),0 8px 24px rgb(0 0 0/40%%);--btn:#f2f2f4;--btn-text:#111113}}
body{margin:0;min-height:100dvh;display:grid;place-items:center;padding:24px;box-sizing:border-box;background:var(--chrome);color:var(--text);font:14px/1.6 -apple-system,"SF Pro Text","PingFang SC","Microsoft YaHei",system-ui,sans-serif}
main{width:min(440px,100%%);box-sizing:border-box;padding:36px 32px 30px;border-radius:16px;background:var(--bg);box-shadow:var(--ring);text-align:center}
.mark{font-weight:700;letter-spacing:-.025em;font-size:15px;margin-bottom:14px}.mark span{opacity:.45}
h1{font-size:20px;font-weight:600;letter-spacing:-.01em;margin:0 0 8px}p{margin:0 0 18px;color:var(--muted)}code{font-size:12.5px}
button{font:inherit;font-weight:500;padding:9px 18px;border:0;border-radius:9px;background:var(--btn);color:var(--btn-text);cursor:pointer}button:focus-visible{outline:2px solid #5b7fa6;outline-offset:2px}</style></head><body><main><div class="mark" aria-hidden="true">agent<span>2</span>human</div><h1>%s</h1>`, lang, title, title)
	if valid {
		page := r.URL.Query().Get("page")
		if _, ok := app.UIFragment(page); !ok {
			page = ""
		}
		fmt.Fprintf(w, `<p>%s</p><form method="post" action="/session"><input type="hidden" name="token" value="%s"><input type="hidden" name="page" value="%s"><button type="submit">%s</button></form>`, info, html.EscapeString(token), html.EscapeString(page), action)
	} else {
		fmt.Fprintf(w, "<p>%s</p>", recover)
	}
	fmt.Fprint(w, "</main></body></html>")
}

// landing is where a sign-in lands: the page's fragment (#todo/ap_0003),
// with ?page=setup kept for the setup review; the token is dropped.
func landing(page string) string {
	frag, ok := app.UIFragment(page)
	switch {
	case !ok:
		return "/"
	case page == "setup":
		return "/?page=setup#setup"
	}
	return "/#" + frag
}
