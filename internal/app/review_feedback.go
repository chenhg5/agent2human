package app

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
)

func reviewProposal(p *domain.Policy, ids []string, source, text, at string) *domain.ReviewProposal {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	scope := "global"
	if len(ids) == 1 {
		switch {
		case p.Contact(ids[0]) != nil:
			scope = "contact:" + ids[0]
		case p.Group(ids[0]) != nil:
			scope = "group:" + ids[0]
		}
	}
	return &domain.ReviewProposal{ID: "rp_" + source, Scope: scope, Text: text, Kind: "should", Source: source, Status: "proposed", At: at}
}

func reviewCorrections(p *domain.Policy, ids []string, base domain.VoiceCorrection) []domain.VoiceCorrection {
	var out []domain.VoiceCorrection
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		v := base
		switch {
		case p.Contact(id) != nil:
			v.Contact = id
		case p.Group(id) != nil:
			v.Group = id
		default:
			continue
		}
		out = append(out, v)
	}
	return out
}

func (s *Service) ReviewProposals() ([]domain.ReviewProposal, error) {
	_, state, err := s.reviewState(true)
	if err != nil {
		return nil, err
	}
	out := []domain.ReviewProposal{}
	for _, p := range state.Proposals {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (s *Service) ReviewConfirm(id string) (*domain.ReviewProposal, error) {
	policy, state, err := s.reviewState(true)
	if err != nil {
		return nil, err
	}
	p, ok := state.Proposals[id]
	if !ok {
		return nil, NotFound("review_proposal_not_found", "list proposals with a2h review proposals", "unknown proposal %q", id)
	}
	if p.Status == "confirmed" {
		return &p, nil
	}
	// A stable rule ID makes confirmation recoverable if the rule has been
	// added but the final proposal update has not yet committed.
	ruleID := "review_" + strings.TrimPrefix(id, "rp_")
	if existing := policy.Rule(ruleID); existing == nil {
		why := "User confirmed review proposal " + id
		_, err := s.AddRule(RuleInput{ID: ruleID, Scope: &p.Scope, Text: &p.Text, Kind: &p.Kind, Why: &why}, false)
		if err != nil {
			return nil, err
		}
	} else if existing.Statement != p.Text || existing.Scope != p.Scope || existing.Strength != p.Kind {
		return nil, Conflict("review_rule_exists", "inspect the existing rule with a2h rule get --id "+ruleID, "the proposal's rule ID is already in use")
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	_, err = st.CommitReview(context.Background(), nil, nil, func(state *domain.ReviewState) error {
		p.Status, p.RuleID = "confirmed", ruleID
		state.Proposals[id] = p
		return nil
	})
	return &p, reviewStoreError(err)
}

type ReviewRateInput struct {
	MessageID  string `json:"message_id"`
	Good       *bool  `json:"good"`
	Reason     string `json:"reason,omitempty"`
	BetterText string `json:"better_text,omitempty"`
	MakeRule   string `json:"make_rule,omitempty"`
	By         string `json:"by,omitempty"`
}

type ReviewRateResult struct {
	domain.ReviewRating
	Proposal  *domain.ReviewProposal `json:"rule_proposal,omitempty"`
	Tightened []domain.ReviewChange  `json:"tightened,omitempty"`
}

func (s *Service) ReviewRate(in ReviewRateInput) (*ReviewRateResult, error) {
	in.Reason, in.BetterText = strings.TrimSpace(in.Reason), strings.TrimSpace(in.BetterText)
	if in.Good == nil || !*in.Good && in.Reason == "" || *in.Good && in.BetterText != "" {
		return nil, Invalid("invalid_rating", "choose good or bad, include a reason for bad, and give better text only for bad", "invalid review rating")
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	m, err := st.GetMessage(ctx, in.MessageID)
	if err != nil {
		return nil, Internal(err, "")
	}
	if m == nil {
		return nil, NotFound("message_not_found", "use an ID from a2h message log list", "unknown message %q", in.MessageID)
	}
	if m.Direction != "out" || m.Status != "sent" {
		return nil, Invalid("not_sent", "rate an outgoing sent message", "message %s was not sent", m.ID)
	}
	p, err := st.LoadPolicy(ctx)
	if err != nil {
		return nil, Internal(err, "")
	}
	state, err := st.LoadReview(ctx, false)
	if err != nil {
		return nil, Internal(err, "")
	}
	now := s.reviewNow()
	at := now.Format(time.RFC3339Nano)
	result := &ReviewRateResult{ReviewRating: domain.ReviewRating{MessageID: m.ID, To: m.To, Good: *in.Good, Reason: in.Reason, At: at, By: decider(in.By), Via: s.via()}}
	result.Proposal = reviewProposal(p, m.To, m.ID, in.MakeRule, at)
	var fixes []domain.VoiceCorrection
	if in.BetterText != "" {
		base := domain.VoiceCorrection{MessageID: m.ID, Scenario: m.Scenario, Channel: m.Channel, Text: in.BetterText, Note: in.Reason, Kind: "voice",
			Source: "after_send", Via: s.via(), Said: s.said(), CreatedAt: at}
		if m.Text != nil {
			base.Original = *m.Text
		}
		fixes = reviewCorrections(p, m.To, base)
	}
	var counts map[string]domain.ReviewCounts
	if !*in.Good {
		counts, err = reviewCounts(ctx, st, p, state.Settings, now, "")
		if err != nil {
			return nil, err
		}
		for _, scope := range reviewScopes(p, m.To) {
			c := counts[scope]
			c.Bad++
			counts[scope] = c
		}
	}
	_, err = st.CommitReview(ctx, nil, fixes, func(state *domain.ReviewState) error {
		if _, rated := state.Ratings[m.ID]; rated {
			return Conflict("already_rated", "use a2h review ratings to see the saved rating", "message %s already has a rating", m.ID)
		}
		state.Ratings[m.ID] = result.ReviewRating
		if result.Proposal != nil {
			state.Proposals[result.Proposal.ID] = *result.Proposal
		}
		if !*in.Good {
			result.Tightened = tightenReview(p, state, m.To, counts, m.ID, reviewReason("bad_rating", in.Reason), now)
		}
		return nil
	})
	return result, reviewStoreError(err)
}

func (s *Service) ReviewRatings() ([]domain.ReviewRating, error) {
	_, state, err := s.reviewState(true)
	if err != nil {
		return nil, err
	}
	out := []domain.ReviewRating{}
	for _, rate := range state.Ratings {
		out = append(out, rate)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].MessageID < out[j].MessageID })
	return out, nil
}

func reviewReason(code, feedback string) string {
	if feedback == "" {
		return code
	}
	return fmt.Sprintf("%s: %s", code, feedback)
}
