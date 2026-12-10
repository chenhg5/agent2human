// Package fetchtest is the contract every port.Fetcher implementation
// passes.
package fetchtest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/port"
)

var png = []byte("\x89PNG\r\n\x1a\n0000")

// Run checks f. newFetcher builds the implementation with an HTTP client
// that trusts the test server.
func Run(t *testing.T, newFetcher func(*http.Client) port.Fetcher) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ok.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(png)
	})
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<html>"))
	})
	mux.HandleFunc("/big.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte(strings.Repeat("x", 2048)))
	})
	mux.HandleFunc("/missing.png", http.NotFound)
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	plain := httptest.NewServer(mux)
	defer plain.Close()
	mux.HandleFunc("/to-http", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+"/ok.png", http.StatusFound)
	})
	f := newFetcher(srv.Client())
	ctx := context.Background()

	got, err := f.FetchImage(ctx, srv.URL+"/ok.png", 1024)
	if err != nil || string(got) != string(png) {
		t.Fatalf("https image: %q %v", got, err)
	}
	for name, url := range map[string]string{
		"plain http":             plain.URL + "/ok.png",
		"not a URL":              "::",
		"other scheme":           "file:///etc/passwd",
		"not an image":           srv.URL + "/page",
		"too large":              srv.URL + "/big.png",
		"not found":              srv.URL + "/missing.png",
		"redirect to plain http": srv.URL + "/to-http",
	} {
		if data, err := f.FetchImage(ctx, url, 1024); err == nil {
			t.Errorf("%s: fetched %d bytes, want an error", name, len(data))
		}
	}
}
