package cli

import "strings"

func briefCommands() []*Command {
	return []*Command{{
		Name:    "brief get",
		Summary: "How to write to these people in this scenario: knobs, do/don't, template, checks, gate",
		Examples: []Example{
			{"a2h brief get --to c_zhang --scenario bad_news", ""},
			{"a2h brief get --to c_zhang,c_li --scenario status_update", "several recipients: strictest wins"},
			{"a2h brief get --to c_wang --scenario request_decision --channel lark", ""},
		},
		Flags: []Flag{
			{Name: "to", Type: FlagString, Required: true, Description: "Contact id(s), comma-separated; find them with a2h contact find"},
			{Name: "scenario", Type: FlagString, Required: true, Description: "Scenario id; see a2h scenario list"},
			{Name: "channel", Type: FlagString, Description: "Channel id (optional layer)"},
		},
		ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound},
		Output:    "{to[], scenario, channel, policy_version, knobs{path:{value,from}}, do[], dont[], template[], checks[], judge_items[], gate{approval,reasons[]}, disabled[], warnings[]}",
		Run: func(ctx *Context) (any, error) {
			var to []string
			for _, id := range strings.Split(ctx.String("to"), ",") {
				if id = strings.TrimSpace(id); id != "" {
					to = append(to, id)
				}
			}
			if len(to) == 0 {
				return nil, usageError("missing_flag_value", "pass --to <contact>[,<contact>...]", "--to has no contact ids")
			}
			return withService(ctx, func(s svc) (any, error) {
				return s.Brief(to, ctx.String("scenario"), ctx.String("channel"))
			})
		},
	}}
}
