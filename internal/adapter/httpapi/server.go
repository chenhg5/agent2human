// Package httpapi exposes local, session-scoped HTTP access to a2h use cases.
package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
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
	"sync/atomic"
	"time"

	"github.com/chenhg5/agent2human/internal/app"
)

type session struct {
	host, token, secret, cookie string
	redeemed                    atomic.Bool
}

func newSession(host string) *session {
	_, port, _ := net.SplitHostPort(host)
	return &session{host: host, token: rand.Text(), secret: rand.Text(), cookie: "a2h_ui_" + port}
}

// Serve binds an IPv4 loopback listener and announces the one-time entry URL.
// It serves until cancellation or a listener error.
// page ("" or "setup") is added to the entry URL and kept through the
// redirect that redeems it, as /?page=setup, for the workbench to open.
func Serve(ctx context.Context, svc *app.Service, assets fs.FS, port int, page string, announce func(string, int) error) error {
	listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return err
	}
	defer listener.Close()
	return serve(ctx, svc, assets, listener, page, announce)
}

func serve(ctx context.Context, svc *app.Service, assets fs.FS, listener net.Listener, page string, announce func(string, int) error) error {
	s := newSession(listener.Addr().String())
	server := &http.Server{
		Handler: s.protect(routes(svc, assets)), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second,
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	q := url.Values{"token": {s.token}}
	if page != "" {
		q.Set("page", page)
	}
	entry := url.URL{Scheme: "http", Host: s.host, Path: "/", RawQuery: q.Encode()}
	if err := announce(entry.String(), os.Getpid()); err != nil {
		_ = server.Close()
		return err
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		stop, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := server.Shutdown(stop); err != nil {
			_ = server.Close()
			return fmt.Errorf("stop UI: %w", err)
		}
		err := <-done
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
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
			signedIn := s.authorized(r)
			if !signedIn {
				valid := subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) == 1 && !s.redeemed.Load()
				s.renderSignIn(w, r, token, valid)
				return
			}
			if r.URL.Query().Has("token") {
				http.Redirect(w, r, landing(r.URL.Query().Get("page")), http.StatusSeeOther)
				return
			}
		}
		if !s.authorized(r) {
			problem(w, r, http.StatusUnauthorized, "session_required", "This tab has no active a2h session.", "Open the one-time URL printed by a2h ui, or start a new session.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *session) authorized(r *http.Request) bool {
	cookie, err := r.Cookie(s.cookie)
	return err == nil && subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(s.secret)) == 1
}

func (s *session) signIn(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	if err := r.ParseForm(); err != nil || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		s.renderSignIn(w, r, "", false)
		return
	}
	if !s.authorized(r) {
		token := r.PostForm.Get("token")
		if subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) != 1 || !s.redeemed.CompareAndSwap(false, true) {
			s.renderSignIn(w, r, "", false)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: s.cookie, Value: s.secret, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	}
	http.Redirect(w, r, landing(r.PostForm.Get("page")), http.StatusSeeOther)
}

func (s *session) renderSignIn(w http.ResponseWriter, r *http.Request, token string, valid bool) {
	lang, title := "en", "Open the a2h workbench"
	action, info := "Open workbench", "Click to start a session in this browser."
	recover := "Open a fresh URL from <code>a2h ui</code> or return to the browser where you already signed in."
	if strings.HasPrefix(strings.ToLower(r.Header.Get("Accept-Language")), "zh") {
		lang, title = "zh-CN", "打开 a2h 工作台"
		action, info = "进入工作台", "点击按钮，在当前浏览器登录。"
		recover = "请用 <code>a2h ui</code> 打开新入口，或返回已登录的浏览器窗口。"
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
	fmt.Fprintf(w, `<!doctype html><html lang="%s"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>%s</title>
<style>html{color-scheme:light dark}body{margin:0;font:1rem system-ui;line-height:1.55}main{max-width:36rem;margin:12vh auto;padding:1.5rem}button{font:inherit;padding:.55rem .9rem;cursor:pointer}</style></head><body><main><h1>%s</h1>`, lang, title, title)
	if valid {
		page := ""
		if r.URL.Query().Get("page") == "setup" {
			page = "setup"
		}
		fmt.Fprintf(w, `<p>%s</p><form method="post" action="/session"><input type="hidden" name="token" value="%s"><input type="hidden" name="page" value="%s"><button type="submit">%s</button></form>`, info, html.EscapeString(token), page, action)
	} else {
		fmt.Fprintf(w, "<p>%s</p>", recover)
	}
	fmt.Fprint(w, "</main></body></html>")
}

// landing keeps the optional setup destination and drops the token.
func landing(page string) string {
	if page == "setup" {
		return "/?page=setup"
	}
	return "/"
}
