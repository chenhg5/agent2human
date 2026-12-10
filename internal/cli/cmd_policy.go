package cli

import (
	"context"
	"encoding/json"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/policy"
	"github.com/chenhg5/agent2human/internal/store"
)

func policyCommands() []*Command {
	fileFlag := Flag{Name: "file", Type: FlagString, Required: true, Description: "Policy pack YAML file; - reads stdin"}
	return []*Command{
		{
			Name:    "policy validate",
			Summary: "Check a policy pack without changing anything",
			Examples: []Example{
				{"a2h policy validate --file team.yaml", ""},
				{"cat team.yaml | a2h policy validate --file -", "read stdin"},
			},
			Flags:     []Flag{fileFlag},
			ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict},
			Output:    "{valid, file, sha256, counts}; problems are an exit-2 error whose details.problems list line, path and message",
			Run:       runPolicyValidate,
		},
		{
			Name:    "policy apply",
			Summary: "Load a policy pack: create and update what it declares (declarative, idempotent)",
			Examples: []Example{
				{"a2h policy apply --file team.yaml --dry-run", "preview the diff; exits 10"},
				{"a2h policy apply --file team.yaml", "apply; a second run changes nothing"},
				{"a2h policy apply --file full.yaml --prune", "also delete objects the pack omits"},
			},
			Flags: []Flag{fileFlag,
				{Name: "prune", Type: FlagBool, Default: false, Description: "Delete objects that are not in the pack (default: keep them)"}},
			Mutates:   true,
			ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict, ExitDryRun},
			Output:    "{changed, changes[], summary{create,update,delete}, policy_version}",
			Run:       runPolicyApply,
		},
		{
			Name:    "policy export",
			Summary: "Print the whole stored policy as a pack that policy apply accepts",
			Examples: []Example{
				{"a2h policy export > policy.yaml", "YAML"},
				{"a2h policy export --format json", "JSON"},
			},
			Flags: []Flag{{Name: "format", Type: FlagString, Default: "yaml", Enum: []string{"yaml", "json"},
				Description: "Pack format (this command's --format replaces the global one)"}},
			ExitCodes: []int{ExitOK, ExitNotFound},
			Output:    "the policy pack (YAML by default)",
			Run:       runPolicyExport,
		},
	}
}

// ValidateResult is the output of `a2h policy validate`.
type ValidateResult struct {
	Valid  bool   `json:"valid"`
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Counts Counts `json:"counts"`
}

func runPolicyValidate(ctx *Context) (any, error) {
	file := ctx.String("file")
	data, err := readInput(file)
	if err != nil {
		return nil, err
	}
	pack, err := parsePack(data, file)
	if err != nil {
		return nil, err
	}
	// Check references against the stored policy when there is one, so a
	// pack that only adds contacts can refer to existing roles.
	cur := &domain.Policy{Version: domain.PolicyFormat}
	if s, err := ctx.App.openStore(); err == nil {
		defer s.Close()
		if cur, err = s.LoadPolicy(context.Background()); err != nil {
			return nil, Internal(err, "")
		}
	}
	if _, _, err := plan(cur, pack, false, file); err != nil {
		return nil, err
	}
	return ValidateResult{Valid: true, File: file, SHA256: policy.Hash(data), Counts: countsOf(pack.Policy)}, nil
}

// ApplyResult is the output of `a2h policy apply`.
type ApplyResult struct {
	Changed       bool                 `json:"changed"`
	Changes       []Change             `json:"changes"`
	Summary       map[string]int       `json:"summary"`
	PolicyVersion *store.PolicyVersion `json:"policy_version"`
}

func runPolicyApply(ctx *Context) (any, error) {
	file := ctx.String("file")
	data, err := readInput(file)
	if err != nil {
		return nil, err
	}
	pack, err := parsePack(data, file)
	if err != nil {
		return nil, err
	}
	s, err := ctx.App.openStore()
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return applyPack(ctx, s, pack, file, ctx.Bool("prune"), "apply:"+file)
}

func applyPack(ctx *Context, s *store.Store, pack *policy.Pack, file string, prune bool, source string) (any, error) {
	bg := context.Background()
	cur, err := s.LoadPolicy(bg)
	if err != nil {
		return nil, Internal(err, "")
	}
	merged, changes, err := plan(cur, pack, prune, file)
	if err != nil {
		return nil, err
	}
	if ctx != nil && ctx.DryRun {
		return &DryRun{DryRun: true, Command: "policy apply", Changes: toChanges(changes)}, nil
	}
	res := ApplyResult{Changed: len(changes) > 0, Changes: toChanges(changes), Summary: map[string]int{"create": 0, "update": 0, "delete": 0}}
	for _, c := range changes {
		res.Summary[c.Op]++
	}
	if len(changes) == 0 {
		res.PolicyVersion, err = s.LatestPolicyVersion(bg)
		if err != nil {
			return nil, Internal(err, "")
		}
		return res, nil
	}
	_, hash := policy.Snapshot(merged)
	pv, err := s.SavePolicy(bg, merged, hash, source, changes)
	if err != nil {
		return nil, Internal(err, "nothing was changed; report this as a bug")
	}
	res.PolicyVersion = pv
	return res, nil
}

func runPolicyExport(ctx *Context) (any, error) {
	s, err := ctx.App.openStore()
	if err != nil {
		return nil, err
	}
	defer s.Close()
	p, err := s.LoadPolicy(context.Background())
	if err != nil {
		return nil, Internal(err, "")
	}
	if ctx.String("format") == "json" {
		for i := range p.Rules {
			p.Rules[i].Version = 0
		}
		raw, err := json.MarshalIndent(p, "", "  ")
		if err != nil {
			return nil, Internal(err, "")
		}
		return Raw(append(raw, '\n')), nil
	}
	raw, err := policy.Marshal(p)
	if err != nil {
		return nil, Internal(err, "")
	}
	return Raw(raw), nil
}
