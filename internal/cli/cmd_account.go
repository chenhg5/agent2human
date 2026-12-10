package cli

import (
	"strings"

	"github.com/chenhg5/agent2human/internal/app"
)

// parseFieldFlags reads repeated --field name=value flags.
func parseFieldFlags(values []string) (map[string]string, error) {
	out := map[string]string{}
	for _, v := range values {
		k, val, ok := strings.Cut(v, "=")
		if !ok || strings.TrimSpace(k) == "" {
			return nil, usageError("invalid_flag_value", "write --field name=value, e.g. --field wxid=wxid_xxx --field remark=张总; an empty value removes the field",
				"--field expects name=value")
		}
		out[strings.TrimSpace(k)] = val
	}
	return out, nil
}

func accountCommands() []*Command {
	contactID := Flag{Name: "id", Type: FlagString, Required: true, Description: "Contact id, e.g. c_zhang"}
	platform := Flag{Name: "platform", Type: FlagString, Required: true, Description: "Platform id, e.g. wechat, lark, slack (a2h platform list)"}
	label := Flag{Name: "label", Type: FlagString, Description: "Tells apart two accounts on one platform, e.g. work"}
	write := []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict, ExitDryRun}
	return []*Command{
		{
			Name: "contact account set", Summary: "Add or change a contact's account on a platform",
			Examples: []Example{
				{"a2h contact account set --id c_zhang --platform wechat --field wxid=wxid_xxx --field remark=张总-示例科技 --primary", ""},
				{"a2h contact account set --id c_zhang --platform lark --field open_id=ou_xxx --field name=张三 --dry-run", ""},
				{"a2h contact account set --id c_zhang --platform slack --label client --field user_id=U0EXAMPLE1", "a second slack account"},
			},
			Flags: []Flag{contactID, platform, label,
				{Name: "field", Type: FlagString, Repeatable: true, Required: true, Identity: true, Description: "name=value; identifier fields (wxid, open_id, email...) are normalized; an empty value removes the field"},
				{Name: "primary", Type: FlagBool, Default: false, Description: "Make this the platform to use by default (the only primary)"},
			},
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version, contact}; exit 5 if another contact has an identifier",
			Run: func(ctx *Context) (any, error) {
				fields, err := parseFieldFlags(ctx.Strings("field"))
				if err != nil {
					return nil, err
				}
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.SetAccount(app.AccountInput{Contact: ctx.String("id"), Platform: ctx.String("platform"), Label: ctx.String("label"),
						Fields: fields, Primary: ctx.Bool("primary")}, ctx.DryRun)
					if err != nil {
						return nil, err
					}
					return dryRunOr(ctx, res.MutationResult, res, nil)
				})
			},
		},
		{
			Name: "contact account remove", Summary: "Remove a contact's account on a platform",
			Examples: []Example{
				{"a2h contact account remove --id c_zhang --platform wechat --dry-run", ""},
				{"a2h contact account remove --id c_zhang --platform slack --label client", ""},
			},
			Flags:   []Flag{contactID, platform, label},
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version, contact}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.RemoveAccount(ctx.String("id"), ctx.String("platform"), ctx.String("label"), ctx.DryRun)
					if err != nil {
						return nil, err
					}
					return dryRunOr(ctx, res.MutationResult, res, nil)
				})
			},
		},
		{
			Name: "contact reach", Summary: "How to find a person or chat on a platform: identifiers unmasked, honorific, quiet hours",
			Examples: []Example{
				{"a2h contact reach --to c_zhang --platform wechat", "the wechat account to search for and message"},
				{"a2h contact reach --to c_zhang", "all accounts, the primary one first"},
				{"a2h contact reach --to g_pay_chat --platform lark", "a chat: its chat_id and its key members' accounts, to @ them"},
			},
			Flags: []Flag{
				{Name: "to", Type: FlagString, Required: true, Description: "Contact or chat id(s), comma-separated"},
				{Name: "platform", Type: FlagString, Description: "Only accounts on this platform; exit 3 if a recipient has none"},
			},
			ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound},
			Output:    "{platform, to[{id, name, honorific, locale, primary_platform, platforms[], timezone, quiet_hours, accounts[{platform, label, primary, <fields>}], kind, key_members[]}]}; unmasked; exit 3 for a team or project (suggestion names its chats)",
			Run: func(ctx *Context) (any, error) {
				var to []string
				for _, id := range strings.Split(ctx.String("to"), ",") {
					if id = strings.TrimSpace(id); id != "" {
						to = append(to, id)
					}
				}
				return withService(ctx, func(s svc) (any, error) { return s.Reach(to, ctx.String("platform")) })
			},
		},
		{
			Name: "platform list", Summary: "List known platforms and their account fields",
			Examples: []Example{
				{"a2h platform list", "descriptions in the policy's language"},
				{"a2h platform list --lang en", ""},
			},
			Flags:     []Flag{{Name: "lang", Type: FlagString, Description: "zh or en (default: from the policy's locale)"}},
			ExitCodes: []int{ExitOK, ExitUsage},
			Output:    "[{id, aliases[], name, id_fields[{name, description}], descriptive_fields[{name, description}], group_fields[{name, description}]}]",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.Platforms(ctx.String("lang")) })
			},
		},
	}
}
