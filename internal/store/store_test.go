package store

import (
	"context"
	"path/filepath"
	"testing"
)

func TestMigrateIsIdempotent(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "a2h.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if v, _ := s.SchemaVersion(ctx); v != 0 {
		t.Fatalf("new database: schema version %d, want 0", v)
	}
	applied, err := s.Migrate(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != LatestVersion() {
		t.Fatalf("applied %d migrations, want %d", len(applied), LatestVersion())
	}
	again, err := s.Migrate(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Fatalf("second migrate applied %d migrations, want 0", len(again))
	}
	if v, _ := s.SchemaVersion(ctx); v != LatestVersion() {
		t.Fatalf("schema version %d, want %d", v, LatestVersion())
	}
}

func TestMeta(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "a2h.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.Meta(ctx, "k"); ok {
		t.Fatal("unset key reported as set")
	}
	for _, v := range []string{"one", "two"} {
		if err := s.SetMeta(ctx, "k", v); err != nil {
			t.Fatal(err)
		}
		got, ok, err := s.Meta(ctx, "k")
		if err != nil || !ok || got != v {
			t.Fatalf("Meta = %q, %v, %v; want %q", got, ok, err, v)
		}
	}
}

func TestMigrationsAreNumberedWithoutGaps(t *testing.T) {
	for i, m := range Migrations() {
		if m.Version != i+1 || m.Name == "" || m.SQL == "" {
			t.Fatalf("migration %d: %+v", i, m)
		}
	}
}
