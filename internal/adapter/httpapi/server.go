// Package httpapi exposes local, session-scoped HTTP access to a2h use cases.
package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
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

		if r.Method == http.MethodGet && r.URL.Path == "/" && r.URL.Query().Has("token") {
			token := r.URL.Query().Get("token")
			if r.Header.Get("Sec-Fetch-Site") != "cross-site" && subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) == 1 && s.redeemed.CompareAndSwap(false, true) {
				http.SetCookie(w, &http.Cookie{Name: s.cookie, Value: s.secret, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
				http.Redirect(w, r, landing(r), http.StatusFound)
				return
			}
			if s.authorized(r) {
				http.Redirect(w, r, landing(r), http.StatusFound)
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

// landing is where the redeemed entry URL goes: the workbench, on the page
// the entry URL named (only known pages).
func landing(r *http.Request) string {
	if page := r.URL.Query().Get("page"); page == "setup" {
		return "/?page=" + page
	}
	return "/"
}
