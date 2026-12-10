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
	return fn(s)
}

func ruleFilter(ctx *Context) app.RuleFilter {
	return app.RuleFilter{Scope: ctx.String("scope"), Strength: ctx.String("strength"), Enforcement: ctx.String("enforcement")}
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

var revealFlag = Flag{Name: "reveal", Type: FlagBool, Default: false, Description: "Show phone numbers and emails unmasked"}

func contactCommands() []*Command {
	contactID := Flag{Name: "id", Type: FlagString, Required: true, Description: "Contact id, e.g. c_zhang"}
	identity := Flag{Name: "identity", Type: FlagString, Required: true, Identity: true, Description: "kind:value; kinds: " + strings.Join(domain.IdentityKinds, ", ")}
	write := []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict, ExitDryRun}
	read := []int{ExitOK, ExitUsage, ExitNotFound}
	return []*Command{
		{
			Name: "contact list", Summary: "List contacts; phone numbers and emails are masked",
			Examples:  []Example{{"a2h contact list", ""}, {"a2h contact list --role manager", "managers, including bosses (boss extends manager)"}},
			Flags:     []Flag{{Name: "role", Type: FlagString, Description: "Only contacts with this role or a role extending it"}, revealFlag},
			ExitCodes: read, Output: "[{id, name, org, title, primary_role, roles[], identities[{kind, value, masked}], tags[], rules[], warnings[]}]",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.ListContacts(ctx.String("role"), ctx.Bool("reveal")) })
			},
		},
		{
			Name: "contact get", Summary: "Show one contact; phone numbers and emails are masked unless --reveal",
			Examples:  []Example{{"a2h contact get --id c_zhang", ""}, {"a2h contact get --id c_zhang --reveal", "unmasked"}},
			Flags:     []Flag{contactID, revealFlag},
			ExitCodes: read, Output: "{id, name, org, title, notes, primary_role, roles[], identities[{kind, value, masked}], tags[], knobs, disable_rules[], rules[], warnings[]}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.GetContact(ctx.String("id"), ctx.Bool("reveal")) })
			},
		},
		{
			Name: "contact find", Summary: "Find contacts by role or text (name, tag, title, org, notes), with reasons",
			Examples: []Example{
				{"a2h contact find --role manager", "who counts as a manager"},
				{"a2h contact find --query 张", "match name, tags, title, org, notes"},
				{"a2h contact find --role peer --query sdk", "both must match"},
			},
			Flags: []Flag{
				{Name: "role", Type: FlagString, Description: "Role id; roles extending it match too"},
				{Name: "query", Type: FlagString, Description: "Case-insensitive substring"},
			},
			ExitCodes: read, Output: "[{...contact, reasons[]}] best match first; [] when nothing matches",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.FindContacts(ctx.String("role"), ctx.String("query")) })
			},
		},
		{
			Name: "contact add", Summary: "Add a contact with roles, identities and tags",
			Examples: []Example{
				{"a2h contact add --id c_li --name 李工 --role peer --identity email:li@example.com", ""},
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
				{Name: "tag", Type: FlagString, Repeatable: true, Description: "Tag"},
			},
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version, contact}",
			Run: func(ctx *Context) (any, error) {
				roles, err := parseRoles(ctx.Strings("role"), "role")
				if err != nil {
					return nil, err
				}
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.AddContact(app.NewContact{ID: ctx.String("id"), Name: ctx.String("name"), Locale: ctx.String("locale"), Org: ctx.String("org"),
						Title: ctx.String("title"), Notes: ctx.String("notes"), Roles: roles, Identities: ctx.Strings("identity"), Tags: ctx.Strings("tag")}, ctx.DryRun)
					if err != nil {
						return nil, err
					}
					return dryRunOr(ctx, res.MutationResult, res, nil)
				})
			},
		},
		{
			Name: "contact update", Summary: "Change a contact's profile, roles or tags",
			Examples: []Example{
				{"a2h contact update --id c_li --title 后端负责人 --add-tag sdk", ""},
				{"a2h contact update --id c_li --add-role manager:primary --remove-role peer --dry-run", ""},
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
			},
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version, contact}",
			Run: func(ctx *Context) (any, error) {
				addRoles, err := parseRoles(ctx.Strings("add-role"), "add-role")
				if err != nil {
					return nil, err
				}
				in := app.ContactUpdate{ID: ctx.String("id"), Name: ctx.Optional("name"), Locale: ctx.Optional("locale"), Org: ctx.Optional("org"), Title: ctx.Optional("title"),
					Notes: ctx.Optional("notes"), AddRoles: addRoles, RemoveRoles: ctx.Strings("remove-role"), AddTags: ctx.Strings("add-tag"), RemoveTags: ctx.Strings("remove-tag")}
				if in.Name == nil && in.Locale == nil && in.Org == nil && in.Title == nil && in.Notes == nil && len(in.AddRoles)+len(in.RemoveRoles)+len(in.AddTags)+len(in.RemoveTags) == 0 {
					return nil, usageError("nothing_to_update", "pass at least one of --name, --org, --title, --notes, --add-role, --remove-role, --add-tag, --remove-tag", "no change requested")
				}
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.UpdateContact(in, ctx.DryRun)
					if err != nil {
						return nil, err
					}
					return dryRunOr(ctx, res.MutationResult, res, nil)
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
			Name: "contact link", Summary: "Attach a platform identity to a contact",
			Examples: []Example{
				{"a2h contact link --id c_zhang --identity lark_union_id:on_zhang", ""},
				{"a2h contact link --id c_zhang --identity phone:138-0000-0000 --dry-run", "normalized to +8613800000000"},
			},
			Flags:   []Flag{contactID, identity},
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version, contact}; exit 5 with details.contact_ids if another contact has it",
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
			Name: "contact unlink", Summary: "Detach a platform identity from a contact",
			Examples: []Example{
				{"a2h contact unlink --id c_zhang --identity email:old@example.com", ""},
				{"a2h contact unlink --id c_zhang --identity slack_user_id:U0001 --dry-run", ""},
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
