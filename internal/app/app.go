// Package app holds a2h's use cases (init, policy validate/apply/export,
// ...). It orchestrates the pure core (domain, policy, resolve, check)
// and the ports (port.Store); it never sees a concrete adapter and never
// parses command lines. internal/cli calls it; cmd/a2h wires its ports.
package app

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/chenhg5/agent2human/internal/port"
)

// DBFile is the database file name inside the a2h home.
const DBFile = "a2h.db"

// Service runs use cases against one a2h home directory.
type Service struct {
	Home    string // data directory, e.g. ~/.a2h
	Stores  port.StoreFactory
	Now     func() time.Time // optional clock for review decisions and windows
	Version string           // a2h build version, recorded at init
	Fetch   port.Fetcher     // downloads avatars when asked; nil: none
	// Getenv reads the environment (a judge's key); nil: nothing is set.
	Getenv func(string) string
	// Via is where the user's decisions in this session are made: cli
	// (the default), web or chat. Said is the user's own words when they
	// agreed in a conversation. Both go into the records of what is
	// decided (policy versions, approvals): a trail, not proof.
	Via, Said string
	// Releases and Bin serve a2h self-update and the new-version check;
	// SkillFiles holds the skills built into this binary (skills/). Any
	// may be nil: the commands that need them then fail.
	Releases   port.Releases
	Bin        port.SelfBinary
	SkillFiles fs.FS
	// GOOS and GOARCH pick the release package; runtime values when empty.
	GOOS, GOARCH string
}

// DBPath is the database file of this home.
func (s *Service) DBPath() string { return filepath.Join(s.Home, DBFile) }

// Change is one entry of a structured diff (dry runs, apply results).
type Change struct {
	Op     string   `json:"op"` // create, update, delete, replace, apply
	Kind   string   `json:"kind"`
	Target string   `json:"target"`
	Detail string   `json:"detail,omitempty"`
	Fields []string `json:"fields,omitempty"` // for update: fields that change
}

// open opens the initialized store and applies pending migrations.
func (s *Service) open() (port.Store, error) {
	path := s.DBPath()
	if !exists(path) {
		return nil, NotFound("not_initialized", "run a2h init first (or set A2H_HOME to an initialized directory)",
			"no a2h database at %s", path)
	}
	st, err := s.Stores.Open(path)
	if err != nil {
		return nil, Internal(err, "check that "+path+" is readable")
	}
	if err := upgrade(context.Background(), st); err != nil {
		st.Close()
		return nil, Internal(err, "the database could not be upgraded; back it up and report this")
	}
	return st, nil
}

// upgrade applies pending migrations and the one-time policy upgrades.
// Processes opening the same database at once (the workbench and agents
// right after an update) take turns: each holds the store's upgrade lock
// and rereads the schema version and the upgrade markers inside it, so
// the first does the work and the others find it done.
func upgrade(ctx context.Context, st port.Store) error {
	unlock, err := st.LockUpgrade(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	if _, err := st.Migrate(ctx); err != nil {
		return err
	}
	return addDefaultRules(ctx, st)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil || !errors.Is(err, os.ErrNotExist)
}
