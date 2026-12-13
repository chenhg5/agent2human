package app

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/check"
	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/judge"
	"github.com/chenhg5/agent2human/internal/resolve"
)

// ApprovalView is an approval with what the user needs to decide: who it
// is for, what it is about, why it needs their look, and the text.
type ApprovalView struct {
	domain.Approval
	To        []PersonRef            `json:"to"`
	Scenario  *resolve.Ref           `json:"scenario"`
	Channel   string                 `json:"channel,omitempty"`
	Reasons   []resolve.GateReason   `json:"reasons"`
	Proposal  *domain.ReviewProposal `json:"rule_proposal,omitempty"`
	Tightened []domain.ReviewChange  `json:"review_tightened,omitempty"`
	Edited    bool                   `json:"edited"`
	// SendText and SendCheckID are what to send and cite once approved:
	// the edited text and its check, or the original.
	SendText    string `json:"send_text"`
	SendCheckID string `json:"send_check_id"`
	// IdentityOverride is the signature asked for this draft alone, from
	// its check, so the page can say why it is written in the user's voice.
	IdentityOverride *domain.IdentityOverride `json:"identity_override,omitempty"`
}

func (s *Service) approvalView(a *domain.Approval) *ApprovalView {
	v := &ApprovalView{Approval: *a, To: []PersonRef{}, Reasons: []resolve.GateReason{}, Edited: a.FinalText != "",
		SendText: a.Text, SendCheckID: a.CheckID}
	if v.Edited {
		v.SendText, v.SendCheckID = a.FinalText, a.FinalCheckID
	}
	st, err := s.open()
	if err != nil {
		return v
	}
	ck, _ := st.GetCheck(context.Background(), a.CheckID)
	st.Close()
	p, err := s.load()
	if ck == nil || err != nil {
		return v
	}
	g := s.guesses()
	for _, id := range ck.To {
		switch c, gr := p.Contact(id), p.Group(id); {
		case c != nil:
			v.To = append(v.To, s.personRef(g, c))
		case gr != nil:
			v.To = append(v.To, PersonRef{ID: gr.ID, Name: gr.Name})
		default:
			v.To = append(v.To, PersonRef{ID: id, Name: id})
		}
	}
	v.Channel = ck.Channel
	v.IdentityOverride = ck.IdentityOverride
	// The reasons the check found (from the text too: money, bad news,
	// ...), then any the brief adds now; older checks have only the brief's.
	seen := map[string]bool{}
	add := func(g resolve.GateReason) {
		if k := g.RuleID + "\x00" + g.Text; !seen[k] {
			seen[k] = true
			v.Reasons = append(v.Reasons, g)
		}
	}
	for _, g := range ck.GateReasons {
		add(resolve.GateReason{RuleID: g.RuleID, Text: g.Text, From: g.From})
	}
	if b, err := s.BriefFor(ck.To, "", ck.Channel, identityOf(ck)); err == nil {
		for _, g := range b.Gate.Reasons {
			add(g)
		}
	}
	if ck.Scenario != "" {
		// A check from before v0.11 names its scenario: shown as it was.
		name := ck.Scenario
		if sc := p.Scenario(ck.Scenario); sc != nil {
			name = sc.Name
		}
		v.Scenario = &resolve.Ref{ID: ck.Scenario, Name: name}
	}
	return v
}

func approvalNotFound(id string) *Error {
	return NotFound("approval_not_found", "list approvals with a2h approval list", "no approval %q", id)
}

// RequestApproval puts a checked draft whose gate requires the user's look
// in the queue. Asking again for the same check returns the same approval.
func (s *Service) RequestApproval(checkID, note string) (*ApprovalView, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	ck, err := st.GetCheck(ctx, checkID)
	if err != nil {
		return nil, Internal(err, "")
	}
	if ck == nil {
		return nil, NotFound("check_not_found", "use the check_id printed by draft check", "no check %q", checkID)
	}
	if ck.Approval != "required" {
		return nil, Conflict("approval_not_required", "send it without asking: the check's gate does not require the user's look", "check %s does not need approval", checkID)
	}
	if ck.Verdict != judge.OK {
		hint := "revise the draft and check it again"
		if ck.Verdict == judge.Unjudged {
			hint = "judge it first: a subagent answers judge_prompt, then a2h draft judge --check-id " + checkID
		}
		return nil, Conflict("check_not_ok", hint, "check %s is %s; only a draft that is ok goes to the user", checkID, ck.Verdict)
	}
	if ck.Render == nil {
		return nil, Conflict("check_not_renderable", "run draft check again", "check %s has no saved text", checkID)
	}
	a, err := st.SaveApproval(ctx, &domain.Approval{CheckID: checkID, Note: strings.TrimSpace(note), CreatedAt: s.reviewNow().Format(time.RFC3339Nano), Text: joinMessage(ck.Render.Visible, ck.Render.Details)})
	if err != nil {
		return nil, Internal(err, "")
	}
	return s.approvalView(a), nil
}

// GetApproval returns an approval.
func (s *Service) GetApproval(id string) (*ApprovalView, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	a, err := st.GetApproval(context.Background(), id)
	st.Close()
	if err != nil {
		return nil, Internal(err, "")
	}
	if a == nil {
		return nil, approvalNotFound(id)
	}
	return s.approvalView(a), nil
}

// ListApprovals returns approvals by status (pending, approved, rejected,
// or "" for all), newest first.
func (s *Service) ListApprovals(status string) ([]ApprovalView, error) {
	if status != "" && !domain.Contains(domain.ApprovalStatuses, status) {
		return nil, Invalid("invalid_status", "use pending, approved or rejected", "unknown status %q", status)
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	list, err := st.ListApprovals(context.Background(), status)
	st.Close()
	if err != nil {
		return nil, Internal(err, "")
	}
	out := []ApprovalView{}
	for i := range list {
		out = append(out, *s.approvalView(&list[i]))
	}
	return out, nil
}

// WaitApproval returns once the approval is decided or after timeout; a
// result still pending means the user has not decided yet.
func (s *Service) WaitApproval(id string, timeout time.Duration) (*ApprovalView, error) {
	deadline := time.Now().Add(timeout)
	for {
		v, err := s.GetApproval(id)
		if err != nil || v.Status != "pending" || !time.Now().Before(deadline) {
			return v, err
		}
		time.Sleep(min(300*time.Millisecond, time.Until(deadline)))
	}
}

func (s *Service) pendingApproval(id string) (*domain.Approval, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	a, err := st.GetApproval(context.Background(), id)
	st.Close()
	if err != nil {
		return nil, Internal(err, "")
	}
	if a == nil {
		return nil, approvalNotFound(id)
	}
	if a.Status != "pending" {
		return nil, Conflict("approval_decided", "it was already "+a.Status+"; see a2h approval get --id "+id, "approval %s is %s", id, a.Status)
	}
	return a, nil
}

func (s *Service) decide(a *domain.Approval, makeRule string) (*ApprovalView, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	ck, err := st.GetCheck(ctx, a.CheckID)
	if err != nil || ck == nil {
		return nil, Internal(err, "")
	}
	p, err := st.LoadPolicy(ctx)
	if err != nil {
		return nil, Internal(err, "")
	}
	var fixes []domain.VoiceCorrection
	if a.FinalText != "" {
		fixes = reviewCorrections(p, ck.To, domain.VoiceCorrection{ApprovalID: a.ID, Scenario: ck.Scenario, Channel: ck.Channel,
			Original: a.Text, Text: a.FinalText, Kind: "voice", Source: "approval_edit", Via: a.DecidedVia, Said: a.Said, CreatedAt: a.DecidedAt})
	}
	proposal := reviewProposal(p, ck.To, a.ID, makeRule, a.DecidedAt)
	var tightened []domain.ReviewChange
	var counts map[string]domain.ReviewCounts
	at := s.reviewNow()
	if a.Status == "rejected" {
		state, err := st.LoadReview(ctx, false)
		if err != nil {
			return nil, Internal(err, "")
		}
		counts, err = reviewCounts(ctx, st, p, state.Settings, at, "")
		if err != nil {
			return nil, err
		}
		for _, scope := range reviewScopes(p, ck.To) {
			c := counts[scope]
			if a.CreatedAt != "" && !recordTime(a.CreatedAt).Before(at.AddDate(0, 0, -state.Settings.WindowDays)) && c.Pending > 0 {
				c.Pending--
			} else {
				c.Approvals++
			}
			c.Rejected++
			c.UnchangedRate = float64(c.Unchanged) / float64(c.Approvals-c.Pending)
			counts[scope] = c
		}
	}
	var update func(*domain.ReviewState) error
	if proposal != nil || a.Status == "rejected" {
		update = func(state *domain.ReviewState) error {
			if proposal != nil {
				state.Proposals[proposal.ID] = *proposal
			}
			if a.Status == "rejected" {
				tightened = tightenReview(p, state, ck.To, counts, a.ID, reviewReason("rejected", a.Reason), at)
			}
			return nil
		}
	}
	ok, err := st.CommitReview(ctx, a, fixes, update)
	if err != nil {
		return nil, reviewStoreError(err)
	}
	if !ok {
		return nil, Conflict("approval_decided", "see a2h approval get --id "+a.ID, "approval %s was decided meanwhile", a.ID)
	}
	view := s.approvalView(a)
	view.Proposal, view.Tightened = proposal, tightened
	return view, nil
}

// ApproveResult is an approval after the user approved it; Check is the
// check of the edited text, when they edited it.
type ApproveResult struct {
	*ApprovalView
	Check *DraftReport `json:"recheck,omitempty"`
}

// Approve records the user's approval. With text the user edited the
// draft: the new text is checked against the same people, scenario and
// channel; its rules must pass (a must or should failure is refused with
// the report), and the user's approval stands for its tone.
func (s *Service) Approve(id string, text *string, by string, makeRule ...string) (*ApproveResult, error) {
	a, err := s.pendingApproval(id)
	if err != nil {
		return nil, err
	}
	a.Status, a.DecidedBy, a.DecidedAt = "approved", decider(by), s.reviewNow().Format(time.RFC3339Nano)
	a.DecidedVia, a.Said = s.via(), s.said()
	out := &ApproveResult{}
	if text != nil && domain.NormalizeText(*text) != domain.NormalizeText(a.Text) {
		if strings.TrimSpace(*text) == "" {
			return nil, Invalid("empty_text", "send the edited text, or approve without text to keep the draft", "the edited text is empty")
		}
		st, err := s.open()
		if err != nil {
			return nil, err
		}
		ck, err := st.GetCheck(context.Background(), a.CheckID)
		st.Close()
		if err != nil || ck == nil {
			return nil, Internal(err, "")
		}
		draft, _ := json.Marshal(map[string]string{"text": *text})
		// The edited text is checked as the original was: with the
		// signature asked for that message, if any.
		r, err := s.DraftCheck(DraftCheckInput{To: ck.To, Channel: ck.Channel, Draft: draft, File: "approval", Record: true, Identity: identityOf(ck)})
		if err != nil {
			return nil, err
		}
		out.Check = r
		if hard := check.Verdict(r.Checks); hard != check.OK || r.Verdict == judge.Revise || r.Verdict == judge.Blocked {
			e := Conflict("edited_text_fails", "fix what the checks point at and approve again", "the edited text does not pass (%s)", r.Verdict)
			e.Details = map[string]any{"verdict": r.Verdict, "checks": r.Checks, "judge": r.Judge}
			return nil, e
		}
		// The user read the edited text: their approval is its judgment.
		if r.Verdict == judge.Unjudged {
			st, err := s.open()
			if err != nil {
				return nil, err
			}
			ck2, _ := st.GetCheck(context.Background(), r.CheckID)
			if ck2 != nil {
				_ = st.SaveJudgment(context.Background(), r.CheckID, judge.OK, "user", ck2.Judge)
			}
			st.Close()
		}
		a.FinalText, a.FinalCheckID = domain.NormalizeText(*text), r.CheckID
	}
	v, err := s.decide(a, firstReviewRule(makeRule))
	if err != nil {
		return nil, err
	}
	out.ApprovalView = v
	return out, nil
}

// Reject records that the user sent the draft back, with a reason.
func (s *Service) Reject(id, reason, by string, makeRule ...string) (*ApprovalView, error) {
	if strings.TrimSpace(reason) == "" {
		return nil, Invalid("missing_reason", "say in a sentence why, so the agent can revise", "a rejection needs a reason")
	}
	a, err := s.pendingApproval(id)
	if err != nil {
		return nil, err
	}
	a.Status, a.DecidedBy, a.DecidedAt, a.Reason = "rejected", decider(by), s.reviewNow().Format(time.RFC3339Nano), strings.TrimSpace(reason)
	a.DecidedVia, a.Said = s.via(), s.said()
	return s.decide(a, firstReviewRule(makeRule))
}

func decider(by string) string {
	if by = strings.TrimSpace(by); by != "" {
		return by
	}
	return "user"
}

// identityOf is the signature request a check was made with, or nil.
func identityOf(ck *domain.CheckRecord) *IdentityRequest {
	if ck == nil || ck.IdentityOverride == nil {
		return nil
	}
	o := ck.IdentityOverride
	if o.Via == domain.ViaWeb {
		return &IdentityRequest{Mode: o.Mode, Web: true}
	}
	return &IdentityRequest{Mode: o.Mode, Said: o.Said, Via: o.Via}
}

func firstReviewRule(rules []string) string {
	if len(rules) == 0 {
		return ""
	}
	return rules[0]
}
