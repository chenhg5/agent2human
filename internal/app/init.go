package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/policy"
)

// InitResult is the outcome of Init.
type InitResult struct {
	Home          string   `json:"home"`
	Database      string   `json:"database"`
	SchemaVersion int      `json:"schema_version"`
	PolicyPack    PackInfo `json:"policy_pack"`
	Changes       []Change `json:"changes"`
}

// PackInfo identifies a policy pack.
type PackInfo struct {
	Name     string `json:"name"`
	Language string `json:"language"`
	SHA256   string `json:"sha256"`
	Counts   Counts `json:"counts"`
}

// PlanInit returns what Init would change. An existing database is a
// conflict unless force is set.
func (s *Service) PlanInit(force bool, lang string) ([]Change, *PackInfo, *policy.Pack, error) {
	dbPath := s.DBPath()
	dbExists := exists(dbPath)
	if dbExists && !force {
		return nil, nil, nil, Conflict("already_initialized",
			"a2h is ready to use; to start over, run a2h init --force (deletes all data)",
			"%s already exists", dbPath)
	}
	var changes []Change
	if !exists(s.Home) {
		changes = append(changes, Change{Op: "create", Kind: "directory", Target: s.Home})
	}
	if dbExists {
		changes = append(changes, Change{Op: "replace", Kind: "database", Target: dbPath, Detail: "existing data is deleted"})
	} else {
		changes = append(changes, Change{Op: "create", Kind: "database", Target: dbPath})
	}
	for _, m := range s.Stores.Migrations() {
		changes = append(changes, Change{Op: "apply", Kind: "migration", Target: fmt.Sprintf("%04d_%s", m.Version, m.Name)})
	}
	if lang == "" {
		lang = "zh"
	}
	raw := policy.DefaultPackFor(lang)
	pack, err := policy.Parse(raw)
	if err != nil {
		return nil, nil, nil, Internal(err, "the embedded default policy pack is invalid; report this as a bug")
	}
	name := "default" // the Chinese pack keeps its original name
	if lang == "en" {
		name = "default.en"
	}
	info := &PackInfo{Name: name, Language: lang, SHA256: policy.Hash(raw), Counts: countsOf(pack.Policy)}
	changes = append(changes, Change{Op: "apply", Kind: "policy_pack", Target: name, Detail: info.Counts.String()})
	return changes, info, pack, nil
}

// Init creates the home directory (0700) and the database (0600), applies
// migrations and loads the default policy pack for lang ("zh" or "en").
func (s *Service) Init(force bool, lang string) (*InitResult, error) {
	changes, info, pack, err := s.PlanInit(force, lang)
	if err != nil {
		return nil, err
	}
	dbPath := s.DBPath()
	if err := os.MkdirAll(s.Home, 0o700); err != nil {
		return nil, Internal(err, "check that the parent of "+s.Home+" is writable, or set A2H_HOME")
	}
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if err := os.Remove(dbPath + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, Internal(err, "close other programs using "+dbPath+" and retry")
		}
	}
	// The database holds phone numbers and emails: create it owner-only.
	// SQLite gives its -journal/-wal/-shm files the database file's mode.
	f, err := os.OpenFile(dbPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, Internal(err, "check that "+s.Home+" is writable")
	}
	f.Close()

	ctx := context.Background()
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	if _, err := s.applyPack(ctx, st, pack, info.Name, false, false, false, "init:"+info.Name); err != nil {
		return nil, err
	}
	for k, v := range map[string]string{
		"initialized_at":        time.Now().UTC().Format(time.RFC3339),
		"a2h_version":           s.Version,
		"default_policy_pack":   info.Name,
		"language":              info.Language,
		"default_policy_sha256": info.SHA256,
	} {
		if err := st.SetMeta(ctx, k, v); err != nil {
			return nil, Internal(err, "rerun with --force")
		}
	}
	if _, err := st.CommitReview(ctx, nil, nil, func(state *domain.ReviewState) error {
		state.Levels["global"] = "all"
		state.History = append(state.History, domain.ReviewChange{Scope: "global", From: "legacy", To: "all", By: "system", Via: "init", Reason: "new_home", At: s.reviewNow().Format(time.RFC3339Nano)})
		return nil
	}); err != nil {
		return nil, Internal(err, "rerun with --force")
	}
	version, err := st.SchemaVersion(ctx)
	if err != nil {
		return nil, Internal(err, "rerun with --force")
	}
	return &InitResult{Home: s.Home, Database: dbPath, SchemaVersion: version, PolicyPack: *info, Changes: changes}, nil
}
