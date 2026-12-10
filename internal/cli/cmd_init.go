package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/chenhg5/agent2human/internal/policy"
	"github.com/chenhg5/agent2human/internal/store"
)

// DBFile is the database file name inside $A2H_HOME.
const DBFile = "a2h.db"

// Home resolves the data directory: $A2H_HOME, else $HOME/.a2h.
func (a *App) Home() (string, error) {
	if h := a.Getenv("A2H_HOME"); h != "" {
		return filepath.Abs(h)
	}
	if h := a.Getenv("HOME"); h != "" {
		return filepath.Join(h, ".a2h"), nil
	}
	return "", &Error{Code: "no_home", Message: "neither A2H_HOME nor HOME is set",
		Suggestion: "set A2H_HOME to the directory a2h should use", Exit: ExitError}
}

// InitResult is the output of `a2h init`.
type InitResult struct {
	Home          string   `json:"home"`
	Database      string   `json:"database"`
	SchemaVersion int      `json:"schema_version"`
	PolicyPack    PackInfo `json:"policy_pack"`
	Changes       []Change `json:"changes"`
}

// PackInfo identifies the policy pack loaded at init.
type PackInfo struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Counts Counts `json:"counts"`
}

func initCommand() *Command {
	return &Command{
		Name:    "init",
		Summary: "Create the data directory and database and load the default policy pack",
		Examples: []Example{
			{"a2h init", "set up $A2H_HOME (default ~/.a2h)"},
			{"a2h init --dry-run", "preview; exits 10, writes nothing"},
			{"a2h init --force", "delete and recreate an existing database"},
			{"A2H_HOME=/tmp/a2h-test a2h init", "use another directory"},
		},
		Flags: []Flag{
			{Name: "force", Type: FlagBool, Default: false,
				Description: "Recreate the database if it exists (deletes all data in it)"},
		},
		Mutates:   true,
		ExitCodes: []int{ExitOK, ExitError, ExitUsage, ExitConflict, ExitDryRun},
		Output:    "{home, database, schema_version, policy_pack, changes[]}",
		Run:       runInit,
	}
}

func runInit(ctx *Context) (any, error) {
	home, err := ctx.App.Home()
	if err != nil {
		return nil, err
	}
	dbPath := filepath.Join(home, DBFile)
	force := ctx.Bool("force")

	var changes []Change
	homeExists := exists(home)
	dbExists := exists(dbPath)
	if dbExists && !force {
		return nil, Conflict("already_initialized",
			"a2h is ready to use; to start over, run a2h init --force (deletes all data)",
			"%s already exists", dbPath)
	}
	if !homeExists {
		changes = append(changes, Change{Op: "create", Kind: "directory", Target: home})
	}
	if dbExists {
		changes = append(changes, Change{Op: "replace", Kind: "database", Target: dbPath, Detail: "existing data is deleted"})
	} else {
		changes = append(changes, Change{Op: "create", Kind: "database", Target: dbPath})
	}
	for _, m := range store.Migrations() {
		changes = append(changes, Change{Op: "apply", Kind: "migration", Target: fmt.Sprintf("%04d_%s", m.Version, m.Name)})
	}
	raw := policy.DefaultPack()
	pack, err := policy.Parse(raw)
	if err != nil {
		return nil, Internal(err, "the embedded default policy pack is invalid; report this as a bug")
	}
	info := PackInfo{Name: "default", SHA256: policy.Hash(raw), Counts: countsOf(pack.Policy)}
	changes = append(changes, Change{Op: "apply", Kind: "policy_pack", Target: "default", Detail: info.Counts.String()})

	if ctx.DryRun {
		return &DryRun{DryRun: true, Command: "init", Changes: changes}, nil
	}

	if err := os.MkdirAll(home, 0o700); err != nil {
		return nil, Internal(err, "check that the parent of "+home+" is writable, or set A2H_HOME")
	}
	if dbExists {
		for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
			if err := os.Remove(dbPath + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, Internal(err, "close other programs using "+dbPath+" and retry")
			}
		}
	}
	// The database holds phone numbers and emails: create it owner-only.
	// SQLite gives its -journal/-wal/-shm files the database file's mode.
	f, err := os.OpenFile(dbPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, Internal(err, "check that "+home+" is writable")
	}
	f.Close()
	bg := context.Background()
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, Internal(err, "check that "+home+" is writable")
	}
	defer s.Close()
	if _, err := s.Migrate(bg); err != nil {
		return nil, Internal(err, "report this as a bug; the database may be half-initialized, rerun with --force")
	}
	if _, err := applyPack(nil, s, pack, "default", false, "init:default"); err != nil {
		return nil, err
	}
	for k, v := range map[string]string{
		"initialized_at":        time.Now().UTC().Format(time.RFC3339),
		"a2h_version":           Version,
		"default_policy_pack":   info.Name,
		"default_policy_sha256": info.SHA256,
	} {
		if err := s.SetMeta(bg, k, v); err != nil {
			return nil, Internal(err, "rerun with --force")
		}
	}
	version, err := s.SchemaVersion(bg)
	if err != nil {
		return nil, Internal(err, "rerun with --force")
	}
	return InitResult{Home: home, Database: dbPath, SchemaVersion: version, PolicyPack: info, Changes: changes}, nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
