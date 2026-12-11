// Package sqlite implements port.Store on SQLite (modernc.org/sqlite, no cgo). Schema changes are numbered
// SQL migrations embedded in the binary (migrations/NNNN_name.sql) and are
// applied in order; applied versions are recorded in schema_migrations.
package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/port"
	_ "modernc.org/sqlite" // pure-Go SQLite driver, registered as "sqlite"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// migration is one numbered schema change.
type migration struct {
	Version int
	Name    string
	SQL     string
}

// Factory opens SQLite stores. It implements port.StoreFactory.
type Factory struct{}

var _ port.StoreFactory = Factory{}
var _ port.Store = (*Store)(nil)

// Open opens (creating if needed) the database file at path.
func (Factory) Open(path string) (port.Store, error) { return Open(path) }

// Migrations lists the embedded migrations.
func (Factory) Migrations() []port.Migration {
	var out []port.Migration
	for _, m := range migrations() {
		out = append(out, port.Migration{Version: m.Version, Name: m.Name})
	}
	return out
}

// migrations returns all embedded migrations in version order.
func migrations() []migration {
	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		panic(err)
	}
	var out []migration
	for _, e := range entries {
		base := strings.TrimSuffix(e.Name(), ".sql")
		num, name, ok := strings.Cut(base, "_")
		v, err := strconv.Atoi(num)
		if !ok || err != nil {
			panic(fmt.Sprintf("store: bad migration file name %q (want NNNN_name.sql)", e.Name()))
		}
		body, err := migrationFS.ReadFile("migrations/" + e.Name())
		if err != nil {
			panic(err)
		}
		out = append(out, migration{Version: v, Name: name, SQL: string(body)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	for i, m := range out {
		if m.Version != i+1 {
			panic(fmt.Sprintf("store: migrations must be numbered 1..n without gaps; got %d at position %d", m.Version, i+1))
		}
	}
	return out
}

// Store wraps an open SQLite database.
type Store struct {
	DB   *sql.DB
	path string
}

// Open opens (creating if needed) the database file at path.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	restrictPermissions(path)
	return &Store{DB: db, path: path}, nil
}

// restrictPermissions makes the database and its sidecar files owner-only:
// they hold contact details. Errors are ignored (e.g. a read-only copy).
func restrictPermissions(path string) {
	for _, suffix := range []string{"", "-journal", "-wal", "-shm", lockSuffix} {
		if fi, err := os.Stat(path + suffix); err == nil && fi.Mode().Perm()&0o077 != 0 {
			os.Chmod(path+suffix, 0o600)
		}
	}
}

// Close closes the database.
func (s *Store) Close() error { return s.DB.Close() }

// pending returns the migrations not yet applied.
func (s *Store) pending(ctx context.Context) ([]migration, error) {
	current, err := s.SchemaVersion(ctx)
	if err != nil {
		return nil, err
	}
	var out []migration
	for _, m := range migrations() {
		if m.Version > current {
			out = append(out, m)
		}
	}
	return out, nil
}

// SchemaVersion returns the highest applied migration, 0 for a new database.
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx,
		`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='schema_migrations'`).Scan(&n)
	if err != nil || n == 0 {
		return 0, err
	}
	var v sql.NullInt64
	if err := s.DB.QueryRowContext(ctx, `SELECT max(version) FROM schema_migrations`).Scan(&v); err != nil {
		return 0, err
	}
	return int(v.Int64), nil
}

// Migrate applies all pending migrations, each in its own transaction
// together with its schema_migrations row, so a failed one leaves nothing
// behind (SQLite rolls back ALTER TABLE too). Callers that may run in
// several processes at once hold LockUpgrade around it.
func (s *Store) Migrate(ctx context.Context) ([]port.Migration, error) {
	if _, err := s.DB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    INTEGER PRIMARY KEY,
		name       TEXT NOT NULL,
		applied_at TEXT NOT NULL
	)`); err != nil {
		return nil, err
	}
	pending, err := s.pending(ctx)
	if err != nil {
		return nil, err
	}
	var applied []port.Migration
	for _, m := range pending {
		tx, err := s.DB.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		// Another process may have applied it since pending was read
		// (one that does not take the upgrade lock, e.g. an older a2h).
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations WHERE version = ?`, m.Version).Scan(&n); err != nil {
			tx.Rollback()
			return nil, err
		}
		if n > 0 {
			tx.Rollback()
			continue
		}
		if _, err := tx.ExecContext(ctx, m.SQL); err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("migration %04d_%s: %w", m.Version, m.Name, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(version, name, applied_at) VALUES (?, ?, ?)`,
			m.Version, m.Name, time.Now().UTC().Format(time.RFC3339)); err != nil {
			tx.Rollback()
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		applied = append(applied, port.Migration{Version: m.Version, Name: m.Name})
	}
	return applied, nil
}

// SetMeta stores a metadata value.
func (s *Store) SetMeta(ctx context.Context, key, value string) error {
	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO meta(key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// Meta reads a metadata value; ok is false when it is not set.
func (s *Store) Meta(ctx context.Context, key string) (value string, ok bool, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = ?`, key).Scan(&value)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	return value, err == nil, err
}
