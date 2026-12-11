package sqlite

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/chenhg5/agent2human/internal/port/storetest"
)

func TestContract(t *testing.T) { storetest.Run(t, Factory{}) }

func TestOpenRestrictsPermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a2h.db")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, want 0600", fi.Mode().Perm())
	}
}

// A migration that fails halfway leaves nothing behind: SQLite rolls back
// ALTER TABLE with the rest of the transaction.
func TestFailedMigrationRollsBackAlterTable(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "a2h.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	tx, err := s.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`ALTER TABLE meta ADD COLUMN extra TEXT; SELECT no_such_function()`); err == nil {
		t.Fatal("bad migration succeeded")
	}
	tx.Rollback()
	var n int
	if err := s.DB.QueryRow(`SELECT count(*) FROM pragma_table_info('meta') WHERE name = 'extra'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("column left behind: %d %v", n, err)
	}
}
