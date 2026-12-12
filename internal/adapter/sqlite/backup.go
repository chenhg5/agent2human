package sqlite

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// SnapshotTo writes a consistent copy of the database to path (VACUUM
// INTO: a single file, no journal, readable while a2h keeps writing).
// path must not exist yet.
func (s *Store) SnapshotTo(ctx context.Context, path string) error {
	if _, err := s.DB.ExecContext(ctx, `VACUUM INTO ?`, path); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

// IntegrityCheck runs SQLite's integrity_check and reports anything but
// "ok" as an error.
func (s *Store) IntegrityCheck(ctx context.Context) error {
	rows, err := s.DB.QueryContext(ctx, `PRAGMA integrity_check`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var problems []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return err
		}
		if line != "ok" {
			problems = append(problems, line)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(problems) > 0 {
		return fmt.Errorf("integrity check failed: %s", strings.Join(problems, "; "))
	}
	return nil
}

// countTables are the record kinds a backup manifest counts, by table.
var countTables = []struct{ name, table string }{
	{"contacts", "contacts"}, {"groups", "groups"}, {"rules", "rules"}, {"formats", "formats"},
	{"voice_examples", "style_examples"}, {"voice_corrections", "voice_corrections"},
	{"messages", "message_log"}, {"checks", "checks"}, {"approvals", "approvals"}, {"policy_versions", "policy_versions"},
	{"memories", "memories"}, {"memory_kinds", "memory_kinds"}, {"outcomes", "outcomes"},
}

// Counts returns how many records of each kind the store holds (a kind
// whose table does not exist yet counts 0).
func (s *Store) Counts(ctx context.Context) (map[string]int, error) {
	out := map[string]int{}
	for _, t := range countTables {
		var exists int
		if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, t.table).Scan(&exists); err != nil {
			return nil, err
		}
		n := 0
		if exists > 0 {
			if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM "`+t.table+`"`).Scan(&n); err != nil {
				return nil, err
			}
		}
		out[t.name] = n
	}
	return out, nil
}
