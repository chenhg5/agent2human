package cli

import (
	"github.com/chenhg5/agent2human/internal/domain"
)

func attributeCommands() []*Command {
	name := Flag{Name: "name", Type: FlagString, Required: true, Description: "Attribute name: lowercase letters, digits and _, e.g. customer_tier"}
	write := []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict, ExitDryRun}
	return []*Command{
		{
			Name: "attribute list", Summary: "List custom attributes with what each means and how to fill it in",
			Examples:  []Example{{"a2h attribute list", "read the descriptions before setting --attr"}, {"a2h attribute list --format text", ""}},
			ExitCodes: []int{ExitOK},
			Output:    "[{name, type, values[], description, applies_to, searchable, layers, used}]",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.ListAttributes() })
			},
		},
		{
			Name: "attribute define", Summary: "Define a custom attribute (or redefine one); confirm with the user first",
			Examples: []Example{
				{"a2h attribute define --name customer_tier --type enum --values A,B,C --description \"客户等级，A 最重要\" --searchable --dry-run", "propose it"},
				{"a2h attribute define --name contract_end --type date --description \"合同到期日\"", ""},
			},
			Flags: []Flag{name,
				{Name: "type", Type: FlagString, Required: true, Description: "text, enum, number or date"},
				{Name: "values", Type: FlagString, Repeatable: true, Description: "Enum values, comma-separated or repeated"},
				{Name: "description", Type: FlagString, Required: true, Description: "What it means and how to fill it in; agents read this"},
				{Name: "applies-to", Type: FlagString, Description: "contact (default), group or both"},
				{Name: "searchable", Type: FlagBool, Default: false, Description: "contact find --query and --about match its values"},
			},
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version, attribute}",
			Run: func(ctx *Context) (any, error) {
				d := domain.AttributeDef{Name: ctx.String("name"), Type: ctx.String("type"), Values: ctx.Strings("values"),
					Description: ctx.String("description"), AppliesTo: ctx.String("applies-to"), Searchable: ctx.Bool("searchable")}
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.DefineAttribute(d, ctx.DryRun)
					if err != nil {
						return nil, err
					}
					return dryRunOr(ctx, res.MutationResult, res, map[string]any{"attribute": res.Attribute})
				})
			},
		},
		{
			Name: "attribute remove", Summary: "Remove an attribute definition no contact, group or rule uses",
			Examples: []Example{
				{"a2h attribute remove --name customer_tier --dry-run", ""},
				{"a2h attribute remove --name customer_tier", "exit 5 while it is in use"},
			},
			Flags:   []Flag{name},
			Mutates: true, ExitCodes: write, Output: "{changed, changes[], policy_version}; exit 5 with details.used_by and details.rules while in use",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.RemoveAttribute(ctx.String("name"), ctx.DryRun)
					if err != nil {
						return nil, err
					}
					return dryRunOr(ctx, res, res, nil)
				})
			},
		},
	}
}
