package app

import (
	"context"
	"fmt"
	"strings"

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
	return s.mutateWith("cli:"+command, dryRun, false, nil, nil, fn)
}

// mutateConsent is mutate for a change that may need the user's
// confirmation: *consent is the warning fn set when it did (the user
// agreed to it), recorded with the policy version.
// dec, when not nil, is filled in by fn with what the change did beyond
// what the diff shows (the rule turned off and for whom, the pack).
func (s *Service) mutateConsent(command string, dryRun bool, consent *string, dec *domain.Decision, fn edit) (*MutationResult, *domain.Policy, error) {
	return s.mutateWith("cli:"+command, dryRun, false, consent, dec, fn)
}

// mutateConfirmed is mutate for a command that can carry the user's
// confirmation (--yes), which turning on ghostwriting needs.
func (s *Service) mutateConfirmed(command string, dryRun, confirm bool, fn edit) (*MutationResult, *domain.Policy, error) {
	return s.mutateWith("cli:"+command, dryRun, confirm, nil, nil, fn)
}

// mutateFrom is mutate with the policy version's source given in full
// (e.g. "setup").
func (s *Service) mutateFrom(source string, dryRun bool, fn edit) (*MutationResult, *domain.Policy, error) {
	return s.mutateWith(source, dryRun, false, nil, nil, fn)
}

func (s *Service) mutateWith(source string, dryRun, confirm bool, consent *string, dec *domain.Decision, fn edit) (*MutationResult, *domain.Policy, error) {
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
	rec := s.record(port.PolicyRecord{Hash: hash, Source: source, Changes: changes, Event: ev})
	rec.Decision = decisionOf(source, cur, merged, changes, dec)
	if consent != nil && *consent != "" {
		rec.Consent = *consent
	}
	if confirm && len(g.warnings) > 0 {
		rec.Consent = strings.Join(append([]string{rec.Consent}, g.warnings...), "\n")
		rec.Consent = strings.TrimPrefix(rec.Consent, "\n")
		rec.Decision = g.decision(rec.Decision)
	}
	res.PolicyVersion, err = st.SavePolicy(ctx, merged, rec)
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

// As is a copy of the service whose decisions are recorded as made via
// (web for the workbench's HTTP API), without words of the user.
func (s *Service) As(via string) *Service {
	c := *s
	c.Via, c.Said = via, ""
	return &c
}

// record fills in where the change was made and what the user said.
func (s *Service) record(r port.PolicyRecord) port.PolicyRecord {
	r.Via, r.Said = s.via(), s.said()
	return r
}

// maxSaid is how much of the user's words a record keeps.
const maxSaid = 500

// via is where this session's decisions are made: cli unless set.
func (s *Service) via() string {
	if s.Via == "" {
		return domain.ViaCLI
	}
	return s.Via
}

// said is the user's words for this session's decision, trimmed and cut
// to maxSaid characters.
func (s *Service) said() string {
	r := []rune(strings.TrimSpace(s.Said))
	if len(r) > maxSaid {
		r = r[:maxSaid]
	}
	return string(r)
}

// CheckVia validates a --via value.
func CheckVia(via string) error {
	if via != "" && !domain.Contains(domain.DecisionVias, via) {
		return Invalid("invalid_via", "use --via cli, web or chat", "unknown place %q", via)
	}
	return nil
}

// PolicyHistory lists policy versions made at or after since (a date or
// RFC 3339 time; "" for all), newest first, at most limit (0: all), each
// with where it was made, what the user said and what they consented to.
func (s *Service) PolicyHistory(since string, limit int) ([]domain.PolicyVersion, error) {
	if since != "" {
		t, err := parseTimeArg("since", since)
		if err != nil {
			return nil, err
		}
		since = t
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	out, err := st.ListPolicyVersions(context.Background(), since, limit)
	if err != nil {
		return nil, Internal(err, "")
	}
	for i := range out {
		out[i] = out[i].Readable()
	}
	return out, nil
}

// decisionOf says what a change did, for the history and the digest: the
// action from the source ("cli:rule off" -> rule_off, "apply:x" -> apply),
// the rule when the change touched exactly one, and whatever the command
// filled in itself (extra), which wins.
func decisionOf(source string, cur, next *domain.Policy, changes []policy.Change, extra *domain.Decision) domain.Decision {
	var d domain.Decision
	if cmd, ok := strings.CutPrefix(source, "cli:"); ok {
		d.Action = strings.ReplaceAll(cmd, " ", "_")
	} else {
		d.Action, _, _ = strings.Cut(source, ":")
	}
	var rules []policy.Change
	for _, c := range changes {
		if c.Kind == "rule" {
			rules = append(rules, c)
		}
	}
	if len(rules) == 1 {
		r := next.Rule(rules[0].Target)
		if r == nil {
			r = cur.Rule(rules[0].Target)
		}
		if r != nil {
			d.RuleID, d.RuleText, d.Scope = r.ID, r.Statement, r.Scope
		}
	}
	if extra != nil {
		for _, f := range []struct {
			dst *string
			v   string
		}{{&d.Action, extra.Action}, {&d.RuleID, extra.RuleID}, {&d.RuleText, extra.RuleText}, {&d.Scope, extra.Scope}, {&d.PackID, extra.PackID}} {
			if f.v != "" {
				*f.dst = f.v
			}
		}
	}
	return d
}
