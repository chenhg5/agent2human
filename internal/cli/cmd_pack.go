package cli

import (
	"github.com/chenhg5/agent2human/internal/app"
)

// packCommands manage rule packs: named sets of rules and settings
// attached to scopes (pack work on audience:dm and audience:group, ...).
func packCommands() []*Command {
	write := []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict, ExitDryRun}
	read := []int{ExitOK, ExitUsage, ExitNotFound}
	packID := Flag{Name: "id", Type: FlagString, Required: true, Description: "Pack id, e.g. work or public_post"}
	yes := Flag{Name: "yes", Type: FlagBool, Default: false, Description: "Confirm when rules that must hold stop applying (after the user agreed)"}
	scope := Flag{Name: "scope", Type: FlagString, Required: true, Description: "audience:dm|group|public, role:<id>, tag:<name>, group:<id> or contact:<id>"}
	out := "{pack: {id, name, description, off, scopes[], knobs, rules[], affects}, warning, affects, people[], changes[], policy_version}"
	packWrite := func(ctx *Context, fn func(s svc) (*app.PackResult, error)) (any, error) {
		return withService(ctx, func(s svc) (any, error) {
			res, err := fn(s)
			return dryRunResult(ctx, res, err, func() []app.Change { return res.Changes })
		})
	}
	return []*Command{
		{
			Name: "pack list", Summary: "List rule packs: where each is attached and its rules",
			Examples:  []Example{{"a2h pack list", ""}, {"a2h pack list --format text", ""}},
			ExitCodes: read, Output: "[{id, name, description, off, scopes[], knobs, rules[], affects}]",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.ListPacks() })
			},
		},
		{
			Name: "pack show", Summary: "Show one pack with its rules and settings",
			Examples:  []Example{{"a2h pack show --id work", ""}, {"a2h pack show --id public_post", ""}},
			Flags:     []Flag{packID},
			ExitCodes: read, Output: "{id, name, description, off, scopes[], knobs, rules[], affects}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.GetPack(ctx.String("id")) })
			},
		},
		{
			Name: "pack add", Summary: "Create a pack; add rules with rule add --pack and settings with knob set --scope pack:<id>",
			Examples: []Example{
				{`a2h pack add --id customer_rules --name "Customer house rules" --scope tag:key_account`, ""},
				{`a2h pack add --id sales --name Sales --dry-run`, "attach it later with pack attach"},
			},
			Flags: []Flag{packID,
				{Name: "name", Type: FlagString, Required: true, Description: "Name people see"},
				{Name: "description", Type: FlagString, Description: "What the pack is for"},
				{Name: "scope", Type: FlagString, Repeatable: true, Description: "Where to attach it (repeatable)"}},
			Mutates: true, ExitCodes: write, Output: out,
			Run: func(ctx *Context) (any, error) {
				return packWrite(ctx, func(s svc) (*app.PackResult, error) {
					return s.AddPack(app.PackInput{ID: ctx.String("id"), Name: ctx.Optional("name"), Description: ctx.Optional("description"), Scopes: ctx.Strings("scope")}, ctx.DryRun)
				})
			},
		},
		{
			Name: "pack update", Summary: "Rename a pack, change its description, or turn it off or on as a whole",
			Examples: []Example{
				{`a2h pack update --id work --name "Work habits"`, ""},
				{"a2h pack update --id public_post --off --dry-run", "rules that must hold: shows who is affected; ask, then --yes"},
			},
			Flags: []Flag{packID,
				{Name: "name", Type: FlagString, Description: "New name"},
				{Name: "description", Type: FlagString, Description: "New description"},
				{Name: "off", Type: FlagBool, Default: false, Description: "Turn the pack off everywhere"},
				{Name: "on", Type: FlagBool, Default: false, Description: "Turn the pack back on"}, yes},
			Mutates: true, ExitCodes: write, Output: out,
			Run: func(ctx *Context) (any, error) {
				in := app.PackInput{ID: ctx.String("id"), Name: ctx.Optional("name"), Description: ctx.Optional("description"), Confirm: ctx.Bool("yes")}
				switch {
				case ctx.Bool("off") && ctx.Bool("on"):
					return nil, usageError("conflicting_flags", "pass --off or --on, not both", "both --off and --on given")
				case ctx.Bool("off"), ctx.Bool("on"):
					off := ctx.Bool("off")
					in.Off = &off
				}
				return packWrite(ctx, func(s svc) (*app.PackResult, error) { return s.UpdatePack(in, ctx.DryRun) })
			},
		},
		{
			Name: "pack remove", Summary: "Delete a pack and its rules",
			Examples: []Example{
				{"a2h pack remove --id sales --dry-run", "see who it reaches"},
				{"a2h pack remove --id sales --yes", ""},
			},
			Flags:   []Flag{packID, yes},
			Mutates: true, ExitCodes: write, Output: "{removed, warning, affects, people[], changes[], policy_version}",
			Run: func(ctx *Context) (any, error) {
				return packWrite(ctx, func(s svc) (*app.PackResult, error) {
					return s.RemovePack(ctx.String("id"), ctx.Bool("yes"), ctx.DryRun)
				})
			},
		},
		{
			Name: "pack attach", Summary: "Attach a pack to a scope: its rules and settings apply there",
			Examples: []Example{
				{"a2h pack attach --id work --scope tag:key_account", ""},
				{"a2h pack attach --id public_post --scope audience:public --dry-run", ""},
			},
			Flags:   []Flag{packID, scope},
			Mutates: true, ExitCodes: write, Output: out + " plus maybe_conflicts[]",
			Run: func(ctx *Context) (any, error) {
				return packWrite(ctx, func(s svc) (*app.PackResult, error) {
					return s.AttachPack(ctx.String("id"), ctx.String("scope"), ctx.DryRun)
				})
			},
		},
		{
			Name: "pack detach", Summary: "Take a pack off a scope",
			Examples: []Example{
				{"a2h pack detach --id work --scope audience:group --dry-run", "who it stops applying to"},
				{"a2h pack detach --id public_post --scope audience:public --yes", "rules that must hold: after the user agreed"},
			},
			Flags:   []Flag{packID, scope, yes},
			Mutates: true, ExitCodes: write, Output: out,
			Run: func(ctx *Context) (any, error) {
				return packWrite(ctx, func(s svc) (*app.PackResult, error) {
					return s.DetachPack(ctx.String("id"), ctx.String("scope"), ctx.Bool("yes"), ctx.DryRun)
				})
			},
		},
	}
}
