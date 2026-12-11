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

// channelCommands manage channels: the platforms a draft is written for,
// with their limits (twitter: 280 characters, ...).
func channelCommands() []*Command {
	write := []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict, ExitDryRun}
	flags := func(required bool) []Flag {
		return []Flag{
			{Name: "id", Type: FlagString, Required: true, Description: "Channel id, e.g. twitter or mastodon"},
			{Name: "name", Type: FlagString, Required: required, Description: "Name people see"},
			{Name: "description", Type: FlagString, Description: "What the channel is"},
			{Name: "max-chars", Type: FlagInt, Default: 0, Description: "Body limit in characters (0: none); a2h's defaults are editable, not authoritative"},
			{Name: "title-max-chars", Type: FlagInt, Default: 0, Description: "Title limit (0: no title)"},
			{Name: "hashtags", Type: FlagBool, Default: false, Description: "The platform uses hashtags"},
			{Name: "public", Type: FlagBool, Default: false, Description: "A public feed (readers not known in advance)"},
			{Name: "markdown", Type: FlagBool, Default: false, Description: "The platform renders Markdown"},
		}
	}
	input := func(ctx *Context) app.ChannelInput {
		in := app.ChannelInput{ID: ctx.String("id"), Name: ctx.Optional("name"), Description: ctx.Optional("description")}
		intFlag := func(n string) *int {
			if !ctx.Set(n) {
				return nil
			}
			v := ctx.Int(n)
			return &v
		}
		boolFlag := func(n string) *bool {
			if !ctx.Set(n) {
				return nil
			}
			v := ctx.Bool(n)
			return &v
		}
		in.MaxChars, in.TitleMaxChars = intFlag("max-chars"), intFlag("title-max-chars")
		in.Hashtags, in.Public, in.Markdown = boolFlag("hashtags"), boolFlag("public"), boolFlag("markdown")
		return in
	}
	out := "{channel: {id, name, description, capabilities{card, collapsible, footer, markdown, max_chars, title_max_chars, hashtags, public}}, changes[], policy_version}"
	return []*Command{
		{
			Name: "channel list", Summary: "List channels and their limits",
			Examples:  []Example{{"a2h channel list", ""}, {"a2h channel list --format text", ""}},
			ExitCodes: []int{ExitOK, ExitUsage}, Output: "[{id, name, description, capabilities}]",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.ListChannels() })
			},
		},
		{
			Name: "channel add", Summary: "Add a channel (a platform drafts are written for)",
			Examples: []Example{
				{"a2h channel add --id mastodon --name Mastodon --max-chars 500 --public", ""},
				{"a2h channel add --id blog --name Blog --markdown --title-max-chars 80 --public --dry-run", ""},
			},
			Flags: flags(true), Mutates: true, ExitCodes: write, Output: out,
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.AddChannel(input(ctx), ctx.DryRun)
					return dryRunResult(ctx, res, err, func() []app.Change { return res.Changes })
				})
			},
		},
		{
			Name: "channel update", Summary: "Change a channel's name or limits",
			Examples: []Example{
				{"a2h channel update --id twitter --max-chars 4000", "a premium account"},
				{"a2h channel update --id xiaohongshu --title-max-chars 20 --dry-run", ""},
			},
			Flags: flags(false), Mutates: true, ExitCodes: write, Output: out,
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.UpdateChannel(input(ctx), ctx.DryRun)
					return dryRunResult(ctx, res, err, func() []app.Change { return res.Changes })
				})
			},
		},
	}
}
