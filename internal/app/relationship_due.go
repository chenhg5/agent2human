package app

import (
	"sort"
	"time"
	_ "time/tzdata"

	"github.com/chenhg5/agent2human/internal/domain"
)

func relationshipLocation(p *domain.Policy) *time.Location {
	if p.Knobs != nil && p.Knobs.Timing != nil && p.Knobs.Timing.Timezone != nil {
		if loc, err := time.LoadLocation(*p.Knobs.Timing.Timezone); err == nil {
			return loc
		}
	}
	return time.Local
}

func normalizeDue(v string) (string, error) {
	if v == "" {
		return "", nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.UTC().Format(time.RFC3339), nil
	}
	if _, err := time.Parse(time.DateOnly, v); err == nil {
		return v, nil
	}
	return "", Invalid("invalid_due", "use YYYY-MM-DD or RFC 3339", "due_at is not a date or time")
}

// A date-only deadline stores a civil date in UTC for calendar arithmetic.
// Its expiry is resolved in the user's current timezone on each read.
type relationshipDue struct {
	at       time.Time
	dateOnly bool
}

func parseRelationshipDue(value string) relationshipDue {
	if date, err := time.Parse(time.DateOnly, value); err == nil {
		return relationshipDue{at: date, dateOnly: true}
	}
	return relationshipDue{at: recordTime(value)}
}

func (d relationshipDue) empty() bool { return !d.dateOnly && d.at.IsZero() }

func (d relationshipDue) boundary(loc *time.Location) time.Time {
	if d.dateOnly {
		y, m, day := d.at.Date()
		return time.Date(y, m, day+1, 0, 0, 0, 0, loc)
	}
	return d.at
}

func (d relationshipDue) overdue(now time.Time) bool {
	if d.dateOnly {
		return civilDate(now).After(d.at)
	}
	return !d.empty() && d.at.Before(now)
}

func civilDate(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func (d relationshipDue) daysUntil(now time.Time) int {
	if d.dateOnly {
		return int((d.at.Unix() - civilDate(now).Unix()) / 86400)
	}
	return daysBetween(now, d.at)
}

func (d relationshipDue) withinWeek(now time.Time) bool {
	if d.dateOnly {
		return d.daysUntil(now) <= 7
	}
	return !d.empty() && !d.at.After(now.Add(7*24*time.Hour))
}

func (d relationshipDue) next(now time.Time, repeat string) (string, int, bool) {
	if d.dateOnly {
		d.at = nextOccurrence(d.at, repeat, civilDate(now))
		if !d.at.IsZero() {
			return d.at.Format(time.DateOnly), d.daysUntil(now), true
		}
	} else if at := nextOccurrence(d.at, repeat, now); !at.IsZero() {
		return at.Format(time.RFC3339), daysBetween(now, at), true
	}
	return "", 0, false
}

// Compare deadlines by their effective boundary. A date ends immediately
// before a timed deadline at the next midnight.
func (d relationshipDue) compare(other relationshipDue, loc *time.Location) int {
	if d.empty() {
		if other.empty() {
			return 0
		}
		return 1
	}
	if other.empty() {
		return -1
	}
	if cmp := d.boundary(loc).Compare(other.boundary(loc)); cmp != 0 {
		return cmp
	}
	if d.dateOnly == other.dateOnly {
		return 0
	}
	if d.dateOnly {
		return -1
	}
	return 1
}

func sortMemoryDeadlines(mems []domain.Memory, loc *time.Location) {
	sort.SliceStable(mems, func(i, j int) bool {
		return parseRelationshipDue(mems[i].DueAt).compare(parseRelationshipDue(mems[j].DueAt), loc) < 0
	})
}
