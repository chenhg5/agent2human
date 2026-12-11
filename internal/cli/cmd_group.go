package cli

import (
	"github.com/chenhg5/agent2human/internal/app"
)

func groupCommands() []*Command {
	groupID := Flag{Name: "id", Type: FlagString, Required: true, Description: "Group id, e.g. g_pay"}
	write := []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict, ExitDryRun}
	read := []int{ExitOK, ExitUsage, ExitNotFound}
	platform := Flag{Name: "platform", Type: FlagString, Required: true, Description: "Platform, any name: lark, wechat, slack, mastodon (a2h platform list shows common fields)"}
	label := Flag{Name: "label", Type: FlagString, Description: "Tells apart two accounts on one platform"}
	profile := []Flag{
		{Name: "purpose", Type: FlagString, Description: "What the group is for, in one line"},
		{Name: "locale", Type: FlagString, Description: "BCP 47 locale of a chat, e.g. zh-CN (default: the policy's)"},
		{Name: "clearance", Type: FlagString, Description: "The group's own clearance; the chat counts as the lowest of this and every member's. public when members are not all recorded"},
		{Name: "platform", Type: FlagString, Description: "The platform a public place is on, any name: twitter, xiaohongshu, mastodon, ..."},
		{Name: "audience-note", Type: FlagString, Description: "Who reads a public place, e.g. \"followers, mostly developers\""},
		{Name: "handle", Type: FlagString, Description: "Your handle on a public place's platform (optional)"},
	}
	groupWrite := func(ctx *Context, fn func(s svc) (*app.GroupResult, error)) (any, error) {
		return withService(ctx, func(s svc) (any, error) {
			res, err := fn(s)
			if err != nil {
				return nil, err
			}
			return dryRunOr(ctx, res.MutationResult, res, warningDetails(res.Warnings, res.StillApprove...))
		})
	}
	return []*Command{
		{
			Name: "group list", Summary: "List groups (chats, teams, projects); chat identifiers are masked",
			Examples:  []Example{{"a2h group list", ""}, {"a2h group list --kind chat", "only chats, the groups you can send to"}},
			Flags:     []Flag{{Name: "kind", Type: FlagString, Description: "chat, team or project"}, revealFlag},
			ExitCodes: []int{ExitOK, ExitUsage}, Output: "[{id, name, kind, purpose, locale, aliases[], members[{contact, name, role, key}], links[], linked_from[], accounts[], attrs, rules[]}]",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.ListGroups(ctx.String("kind"), ctx.Bool("reveal")) })
			},
		},
		{
			Name: "group get", Summary: "Show one group with its members, their roles in it, and linked groups",
			Examples:  []Example{{"a2h group get --id g_pay", ""}, {"a2h group get --id g_pay_chat --reveal", "chat identifiers unmasked"}},
			Flags:     []Flag{groupID, revealFlag},
			ExitCodes: read, Output: "{id, name, kind, purpose, locale, aliases[], members[{contact, name, role, key}], links[{id, name, kind}], linked_from[], accounts[], attrs, knobs, disable_rules[], rules[]}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.GetGroup(ctx.String("id"), ctx.Bool("reveal")) })
			},
		},
		{
			Name: "group add", Summary: "Add a chat, team, project or public place (Twitter, Moments, ...)",
			Examples: []Example{
				{"a2h group add --id g_pay --name 支付项目 --kind project --purpose \"支付接口重构，12 月底上线\" --alias 支付 --dry-run", ""},
				{"a2h group add --id p_twitter --name 我的推特 --kind public --platform twitter --audience-note \"关注者，多是开发者\"", "then draft check --to p_twitter"},
				{"a2h group add --id g_pay_chat --name 支付项目对接群 --kind chat --link g_pay", "then a2h group account set and group member add"},
			},
			Flags: append([]Flag{groupID,
				{Name: "name", Type: FlagString, Required: true, Description: "Display name"},
				{Name: "kind", Type: FlagString, Required: true, Description: "chat (can receive messages), team, project, or public (a public place; needs --platform)"},
				{Name: "alias", Type: FlagString, Repeatable: true, Description: "Another name people use for it"},
				{Name: "link", Type: FlagString, Repeatable: true, Description: "Related group id, e.g. a project's chat"},
				{Name: "attr", Type: FlagString, Repeatable: true, Description: "name=value of a defined attribute (a2h attribute list)"},
			}, profile...),
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version, group}",
			Run: func(ctx *Context) (any, error) {
				return groupWrite(ctx, func(s svc) (*app.GroupResult, error) {
					return s.AddGroup(app.GroupInput{ID: ctx.String("id"), Name: ctx.Optional("name"), Kind: ctx.Optional("kind"), Purpose: ctx.Optional("purpose"),
						Locale: ctx.Optional("locale"), AddAliases: ctx.Strings("alias"), AddLinks: ctx.Strings("link"), Attrs: ctx.Strings("attr"), Clearance: ctx.Optional("clearance"),
						Platform: ctx.Optional("platform"), AudienceNote: ctx.Optional("audience-note"), Handle: ctx.Optional("handle")}, ctx.DryRun)
				})
			},
		},
		{
			Name: "group update", Summary: "Change a group's name, purpose, aliases, links or attributes",
			Examples: []Example{
				{"a2h group update --id g_pay --purpose \"支付接口重构，1 月中上线\"", ""},
				{"a2h group update --id g_pay --add-link g_pay_chat --add-alias payment --dry-run", ""},
			},
			Flags: append([]Flag{groupID,
				{Name: "name", Type: FlagString, Description: "New display name"},
				{Name: "kind", Type: FlagString, Description: "chat, team or project"},
				{Name: "add-alias", Type: FlagString, Repeatable: true, Description: "Alias to add"},
				{Name: "remove-alias", Type: FlagString, Repeatable: true, Description: "Alias to remove"},
				{Name: "add-link", Type: FlagString, Repeatable: true, Description: "Related group id to link"},
				{Name: "remove-link", Type: FlagString, Repeatable: true, Description: "Group id to unlink"},
				{Name: "attr", Type: FlagString, Repeatable: true, Description: "name=value of a defined attribute"},
				{Name: "remove-attr", Type: FlagString, Repeatable: true, Description: "Attribute name to clear"},
				{Name: "identity-mode", Type: FlagString, Description: "agent, as_user (in the user's voice; important ones wait for them) or as_user_direct (in their voice, sent without review); \"\" clears. Turning ghostwriting on: --dry-run, show the user the warnings, then --yes"},
				{Name: "yes", Type: FlagBool, Default: false, Description: "Confirm turning on ghostwriting (after the user agreed)"},
			}, profile...),
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version, group}",
			Run: func(ctx *Context) (any, error) {
				in := app.GroupInput{ID: ctx.String("id"), Name: ctx.Optional("name"), Kind: ctx.Optional("kind"), Purpose: ctx.Optional("purpose"), Locale: ctx.Optional("locale"),
					AddAliases: ctx.Strings("add-alias"), RemoveAliases: ctx.Strings("remove-alias"), AddLinks: ctx.Strings("add-link"), RemoveLinks: ctx.Strings("remove-link"),
					Attrs: ctx.Strings("attr"), RemoveAttrs: ctx.Strings("remove-attr"), Clearance: ctx.Optional("clearance"), IdentityMode: ctx.Optional("identity-mode"), Confirm: ctx.Bool("yes"),
					Platform: ctx.Optional("platform"), AudienceNote: ctx.Optional("audience-note"), Handle: ctx.Optional("handle")}
				if in.Name == nil && in.Kind == nil && in.Purpose == nil && in.Locale == nil && in.Clearance == nil && in.IdentityMode == nil && in.Platform == nil && in.AudienceNote == nil && in.Handle == nil &&
					len(in.AddAliases)+len(in.RemoveAliases)+len(in.AddLinks)+len(in.RemoveLinks)+len(in.Attrs)+len(in.RemoveAttrs) == 0 {
					return nil, usageError("nothing_to_update", "pass at least one of --name, --kind, --purpose, --locale, --add-alias, --remove-alias, --add-link, --remove-link, --attr, --remove-attr", "no change requested")
				}
				return groupWrite(ctx, func(s svc) (*app.GroupResult, error) { return s.UpdateGroup(in, ctx.DryRun) })
			},
		},
		{
			Name: "group remove", Summary: "Delete a group, links to it and its group rules",
			Examples: []Example{
				{"a2h group remove --id g_old --dry-run", "see what goes"},
				{"a2h group remove --id g_old --yes", "from a script or agent"},
			},
			Flags: []Flag{groupID,
				{Name: "yes", Type: FlagBool, Default: false, Description: "Confirm deletion when not on a terminal (scripts, agents)"},
				{Name: "force", Type: FlagBool, Default: false, Description: "Confirm deletion on a terminal"}},
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version}",
			Run: func(ctx *Context) (any, error) {
				if !ctx.DryRun {
					if ctx.App.IsTTY && !ctx.Bool("force") {
						return nil, usageError("confirmation_required", "deleting cannot be undone; preview with --dry-run, then rerun with --force", "group remove needs --force on a terminal")
					}
					if !ctx.App.IsTTY && !ctx.Bool("yes") {
						return nil, usageError("confirmation_required", "deleting cannot be undone; preview with --dry-run, then rerun with --yes", "group remove needs --yes when not on a terminal")
					}
				}
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.DeleteGroup(ctx.String("id"), ctx.DryRun)
					if err != nil {
						return nil, err
					}
					return dryRunOr(ctx, res, res, nil)
				})
			},
		},
		{
			Name: "group member add", Summary: "Add a contact to a group, or change their role in it or key flag",
			Examples: []Example{
				{"a2h group member add --id g_pay --contact c_chen --role 运维", "role in this project"},
				{"a2h group member add --id g_pay_chat --contact c_zhang --key --dry-run", "a key member: part of the chat's brief"},
			},
			Flags: []Flag{groupID,
				{Name: "contact", Type: FlagString, Required: true, Description: "Contact id"},
				{Name: "role", Type: FlagString, Description: "Role in this group, free text, e.g. 运维 or backend lead"},
				{Name: "key", Type: FlagBool, Default: false, Description: "Key member: a chat's brief includes their policy and @-mentions them"},
				{Name: "no-key", Type: FlagBool, Default: false, Description: "No longer a key member"},
			},
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version, group}",
			Run: func(ctx *Context) (any, error) {
				in := app.MemberInput{Group: ctx.String("id"), Contact: ctx.String("contact"), Role: ctx.Optional("role")}
				switch {
				case ctx.Bool("key") && ctx.Bool("no-key"):
					return nil, usageError("conflicting_flags", "pass --key or --no-key, not both", "--key and --no-key both given")
				case ctx.Bool("key"):
					in.Key = boolPtr(true)
				case ctx.Bool("no-key"):
					in.Key = boolPtr(false)
				}
				return groupWrite(ctx, func(s svc) (*app.GroupResult, error) { return s.SetMember(in, ctx.DryRun) })
			},
		},
		{
			Name: "group member remove", Summary: "Remove a contact from a group",
			Examples: []Example{
				{"a2h group member remove --id g_pay --contact c_chen --dry-run", ""},
				{"a2h group member remove --id g_pay --contact c_chen", ""},
			},
			Flags:   []Flag{groupID, {Name: "contact", Type: FlagString, Required: true, Description: "Contact id"}},
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version, group}",
			Run: func(ctx *Context) (any, error) {
				return groupWrite(ctx, func(s svc) (*app.GroupResult, error) {
					return s.RemoveMember(ctx.String("id"), ctx.String("contact"), ctx.DryRun)
				})
			},
		},
		{
			Name: "group account set", Summary: "Add or change where a chat lives on a platform (chat_id, chatroom_id, ...)",
			Examples: []Example{
				{"a2h group account set --id g_pay_chat --platform lark --field chat_id=oc_xxx --field name=支付对接", ""},
				{"a2h group account set --id g_pay_chat --platform wechat --field chatroom_id=123@chatroom --dry-run", ""},
			},
			Flags: []Flag{groupID, platform, label,
				{Name: "field", Type: FlagString, Repeatable: true, Required: true, Identity: true, Description: "name=value; group chat fields are in a2h platform list; an empty value removes the field"},
				{Name: "primary", Type: FlagBool, Default: false, Description: "Make this the chat's default platform"},
			},
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version, group}; exit 5 if another chat has the identifier",
			Run: func(ctx *Context) (any, error) {
				fields, err := parseFieldFlags(ctx.Strings("field"))
				if err != nil {
					return nil, err
				}
				return groupWrite(ctx, func(s svc) (*app.GroupResult, error) {
					return s.SetGroupAccount(app.AccountInput{Contact: ctx.String("id"), Platform: ctx.String("platform"), Label: ctx.String("label"),
						Fields: fields, Primary: ctx.Bool("primary")}, ctx.DryRun)
				})
			},
		},
		{
			Name: "group account remove", Summary: "Remove a chat's account on a platform",
			Examples: []Example{
				{"a2h group account remove --id g_pay_chat --platform lark --dry-run", ""},
				{"a2h group account remove --id g_pay_chat --platform lark --label old", ""},
			},
			Flags:   []Flag{groupID, platform, label},
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version, group}",
			Run: func(ctx *Context) (any, error) {
				return groupWrite(ctx, func(s svc) (*app.GroupResult, error) {
					return s.RemoveGroupAccount(ctx.String("id"), ctx.String("platform"), ctx.String("label"), ctx.DryRun)
				})
			},
		},
	}
}

func boolPtr(b bool) *bool { return &b }
