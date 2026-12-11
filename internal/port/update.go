package port

import (
	"context"

	"github.com/chenhg5/agent2human/internal/domain"
)

// Releases finds and downloads published a2h releases (a2h self-update and
// the new-version check). Implementations give up after a short timeout
// and refuse downloads larger than limit.
type Releases interface {
	// Latest is the newest release that is not a pre-release.
	Latest(ctx context.Context) (*domain.Release, error)
	// Release is the release with this tag (v0.8.0); nil, nil when there
	// is none.
	Release(ctx context.Context, tag string) (*domain.Release, error)
	// Download fetches a release file.
	Download(ctx context.Context, url string, limit int64) ([]byte, error)
}

// SelfBinary is the running a2h executable.
type SelfBinary interface {
	// Path is the executable's file, symlinks resolved.
	Path() (string, error)
	// Replace puts binary in place of the file at path so the next start
	// runs it; on error the old file is left as it was.
	Replace(path string, binary []byte) error
	// CleanupOld removes what an earlier Replace left behind (the old
	// executable on Windows). It never fails.
	CleanupOld(path string)
	// CheckInBackground starts `a2h self-update --check` detached, so a
	// command never waits on the network.
	CheckInBackground(home string) error
}
