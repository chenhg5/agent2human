package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A fake GitHub API: never the real one.
func fakeAPI(t *testing.T) *httptest.Server {
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("GET /releases/latest", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("no User-Agent")
		}
		w.Write([]byte(`{"tag_name":"v0.8.0","name":"a2h v0.8.0","body":"- new","html_url":"https://example.com/r","assets":[{"name":"checksums.txt","browser_download_url":"` + srv.URL + `/dl/checksums.txt"}]}`))
	})
	mux.HandleFunc("GET /releases/tags/v0.7.0", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tag_name":"v0.7.0","assets":[]}`))
	})
	mux.HandleFunc("GET /releases/tags/v0.9.0", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tag_name":"v0.9.0","draft":true,"assets":[]}`))
	})
	mux.HandleFunc("GET /releases/tags/v0.5.0", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusBadGateway)
	})
	mux.HandleFunc("GET /dl/checksums.txt", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/files/checksums.txt", http.StatusFound)
	})
	mux.HandleFunc("GET /files/checksums.txt", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("0123456789"))
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestReleases(t *testing.T) {
	srv := fakeAPI(t)
	g := Releases{Base: srv.URL}
	ctx := context.Background()
	r, err := g.Latest(ctx)
	if err != nil || r.Tag != "v0.8.0" || r.Notes != "- new" || r.URL != "https://example.com/r" || r.Asset("checksums.txt") == nil {
		t.Fatalf("latest: %+v %v", r, err)
	}
	if r, err := g.Release(ctx, "v0.7.0"); err != nil || r == nil || r.Tag != "v0.7.0" {
		t.Fatalf("tag: %+v %v", r, err)
	}
	if r, err := g.Release(ctx, "v0.6.0"); err != nil || r != nil {
		t.Fatalf("missing tag: %+v %v", r, err)
	}
	if r, err := g.Release(ctx, "v0.9.0"); err != nil || r != nil {
		t.Fatalf("draft: %+v %v", r, err)
	}
	if _, err := g.Release(ctx, "v0.5.0"); err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("server error: %v", err)
	}
	// Downloads follow redirects and refuse more than the limit.
	b, err := g.Download(ctx, r.Asset("checksums.txt").URL, 100)
	if err != nil || string(b) != "0123456789" {
		t.Fatalf("download: %q %v", b, err)
	}
	if _, err := g.Download(ctx, r.Asset("checksums.txt").URL, 5); err == nil {
		t.Fatal("over the limit")
	}
	if _, err := g.Download(ctx, srv.URL+"/nope", 100); err == nil {
		t.Fatal("404 download")
	}
}

// Without an override only https is allowed.
func TestDefaultBaseRefusesHTTP(t *testing.T) {
	if _, err := (Releases{}).Download(context.Background(), "http://example.com/x", 10); err == nil {
		t.Fatal("http accepted without an override")
	}
	if (Releases{}).base() != DefaultBase {
		t.Fatal("default base")
	}
}
