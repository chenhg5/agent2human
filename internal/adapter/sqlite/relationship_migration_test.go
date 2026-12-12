package sqlite

import (
	"context"
	"path/filepath"
	"testing"
)

func TestAwaitingStarterMigration(t *testing.T) {
	for _, tc := range []struct{ name, edit, want string }{
		{"default", "", "own_outbound"},
		{"edited about", "UPDATE memory_kinds SET about='Custom description' WHERE name='awaiting'", "none"},
		{"edited auto confirm", "UPDATE memory_kinds SET auto_confirm='always' WHERE name='awaiting'", "always"},
		{"replacement kind", "UPDATE memory_kinds SET built_in_starter=0 WHERE name='awaiting'", "none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := Open(filepath.Join(t.TempDir(), "a2h.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			ctx := context.Background()
			for _, m := range migrations() {
				if m.Version > 25 {
					break
				}
				if _, err := s.DB.ExecContext(ctx, m.SQL); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := s.DB.ExecContext(ctx, "CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, name TEXT, applied_at TEXT); INSERT INTO schema_migrations VALUES (25, 'relationship', '')"); err != nil {
				t.Fatal(err)
			}
			if tc.edit != "" {
				if _, err := s.DB.ExecContext(ctx, tc.edit); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := s.Migrate(ctx); err != nil {
				t.Fatal(err)
			}
			k, err := s.GetMemoryKind(ctx, "awaiting")
			if err != nil || k == nil || k.AutoConfirm != tc.want {
				t.Fatalf("awaiting = %+v, %v; want %s", k, err, tc.want)
			}
		})
	}
}
