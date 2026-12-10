package port

import "context"

// Fetcher downloads a small image over HTTPS: avatars, and only when the
// user asked for it (setup import --fetch-avatars). Implementations refuse
// anything but https, give up after a few seconds, refuse more than
// maxBytes and refuse responses that are not images.
type Fetcher interface {
	FetchImage(ctx context.Context, url string, maxBytes int64) ([]byte, error)
}
