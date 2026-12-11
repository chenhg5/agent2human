package app

import (
	"context"
	"fmt"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/policy"
	"github.com/chenhg5/agent2human/internal/port"
)

// MutationResult is the common part of every write: what changed and the
// policy version it produced.
type MutationResult struct {
	Changed       bool                  `json:"changed"`
	Changes       []Change              `json:"changes"`
	PolicyVersion *domain.PolicyVersion `json:"policy_version"`
	DryRun        bool                  `json:"dry_run,omitempty"`
	// Warnings say what a change means before it is confirmed (e.g.
	// turning on ghostwriting).
	Warnings []string `json:"warnings,omitempty"`
	// StillApprove lists, when someone is set to as_user_direct, the approve
	// rules that still apply to them; turning them off is a separate choice.
	StillApprove []ApproveRule `json:"still_approve,omitempty"`
}

// ApproveRule is an approve rule that still applies to a person or chat
// set to as_user_direct.
type ApproveRule struct {
	Person string `json:"person,omitempty"` // contact id
	Group  string `json:"group,omitempty"`  // group id
	RuleID string `json:"rule_id"`
	Text   string `json:"text"`
	Kind   string `json:"kind"`
	Source Source `json:"source"`
}

// edit is a change to the policy: it mutates p in place and may return an
// event to record with the new policy version.
type edit func(p *domain.Policy) (*domain.MergeEvent, error)

// mutate is the single write path for CLI edits: load, edit a copy,
// validate the result as a whole, diff, and save atomically with a policy
// version whose source is "cli:<command>".
func (s *Service) mutate(command string, dryRun bool, fn edit) (*MutationResult, *domain.Policy, error) {
	return s.mutateWith("cli:"+command, dryRun, false, fn)
}

// mutateConfirmed is mutate for a command that can carry the user's
// confirmation (--yes), which turning on ghostwriting needs.
func (s *Service) mutateConfirmed(command string, dryRun, confirm bool, fn edit) (*MutationResult, *domain.Policy, error) {
	return s.mutateWith("cli:"+command, dryRun, confirm, fn)
}

// mutateFrom is mutate with the policy version's source given in full
// (e.g. "setup").
func (s *Service) mutateFrom(source string, dryRun bool, fn edit) (*MutationResult, *domain.Policy, error) {
	return s.mutateWith(source, dryRun, false, fn)
}

func (s *Service) mutateWith(source string, dryRun, confirm bool, fn edit) (*MutationResult, *domain.Policy, error) {
	st, err := s.open()
	if err != nil {
		return nil, nil, err
	}
	defer st.Close()
	ctx := context.Background()
	cur, err := st.LoadPolicy(ctx)
	if err != nil {
		return nil, nil, Internal(err, "")
	}
	next := policy.Clone(cur)
	ev, err := fn(next)
	if err != nil {
		return nil, nil, err
	}
	if ps := next.Validate(); len(ps) > 0 {
		return nil, nil, invalidProblems(ps)
	}
	next.Normalize()
	if ps := next.ValidateRefs(); len(ps) > 0 {
		return nil, nil, invalidProblems(ps)
	}
	if cs := next.IdentityConflicts(); len(cs) > 0 {
		return nil, nil, identityConflict(cs[0].Identity, cs[0].Contacts)
	}
	merged := policy.Merge(cur, next, true) // carries rule versions over
	changes := policy.Diff(cur, merged)
	res := &MutationResult{Changed: len(changes) > 0, Changes: toChanges(changes), DryRun: dryRun}
	g, err := guardAsUser(cur, merged, dryRun, confirm)
	if err != nil {
		return nil, nil, err
	}
	res.Warnings, res.StillApprove = g.warnings, g.stillApprove
	if dryRun {
		return res, merged, nil
	}
	if len(changes) == 0 {
		res.PolicyVersion, err = st.LatestPolicyVersion(ctx)
		if err != nil {
			return nil, nil, Internal(err, "")
		}
		return res, merged, nil
	}
	if ev != nil {
		ev.Actor = "cli"
	}
	_, hash := policy.Snapshot(merged)
	res.PolicyVersion, err = st.SavePolicy(ctx, merged, port.PolicyRecord{Hash: hash, Source: source, Changes: changes, Event: ev})
	if err != nil {
		return nil, nil, Internal(err, "nothing was changed; report this as a bug")
	}
	return res, merged, nil
}

func invalidProblems(ps []domain.Problem) *Error {
	msg := ps[0].Error()
	if len(ps) > 1 {
		msg += fmt.Sprintf(" (and %d more)", len(ps)-1)
	}
	e := Invalid("invalid_input", "fix the value and retry; see a2h schema for the allowed values", "%s", msg)
	e.Details = map[string]any{"problems": ps}
	return e
}

// identityConflict reports an identity owned by another contact. The value
// is masked: it may be personal data.
func identityConflict(id domain.Identity, contacts []string) *Error {
	masked := id.Kind + ":" + domain.MaskValue(id.Kind, id.Value)
	e := Conflict("identity_conflict",
		"an identity belongs to one contact only; unlink it from the other contact or merge the two (a2h contact merge)",
		"identity %s already belongs to %v", masked, contacts)
	e.Details = map[string]any{"identity": masked, "contact_ids": contacts}
	return e
}
