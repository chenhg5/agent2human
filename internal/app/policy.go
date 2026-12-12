package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/policy"
	"github.com/chenhg5/agent2human/internal/port"
	"github.com/chenhg5/agent2human/internal/resolve"
)

// Counts summarizes a policy's size.
type Counts struct {
	Roles     int `json:"roles"`
	Scenarios int `json:"scenarios"`
	Platforms int `json:"platforms"` // platform layers with settings
	Contacts  int `json:"contacts"`
	Rules     int `json:"rules"`
}

func countsOf(p *domain.Policy) Counts {
	return Counts{len(p.Roles), len(p.Scenarios), len(p.Platforms), len(p.Contacts), len(p.Rules)}
}

func (c Counts) String() string {
	return fmt.Sprintf("%d roles, %d scenarios, %d platforms, %d contacts, %d rules", c.Roles, c.Scenarios, c.Platforms, c.Contacts, c.Rules)
}

// ValidateResult is the outcome of ValidatePack.
type ValidateResult struct {
	Valid    bool     `json:"valid"`
	File     string   `json:"file"`
	SHA256   string   `json:"sha256"`
	Counts   Counts   `json:"counts"`
	Warnings []string `json:"warnings"` // e.g. a template that cannot fit a role's line limit
}

// ApplyResult is the outcome of ApplyPack.
type ApplyResult struct {
	Changed       bool                  `json:"changed"`
	Changes       []Change              `json:"changes"`
	Summary       map[string]int        `json:"summary"`
	PolicyVersion *domain.PolicyVersion `json:"policy_version"`
	Warnings      []string              `json:"warnings,omitempty"`
	StillApprove  []ApproveRule         `json:"still_approve,omitempty"`
}

// ValidatePack checks a pack (data read from file). When the home is
// initialized, references are also checked against the stored policy.
func (s *Service) ValidatePack(data []byte, file string) (*ValidateResult, error) {
	pack, err := parsePack(data, file)
	if err != nil {
		return nil, err
	}
	cur := &domain.Policy{Version: domain.PolicyFormat}
	if exists(s.DBPath()) {
		st, err := s.open()
		if err != nil {
			return nil, err
		}
		defer st.Close()
		if cur, err = st.LoadPolicy(context.Background()); err != nil {
			return nil, Internal(err, "")
		}
	}
	merged, _, err := plan(cur, pack, false, file)
	if err != nil {
		return nil, err
	}
	warnings := TemplateFitWarnings(merged)
	if pack.ScenarioNote != "" {
		warnings = append([]string{pack.ScenarioNote}, warnings...)
	}
	if warnings == nil {
		warnings = []string{}
	}
	return &ValidateResult{Valid: true, File: file, SHA256: policy.Hash(data), Counts: countsOf(pack.Policy), Warnings: warnings}, nil
}

// ApplyOptions controls ApplyPack.
type ApplyOptions struct {
	Prune   bool // delete objects the pack omits
	DryRun  bool // compute the diff, write nothing
	Confirm bool // the user confirmed turning on ghostwriting (--yes)
}

// ApplyPack loads a pack declaratively. With DryRun it only reports the changes.
func (s *Service) ApplyPack(data []byte, file string, opts ApplyOptions) (*ApplyResult, error) {
	pack, err := parsePack(data, file)
	if err != nil {
		return nil, err
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	return s.applyPack(context.Background(), st, pack, file, opts.Prune, opts.DryRun, opts.Confirm, "apply:"+file)
}

func (s *Service) applyPack(ctx context.Context, st port.Store, pack *policy.Pack, file string, prune, dryRun, confirm bool, source string) (*ApplyResult, error) {
	cur, err := st.LoadPolicy(ctx)
	if err != nil {
		return nil, Internal(err, "")
	}
	merged, changes, err := plan(cur, pack, prune, file)
	if err != nil {
		return nil, err
	}
	res := &ApplyResult{Changed: len(changes) > 0, Changes: toChanges(changes), Summary: map[string]int{"create": 0, "update": 0, "delete": 0}}
	for _, c := range changes {
		res.Summary[c.Op]++
	}
	g, err := guardAsUser(cur, merged, dryRun, confirm)
	if err != nil {
		return nil, err
	}
	res.Warnings, res.StillApprove = g.warnings, g.stillApprove
	if pack.ScenarioNote != "" {
		res.Warnings = append(res.Warnings, pack.ScenarioNote)
	}
	if w := resolve.ScenarioLeftovers(merged); w != "" {
		res.Warnings = append(res.Warnings, w)
	}
	if dryRun {
		return res, nil
	}
	if len(changes) == 0 {
		if res.PolicyVersion, err = st.LatestPolicyVersion(ctx); err != nil {
			return nil, Internal(err, "")
		}
		return res, nil
	}
	_, hash := policy.Snapshot(merged)
	rec := s.record(port.PolicyRecord{Hash: hash, Source: source, Changes: changes})
	rec.Decision = decisionOf(source, cur, merged, changes, nil)
	if confirm && len(g.warnings) > 0 {
		rec.Consent = strings.Join(g.warnings, "\n")
		rec.Decision = g.decision(rec.Decision)
	}
	if res.PolicyVersion, err = st.SavePolicy(ctx, merged, rec); err != nil {
		return nil, Internal(err, "nothing was changed; report this as a bug")
	}
	return res, nil
}

// ExportPolicy returns the stored policy as a pack, "yaml" or "json".
func (s *Service) ExportPolicy(format string) ([]byte, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	p, err := st.LoadPolicy(context.Background())
	if err != nil {
		return nil, Internal(err, "")
	}
	if format == "json" {
		p.Version = p.ExportFormat()
		for i := range p.Rules {
			p.Rules[i].Version = 0
		}
		// Scenarios (removed in v0.11) are never exported.
		var m map[string]any
		raw, _ := json.Marshal(p)
		json.Unmarshal(raw, &m)
		delete(m, "scenarios")
		raw, err := json.MarshalIndent(m, "", "  ")
		if err != nil {
			return nil, Internal(err, "")
		}
		return append(raw, '\n'), nil
	}
	raw, err := policy.Marshal(p)
	if err != nil {
		return nil, Internal(err, "")
	}
	return raw, nil
}

func parsePack(data []byte, file string) (*policy.Pack, error) {
	pack, err := policy.Parse(data)
	if err != nil {
		return nil, invalidPack(err, file)
	}
	return pack, nil
}

func invalidPack(err error, file string) error {
	inv, ok := err.(*policy.InvalidError)
	if !ok {
		return Internal(err, "")
	}
	e := Invalid("invalid_policy", "fix the listed problems (see docs/policy.md for the format) and run a2h policy validate --file "+file+" again",
		"%s: %s", file, inv.Error())
	e.Details = map[string]any{"problems": inv.Problems}
	return e
}

// plan merges a pack into the current policy and checks the result:
// broken references are invalid, identities claimed twice a conflict.
func plan(cur *domain.Policy, pack *policy.Pack, prune bool, file string) (*domain.Policy, []policy.Change, error) {
	merged := policy.Merge(cur, pack.Policy, prune)
	merged.EnsureTags()
	merged.Sort()
	if ps := merged.ValidateRefs(); len(ps) > 0 {
		return nil, nil, invalidPack(&policy.InvalidError{Problems: pack.Locate(ps)}, file)
	}
	if conflicts := merged.IdentityConflicts(); len(conflicts) > 0 {
		return nil, nil, identityConflict(conflicts[0].Identity, conflicts[0].Contacts)
	}
	return merged, policy.Diff(cur, merged), nil
}

func toChanges(cs []policy.Change) []Change {
	out := make([]Change, 0, len(cs))
	for _, c := range cs {
		out = append(out, Change{Op: c.Op, Kind: c.Kind, Target: c.Target, Fields: c.Fields})
	}
	return out
}
