// Package storetest is the contract test for port.Store. Every store
// implementation runs it from its own tests:
//
//	func TestContract(t *testing.T) { storetest.Run(t, sqlite.Factory{}) }
package storetest

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/policy"
	"github.com/chenhg5/agent2human/internal/port"
)

// Run runs the store contract against f.
func Run(t *testing.T, f port.StoreFactory) {
	t.Run("MigrationsNumbered", func(t *testing.T) { migrationsNumbered(t, f) })
	t.Run("MigrateIdempotent", func(t *testing.T) { migrateIdempotent(t, f) })
	t.Run("Meta", func(t *testing.T) { meta(t, f) })
	t.Run("PolicyRoundTrip", func(t *testing.T) { policyRoundTrip(t, f) })
	t.Run("EmptyPolicy", func(t *testing.T) { emptyPolicy(t, f) })
}

func open(t *testing.T, f port.StoreFactory) port.Store {
	t.Helper()
	s, err := f.Open(filepath.Join(t.TempDir(), "a2h.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func migrated(t *testing.T, f port.StoreFactory) port.Store {
	t.Helper()
	s := open(t, f)
	if _, err := s.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s
}

func migrationsNumbered(t *testing.T, f port.StoreFactory) {
	ms := f.Migrations()
	if len(ms) == 0 {
		t.Fatal("no migrations")
	}
	for i, m := range ms {
		if m.Version != i+1 || m.Name == "" {
			t.Fatalf("migration %d: %+v (want versions 1..n without gaps)", i, m)
		}
	}
}

func migrateIdempotent(t *testing.T, f port.StoreFactory) {
	ctx := context.Background()
	s := open(t, f)
	if v, _ := s.SchemaVersion(ctx); v != 0 {
		t.Fatalf("new store: schema version %d, want 0", v)
	}
	applied, err := s.Migrate(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != len(f.Migrations()) {
		t.Fatalf("applied %d migrations, want %d", len(applied), len(f.Migrations()))
	}
	again, err := s.Migrate(ctx)
	if err != nil || len(again) != 0 {
		t.Fatalf("second migrate applied %d (%v), want 0", len(again), err)
	}
	if v, _ := s.SchemaVersion(ctx); v != len(f.Migrations()) {
		t.Fatalf("schema version %d, want %d", v, len(f.Migrations()))
	}
}

func meta(t *testing.T, f port.StoreFactory) {
	ctx := context.Background()
	s := migrated(t, f)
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

func policyRoundTrip(t *testing.T, f port.StoreFactory) {
	ctx := context.Background()
	s := migrated(t, f)
	pack, err := policy.Parse(policy.DefaultPack())
	if err != nil {
		t.Fatal(err)
	}
	want := policy.Merge(&domain.Policy{}, pack.Policy, false)
	want.Channels = []domain.Channel{{ID: "lark", Name: "飞书", Knobs: &domain.Knobs{Emoji: ptr("few")}, DisableRules: []string{"concise"}}}
	want.Contacts = []domain.Contact{{ID: "c_zhang", Name: "张总", Org: "示例科技", Tags: []string{"只看结论"},
		Roles:      []domain.ContactRole{{Role: "boss", Primary: true}, {Role: "partner"}},
		Identities: []domain.Identity{{Kind: "email", Value: "zhang@example.com"}, {Kind: "phone", Value: "+8613800000000"}},
		Knobs:      &domain.Knobs{Length: &domain.Length{MaxLines: ptr(3)}}}}
	_, hash := policy.Snapshot(want)
	pv, err := s.SavePolicy(ctx, want, hash, "test", []string{"x"})
	if err != nil {
		t.Fatal(err)
	}
	if pv == nil || pv.ID != "pv_0001" || pv.SnapshotHash != hash {
		t.Fatalf("version %+v", pv)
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
	// Saving without changes records no version.
	if pv, err := s.SavePolicy(ctx, got, hash, "test", nil); err != nil || pv != nil {
		t.Fatalf("save without changes: %+v %v", pv, err)
	}
	latest, err := s.LatestPolicyVersion(ctx)
	if err != nil || latest == nil || latest.ID != "pv_0001" {
		t.Fatalf("latest %+v %v", latest, err)
	}
}

func emptyPolicy(t *testing.T, f port.StoreFactory) {
	ctx := context.Background()
	s := migrated(t, f)
	p, err := s.LoadPolicy(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Roles)+len(p.Rules)+len(p.Contacts) != 0 || p.Knobs != nil {
		t.Fatalf("new store has policy: %+v", p)
	}
	if v, err := s.LatestPolicyVersion(ctx); err != nil || v != nil {
		t.Fatalf("new store has a version: %+v %v", v, err)
	}
}

func ptr[T any](v T) *T { return &v }
