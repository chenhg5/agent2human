package app

import (
	"context"
	"sort"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
	"github.com/chenhg5/agent2human/internal/resolve"
)

const relationshipLimit = 8

func recordTime(v string) time.Time  { t, _ := time.Parse(time.RFC3339, v); return t }
func daysBetween(a, b time.Time) int { return int(b.Sub(a).Hours() / 24) }

func nextOccurrence(due time.Time, repeat string, now time.Time) time.Time {
	if due.IsZero() {
		return due
	}
	for n := 0; n < 10000 && due.Before(now.Add(-7*24*time.Hour)); n++ {
		switch repeat {
		case "weekly":
			due = due.AddDate(0, 0, 7)
		case "monthly":
			due = due.AddDate(0, 1, 0)
		case "yearly":
			due = due.AddDate(1, 0, 0)
		default:
			return time.Time{}
		}
	}
	return due
}

func outcomeThreshold(median *int64) time.Duration {
	if median == nil {
		return 72 * time.Hour
	}
	return time.Duration(*median*3) * time.Second
}

func medianDuration(values []int64) *int64 {
	if len(values) < 3 {
		return nil
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	v := values[len(values)/2]
	if len(values)%2 == 0 {
		v = (values[len(values)/2-1] + v) / 2
	}
	return &v
}

func derivedOutcome(o domain.Outcome, sentAt time.Time, median *int64, now time.Time) domain.Outcome {
	if o.ExpectsReply && o.ReplyMessageID == "" && o.Result == "" && !sentAt.IsZero() && now.Sub(sentAt) > outcomeThreshold(median) {
		o.Result = "no_reply"
	}
	return o
}

func (s *Service) Relationships(ids []string) ([]resolve.Relationship, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	return relationshipData(st, ids, time.Now().UTC())
}

func relationshipData(st port.Store, ids []string, now time.Time) ([]resolve.Relationship, error) {
	ctx := context.Background()
	msgs, err := st.ListMessages(ctx, domain.MessageFilter{})
	if err != nil {
		return nil, Internal(err, "")
	}
	outs, err := st.ListOutcomes(ctx)
	if err != nil {
		return nil, Internal(err, "")
	}
	byOutcome := map[string]domain.Outcome{}
	for _, o := range outs {
		byOutcome[o.MessageID] = o
	}
	answerTo := map[string]bool{}
	for _, m := range msgs {
		if m.Direction == "out" && m.InReplyTo != "" {
			answerTo[m.InReplyTo] = true
		}
	}
	res := make([]resolve.Relationship, 0, len(ids))
	for _, id := range ids {
		r := resolve.Relationship{ContactID: id, CaresAbout: []domain.Memory{}, OwesMe: []resolve.MemoryDue{}, OwesThem: []resolve.MemoryDue{}, Dates: []resolve.RelationshipDate{}}
		mems, e := st.ListMemories(ctx, domain.MemoryFilter{Contact: id, Status: "confirmed"})
		if e != nil {
			return nil, Internal(e, "")
		}
		for _, m := range mems {
			if m.Owes == "me" || m.Owes == "them" {
				d := resolve.MemoryDue{Memory: m}
				if m.DueAt != "" {
					v := daysBetween(now, recordTime(m.DueAt))
					d.DaysUntilDue = &v
				}
				if m.Owes == "them" {
					v := daysBetween(recordTime(m.CreatedAt), now)
					d.WaitingDays = &v
					r.OwesThem = append(r.OwesThem, d)
				} else {
					r.OwesMe = append(r.OwesMe, d)
				}
			} else if m.DueAt != "" {
				at := nextOccurrence(recordTime(m.DueAt), m.Repeat, now)
				if !at.IsZero() {
					v := daysBetween(now, at)
					r.Dates = append(r.Dates, resolve.RelationshipDate{Memory: m, NextAt: at.Format(time.RFC3339), DaysUntil: &v})
				}
			} else if len(r.CaresAbout) < relationshipLimit {
				r.CaresAbout = append(r.CaresAbout, m)
			}
		}
		// Obligations come first by deadline. Without one, the longest
		// outstanding obligation to us is the most urgent follow-up.
		sort.Slice(r.OwesThem, func(i, j int) bool {
			a, b := r.OwesThem[i], r.OwesThem[j]
			if a.DueAt != b.DueAt {
				if a.DueAt == "" {
					return false
				}
				if b.DueAt == "" {
					return true
				}
				return a.DueAt < b.DueAt
			}
			return a.CreatedAt < b.CreatedAt
		})
		if len(r.OwesThem) > relationshipLimit {
			r.OwesThem = r.OwesThem[:relationshipLimit]
		}
		if len(r.OwesMe) > relationshipLimit {
			r.OwesMe = r.OwesMe[:relationshipLimit]
		}
		sort.Slice(r.Dates, func(i, j int) bool { return r.Dates[i].NextAt < r.Dates[j].NextAt })
		if len(r.Dates) > relationshipLimit {
			r.Dates = r.Dates[:relationshipLimit]
		}
		var sent, answered int
		var latencies []int64
		for _, m := range msgs {
			involved := m.Direction == "in" && m.From == id || m.Direction == "out" && domain.Contains(m.To, id)
			if !involved {
				continue
			}
			if m.CreatedAt > r.LastContactAt {
				r.LastContactAt = m.CreatedAt
			}
			if m.Direction == "in" {
				if !answerTo[m.ID] && (m.ExternalRef == "" || !answerTo[m.ExternalRef]) {
					r.UnansweredInbound++
				}
				continue
			}
			if m.Status != "sent" {
				continue
			}
			o, ok := byOutcome[m.ID]
			if !ok || !o.ExpectsReply {
				continue
			}
			sent++
			if o.ReplyMessageID != "" {
				answered++
				latencies = append(latencies, o.LatencySeconds)
			}
		}
		r.MedianReplySeconds = medianDuration(latencies)
		if r.MedianReplySeconds != nil {
			v := float64(*r.MedianReplySeconds) / 86400
			r.MedianReplyDays = &v
		}
		if sent >= 3 {
			v := float64(answered) / float64(sent)
			r.ReplyRate = &v
		}
		if len(r.CaresAbout)+len(r.OwesMe)+len(r.OwesThem)+len(r.Dates) > 0 || r.LastContactAt != "" {
			res = append(res, r)
		}
	}
	return res, nil
}

// ListOutcomes derives no_reply at read time; it never writes a timer result.
func (s *Service) ListOutcomes(contact string) ([]domain.Outcome, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	msgs, err := st.ListMessages(ctx, domain.MessageFilter{})
	if err != nil {
		return nil, Internal(err, "")
	}
	outs, err := st.ListOutcomes(ctx)
	if err != nil {
		return nil, Internal(err, "")
	}
	byMsg := map[string]domain.MessageRecord{}
	for _, m := range msgs {
		byMsg[m.ID] = m
	}
	byContact := map[string][]int64{}
	for _, o := range outs {
		m := byMsg[o.MessageID]
		if o.ReplyMessageID != "" && len(m.To) == 1 {
			byContact[m.To[0]] = append(byContact[m.To[0]], o.LatencySeconds)
		}
	}
	medians := map[string]*int64{}
	for id, values := range byContact {
		medians[id] = medianDuration(values)
	}
	now := time.Now().UTC()
	result := []domain.Outcome{}
	for _, o := range outs {
		m := byMsg[o.MessageID]
		if contact != "" && !domain.Contains(m.To, contact) {
			continue
		}
		var median *int64
		if len(m.To) == 1 {
			median = medians[m.To[0]]
		}
		result = append(result, derivedOutcome(o, recordTime(m.CreatedAt), median, now))
	}
	return result, nil
}
