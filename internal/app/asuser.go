package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
)

// AsUserDryRunWindow is how long a dry run that turns ghostwriting on
// stays valid for the real change.
const AsUserDryRunWindow = time.Hour

func (s *Service) asUserMarker() string { return filepath.Join(s.Home, "as_user_dry_run") }

// guardAsUser lets a change turn ghostwriting (identity.mode as_user) on
// for a layer only after the same change ran with --dry-run within the
// hour: the agent has to show the user what changes and get consent
// first. Turning it off needs nothing.
func (s *Service) guardAsUser(cur, next *domain.Policy, dryRun bool) error {
	before := cur.AsUserLayers()
	var added []string
	for _, l := range next.AsUserLayers() {
		if !domain.Contains(before, l) {
			added = append(added, l)
		}
	}
	if len(added) == 0 {
		return nil
	}
	key := strings.Join(added, ",")
	if dryRun {
		_ = os.WriteFile(s.asUserMarker(), []byte(key+"\n"+strconv.FormatInt(time.Now().Unix(), 10)), 0o600)
		return nil
	}
	data, err := os.ReadFile(s.asUserMarker())
	if err == nil {
		k, at, _ := strings.Cut(string(data), "\n")
		sec, _ := strconv.ParseInt(at, 10, 64)
		if k == key && time.Since(time.Unix(sec, 0)) < AsUserDryRunWindow {
			os.Remove(s.asUserMarker())
			return nil
		}
	}
	e := Invalid("dry_run_required",
		"run the same command with --dry-run first, show the user what changes and get their consent to ghostwriting, then run it without --dry-run within the hour",
		"turning on ghostwriting (identity.mode as_user) for %s needs a dry run first", key)
	e.Details = map[string]any{"layers": added}
	return e
}
