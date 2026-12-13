package app

import (
	"context"
	"slices"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

type ReviewSuggestion struct {
	Scope      string              `json:"scope"`
	From       string              `json:"from"`
	To         string              `json:"to"`
	Counts     domain.ReviewCounts `json:"counts"`
	WindowDays int                 `json:"window_days"`
}

type ReviewDigest struct {
	Suggestions []ReviewSuggestion    `json:"suggestions"`
	Tightened   []domain.ReviewChange `json:"tightened"`
	AfterSend   []DigestMessage       `json:"after_send"`
}

func reviewSuggestions(p *domain.Policy, state domain.ReviewState, counts map[string]domain.ReviewCounts) []ReviewSuggestion {
	out := []ReviewSuggestion{}
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, scope := range keys {
		c := counts[scope]
		n := c.Approvals - c.Pending
		cfg := state.Settings
		if n < cfg.MinCount || c.Unchanged*100 < cfg.MinUnchangedPercent*n || c.Rejected > cfg.MaxRejected || c.Bad > 0 {
			continue
		}
		level := configuredReview(p, state.Levels, scope)
		i := slices.Index(domain.ReviewLevels, level)
		if i < 0 || i+1 == len(domain.ReviewLevels) {
			continue
		}
		out = append(out, ReviewSuggestion{Scope: scope, From: level, To: domain.ReviewLevels[i+1], Counts: c, WindowDays: cfg.WindowDays})
	}
	return out
}

func (s *Service) reviewDigest(st port.Store, p *domain.Policy, msgs []domain.MessageRecord, from string) (*ReviewDigest, error) {
	ctx := context.Background()
	state, err := st.LoadReview(ctx, true)
	if err != nil {
		return nil, Internal(err, "")
	}
	now := s.reviewNow()
	counts, err := reviewCounts(ctx, st, p, state.Settings, now, "")
	if err != nil {
		return nil, err
	}
	v := &ReviewDigest{Suggestions: reviewSuggestions(p, state, counts), Tightened: []domain.ReviewChange{}, AfterSend: []DigestMessage{}}
	for i := len(state.History) - 1; i >= 0; i-- {
		h := state.History[i]
		if h.By == "system" && h.Source != "" && !recordTime(h.At).Before(recordTime(from)) {
			v.Tightened = append(v.Tightened, h)
		}
	}
	for _, m := range msgs {
		if len(v.AfterSend) >= 20 {
			break
		}
		if m.Direction != "out" || m.Status != "sent" {
			continue
		}
		if _, rated := state.Ratings[m.ID]; rated {
			continue
		}
		if m.ApprovedBy != "" {
			if m.CheckID == "" {
				continue
			}
			ck, err := st.GetCheck(ctx, m.CheckID)
			if err != nil {
				return nil, Internal(err, "")
			}
			if ck == nil || ck.Review == nil || ck.Review.Level != "after" {
				continue
			}
		}
		v.AfterSend = append(v.AfterSend, DigestMessage{ID: m.ID, At: m.CreatedAt, To: m.To, Flags: m.Flags(), Preview: m.Preview})
	}
	return v, nil
}
