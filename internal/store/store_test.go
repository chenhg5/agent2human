package store

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/policy"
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

func TestSaveLoadPolicyRoundTrip(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "a2h.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	pack, err := policy.Parse(policy.DefaultPack())
	if err != nil {
		t.Fatal(err)
	}
	want := policy.Merge(&domain.Policy{}, pack.Policy, false)
	want.Contacts = []domain.Contact{{ID: "c_zhang", Name: "张总",
		Roles:      []domain.ContactRole{{Role: "boss", Primary: true}, {Role: "partner"}},
		Identities: []domain.Identity{{Kind: "email", Value: "zhang@example.com"}, {Kind: "phone", Value: "+8613800000000"}}}}
	_, hash := policy.Snapshot(want)
	pv, err := s.SavePolicy(ctx, want, hash, "test", []string{"x"})
	if err != nil {
		t.Fatal(err)
	}
	if pv.Name != "pv_0001" {
		t.Fatalf("version %s", pv.Name)
	}
	got, err := s.LoadPolicy(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if d := policy.Diff(want, got); len(d) != 0 {
		t.Fatalf("load differs from save: %+v", d)
	}
	if _, h := policy.Snapshot(got); h != hash {
		t.Fatal("snapshot hash changed after load")
	}
	latest, _ := s.LatestPolicyVersion(ctx)
	if latest == nil || latest.Name != "pv_0001" || latest.SnapshotHash != hash {
		t.Fatalf("latest %+v", latest)
	}
}
