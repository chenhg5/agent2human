package cli

import (
	"io"
	"os"

	"github.com/chenhg5/agent2human/internal/app"
)

func policyCommands() []*Command {
	fileFlag := Flag{Name: "file", Type: FlagString, Required: true, Description: "Policy pack YAML file; - reads stdin"}
	return []*Command{
		{
			Name: "policy history", Summary: "List policy versions: what changed when, where it was decided and what the user agreed to",
			Examples: []Example{
				{"a2h policy history --since 7d", "the last week"},
				{"a2h policy history --limit 5 --format text", ""},
			},
			Flags: []Flag{
				{Name: "since", Type: FlagString, Description: "Date (2026-05-01), RFC 3339 time, or a span back from now (7d, 36h)"},
				{Name: "limit", Type: FlagInt, Default: 50, Description: "At most this many (0: all)"},
			},
			ExitCodes: []int{ExitOK, ExitUsage},
			Output:    "[{id, created_at, snapshot_hash, source, changes[], via, said, consent, action, rule_id, rule_text, scope, pack_id}]",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.PolicyHistory(ctx.String("since"), ctx.Int("limit")) })
			},
		},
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
			Run: func(ctx *Context) (any, error) {
				svc, data, err := serviceAndFile(ctx)
				if err != nil {
					return nil, err
				}
				return svc.ValidatePack(data, ctx.String("file"))
			},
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
				{Name: "prune", Type: FlagBool, Default: false, Description: "Delete objects that are not in the pack (default: keep them)"},
				{Name: "yes", Type: FlagBool, Default: false, Description: "Confirm turning on ghostwriting the pack sets (after the user agreed)"}},
			Mutates:   true,
			ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict, ExitDryRun},
			Output:    "{changed, changes[], summary{create,update,delete}, policy_version}",
			Run: func(ctx *Context) (any, error) {
				svc, data, err := serviceAndFile(ctx)
				if err != nil {
					return nil, err
				}
				res, err := svc.ApplyPack(data, ctx.String("file"), app.ApplyOptions{Prune: ctx.Bool("prune"), DryRun: ctx.DryRun, Confirm: ctx.Bool("yes")})
				if err != nil || !ctx.DryRun {
					return res, err
				}
				return &DryRun{DryRun: true, Command: "policy apply", Changes: res.Changes}, nil
			},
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
			Run: func(ctx *Context) (any, error) {
				svc, err := ctx.App.service()
				if err != nil {
					return nil, err
				}
				raw, err := svc.ExportPolicy(ctx.String("format"))
				return Raw(raw), err
			},
		},
	}
}

func serviceAndFile(ctx *Context) (*app.Service, []byte, error) {
	svc, err := ctx.App.service()
	if err != nil {
		return nil, nil, err
	}
	data, err := readInput(ctx.String("file"))
	return svc, data, err
}

// readInput reads --file; "-" means stdin, which is only read when asked for.
func readInput(path string) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(os.Stdin)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, NotFound("file_not_found", "check the path passed to --file", "%s does not exist", path)
		}
		return nil, Internal(err, "check that "+path+" is readable")
	}
	return data, nil
}
