// Package storetest is the contract test for port.Store. Every store
// implementation runs it from its own tests:
//
//	func TestContract(t *testing.T) { storetest.Run(t, sqlite.Factory{}) }
package storetest

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	t.Run("Accounts", func(t *testing.T) { accounts(t, f) })
	t.Run("MessageLog", func(t *testing.T) { messageLog(t, f) })
	t.Run("GroupsAndAttributes", func(t *testing.T) { groupsAndAttributes(t, f) })
	t.Run("BriefSnapshots", func(t *testing.T) { briefSnapshots(t, f) })
	t.Run("Setup", func(t *testing.T) { setupSessions(t, f) })
	t.Run("GuessMarks", func(t *testing.T) { guessMarks(t, f) })
	t.Run("StyleObserved", func(t *testing.T) { styleObserved(t, f) })
	t.Run("StyleExamples", func(t *testing.T) { styleExamples(t, f) })
	t.Run("VoiceCorrections", func(t *testing.T) { voiceCorrections(t, f) })
	t.Run("PolicyHistory", func(t *testing.T) { policyHistory(t, f) })
	t.Run("Snapshot", func(t *testing.T) { snapshot(t, f) })
	t.Run("UpgradeLock", func(t *testing.T) { upgradeLock(t, f) })
}

// upgradeLock: a second store on the same file waits for the first
// holder's unlock, then gets the lock; the holder can still write.
func upgradeLock(t *testing.T, f port.StoreFactory) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "a2h.db")
	a, err := f.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := f.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	unlockA, err := a.LockUpgrade(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Migrate(ctx); err != nil {
		t.Fatalf("holder cannot write: %v", err)
	}
	got := make(chan error, 1)
	go func() {
		unlockB, err := b.LockUpgrade(ctx)
		if err == nil {
			unlockB()
		}
		got <- err
	}()
	select {
	case err := <-got:
		t.Fatalf("second lock did not wait (err %v)", err)
	case <-time.After(300 * time.Millisecond):
	}
	unlockA()
	select {
	case err := <-got:
		if err != nil {
			t.Fatalf("second lock after unlock: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("second lock never acquired")
	}
}

// snapshot: a copy taken while the store is open is a complete store of
// its own, passes the integrity check, and counts the same records.
func snapshot(t *testing.T, f port.StoreFactory) {
	ctx := context.Background()
	s := migrated(t, f)
	pack, err := policy.Parse(policy.DefaultPack())
	if err != nil {
		t.Fatal(err)
	}
	p := policy.Merge(&domain.Policy{}, pack.Policy, false)
	p.Contacts = []domain.Contact{{ID: "c_li", Name: "李工", Roles: []domain.ContactRole{{Role: "peer", Primary: true}}}}
	_, hash := policy.Snapshot(p)
	if _, err := s.SavePolicy(ctx, p, port.PolicyRecord{Hash: hash, Source: "test", Changes: []string{"x"}}); err != nil {
		t.Fatal(err)
	}
	want, err := s.Counts(ctx)
	if err != nil || want["contacts"] != 1 || want["rules"] != len(p.Rules) || want["policy_versions"] != 1 {
		t.Fatalf("Counts: %v %v", want, err)
	}
	if err := s.IntegrityCheck(ctx); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "copy.db")
	if err := s.SnapshotTo(ctx, dst); err != nil {
		t.Fatal(err)
	}
	if err := s.SnapshotTo(ctx, dst); err == nil {
		t.Fatal("SnapshotTo overwrote an existing file")
	}
	c, err := f.Open(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.IntegrityCheck(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := c.Counts(ctx)
	if err != nil || fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("copy counts %v, want %v (%v)", got, want, err)
	}
	if v, _ := c.SchemaVersion(ctx); v != len(f.Migrations()) {
		t.Fatalf("copy schema %d", v)
	}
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
	want.Platforms = []domain.PlatformLayer{{Name: "lark", Knobs: &domain.Knobs{Emoji: ptr("few")}, DisableRules: []string{"concise"}}}
	want.Locale = "zh-CN"
	want.Locales = map[string]*domain.LocaleLayer{"en-US": {Description: "US habits", Knobs: &domain.Knobs{Directness: ptr(4)}, DisableRules: []string{"concise"},
		Acknowledgements: []string{"ok", "got it"}}}
	want.Rules = append(want.Rules, domain.Rule{ID: "first_names", Scope: "locale:en-US", Category: "tone", Statement: "Use first names",
		Strength: "should", Enforcement: []string{"guide"}, Overridable: ptr(true), Enabled: ptr(true), Version: 1})
	want.Contacts = []domain.Contact{{ID: "c_zhang", Name: "张总", Locale: "zh-CN", Org: "示例科技", Tags: []string{"只看结论"},
		Roles:      []domain.ContactRole{{Role: "boss", Primary: true}, {Role: "partner"}},
		Identities: []domain.Identity{{Kind: "email", Value: "zhang@example.com"}, {Kind: "phone", Value: "+8613800000000"}},
		Accounts: domain.Accounts{
			{Platform: "lark", Fields: map[string]string{"open_id": "ou_zhang", "name": "张三"}},
			{Platform: "wechat", Primary: true, Fields: map[string]string{"wxid": "wxid_zhang", "remark": "张总-示例科技"}},
			{Platform: "wechat", Label: "personal", Fields: map[string]string{"wechat_id": "zhang_personal"}},
		},
		Knobs: &domain.Knobs{Length: &domain.Length{MaxLines: ptr(3)}}}}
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

// accounts: identifier fields are unique per platform across contacts,
// descriptive fields are not, and ContactByAccount finds the owner.
func accounts(t *testing.T, f port.StoreFactory) {
	ctx := context.Background()
	s := migrated(t, f)
	acc := func(platform, label string, kv ...string) domain.Account {
		a := domain.Account{Platform: platform, Label: label, Fields: map[string]string{}}
		for i := 0; i+1 < len(kv); i += 2 {
			a.Fields[kv[i]] = kv[i+1]
		}
		return a
	}
	p := &domain.Policy{Contacts: []domain.Contact{
		{ID: "c_li", Name: "李工", Accounts: domain.Accounts{acc("wechat", "", "wxid", "wxid_li", "remark", "同名")}},
		{ID: "c_zhang", Name: "张总", Accounts: domain.Accounts{
			acc("wechat", "", "wxid", "wxid_zhang", "remark", "同名"), // same remark is fine
			acc("slack", "", "user_id", "U0EXAMPLE1"),
			acc("line", "", "id", "line_zhang"), // unregistered platform
		}},
	}}
	domain.SortAccounts(p.Contacts[1].Accounts) // stores return accounts by platform, label
	if _, err := s.SavePolicy(ctx, p, port.PolicyRecord{Hash: "h1", Source: "test", Changes: []string{"x"}}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		ref  domain.AccountRef
		want string
	}{
		{domain.AccountRef{Platform: "wechat", Field: "wxid", Value: "wxid_zhang"}, "c_zhang"},
		{domain.AccountRef{Platform: "wechat", Field: "wxid", Value: "wxid_li"}, "c_li"},
		{domain.AccountRef{Platform: "slack", Field: "user_id", Value: "U0EXAMPLE1"}, "c_zhang"},
		{domain.AccountRef{Platform: "line", Field: "id", Value: "line_zhang"}, "c_zhang"},
		{domain.AccountRef{Platform: "wechat", Field: "remark", Value: "同名"}, ""},     // descriptive: not a lookup key
		{domain.AccountRef{Platform: "lark", Field: "wxid", Value: "wxid_zhang"}, ""}, // other platform
		{domain.AccountRef{Platform: "wechat", Field: "wxid", Value: "wxid_nobody"}, ""},
	} {
		if got, err := s.ContactByAccount(ctx, c.ref); err != nil || got != c.want {
			t.Errorf("ContactByAccount(%s) = %q, %v; want %q", c.ref, got, err, c.want)
		}
	}
	got, err := s.LoadPolicy(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if d := policy.Diff(p, got); len(d) != 0 {
		t.Fatalf("accounts round trip: %+v", d)
	}

	// The same identifier on two contacts is refused, and nothing is saved.
	dup := policy.Clone(p)
	dup.Contacts[0].Accounts = append(dup.Contacts[0].Accounts, acc("slack", "", "user_id", "U0EXAMPLE1"))
	if _, err := s.SavePolicy(ctx, dup, port.PolicyRecord{Hash: "h2", Source: "test", Changes: []string{"x"}}); err == nil {
		t.Fatal("duplicate slack user_id across contacts was saved")
	} else if strings.Contains(err.Error(), "U0EXAMPLE1") {
		t.Errorf("error repeats the identifier: %v", err)
	}
	if after, _ := s.LoadPolicy(ctx); len(policy.Diff(got, after)) != 0 {
		t.Fatal("a refused save changed the store")
	}
	// The same identifier on two platforms is fine.
	other := policy.Clone(p)
	other.Contacts[0].Accounts = append(other.Contacts[0].Accounts, acc("line", "", "id", "wxid_zhang"))
	if _, err := s.SavePolicy(ctx, other, port.PolicyRecord{Hash: "h3", Source: "test", Changes: []string{"x"}}); err != nil {
		t.Fatalf("same value on another platform: %v", err)
	}
}

// messageLog: checks and message log entries round-trip, filters work,
// and prune removes old entries and the checks nothing cites any more.
func messageLog(t *testing.T, f port.StoreFactory) {
	ctx := context.Background()
	s := migrated(t, f)
	if c, err := s.GetCheck(ctx, "ck_0001"); err != nil || c != nil {
		t.Fatalf("empty store has a check: %+v %v", c, err)
	}
	ck := &domain.CheckRecord{To: []string{"c_zhang"}, Scenario: "bad_news", TextSHA256: domain.TextHash("x"), Verdict: "unjudged", HardVerdict: "ok", Approval: "required", PolicyVersion: "pv_0001",
		Judge:            []domain.JudgeRecord{{RuleID: "no_insults", Question: "q", Strength: "must"}},
		IdentityOverride: &domain.IdentityOverride{Mode: "as_user", Configured: "agent", ConfiguredFrom: "default", Said: "这条用我的口吻发", Via: "cli"},
		GateReasons:      []domain.GateReason{{RuleID: "as_user_high_risk", Text: "代你发的坏消息，先给你过目", From: "global"}}}
	if err := s.SaveCheck(ctx, ck); err != nil || ck.ID != "ck_0001" || ck.CreatedAt == "" {
		t.Fatalf("SaveCheck: %+v %v", ck, err)
	}
	old := &domain.CheckRecord{CreatedAt: "2020-01-01T00:00:00Z", To: []string{"c_li"}, Scenario: "ask_info", TextSHA256: "h", Verdict: "revise", HardVerdict: "revise", Approval: "none"}
	if err := s.SaveCheck(ctx, old); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetCheck(ctx, "ck_0001")
	if err != nil || got == nil || got.TextSHA256 != ck.TextSHA256 || got.Approval != "required" || got.To[0] != "c_zhang" ||
		got.Verdict != "unjudged" || got.HardVerdict != "ok" || got.JudgedBy != "none" || len(got.Judge) != 1 || got.Judge[0].OK != nil ||
		got.IdentityOverride == nil || *got.IdentityOverride != *ck.IdentityOverride || len(got.GateReasons) != 1 || got.GateReasons[0] != ck.GateReasons[0] {
		t.Fatalf("GetCheck: %+v %v", got, err)
	}
	yes := true
	answered := []domain.JudgeRecord{{RuleID: "no_insults", Question: "q", Strength: "must", OK: &yes, Reason: "r"}}
	if err := s.SaveJudgment(ctx, "ck_0001", "ok", "subagent", answered); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetCheck(ctx, "ck_0001"); got.Verdict != "ok" || got.HardVerdict != "ok" || got.JudgedBy != "subagent" || got.Judge[0].OK == nil || !*got.Judge[0].OK {
		t.Fatalf("after SaveJudgment: %+v", got)
	}
	if err := s.SaveJudgment(ctx, "ck_0099", "ok", "subagent", nil); err == nil {
		t.Fatal("SaveJudgment of a missing check")
	}
	if by, items, err := s.JudgeCache(ctx, "k1"); err != nil || by != "" || items != nil {
		t.Fatalf("empty cache: %q %v %v", by, items, err)
	}
	if err := s.SaveJudgeCache(ctx, "k1", "model:m", answered); err != nil {
		t.Fatal(err)
	}
	if by, items, err := s.JudgeCache(ctx, "k1"); err != nil || by != "model:m" || len(items) != 1 {
		t.Fatalf("cache: %q %v %v", by, items, err)
	}

	// Approvals: one per check; decided once.
	a, err := s.SaveApproval(ctx, &domain.Approval{CheckID: "ck_0001", Note: "n", Text: "原文"})
	if err != nil || a.ID != "ap_0001" || a.Status != "pending" || a.CreatedAt == "" {
		t.Fatalf("SaveApproval: %+v %v", a, err)
	}
	if again, err := s.SaveApproval(ctx, &domain.Approval{CheckID: "ck_0001", Text: "x"}); err != nil || again.ID != "ap_0001" || again.Text != "原文" {
		t.Fatalf("second request: %+v %v", again, err)
	}
	if list, err := s.ListApprovals(ctx, "pending"); err != nil || len(list) != 1 || list[0].CheckID != "ck_0001" {
		t.Fatalf("pending list: %+v %v", list, err)
	}
	edited := &domain.CheckRecord{To: []string{"c_zhang"}, Scenario: "bad_news", TextSHA256: "e", Verdict: "ok", HardVerdict: "ok", Approval: "required"}
	if err := s.SaveCheck(ctx, edited); err != nil {
		t.Fatal(err)
	}
	a.Status, a.DecidedBy, a.DecidedAt, a.FinalText, a.FinalCheckID = "approved", "用户", "2026-12-11T00:00:00Z", "改过的", edited.ID
	if ok, err := s.DecideApproval(ctx, a); err != nil || !ok {
		t.Fatalf("DecideApproval: %v %v", ok, err)
	}
	if ok, _ := s.DecideApproval(ctx, a); ok {
		t.Fatal("decided twice")
	}
	got2, err := s.GetApproval(ctx, "ap_0001")
	if err != nil || got2.Status != "approved" || got2.FinalCheckID != edited.ID || got2.FinalText != "改过的" || got2.DecidedBy != "用户" {
		t.Fatalf("GetApproval: %+v %v", got2, err)
	}
	if byFinal, _ := s.ApprovalForCheck(ctx, edited.ID); byFinal == nil || byFinal.ID != "ap_0001" {
		t.Fatalf("ApprovalForCheck(final): %+v", byFinal)
	}
	if none, _ := s.GetApproval(ctx, "ap_0099"); none != nil {
		t.Fatal("missing approval found")
	}
	if list, _ := s.ListApprovals(ctx, "pending"); len(list) != 0 {
		t.Fatalf("still pending: %+v", list)
	}
	for _, id := range []string{"ck_9", "ml_0001", "", "ck_0099"} {
		if c, err := s.GetCheck(ctx, id); err != nil || c != nil {
			t.Fatalf("GetCheck(%q) = %+v %v", id, c, err)
		}
	}

	text := "hello"
	entries := []*domain.MessageRecord{
		{CreatedAt: "2020-01-02T00:00:00Z", To: []string{"c_li"}, Platform: "lark", TextSHA256: "h1", Approval: "none", Method: "api", Status: "failed", Error: "boom", Unchecked: true},
		{To: []string{"c_zhang", "c_li"}, Platform: "wechat", Account: &domain.AccountRef{Platform: "wechat", Field: "wxid", Value: "wxid_zhang"},
			Text: &text, TextSHA256: domain.TextHash(text), CheckID: "ck_0001", Verdict: "ok", Approval: "required", Method: "computer_use", Status: "sent",
			TextChangedAfterCheck: true, ApprovalMissing: true},
	}
	for _, m := range entries {
		if err := s.AddMessage(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	if entries[0].ID != "ml_0001" || entries[1].ID != "ml_0002" {
		t.Fatalf("ids: %s %s", entries[0].ID, entries[1].ID)
	}
	m, err := s.GetMessage(ctx, "ml_0002")
	if err != nil || m == nil || m.Text == nil || *m.Text != "hello" || m.Account == nil || m.Account.Value != "wxid_zhang" || m.CheckID != "ck_0001" ||
		!m.TextChangedAfterCheck || !m.ApprovalMissing || m.Unchecked || len(m.To) != 2 {
		t.Fatalf("GetMessage: %+v %v", m, err)
	}
	if m, err := s.GetMessage(ctx, "ml_0001"); err != nil || m.Text != nil || m.Error != "boom" {
		t.Fatalf("no text: %+v %v", m, err)
	}
	count := func(f domain.MessageFilter) int {
		t.Helper()
		list, err := s.ListMessages(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	for _, c := range []struct {
		f    domain.MessageFilter
		want int
	}{
		{domain.MessageFilter{}, 2},
		{domain.MessageFilter{To: "c_li"}, 2},
		{domain.MessageFilter{To: "c_zhang"}, 1},
		{domain.MessageFilter{Platform: "wechat"}, 1},
		{domain.MessageFilter{Status: "failed"}, 1},
		{domain.MessageFilter{Flag: "unchecked"}, 1},
		{domain.MessageFilter{Flag: "approval_missing"}, 1},
		{domain.MessageFilter{Flag: "text_changed_after_check", To: "c_li"}, 1},
		{domain.MessageFilter{Since: "2021-01-01T00:00:00Z"}, 1},
		{domain.MessageFilter{Before: "2021-01-01T00:00:00Z"}, 1},
		{domain.MessageFilter{Limit: 1}, 1},
	} {
		if got := count(c.f); got != c.want {
			t.Errorf("ListMessages(%+v) = %d entries, want %d", c.f, got, c.want)
		}
	}
	if list, _ := s.ListMessages(ctx, domain.MessageFilter{}); list[0].ID != "ml_0002" {
		t.Errorf("newest first: %s", list[0].ID)
	}

	n, err := s.PruneMessages(ctx, "2021-01-01T00:00:00Z")
	if err != nil || n != 1 || count(domain.MessageFilter{}) != 1 {
		t.Fatalf("prune: %d %v", n, err)
	}
	if c, _ := s.GetCheck(ctx, old.ID); c != nil {
		t.Error("an old check nothing cites should be pruned")
	}
	if c, _ := s.GetCheck(ctx, "ck_0001"); c == nil {
		t.Error("a check a kept entry cites must stay")
	}
}

// groupsAndAttributes: policy format 3 objects round-trip, and a chat
// identifier belongs to one group.
func groupsAndAttributes(t *testing.T, f port.StoreFactory) {
	ctx := context.Background()
	s := migrated(t, f)
	p := &domain.Policy{
		Roles:       []domain.Role{{ID: "boss", Name: "上级", Knobs: &domain.Knobs{Clearance: ptr("restricted")}}},
		Sensitivity: []domain.Sensitivity{{ID: "compensation", Name: "薪酬", Level: "confidential", Terms: []string{"薪资", "年终奖"}, Description: "个人薪酬"}},
		Contacts: []domain.Contact{
			{ID: "c_chen", Name: "陈工", ReportsTo: "c_li", Familiarity: "familiar", Responsibilities: []string{"运维", "值班"}},
			{ID: "c_li", Name: "李工", Aliases: []string{"老李", "Li"}, Attrs: map[string]string{"customer_tier": "A"}},
		},
		Groups: []domain.Group{
			{ID: "g_pay", Name: "支付项目", Kind: "project", Purpose: "支付接口重构", Aliases: []string{"支付"},
				Members: []domain.GroupMember{{Contact: "c_li", Role: "后端负责人", Key: true}, {Contact: "c_chen", Role: "运维"}},
				Links:   []string{"g_pay_chat"}, Attrs: map[string]string{"region": "华东"}},
			{ID: "g_pay_chat", Name: "支付项目对接群", Kind: "chat", Locale: "zh-CN",
				Members:  []domain.GroupMember{{Contact: "c_li", Key: true}},
				Accounts: domain.Accounts{{Platform: "lark", Fields: map[string]string{"chat_id": "oc_example_pay", "name": "支付对接"}}},
				Knobs:    &domain.Knobs{Length: &domain.Length{MaxLines: ptr(8)}}, DisableRules: []string{"concise"}},
			{ID: "p_twitter", Name: "我的推特", Kind: "public", Platform: "twitter", AudienceNote: "关注者",
				Accounts: domain.Accounts{{Platform: "twitter", Fields: map[string]string{"handle": "@example"}}}},
		},
		Platforms: []domain.PlatformLayer{{Name: "推特", Description: "公司账号", Knobs: &domain.Knobs{Emoji: ptr("none")}}},
		Audiences: map[string]*domain.AudienceLayer{
			"dm":     {Description: "私聊", Knobs: &domain.Knobs{Emoji: ptr("few")}, DisableRules: []string{"intro"}},
			"public": {Description: "公开发布"},
		},
		Packs: []domain.Pack{{ID: "work", Name: "工作沟通", Description: "工作习惯", Scopes: []string{"audience:dm", "audience:group"},
			Knobs: &domain.Knobs{Structure: ptr("conclusion_first")}}, {ID: "spare", Name: "备用", Off: true}},
		Familiarity: map[string]*domain.FamiliarityLayer{
			"close":    {Description: "老朋友", Adjust: &domain.Adjust{Formality: ptr(-1), Warmth: ptr(1)}},
			"stranger": {DisableRules: []string{"concise"}},
		},
		Attributes: []domain.AttributeDef{
			{Name: "customer_tier", Type: "enum", Values: []string{"A", "B", "C"}, Description: "客户等级", AppliesTo: "contact", Searchable: true,
				Layers: map[string]*domain.AttributeLayer{"A": {Knobs: &domain.Knobs{Formality: ptr(4)}}}},
			{Name: "region", Type: "text", Description: "所在区域", AppliesTo: "both"},
		},
		Rules: []domain.Rule{
			{ID: "concise", Scope: "global", Category: "structure", Statement: "简洁", Strength: "should", Enforcement: []string{"guide"}, Overridable: ptr(true), Enabled: ptr(true), Version: 1},
			{ID: "no_private", Scope: "group_kind:chat", Category: "content", Statement: "不谈隐私", Strength: "must", Enforcement: []string{"guide"}, Overridable: ptr(false), Enabled: ptr(true), Version: 1},
			{ID: "intro", Scope: "familiarity:stranger", Category: "content", Statement: "先介绍自己", Strength: "should", Enforcement: []string{"guide"}, Overridable: ptr(true), Enabled: ptr(true), Version: 1},
			{ID: "tier_a", Scope: "attr:customer_tier=A", Category: "approval", Statement: "本人过目", Strength: "must", Enforcement: []string{"approval"}, Overridable: ptr(false), Enabled: ptr(true), Version: 1},
			{ID: "work_ask", Scope: "pack:work", Category: "structure", Statement: "一次只问一件事", Strength: "should", Enforcement: []string{"guide"}, Overridable: ptr(true), Enabled: ptr(true), Version: 1},
			{ID: "dm_hello", Scope: "audience:dm", Category: "tone", Statement: "先打招呼", Strength: "should", Enforcement: []string{"guide"}, Overridable: ptr(true), Enabled: ptr(true), Version: 1},
			{ID: "pay_chat", Scope: "group:g_pay_chat", Category: "format", Statement: "带上工单号", Strength: "should", Enforcement: []string{"guide"}, Overridable: ptr(true), Enabled: ptr(true), Version: 1},
		},
	}
	if ps := p.Validate(); len(ps) > 0 {
		t.Fatalf("fixture invalid: %v", ps)
	}
	p.Normalize()
	if ps := p.ValidateRefs(); len(ps) > 0 {
		t.Fatalf("fixture refs invalid: %v", ps)
	}
	_, hash := policy.Snapshot(p)
	if _, err := s.SavePolicy(ctx, p, port.PolicyRecord{Hash: hash, Source: "test", Changes: []string{"x"}}); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadPolicy(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if d := policy.Diff(p, got); len(d) != 0 {
		t.Fatalf("load differs from save: %+v", d)
	}
	if _, h := policy.Snapshot(got); h != hash {
		t.Fatal("snapshot hash changed after load")
	}
	// The same chat_id on two groups is refused, and the message does not
	// repeat it.
	dup := policy.Clone(got)
	dup.Groups = append(dup.Groups, domain.Group{ID: "g_other", Name: "另一个群", Kind: "chat",
		Accounts: domain.Accounts{{Platform: "lark", Fields: map[string]string{"chat_id": "oc_example_pay"}}}})
	if _, err := s.SavePolicy(ctx, dup, port.PolicyRecord{Hash: "h2", Source: "test", Changes: []string{"x"}}); err == nil {
		t.Fatal("duplicate chat_id across groups was saved")
	} else if strings.Contains(err.Error(), "oc_example_pay") {
		t.Errorf("error repeats the identifier: %v", err)
	}
	// Removing the policy removes groups, members and values.
	if _, err := s.SavePolicy(ctx, &domain.Policy{}, port.PolicyRecord{Hash: "h3", Source: "test", Changes: []string{"x"}}); err != nil {
		t.Fatal(err)
	}
	if after, _ := s.LoadPolicy(ctx); len(after.Groups)+len(after.Attributes)+len(after.Familiarity)+len(after.Sensitivity) != 0 {
		t.Fatalf("empty save left %+v", after)
	}
}

// briefSnapshots: a snapshot round-trips, the first one under an etag
// stays, and an unknown etag is nil.
func briefSnapshots(t *testing.T, f port.StoreFactory) {
	ctx := context.Background()
	s := migrated(t, f)
	if err := s.SaveBriefSnapshot(ctx, "e1", []byte(`{"a":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveBriefSnapshot(ctx, "e1", []byte(`{"a":2}`)); err != nil {
		t.Fatal(err)
	}
	if got, err := s.BriefSnapshot(ctx, "e1"); err != nil || string(got) != `{"a":1}` {
		t.Fatalf("snapshot %s %v", got, err)
	}
	if got, err := s.BriefSnapshot(ctx, "nope"); err != nil || got != nil {
		t.Fatalf("unknown etag: %s %v", got, err)
	}
}

// setupSessions: a session and its candidates round-trip in order; a
// new save replaces the old one; reset removes everything.
func setupSessions(t *testing.T, f port.StoreFactory) {
	ctx := context.Background()
	s := migrated(t, f)
	if ss, cs, err := s.LoadSetup(ctx); err != nil || ss != nil || cs != nil {
		t.Fatalf("empty store: %+v %+v %v", ss, cs, err)
	}
	ss := &domain.SetupSession{ID: "su_0001", Status: domain.SetupCollecting, Sources: []string{"lark"}, Exclude: []string{"家人群"}, CreatedAt: "2026-12-10T00:00:00Z", UpdatedAt: "2026-12-10T00:00:00Z"}
	cands := []domain.SetupCandidate{
		{ID: "cand_0002", Kind: "person", Name: "张总", Status: domain.CandidatePending, Accounts: []domain.SetupRef{{Platform: "lark", Field: "open_id", Value: "ou_x"}},
			Guess: domain.SetupGuess{Role: "manager", Evidence: []string{"leader"}}},
		{ID: "cand_0001", Kind: "group", Name: "群", Status: domain.CandidateConfirmed, Answer: &domain.SetupAnswer{GroupKind: "chat"}, GroupID: "g_x"},
	}
	if err := s.SaveSetup(ctx, ss, cands); err != nil {
		t.Fatal(err)
	}
	got, gc, err := s.LoadSetup(ctx)
	if err != nil || got.ID != "su_0001" || strings.Join(got.Exclude, ",") != "家人群" || len(gc) != 2 || gc[0].ID != "cand_0002" || gc[1].Answer.GroupKind != "chat" || gc[0].Guess.Role != "manager" {
		t.Fatalf("round trip: %+v %+v %v", got, gc, err)
	}
	ss.Status = domain.SetupApplied
	if err := s.SaveSetup(ctx, ss, cands[:1]); err != nil {
		t.Fatal(err)
	}
	if got, gc, _ := s.LoadSetup(ctx); got.Status != domain.SetupApplied || len(gc) != 1 {
		t.Fatalf("replace: %+v %+v", got, gc)
	}
	if err := s.ResetSetup(ctx); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := s.LoadSetup(ctx); got != nil {
		t.Fatal("reset left a session")
	}
}

func ptr[T any](v T) *T { return &v }

// guessMarks: marks round-trip; saving replaces per contact or group; a
// mark without fields deletes it.
func guessMarks(t *testing.T, f port.StoreFactory) {
	ctx := context.Background()
	s := migrated(t, f)
	marks := []domain.GuessMark{
		{Kind: "contact", ID: "c_wang", Fields: map[string]string{"role": "manager", "familiarity": "familiar"}, Evidence: []string{"leader"}, Candidate: "cand_0001"},
		{Kind: "group", ID: "g_pay", Fields: map[string]string{"group_kind": "chat"}, Evidence: []string{}},
	}
	if err := s.SaveGuessMarks(ctx, marks); err != nil {
		t.Fatal(err)
	}
	got, err := s.GuessMarks(ctx)
	if err != nil || len(got) != 2 || got[0].ID != "c_wang" || got[0].Fields["role"] != "manager" || got[0].Evidence[0] != "leader" || got[0].Candidate != "cand_0001" {
		t.Fatalf("marks: %+v %v", got, err)
	}
	if err := s.SaveGuessMarks(ctx, []domain.GuessMark{{Kind: "contact", ID: "c_wang", Fields: map[string]string{"familiarity": "familiar"}}, {Kind: "group", ID: "g_pay"}}); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GuessMarks(ctx)
	if len(got) != 1 || len(got[0].Fields) != 1 || got[0].Evidence == nil {
		t.Fatalf("after replace: %+v", got)
	}
}

// styleObserved: statistics per scope round-trip, are replaced, and nil
// deletes them.
func styleObserved(t *testing.T, f port.StoreFactory) {
	ctx := context.Background()
	s := migrated(t, f)
	if st, err := s.StyleObserved(ctx, ""); st != nil || err != nil {
		t.Fatalf("empty: %+v %v", st, err)
	}
	in := &domain.UserStyle{Messages: 120, AvgChars: 18, Emoji: "never", Phrases: []string{"收到"}}
	if err := s.SaveStyleObserved(ctx, "", in, "2026-12-10T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveStyleObserved(ctx, "c_wang", &domain.UserStyle{Messages: 40, Address: "王总"}, "2026-12-10T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveStyleObserved(ctx, "", &domain.UserStyle{Messages: 130}, "2026-12-11T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if st, _ := s.StyleObserved(ctx, ""); st == nil || st.Messages != 130 {
		t.Fatalf("overall: %+v", st)
	}
	if st, _ := s.StyleObserved(ctx, "c_wang"); st == nil || st.Address != "王总" {
		t.Fatalf("per contact: %+v", st)
	}
	if err := s.SaveStyleObserved(ctx, "c_wang", nil, ""); err != nil {
		t.Fatal(err)
	}
	if st, _ := s.StyleObserved(ctx, "c_wang"); st != nil {
		t.Fatalf("not deleted: %+v", st)
	}
}

// styleExamples: ids count up, removal reports whether it found one, the
// list keeps insertion order.
func styleExamples(t *testing.T, f port.StoreFactory) {
	ctx := context.Background()
	s := migrated(t, f)
	if l, err := s.StyleExamples(ctx); err != nil || len(l) != 0 {
		t.Fatalf("empty: %v %v", l, err)
	}
	a, err := s.AddStyleExample(ctx, domain.StyleExample{Text: "收到，我看下", CreatedAt: "2026-12-10T00:00:00Z"})
	if err != nil || a.ID != "se_0001" {
		t.Fatalf("add: %+v %v", a, err)
	}
	b, _ := s.AddStyleExample(ctx, domain.StyleExample{Contact: "c_wang", Text: "王总，好的", CreatedAt: "2026-12-10T00:00:00Z"})
	if b.ID != "se_0002" {
		t.Fatalf("second id %s", b.ID)
	}
	if ok, err := s.RemoveStyleExample(ctx, "se_0001"); !ok || err != nil {
		t.Fatalf("remove: %v %v", ok, err)
	}
	if ok, _ := s.RemoveStyleExample(ctx, "se_0001"); ok {
		t.Fatal("removed twice")
	}
	c, _ := s.AddStyleExample(ctx, domain.StyleExample{Text: "ok", CreatedAt: "2026-12-10T00:00:00Z"})
	l, _ := s.StyleExamples(ctx)
	if c.ID != "se_0003" || len(l) != 2 || l[0].Contact != "c_wang" || l[1].Text != "ok" {
		t.Fatalf("list %+v (new id %s)", l, c.ID)
	}
}

// policyHistory: a policy version keeps where it was decided, what the user
// said and what they consented to; the list is newest first, by time and
// limit.
func policyHistory(t *testing.T, f port.StoreFactory) {
	s := migrated(t, f)
	ctx := context.Background()
	p := &domain.Policy{}
	if _, err := s.SavePolicy(ctx, p, port.PolicyRecord{Hash: "h1", Source: "cli:a", Changes: []string{"x"}}); err != nil {
		t.Fatal(err)
	}
	pv, err := s.SavePolicy(ctx, p, port.PolicyRecord{Hash: "h2", Source: "cli:rule off", Changes: []string{"y"}, Via: "chat", Said: "好的", Consent: "turns off a must rule"})
	if err != nil {
		t.Fatal(err)
	}
	if pv.Via != "chat" || pv.Said != "好的" || pv.Consent == "" {
		t.Fatalf("saved %+v", pv)
	}
	all, err := s.ListPolicyVersions(ctx, "", 0)
	if err != nil || len(all) != 2 || all[0].ID != pv.ID || all[0].Via != "chat" || all[0].Said != "好的" || all[1].Via != "" {
		t.Fatalf("list %+v %v", all, err)
	}
	if one, _ := s.ListPolicyVersions(ctx, "", 1); len(one) != 1 {
		t.Fatalf("limit: %+v", one)
	}
	if none, _ := s.ListPolicyVersions(ctx, "2999-01-01T00:00:00Z", 0); len(none) != 0 {
		t.Fatalf("since: %+v", none)
	}
	if got, _ := s.GetPolicyVersion(ctx, pv.ID); got == nil || got.Consent != pv.Consent {
		t.Fatalf("get %+v", got)
	}
}

// voiceCorrections: ids, newest first, filters, update, delete, and at most
// domain.MaxVoicePerTarget kept per contact or group.
func voiceCorrections(t *testing.T, f port.StoreFactory) {
	ctx := context.Background()
	s := migrated(t, f)
	add := func(v domain.VoiceCorrection) *domain.VoiceCorrection {
		t.Helper()
		v.CreatedAt = "2026-12-11T00:00:00Z"
		if v.Kind == "" {
			v.Kind = "voice"
		}
		if v.Source == "" {
			v.Source = "chat"
		}
		out, err := s.AddVoiceCorrection(ctx, v)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	a := add(domain.VoiceCorrection{Contact: "c_li", Original: "您好，李工", Text: "老李", Reason: "too_formal", Via: "chat", Said: "别这么客气"})
	if a.ID != "vc_0001" {
		t.Fatalf("id %s", a.ID)
	}
	add(domain.VoiceCorrection{Contact: "c_li", Original: "100 元", Text: "120 元", Kind: "content", Reason: "content"})
	add(domain.VoiceCorrection{Group: "g_pay", Original: "各位好", Text: "大家好"})
	l, _ := s.ListVoiceCorrections(ctx, domain.VoiceFilter{Contact: "c_li"})
	if len(l) != 2 || l[0].ID != "vc_0002" || l[1].Said != "别这么客气" {
		t.Fatalf("list: %+v", l)
	}
	if l, _ := s.ListVoiceCorrections(ctx, domain.VoiceFilter{Contact: "c_li", Kind: "voice"}); len(l) != 1 {
		t.Fatalf("kind: %+v", l)
	}
	if l, _ := s.ListVoiceCorrections(ctx, domain.VoiceFilter{Group: "g_pay"}); len(l) != 1 || l[0].Group != "g_pay" {
		t.Fatalf("group: %+v", l)
	}
	if l, _ := s.ListVoiceCorrections(ctx, domain.VoiceFilter{Limit: 2}); len(l) != 2 {
		t.Fatalf("limit: %+v", l)
	}
	u, err := s.UpdateVoiceCorrection(ctx, "vc_0001", "content", "content")
	if err != nil || u == nil || u.Kind != "content" || u.Reason != "content" {
		t.Fatalf("update: %+v %v", u, err)
	}
	if u, err := s.UpdateVoiceCorrection(ctx, "vc_0099", "voice", ""); err != nil || u != nil {
		t.Fatalf("update missing: %+v %v", u, err)
	}
	r, err := s.RefreshVoiceCorrection(ctx, "vc_0003", domain.VoiceCorrection{Reason: "wording", Note: "again", Kind: "voice", Via: "web", CreatedAt: "2026-12-12T00:00:00Z"})
	if err != nil || r == nil || r.Note != "again" || r.Via != "web" || r.CreatedAt != "2026-12-12T00:00:00Z" || r.Original != "各位好" {
		t.Fatalf("refresh: %+v %v", r, err)
	}
	if r, err := s.RefreshVoiceCorrection(ctx, "vc_0099", domain.VoiceCorrection{}); err != nil || r != nil {
		t.Fatalf("refresh missing: %+v %v", r, err)
	}
	if n, _ := s.DeleteVoiceCorrections(ctx, domain.VoiceFilter{ID: "vc_0001"}); n != 1 {
		t.Fatalf("delete one: %d", n)
	}
	if n, _ := s.DeleteVoiceCorrections(ctx, domain.VoiceFilter{Contact: "c_li"}); n != 1 {
		t.Fatalf("delete contact: %d", n)
	}
	// Oldest go first past the cap.
	for i := 0; i < domain.MaxVoicePerTarget+3; i++ {
		add(domain.VoiceCorrection{Contact: "c_wang", Original: "a", Text: "b"})
	}
	l, _ = s.ListVoiceCorrections(ctx, domain.VoiceFilter{Contact: "c_wang"})
	if len(l) != domain.MaxVoicePerTarget || l[len(l)-1].ID != "vc_0007" {
		t.Fatalf("cap: %d, oldest %s", len(l), l[len(l)-1].ID)
	}
	if n, _ := s.DeleteVoiceCorrections(ctx, domain.VoiceFilter{}); n != domain.MaxVoicePerTarget+1 {
		t.Fatalf("delete all: %d", n)
	}
}
