package cli

import (
	"strings"

	"github.com/chenhg5/agent2human/internal/resolve"
)

func briefCommands() []*Command {
	return []*Command{{
		Name:    "brief get",
		Summary: "How to write to these people in this scenario: knobs, do/don't, template, checks, gate",
		Examples: []Example{
			{"a2h brief get --to c_zhang --scenario bad_news", ""},
			{"a2h brief get --to c_zhang,c_li --scenario status_update", "several recipients: strictest wins"},
			{"a2h brief get --to c_wang --scenario request_decision --channel lark", ""},
			{"a2h brief get --to c_zhang --scenario bad_news --if-none-match be_0123456789abcdef", "{unchanged: true, brief_etag} if the brief still says the same"},
			{"a2h brief get --to c_zhang --scenario bad_news --compact", "values, must rules, what not to mention, etag: about half the size"},
		},
		Flags: []Flag{
			{Name: "to", Type: FlagString, Required: true, Description: "Contact id(s), comma-separated; find them with a2h contact find"},
			{Name: "scenario", Type: FlagString, Required: true, Description: "Scenario id; see a2h scenario list"},
			{Name: "channel", Type: FlagString, Description: "Channel id (optional layer)"},
			{Name: "if-changed-since", Type: FlagString, Description: "policy_version of a brief you already have; returns {unchanged, policy_version} if the policy is still at it (any policy change counts; prefer --if-none-match). A brief_etag here works like --if-none-match"},
			{Name: "if-none-match", Type: FlagString, Description: "brief_etag of a brief you already have; returns {unchanged, brief_etag} if this brief still says the same (other policy changes do not count)"},
			{Name: "compact", Type: FlagBool, Default: false, Description: "Short form: values, must rules, avoid, withheld categories, gate and etag"},
		},
		ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound},
		Output:    "{unchanged: true, policy_version} with --if-changed-since, {unchanged: true, brief_etag} with --if-none-match, when nothing changed; otherwise {to[], scenario, channel, policy_version, knobs{path:{value,from}}, must[], should[], avoid[], template[], checks[], judge_items[], gate{approval,reasons[]}, disclosure, disabled[], warnings[], brief_etag}; --compact: {to[], locale, scenario, channel, knobs{path:value}, must[], avoid[], withheld[], approval, warnings[], brief_etag, policy_version}",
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
			if ctx.String("if-changed-since") != "" && ctx.String("if-none-match") != "" {
				return nil, usageError("conflicting_flags", "use --if-none-match (this brief) or --if-changed-since (the whole policy), not both", "--if-changed-since and --if-none-match both given")
			}
			return withService(ctx, func(s svc) (any, error) {
				var out any
				var err error
				switch {
				case strings.HasPrefix(ctx.String("if-changed-since"), "be_"):
					// An etag given to the older flag means the same as --if-none-match.
					out, err = s.BriefIfNoneMatch(to, ctx.String("scenario"), ctx.String("channel"), ctx.String("if-changed-since"))
				case ctx.String("if-changed-since") != "":
					out, err = s.BriefIfChanged(to, ctx.String("scenario"), ctx.String("channel"), ctx.String("if-changed-since"))
				case ctx.String("if-none-match") != "":
					out, err = s.BriefIfNoneMatch(to, ctx.String("scenario"), ctx.String("channel"), ctx.String("if-none-match"))
				default:
					out, err = s.Brief(to, ctx.String("scenario"), ctx.String("channel"))
				}
				if b, ok := out.(*resolve.Brief); ok && ctx.Bool("compact") {
					return resolve.Compact(b), err
				}
				return out, err
			})
		},
	}}
}
