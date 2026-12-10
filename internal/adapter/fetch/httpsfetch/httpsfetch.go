// Package httpsfetch downloads avatar images over HTTPS for setup import
// --fetch-avatars. a2h makes no other network requests.
package httpsfetch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Timeout bounds one download.
const Timeout = 5 * time.Second

// Fetcher implements port.Fetcher. Client is the HTTP client to use (nil:
// a default one); it is replaced by one that refuses redirects away from
// https.
type Fetcher struct {
	Client *http.Client
}

// FetchImage downloads url: https only, at most maxBytes, an image
// content type, within Timeout.
func (f Fetcher) FetchImage(ctx context.Context, raw string, maxBytes int64) ([]byte, error) {
	if err := httpsOnly(raw); err != nil {
		return nil, err
	}
	client := http.Client{Timeout: Timeout}
	if f.Client != nil {
		client = *f.Client
		client.Timeout = Timeout
	}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return errors.New("too many redirects")
		}
		return httpsOnly(req.URL.String())
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, errors.New("not a valid URL")
	}
	req.Header.Set("Accept", "image/png, image/jpeg, image/webp")
	res, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) && ue.Timeout() {
			return nil, errors.New("timed out")
		}
		return nil, errors.New("download failed")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP status %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(strings.ToLower(ct), "image/") {
		return nil, errors.New("not an image")
	}
	if res.ContentLength > maxBytes {
		return nil, fmt.Errorf("larger than %d bytes", maxBytes)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err != nil {
		return nil, errors.New("download failed")
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("larger than %d bytes", maxBytes)
	}
	return data, nil
}

func httpsOnly(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return errors.New("not a valid URL")
	}
	if u.Scheme != "https" {
		return errors.New("only https URLs are fetched")
	}
	return nil
}
