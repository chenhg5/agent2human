package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
	"github.com/chenhg5/agent2human/internal/update"
)

// UpdateFile caches the new-version check in the home: when it last ran,
// the newest release it found, and which versions a notice was shown for.
const UpdateFile = "update.json"

// Update check timing: a successful check is good for a day; a failed one
// (no network) is retried after an hour.
const (
	updateCheckEvery = 24 * time.Hour
	updateRetryAfter = time.Hour
)

// Download limits for a release's files.
const (
	maxChecksums = 1 << 20
	maxPackage   = 200 << 20
)

type updateCache struct {
	CheckedAt   string `json:"checked_at,omitempty"`
	AttemptedAt string `json:"attempted_at,omitempty"`
	Latest      string `json:"latest,omitempty"`
	Highlights  string `json:"highlights,omitempty"`
	URL         string `json:"url,omitempty"`
	// Notified maps a version to the day (YYYY-MM-DD) a notice about it
	// was last shown.
	Notified map[string]string `json:"notified,omitempty"`
}

func (s *Service) updateFile() string { return filepath.Join(s.Home, UpdateFile) }

func (s *Service) readUpdateCache() updateCache {
	var c updateCache
	if b, err := os.ReadFile(s.updateFile()); err == nil {
		json.Unmarshal(b, &c)
	}
	return c
}

// writeUpdateCache writes the cache atomically; it never creates the home.
func (s *Service) writeUpdateCache(c updateCache) error {
	if _, err := os.Stat(s.Home); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(s.updateFile(), b, 0o600)
}

// writeAtomic writes data to a temporary file next to path and renames it.
func writeAtomic(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(name, mode)
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		os.Remove(name)
	}
	return err
}

func (s *Service) goos() string {
	if s.GOOS != "" {
		return s.GOOS
	}
	return runtime.GOOS
}

func (s *Service) goarch() string {
	if s.GOARCH != "" {
		return s.GOARCH
	}
	return runtime.GOARCH
}

// UpdateStatus is what a2h knows about newer releases, from the last check.
type UpdateStatus struct {
	Version         string `json:"version"`
	Latest          string `json:"latest,omitempty"`
	UpdateAvailable bool   `json:"update_available"`
	Highlights      string `json:"highlights,omitempty"`
	URL             string `json:"url,omitempty"`
	CheckedAt       string `json:"checked_at,omitempty"`
}

// UpdateStatus reads the cached check; it never goes to the network.
func (s *Service) UpdateStatus() UpdateStatus {
	c := s.readUpdateCache()
	st := UpdateStatus{Version: s.Version, Latest: c.Latest, CheckedAt: c.CheckedAt}
	if c.Latest != "" && update.Compare(c.Latest, s.Version) > 0 {
		st.UpdateAvailable, st.Highlights, st.URL = true, c.Highlights, c.URL
	}
	return st
}

// UpdateCheckDue reports whether a background check should run now: the
// home exists, the last check is more than a day old and no attempt was
// made in the last hour. It records the attempt, so concurrent commands
// do not all start one.
func (s *Service) UpdateCheckDue(now time.Time) bool {
	if s.Releases == nil || s.Bin == nil {
		return false
	}
	if fi, err := os.Stat(s.Home); err != nil || !fi.IsDir() {
		return false
	}
	c := s.readUpdateCache()
	if t, err := time.Parse(time.RFC3339, c.CheckedAt); err == nil && now.Sub(t) < updateCheckEvery {
		return false
	}
	if t, err := time.Parse(time.RFC3339, c.AttemptedAt); err == nil && now.Sub(t) < updateRetryAfter {
		return false
	}
	c.AttemptedAt = now.UTC().Format(time.RFC3339)
	return s.writeUpdateCache(c) == nil
}

// Notice is a short message for the agent at the top of some outputs.
type Notice struct {
	Code    string `json:"code"` // update_available
	Current string `json:"current"`
	Latest  string `json:"latest"`
	Message string `json:"message"`
}

// UpdateNotice returns the update_available notice when a newer release is
// known and no notice for it was shown in this home today; showing it is
// recorded. Nil otherwise.
func (s *Service) UpdateNotice(now time.Time) *Notice {
	st := s.UpdateStatus()
	if !st.UpdateAvailable {
		return nil
	}
	c := s.readUpdateCache()
	day := now.UTC().Format("2006-01-02")
	if c.Notified[st.Latest] == day {
		return nil
	}
	c.Notified = map[string]string{st.Latest: day} // older versions no longer matter
	if s.writeUpdateCache(c) != nil {
		return nil // cannot record it: stay quiet rather than repeat
	}
	lang := i18n.Default
	if p, err := s.load(); err == nil {
		lang = policyLang(p)
	}
	msg := i18n.T(lang, "update.notice", st.Latest, st.Version)
	if st.Highlights != "" {
		msg = i18n.T(lang, "update.notice_highlights", st.Latest, st.Version, st.Highlights)
	}
	return &Notice{Code: "update_available", Current: st.Version, Latest: st.Latest, Message: msg}
}

// SelfUpdateInput are the options of a2h self-update.
type SelfUpdateInput struct {
	Version string // a release tag; empty: the latest release
	Check   bool   // only look, download nothing
	DryRun  bool   // say what would happen
	Yes     bool   // confirm a downgrade
}

// SelfUpdateResult is the outcome of a2h self-update.
type SelfUpdateResult struct {
	From            string   `json:"from"`
	To              string   `json:"to"`
	UpToDate        bool     `json:"up_to_date"`
	UpdateAvailable bool     `json:"update_available"`
	Downgrade       bool     `json:"downgrade,omitempty"`
	Asset           string   `json:"asset,omitempty"`
	Verified        bool     `json:"verified"`
	Replaced        bool     `json:"replaced"`
	Executable      string   `json:"executable,omitempty"`
	SkillsUpdated   []string `json:"skills_updated"`
	SkillsFailed    []string `json:"skills_failed,omitempty"`
	Highlights      string   `json:"highlights,omitempty"`
	URL             string   `json:"url,omitempty"`
	Message         string   `json:"message"`
	// Steps is what a dry run would do.
	Steps  []string `json:"steps,omitempty"`
	DryRun bool     `json:"dry_run,omitempty"`
}

// SelfUpdate replaces this a2h with a release (the latest by default),
// verified against the release's checksums.txt, then updates the skills
// installed with a2h skills install. If any step before the replace
// fails, nothing is changed.
func (s *Service) SelfUpdate(ctx context.Context, in SelfUpdateInput) (*SelfUpdateResult, error) {
	if s.Releases == nil || s.Bin == nil {
		return nil, Invalid("self_update_unavailable", "install a release build of a2h (see INSTALL.md)", "this a2h build cannot update itself")
	}
	lang := s.lang()
	rel, err := s.findRelease(ctx, in.Version)
	if err != nil {
		return nil, err
	}
	from := s.Version
	res := &SelfUpdateResult{From: from, To: rel.Tag, SkillsUpdated: []string{}, Highlights: update.Highlights(rel.Notes), URL: rel.URL}
	cmp := update.Compare(rel.Tag, from)
	if in.Version == "" {
		s.rememberLatest(rel)
	}
	if cmp == 0 || (cmp < 0 && in.Version == "") {
		res.UpToDate, res.To = true, from
		res.Message = i18n.T(lang, "update.up_to_date", from)
		return res, nil
	}
	res.UpdateAvailable = cmp > 0
	res.Downgrade = cmp < 0
	res.Asset = update.AssetName(rel.Tag, s.goos(), s.goarch())
	if in.Check {
		res.Message = i18n.T(lang, "update.check", rel.Tag, from)
		if res.Downgrade {
			res.Message = i18n.T(lang, "update.check_older", rel.Tag, from)
		}
		return res, nil
	}
	if res.Downgrade && !in.Yes && !in.DryRun {
		return nil, Invalid("confirmation_required", "pass --yes to install the older version "+rel.Tag, "%s is older than the running %s", rel.Tag, from)
	}
	asset, sums := rel.Asset(res.Asset), rel.Asset(update.ChecksumsFile)
	if asset == nil || sums == nil {
		names := []string{}
		for _, a := range rel.Assets {
			names = append(names, a.Name)
		}
		e := NotFound("package_not_found", "download a package from the release page by hand, or build from source", "release %s has no %s for this platform", rel.Tag, missingName(asset, sums, res.Asset))
		e.Details = map[string]any{"assets": names}
		return nil, e
	}
	exe, err := s.Bin.Path()
	if err != nil {
		return nil, Internal(err, "run a2h self-update from the installed a2h")
	}
	res.Executable = exe
	dirs := s.skillDirs()
	if in.DryRun {
		res.DryRun = true
		res.Steps = []string{"download " + res.Asset + " and " + update.ChecksumsFile, "verify its SHA-256 against " + update.ChecksumsFile, "replace " + exe}
		for _, d := range dirs {
			res.Steps = append(res.Steps, "update the a2h skills in "+d)
		}
		res.Message = i18n.T(lang, "update.check", rel.Tag, from)
		return res, nil
	}
	sumData, err := s.Releases.Download(ctx, sums.URL, maxChecksums)
	if err != nil {
		return nil, Unavailable("download_failed", "check the network and retry; nothing was changed", "downloading %s: %v", update.ChecksumsFile, err)
	}
	want, ok := update.Checksum(sumData, res.Asset)
	if !ok {
		return nil, NotFound("checksum_missing", "report this; download the package by hand meanwhile", "%s lists no checksum for %s", update.ChecksumsFile, res.Asset)
	}
	data, err := s.Releases.Download(ctx, asset.URL, maxPackage)
	if err != nil {
		return nil, Unavailable("download_failed", "check the network and retry; nothing was changed", "downloading %s: %v", res.Asset, err)
	}
	if got := update.SHA256(data); got != want {
		e := Unavailable("checksum_mismatch", "retry; if it fails again, report it. Nothing was changed", "%s does not match its checksum (the download may be damaged)", res.Asset)
		e.Details = map[string]any{"want": want, "got": got}
		return nil, e
	}
	res.Verified = true
	pkg, err := update.Extract(data, res.Asset, update.PackageName(rel.Tag, s.goos(), s.goarch()), s.goos())
	if err != nil {
		return nil, &Error{Kind: KindInternal, Code: "package_incomplete", Suggestion: "report this; nothing was changed", Message: res.Asset + ": " + err.Error()}
	}
	if err := s.Bin.Replace(exe, pkg.Binary); err != nil {
		return nil, Internal(err, "check that you can write to "+filepath.Dir(exe)+"; the old a2h is still in place")
	}
	res.Replaced = true
	if len(pkg.Skills) > 0 {
		for _, d := range dirs {
			if err := writeSkills(d, pkg.Skills); err != nil {
				res.SkillsFailed = append(res.SkillsFailed, d)
				continue
			}
			res.SkillsUpdated = append(res.SkillsUpdated, d)
		}
	}
	s.rememberLatest(rel)
	res.Message = i18n.T(lang, "update.done", from, rel.Tag)
	return res, nil
}

func missingName(asset, sums *domain.ReleaseAsset, name string) string {
	if asset == nil {
		return name
	}
	return update.ChecksumsFile
}

// findRelease looks up the release to install: the tag asked for, or the
// latest release.
func (s *Service) findRelease(ctx context.Context, version string) (*domain.Release, error) {
	if version == "" {
		rel, err := s.Releases.Latest(ctx)
		if err != nil {
			return nil, Unavailable("release_lookup_failed", "check the network and retry", "cannot look up the latest release: %v", err)
		}
		return rel, nil
	}
	v := update.Parse(version)
	if !v.Valid() {
		return nil, Invalid("invalid_version", "pass a release tag such as v0.8.0", "%q is not a version", version)
	}
	rel, err := s.Releases.Release(ctx, v.Tag())
	if err != nil {
		return nil, Unavailable("release_lookup_failed", "check the network and retry", "cannot look up release %s: %v", v.Tag(), err)
	}
	if rel == nil {
		return nil, NotFound("release_not_found", "see the releases at https://github.com/chenhg5/agent2human/releases", "there is no release %s", v.Tag())
	}
	return rel, nil
}

// rememberLatest records a successful lookup of the latest release.
func (s *Service) rememberLatest(rel *domain.Release) {
	c := s.readUpdateCache()
	c.CheckedAt = time.Now().UTC().Format(time.RFC3339)
	if c.Latest == "" || update.Compare(rel.Tag, c.Latest) >= 0 {
		c.Latest, c.Highlights, c.URL = rel.Tag, update.Highlights(rel.Notes), rel.URL
	}
	s.writeUpdateCache(c)
}

// lang is the policy's language, or the default when there is no policy.
func (s *Service) lang() string {
	if p, err := s.load(); err == nil {
		return policyLang(p)
	}
	return i18n.Default
}
