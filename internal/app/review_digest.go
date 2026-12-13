package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
	"github.com/chenhg5/agent2human/internal/resolve"
)

type ReviewSuggestion struct {
	DistinctContacts int                 `json:"distinct_contacts"`
	Scope            string              `json:"scope"`
	From             string              `json:"from"`
	To               string              `json:"to"`
	Counts           domain.ReviewCounts `json:"counts"`
	WindowDays       int                 `json:"window_days"`
}

type ReviewDigest struct {
	Suggestions []ReviewSuggestion    `json:"suggestions"`
	Tightened   []domain.ReviewChange `json:"tightened"`
	AfterSend   []DigestMessage       `json:"after_send"`
}

type reviewEvidence struct {
	counts    domain.ReviewCounts
	approvals []string
	contacts  map[string]bool
}

// Only decisions on drafts that could skip review supply positive evidence.
// Resolve against live rules so a mandatory rule added or removed since the
// draft was checked is reflected in today's suggestion.
func reviewEvidenceCollector(p *domain.Policy, evidence map[string]*reviewEvidence) func(domain.Approval, *domain.CheckRecord, []string) {
	eligible := map[string]bool{}
	return func(a domain.Approval, ck *domain.CheckRecord, scopes []string) {
		if a.Status == "pending" {
			return
		}
		in := resolve.Input{To: ck.To, Channel: ck.Channel}
		if ck.IdentityOverride != nil {
			in.Identity = ck.IdentityOverride.Mode
		}
		key, _ := json.Marshal([]any{in.To, in.Channel, in.Identity})
		canLoosen, seen := eligible[string(key)]
		if !seen {
			brief, err := resolve.Resolve(p, in)
			canLoosen = err == nil && brief.Gate.Approval != "required"
			eligible[string(key)] = canLoosen
		}
		if !canLoosen {
			return
		}
		for _, scope := range scopes {
			e := evidence[scope]
			if e == nil {
				e = &reviewEvidence{contacts: map[string]bool{}}
				evidence[scope] = e
			}
			e.counts = countReviewApproval(e.counts, a)
			e.approvals = append(e.approvals, a.ID)
			// Shared and group messages are evidence for the decision count,
			// but do not prove independent coverage of the people on the thread.
			if len(ck.To) == 1 && p.Contact(ck.To[0]) != nil {
				e.contacts[ck.To[0]] = true
			}
		}
	}
}

func reviewSuggestions(p *domain.Policy, state domain.ReviewState, counts map[string]domain.ReviewCounts, evidence map[string]*reviewEvidence) []ReviewSuggestion {
	out := []ReviewSuggestion{}
	keys := make([]string, 0, len(evidence))
	for key := range evidence {
		keys = append(keys, key)
	}
	specificity := func(scope string) int {
		kind, id, _ := strings.Cut(scope, ":")
		switch kind {
		case "contact":
			return len(p.Roles) + 1
		case "role":
			return len(p.RoleChain(id))
		default:
			return 0
		}
	}
	slices.SortFunc(keys, func(a, b string) int {
		if diff := specificity(b) - specificity(a); diff != 0 {
			return diff
		}
		return strings.Compare(a, b)
	})
	cfg := state.Settings.WithCoverageDefaults()
	seen := map[string]bool{}
	for _, scope := range keys {
		e, all := evidence[scope], counts[scope]
		c := e.counts
		n := c.Approvals
		if n < cfg.MinCount || c.Unchanged*100 < cfg.MinUnchangedPercent*n || all.Rejected > cfg.MaxRejected || all.Bad > 0 {
			continue
		}
		minimum := 0
		switch {
		case scope == "global":
			minimum = cfg.MinGlobalContacts
		case strings.HasPrefix(scope, "role:"):
			minimum = cfg.MinRoleContacts
		}
		if len(e.contacts) < minimum {
			continue
		}
		level := configuredReview(p, state.Levels, scope)
		i := slices.Index(domain.ReviewLevels, level)
		if i < 0 || i+1 == len(domain.ReviewLevels) {
			continue
		}

		// Each collector sees the same ordered stream. Equal ID sequences
		// represent the exact same batch, even when their totals match others.
		batch := strings.Join(e.approvals, ",")
		if seen[batch] {
			continue
		}
		seen[batch] = true
		c.UnchangedRate = float64(c.Unchanged) / float64(n)
		c.Good, c.Bad = all.Good, all.Bad
		out = append(out, ReviewSuggestion{Scope: scope, From: level, To: domain.ReviewLevels[i+1], Counts: c, WindowDays: cfg.WindowDays, DistinctContacts: len(e.contacts)})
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
	evidence := map[string]*reviewEvidence{}
	counts, err := collectReviewCounts(ctx, st, p, state.Settings, now, "", reviewEvidenceCollector(p, evidence))
	if err != nil {
		return nil, err
	}
	v := &ReviewDigest{Suggestions: reviewSuggestions(p, state, counts, evidence), Tightened: []domain.ReviewChange{}, AfterSend: []DigestMessage{}}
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
