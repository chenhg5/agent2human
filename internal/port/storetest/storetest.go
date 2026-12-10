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
	t.Run("MergeEvents", func(t *testing.T) { mergeEvents(t, f) })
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
	want.Locale = "zh-CN"
	want.Locales = map[string]*domain.LocaleLayer{"en-US": {Description: "US habits", Knobs: &domain.Knobs{Directness: ptr(4)}, DisableRules: []string{"concise"}}}
	want.Rules = append(want.Rules, domain.Rule{ID: "first_names", Scope: "locale:en-US", Category: "tone", Statement: "Use first names",
		Strength: "should", Enforcement: []string{"guide"}, Overridable: ptr(true), Enabled: ptr(true), Version: 1})
	want.Contacts = []domain.Contact{{ID: "c_zhang", Name: "张总", Locale: "zh-CN", Org: "示例科技", Tags: []string{"只看结论"},
		Roles:      []domain.ContactRole{{Role: "boss", Primary: true}, {Role: "partner"}},
		Identities: []domain.Identity{{Kind: "email", Value: "zhang@example.com"}, {Kind: "phone", Value: "+8613800000000"}},
		Knobs:      &domain.Knobs{Length: &domain.Length{MaxLines: ptr(3)}}}}
	want.Sort()
	_, hash := policy.Snapshot(want)
	pv, err := s.SavePolicy(ctx, want, port.PolicyRecord{Hash: hash, Source: "test", Changes: []string{"x"}})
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
	if pv, err := s.SavePolicy(ctx, got, port.PolicyRecord{Hash: hash, Source: "test"}); err != nil || pv != nil {
		t.Fatalf("save without changes: %+v %v", pv, err)
	}
	latest, err := s.LatestPolicyVersion(ctx)
	if err != nil || latest == nil || latest.ID != "pv_0001" {
		t.Fatalf("latest %+v %v", latest, err)
	}
	if got, err := s.GetPolicyVersion(ctx, "pv_0001"); err != nil || got == nil || got.SnapshotHash != hash {
		t.Fatalf("GetPolicyVersion(pv_0001) = %+v, %v", got, err)
	}
	for _, id := range []string{"pv_0002", "pv_1", "nope", ""} {
		if got, err := s.GetPolicyVersion(ctx, id); err != nil || got != nil {
			t.Fatalf("GetPolicyVersion(%q) = %+v, %v; want nil", id, got, err)
		}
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

func mergeEvents(t *testing.T, f port.StoreFactory) {
	ctx := context.Background()
	s := migrated(t, f)
	if evs, err := s.MergeEvents(ctx); err != nil || len(evs) != 0 {
		t.Fatalf("new store has events: %v %v", evs, err)
	}
	p := &domain.Policy{Contacts: []domain.Contact{{ID: "c_b", Name: "B"}}}
	ev := &domain.MergeEvent{Kind: "merge", ContactIDs: []string{"c_a", "c_b"},
		Identities: []domain.Identity{{Kind: "email", Value: "a@example.com"}},
		Snapshot:   []byte(`{"from":{"id":"c_a"}}`), Actor: "cli"}
	pv, err := s.SavePolicy(ctx, p, port.PolicyRecord{Hash: "h", Source: "cli:contact merge", Changes: []string{"x"}, Event: ev})
	if err != nil {
		t.Fatal(err)
	}
	if ev.ID != "me_0001" || ev.PolicyVersion != pv.ID {
		t.Fatalf("event not filled in: %+v", ev)
	}
	// An event without changes is not recorded.
	if _, err := s.SavePolicy(ctx, p, port.PolicyRecord{Event: &domain.MergeEvent{Kind: "link", Snapshot: []byte("{}"), Actor: "cli"}}); err != nil {
		t.Fatal(err)
	}
	evs, err := s.MergeEvents(ctx)
	if err != nil || len(evs) != 1 {
		t.Fatalf("events %v %v", evs, err)
	}
	got := evs[0]
	if got.ID != "me_0001" || got.Kind != "merge" || len(got.ContactIDs) != 2 || len(got.Identities) != 1 ||
		string(got.Snapshot) != `{"from":{"id":"c_a"}}` || got.PolicyVersion != pv.ID {
		t.Fatalf("event round trip: %+v", got)
	}
}

func ptr[T any](v T) *T { return &v }
