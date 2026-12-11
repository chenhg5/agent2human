package cli

import (
	"strings"

	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/domain"
)

type svc = *app.Service

// withService builds the use-case service and runs fn with it.
func withService(ctx *Context, fn func(svc) (any, error)) (any, error) {
	s, err := ctx.App.service()
	if err != nil {
		return nil, err
	}
	s.Via, s.Said = ctx.String("via"), ctx.String("said")
	return fn(s)
}

func ruleFilter(ctx *Context) app.RuleFilter {
	return app.RuleFilter{Scope: ctx.String("scope"), Strength: ctx.String("strength"), Kind: ctx.String("kind"), Enforcement: ctx.String("enforcement")}
}

// dryRunOr turns a write result into a DryRun when --dry-run was given.
func dryRunOr(ctx *Context, res *app.MutationResult, out any, details any) (any, error) {
	if ctx.DryRun {
		return &DryRun{DryRun: true, Command: ctx.Command.Name, Changes: res.Changes, Details: details}, nil
	}
	return out, nil
}

// parseRoles reads "role" or "role:primary" values.
func parseRoles(values []string, flag string) ([]domain.ContactRole, error) {
	var out []domain.ContactRole
	for _, v := range values {
		role, mod, hasMod := strings.Cut(v, ":")
		if role == "" || (hasMod && mod != "primary") {
			return nil, usageError("invalid_flag_value", "write --"+flag+" <role> or --"+flag+" <role>:primary", "--%s %q: expected <role> or <role>:primary", flag, v)
		}
		out = append(out, domain.ContactRole{Role: role, Primary: hasMod})
	}
	return out, nil
}

// warningDetails puts write warnings (e.g. clearance_raised) into a dry
// run's details so the preview shows them.
func warningDetails(w []string, still ...app.ApproveRule) any {
	if len(w) == 0 && len(still) == 0 {
		return nil
	}
	d := map[string]any{"warnings": w}
	if len(still) > 0 {
		d["still_approve"] = still
	}
	return d
}

var revealFlag = Flag{Name: "reveal", Type: FlagBool, Default: false, Description: "Show phone numbers and emails unmasked"}

func contactCommands() []*Command {
	contactID := Flag{Name: "id", Type: FlagString, Required: true, Description: "Contact id, e.g. c_zhang"}
	identity := Flag{Name: "identity", Type: FlagString, Required: true, Identity: true, Description: "kind:value; kinds: phone, email (lark_open_id, lark_union_id, slack_user_id are deprecated: they become accounts)"}
	account := Flag{Name: "account", Type: FlagString, Repeatable: true, Identity: true, Description: "platform:field=value[,field=value], e.g. wechat:wxid=wxid_x,remark=张总 (see a2h platform list)"}
	write := []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict, ExitDryRun}
	read := []int{ExitOK, ExitUsage, ExitNotFound}
	return []*Command{
		{
			Name: "contact list", Summary: "List contacts; phone numbers and emails are masked",
			Examples:  []Example{{"a2h contact list", ""}, {"a2h contact list --role manager", "managers, including bosses (boss extends manager)"}},
			Flags:     []Flag{{Name: "role", Type: FlagString, Description: "Only contacts with this role or a role extending it"}, revealFlag},
			ExitCodes: read, Output: "[{id, name, org, title, primary_role, roles[], identities[{kind, value, masked}], accounts[{platform, label, primary, fields, masked[]}], tags[], rules[], warnings[]}]",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.ListContacts(ctx.String("role"), ctx.Bool("reveal")) })
			},
		},
		{
			Name: "contact get", Summary: "Show one contact; phone numbers and emails are masked unless --reveal",
			Examples:  []Example{{"a2h contact get --id c_zhang", ""}, {"a2h contact get --id c_zhang --reveal", "unmasked"}},
			Flags:     []Flag{contactID, revealFlag},
			ExitCodes: read, Output: "{id, name, org, title, notes, primary_role, roles[], identities[{kind, value, masked}], accounts[{platform, label, primary, fields, masked[]}], tags[], aliases[], responsibilities[], familiarity, reports_to, direct_reports[], groups[{group, name, kind, role, key}], attrs, knobs, disable_rules[], rules[], warnings[]}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.GetContact(ctx.String("id"), ctx.Bool("reveal")) })
			},
		},
		{
			Name: "contact find", Summary: "Find contacts by role, text, platform account, or the matter at hand, with reasons",
			Examples: []Example{
				{"a2h contact find --role manager", "who counts as a manager"},
				{"a2h contact find --query 张", "match name, tags, title, org, notes"},
				{"a2h contact find --role peer --query sdk", "both must match"},
				{"a2h contact find --account lark.open_id=ou_xxx", "who sent this message: exact identifier lookup"},
				{"a2h contact find --about \"支付项目今晚要发版，需要运维值守\"", "who to turn to for a matter: groups, roles in them, responsibilities"},
			},
			Flags: []Flag{
				{Name: "role", Type: FlagString, Description: "Role id; roles extending it match too"},
				{Name: "query", Type: FlagString, Description: "Case-insensitive substring of name, aliases, tags, title, org, notes, responsibilities, searchable attributes, account names and remarks"},
				{Name: "account", Type: FlagString, Identity: true, Description: "platform.field=value with an identifier field, e.g. wechat.wxid=wxid_x"},
				{Name: "about", Type: FlagString, Description: "A matter in free text; returns {about, candidates[{...contact, score, reasons[], matched[], fallback[]}], groups[{id, name, kind, term, chats[]}], suggestion}"},
			},
			ExitCodes: read, Output: "[{...contact, reasons[]}] best match first; [] when nothing matches. With --about: an object, see the flag",
			Run: func(ctx *Context) (any, error) {
				if about := ctx.Optional("about"); about != nil {
					if ctx.String("query") != "" || ctx.String("account") != "" {
						return nil, usageError("conflicting_flags", "use --about alone (optionally with --role), or --query/--account without --about", "--about cannot be combined with --query or --account")
					}
					return withService(ctx, func(s svc) (any, error) { return s.FindAbout(*about, ctx.String("role")) })
				}
				return withService(ctx, func(s svc) (any, error) {
					return s.FindContacts(ctx.String("role"), ctx.String("query"), ctx.String("account"))
				})
			},
		},
		{
			Name: "contact add", Summary: "Add a contact with roles, identities and tags",
			Examples: []Example{
				{"a2h contact add --id c_li --name 李工 --role peer --identity email:li@example.com --account wechat:wxid=wxid_li,remark=李工", ""},
				{"a2h contact add --id c_zhang --name 张总 --role boss:primary --role partner --identity phone:+8613800000000 --tag 只看结论 --dry-run", ""},
			},
			Flags: []Flag{
				contactID,
				{Name: "name", Type: FlagString, Required: true, Description: "Display name"},
				{Name: "locale", Type: FlagString, Description: "BCP 47 locale, e.g. en-US or zh-CN (default: the policy's)"},
				{Name: "org", Type: FlagString, Description: "Organization"},
				{Name: "title", Type: FlagString, Description: "Job title"},
				{Name: "notes", Type: FlagString, Description: "Free-form notes"},
				{Name: "role", Type: FlagString, Repeatable: true, Description: "<role> or <role>:primary; a single role becomes primary"},
				{Name: "identity", Type: FlagString, Repeatable: true, Identity: true, Description: "kind:value, e.g. phone:+8613800000000"},
				account,
				{Name: "tag", Type: FlagString, Repeatable: true, Description: "Tag"},
				{Name: "alias", Type: FlagString, Repeatable: true, Description: "Another name people use, e.g. 老张"},
				{Name: "responsibility", Type: FlagString, Repeatable: true, Description: "What they are in charge of or good at, e.g. 运维"},
				{Name: "familiarity", Type: FlagString, Description: "How well you know them: stranger, acquaintance, familiar or close"},
				{Name: "reports-to", Type: FlagString, Description: "Contact id of their manager"},
				{Name: "attr", Type: FlagString, Repeatable: true, Description: "name=value of a defined attribute (a2h attribute list)"},
				{Name: "clearance", Type: FlagString, Description: "What they may be told: public, internal, confidential or restricted (default: their role's); raising it needs the user's explicit OK"},
			},
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version, contact, warnings[]}",
			Run: func(ctx *Context) (any, error) {
				roles, err := parseRoles(ctx.Strings("role"), "role")
				if err != nil {
					return nil, err
				}
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.AddContact(app.NewContact{ID: ctx.String("id"), Name: ctx.String("name"), Locale: ctx.String("locale"), Org: ctx.String("org"),
						Title: ctx.String("title"), Notes: ctx.String("notes"), Roles: roles, Identities: ctx.Strings("identity"), Accounts: ctx.Strings("account"), Tags: ctx.Strings("tag"),
						Aliases: ctx.Strings("alias"), Responsibilities: ctx.Strings("responsibility"), Familiarity: ctx.String("familiarity"), ReportsTo: ctx.String("reports-to"),
						Attrs: ctx.Strings("attr"), Clearance: ctx.String("clearance")}, ctx.DryRun)
					if err != nil {
						return nil, err
					}
					return dryRunOr(ctx, res.MutationResult, res, warningDetails(res.Warnings))
				})
			},
		},
		{
			Name: "contact update", Summary: "Change a contact's profile, roles, facts, attributes or accounts",
			Examples: []Example{
				{"a2h contact update --id c_li --title 后端负责人 --add-tag sdk", ""},
				{"a2h contact update --id c_li --add-role manager:primary --remove-role peer --dry-run", ""},
				{"a2h contact update --id c_chen --responsibility 运维 --familiarity familiar --reports-to c_li --dry-run", "facts, confirmed with the user"},
				{"a2h contact update --id c_liu --attr customer_tier=A", "a defined attribute (a2h attribute list)"},
			},
			Flags: []Flag{
				contactID,
				{Name: "name", Type: FlagString, Description: "New display name"},
				{Name: "locale", Type: FlagString, Description: "New BCP 47 locale; empty resets to the policy default"},
				{Name: "org", Type: FlagString, Description: "New organization"},
				{Name: "title", Type: FlagString, Description: "New job title"},
				{Name: "notes", Type: FlagString, Description: "New notes (replaces the old)"},
				{Name: "add-role", Type: FlagString, Repeatable: true, Description: "<role> or <role>:primary (makes it the only primary)"},
				{Name: "remove-role", Type: FlagString, Repeatable: true, Description: "Role to remove"},
				{Name: "add-tag", Type: FlagString, Repeatable: true, Description: "Tag to add"},
				{Name: "remove-tag", Type: FlagString, Repeatable: true, Description: "Tag to remove"},
				account,
				{Name: "alias", Type: FlagString, Repeatable: true, Description: "Alias to add"},
				{Name: "remove-alias", Type: FlagString, Repeatable: true, Description: "Alias to remove"},
				{Name: "responsibility", Type: FlagString, Repeatable: true, Description: "Responsibility to add"},
				{Name: "remove-responsibility", Type: FlagString, Repeatable: true, Description: "Responsibility to remove"},
				{Name: "familiarity", Type: FlagString, Description: "stranger, acquaintance, familiar or close; \"\" clears"},
				{Name: "reports-to", Type: FlagString, Description: "Contact id of their manager (\"\" clears)"},
				{Name: "attr", Type: FlagString, Repeatable: true, Description: "name=value of a defined attribute (a2h attribute list)"},
				{Name: "remove-attr", Type: FlagString, Repeatable: true, Description: "Attribute name to clear"},
				{Name: "clearance", Type: FlagString, Description: "public, internal, confidential or restricted; \"\" goes back to the role's. Raising it warns clearance_raised: confirm with the user first"},
				{Name: "avatar", Type: FlagString, Description: "PNG, JPEG or WebP image (at most 256 KB); kept on this machine, never exported"},
				{Name: "avatar-clear", Type: FlagBool, Default: false, Description: "Remove the avatar"},
				{Name: "identity-mode", Type: FlagString, Description: "agent, as_user (in the user's voice; important ones wait for them) or as_user_direct (in their voice, sent without review); \"\" clears. Turning ghostwriting on: --dry-run, show the user the warnings, then --yes"},
				{Name: "yes", Type: FlagBool, Default: false, Description: "Confirm turning on ghostwriting (after the user agreed)"},
			},
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version, contact}",
			Run: func(ctx *Context) (any, error) {
				addRoles, err := parseRoles(ctx.Strings("add-role"), "add-role")
				if err != nil {
					return nil, err
				}
				in := app.ContactUpdate{ID: ctx.String("id"), Name: ctx.Optional("name"), Locale: ctx.Optional("locale"), Org: ctx.Optional("org"), Title: ctx.Optional("title"),
					Notes: ctx.Optional("notes"), AddRoles: addRoles, RemoveRoles: ctx.Strings("remove-role"), AddTags: ctx.Strings("add-tag"), RemoveTags: ctx.Strings("remove-tag"), Accounts: ctx.Strings("account"),
					AddAliases: ctx.Strings("alias"), RemoveAliases: ctx.Strings("remove-alias"), AddResponsibilities: ctx.Strings("responsibility"), RemoveResponsibilities: ctx.Strings("remove-responsibility"),
					Familiarity: ctx.Optional("familiarity"), ReportsTo: ctx.Optional("reports-to"), Attrs: ctx.Strings("attr"), RemoveAttrs: ctx.Strings("remove-attr"),
					Clearance: ctx.Optional("clearance"), AvatarFile: ctx.String("avatar"), AvatarClear: ctx.Bool("avatar-clear"), IdentityMode: ctx.Optional("identity-mode"), Confirm: ctx.Bool("yes")}
				if in.Empty() {
					return nil, usageError("nothing_to_update", "pass at least one field flag, e.g. --title, --add-role, --alias, --responsibility, --familiarity, --reports-to, --attr or --avatar (a2h contact update --help)", "no change requested")
				}
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.UpdateContact(in, ctx.DryRun)
					if err != nil {
						return nil, err
					}
					return dryRunOr(ctx, res.MutationResult, res, warningDetails(res.Warnings, res.StillApprove...))
				})
			},
		},
		{
			Name: "contact delete", Summary: "Delete a contact, its identities and its contact rules",
			Examples: []Example{
				{"a2h contact delete --id c_old --dry-run", "see what goes"},
				{"a2h contact delete --id c_old --yes", "from a script or agent"},
				{"a2h contact delete --id c_old --force", "from a terminal"},
			},
			Flags: []Flag{contactID,
				{Name: "yes", Type: FlagBool, Default: false, Description: "Confirm deletion when not on a terminal (scripts, agents)"},
				{Name: "force", Type: FlagBool, Default: false, Description: "Confirm deletion on a terminal"}},
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version}",
			Run: func(ctx *Context) (any, error) {
				if !ctx.DryRun {
					if ctx.App.IsTTY && !ctx.Bool("force") {
						return nil, usageError("confirmation_required", "deleting cannot be undone; preview with --dry-run, then rerun with --force", "contact delete needs --force on a terminal")
					}
					if !ctx.App.IsTTY && !ctx.Bool("yes") {
						return nil, usageError("confirmation_required", "deleting cannot be undone; preview with --dry-run, then rerun with --yes", "contact delete needs --yes when not on a terminal")
					}
				}
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.DeleteContact(ctx.String("id"), ctx.DryRun)
					if err != nil {
						return nil, err
					}
					return dryRunOr(ctx, res, res, nil)
				})
			},
		},
		{
			Name: "contact link", Summary: "Attach a phone number or email to a contact",
			Examples: []Example{
				{"a2h contact link --id c_zhang --identity email:zhang@example.com", ""},
				{"a2h contact link --id c_zhang --identity phone:138-0000-0000 --dry-run", "normalized to +8613800000000"},
			},
			Flags:   []Flag{contactID, identity},
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version, contact, warnings[]}; exit 5 with details.contact_ids if another contact has it",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.LinkIdentity(ctx.String("id"), ctx.String("identity"), ctx.DryRun)
					if err != nil {
						return nil, err
					}
					return dryRunOr(ctx, res.MutationResult, res, nil)
				})
			},
		},
		{
			Name: "contact unlink", Summary: "Detach a phone number or email from a contact",
			Examples: []Example{
				{"a2h contact unlink --id c_zhang --identity email:old@example.com", ""},
				{"a2h contact unlink --id c_zhang --identity phone:+8613800000000 --dry-run", ""},
			},
			Flags:   []Flag{contactID, identity},
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version, contact}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.UnlinkIdentity(ctx.String("id"), ctx.String("identity"), ctx.DryRun)
					if err != nil {
						return nil, err
					}
					return dryRunOr(ctx, res.MutationResult, res, nil)
				})
			},
		},
		{
			Name: "contact familiarity suggest", Summary: "Propose a familiarity level from the logged messages; writes nothing",
			Examples: []Example{
				{"a2h contact familiarity suggest --id c_li", "then ask the user before contact update --familiarity"},
				{"a2h contact familiarity suggest --id c_li --format text", ""},
			},
			Flags:     []Flag{contactID},
			ExitCodes: read, Output: "{id, name, current, suggestion, change, reasons[], sent, first_sent_at, last_sent_at, next}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.SuggestFamiliarity(ctx.String("id")) })
			},
		},
		{
			Name: "contact merge", Summary: "Merge a duplicate contact into another and delete it",
			Examples: []Example{
				{"a2h contact merge --id c_zhang_lark --into c_zhang --dry-run", "preview, with conflicts"},
				{"a2h contact merge --id c_zhang_lark --into c_zhang", ""},
			},
			Flags: []Flag{
				{Name: "id", Type: FlagString, Required: true, Description: "Contact to merge away (deleted afterwards)"},
				{Name: "into", Type: FlagString, Required: true, Description: "Contact to keep; its values win conflicts"},
			},
			Mutates: true, ExitCodes: write,
			Output: "{changed, changes[], policy_version, from, into, contact, conflicts[{field, kept, dropped}], moved_rules[], event}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.MergeContacts(ctx.String("id"), ctx.String("into"), ctx.DryRun)
					if err != nil {
						return nil, err
					}
					return dryRunOr(ctx, res.MutationResult, res, map[string]any{"conflicts": res.Conflicts, "moved_rules": res.MovedRules, "contact": res.Contact})
				})
			},
		},
	}
}
