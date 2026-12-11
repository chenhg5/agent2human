// Package github finds a2h releases through the GitHub REST API
// (port.Releases). Tests point it at a fake server; the base URL can be
// overridden with A2H_UPDATE_URL.
package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
)

// DefaultBase is the a2h repository in the GitHub REST API.
const DefaultBase = "https://api.github.com/repos/chenhg5/agent2human"

// Releases implements port.Releases.
type Releases struct {
	// Base is the repository's API URL; DefaultBase when empty. Only an
	// override may use http (a local test server).
	Base string
	// Client is used for requests; one with a timeout when nil.
	Client *http.Client
}

// apiTimeout bounds a release lookup; downloads get downloadTimeout.
const (
	apiTimeout      = 10 * time.Second
	downloadTimeout = 5 * time.Minute
)

func (g Releases) base() string {
	if g.Base == "" {
		return DefaultBase
	}
	return strings.TrimRight(g.Base, "/")
}

func (g Releases) client() *http.Client {
	if g.Client != nil {
		return g.Client
	}
	return &http.Client{}
}

type apiRelease struct {
	TagName    string `json:"tag_name"`
	Name       string `json:"name"`
	Body       string `json:"body"`
	HTMLURL    string `json:"html_url"`
	Prerelease bool   `json:"prerelease"`
	Draft      bool   `json:"draft"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// Latest is GET {base}/releases/latest (GitHub leaves out drafts and
// pre-releases).
func (g Releases) Latest(ctx context.Context) (*domain.Release, error) {
	r, err := g.get(ctx, "/releases/latest")
	if err == nil && r == nil {
		err = errors.New("no release published yet")
	}
	return r, err
}

// Release is GET {base}/releases/tags/{tag}.
func (g Releases) Release(ctx context.Context, tag string) (*domain.Release, error) {
	return g.get(ctx, "/releases/tags/"+url.PathEscape(tag))
}

func (g Releases) get(ctx context.Context, p string) (*domain.Release, error) {
	if err := g.checkScheme(g.base()); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, apiTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.base()+p, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "a2h-self-update")
	resp, err := g.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release lookup: HTTP %d", resp.StatusCode)
	}
	var a apiRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&a); err != nil {
		return nil, fmt.Errorf("release lookup: %w", err)
	}
	if a.Draft || a.TagName == "" {
		return nil, nil
	}
	out := &domain.Release{Tag: a.TagName, Name: a.Name, Notes: a.Body, URL: a.HTMLURL, Prerelease: a.Prerelease, Assets: []domain.ReleaseAsset{}}
	for _, as := range a.Assets {
		out.Assets = append(out.Assets, domain.ReleaseAsset{Name: as.Name, URL: as.URL})
	}
	return out, nil
}

// Download fetches a release file, following redirects, refusing more
// than limit bytes.
func (g Releases) Download(ctx context.Context, u string, limit int64) ([]byte, error) {
	if err := g.checkScheme(u); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "a2h-self-update")
	resp, err := g.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download: HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("download: %w", err)
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("download: larger than %d bytes", limit)
	}
	return b, nil
}

// checkScheme allows https, and http only when the base was overridden
// (a test server).
func (g Releases) checkScheme(u string) error {
	p, err := url.Parse(u)
	if err != nil {
		return err
	}
	if p.Scheme == "https" || (p.Scheme == "http" && g.Base != "") {
		return nil
	}
	return fmt.Errorf("refusing %s URL %q", p.Scheme, u)
}
