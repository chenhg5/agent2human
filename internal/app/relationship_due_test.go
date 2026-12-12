package app

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/chenhg5/agent2human/internal/adapter/sqlite"
	"github.com/chenhg5/agent2human/internal/domain"
)

func TestRelationshipCalendarDeadline(t *testing.T) {
	s := &Service{Home: t.TempDir(), Stores: sqlite.Factory{}}
	if _, err := s.Init(false, "en"); err != nil {
		t.Fatal(err)
	}
	st, err := s.open()
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	m := domain.Memory{ContactID: "c_dana", Kind: "promise", Text: "Send the plan",
		Owes: "me", Status: "confirmed", Source: "manual", DueAt: "2026-12-18"}
	if err := st.AddMemory(ctx, &m); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		zone, clock string
		days        int
		overdue     bool
	}{
		{"America/New_York", "2026-12-13T04:59:59Z", 6, false},
		{"Asia/Shanghai", "2026-12-12T15:59:59Z", 6, false},
		{"America/New_York", "2026-12-19T04:59:59Z", 0, false},
		{"Asia/Shanghai", "2026-12-18T15:59:59Z", 0, false},
		{"America/New_York", "2026-12-19T05:00:00Z", -1, true},
		{"Asia/Shanghai", "2026-12-18T16:00:00Z", -1, true},
		// At the same instant, Shanghai has entered Saturday and New York
		// is still on Friday. Switching the policy timezone needs no rewrite.
		{"America/New_York", "2026-12-18T16:00:00Z", 0, false},
	} {
		t.Run(tc.zone+"/"+tc.clock, func(t *testing.T) {
			p := &domain.Policy{Knobs: &domain.Knobs{Timing: &domain.Timing{Timezone: &tc.zone}}}
			now := recordTime(tc.clock).In(relationshipLocation(p))
			brief, err := relationshipData(st, []string{m.ContactID}, now)
			if err != nil {
				t.Fatal(err)
			}
			got := brief[0].UserOwes[0]
			items := digestDueItems([]domain.Memory{m}, nil, now)
			if got.DueAt != m.DueAt || got.DaysUntilDue == nil || *got.DaysUntilDue != tc.days ||
				len(items) != 1 || items[0].DueAt != m.DueAt || items[0].Overdue != tc.overdue {
				t.Fatalf("brief = %+v, digest = %+v", got, items)
			}
			out, err := json.Marshal(map[string]any{"due_at": got.DueAt, "days_until_due": *got.DaysUntilDue, "overdue": items[0].Overdue})
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%s %s %s", tc.zone, now.Format(time.RFC3339), out)
		})
	}
}

func TestRelationshipTimedDeadlineAndCivilDate(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	now := recordTime("2026-03-08T04:59:59Z").In(ny)
	date := parseRelationshipDue("2026-03-09")
	if date.daysUntil(now) != 2 {
		t.Fatalf("calendar days across spring DST = %d, want 2", date.daysUntil(now))
	}
	timed := parseRelationshipDue("2026-12-18T00:00:00Z")
	instant := recordTime("2026-12-18T00:00:01Z")
	at, err := normalizeDue("2026-12-17T19:00:00-05:00")
	if err != nil || at != "2026-12-18T00:00:00Z" || !timed.overdue(instant.In(ny)) || timed.daysUntil(instant.In(ny)) != 0 {
		t.Fatalf("timed deadline changed: %s, %v", at, err)
	}
	next, days, ok := parseRelationshipDue("2025-12-18").next(recordTime("2026-12-17T01:00:00Z").In(ny), "yearly")
	if !ok || next != "2026-12-18" || days != 2 {
		t.Fatalf("recurring civil date = %q, %d, %t", next, days, ok)
	}
}
