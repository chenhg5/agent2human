package cli

import (
	"strings"

	"github.com/chenhg5/agent2human/internal/app"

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
			{"a2h brief get --to c_zhang --plain", "5 to 8 plain sentences for a person to read, each with its sources"},
			{`a2h brief get --to c_li --scenario ask_info --identity as_user --said "这条用我的口吻发"`, "this message only, as the user asked; pass the same to draft check"},
		},
		Flags: append([]Flag{
			{Name: "to", Type: FlagString, Required: true, Description: "Contact id(s), comma-separated; find them with a2h contact find"},
			{Name: "scenario", Type: FlagString, Description: "Scenario id (required except with --plain); see a2h scenario list"},
			{Name: "channel", Type: FlagString, Description: "Platform it goes out on, any name (adds the platform:<name> layer)"},
			{Name: "if-none-match", Type: FlagString, Description: "brief_etag of a brief you already have; returns {unchanged, brief_etag} if this brief still says the same (other policy changes do not count)"},
			{Name: "compact", Type: FlagBool, Default: false, Description: "Short form: values, must rules, avoid, withheld categories, gate and etag"},
			{Name: "plain", Type: FlagBool, Default: false, Description: "What to keep in mind, for people: 5 to 8 sentences, each with why; one recipient"},
		}, identityFlags()...),
		ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound},
		Output:    "{unchanged: true, brief_etag} with --if-none-match, when nothing changed; --plain: {person|group, about, abouts[], lines[{text, why[{source, rule_id, knob}]}]}; otherwise {to[], scenario, channel, policy_version, knobs{path:{value,from}}, must[], should[], avoid[], template[], checks[], judge_items[], gate{approval,reasons[]}, disclosure, disabled[], warnings[], brief_etag}; --compact: {to[], locale, scenario, channel, knobs{path:value}, must[], avoid[], withheld[], approval, warnings[], brief_etag, policy_version}",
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
			if ctx.Bool("plain") {
				if len(to) != 1 {
					return nil, usageError("one_recipient", "pass one contact or group with --plain", "--plain describes one recipient")
				}
				return withService(ctx, func(s svc) (any, error) { return s.GuideFor(to[0], ctx.String("scenario"), identityRequest(ctx)) })
			}
			if ctx.String("scenario") == "" && !publicTarget(ctx, to) {
				return nil, usageError("missing_flag", "pass --scenario <id> (see a2h scenario list), or --plain; a public place needs none", "--scenario is required")
			}
			return withService(ctx, func(s svc) (any, error) {
				var out any
				var err error
				switch {
				case ctx.String("if-none-match") != "":
					out, err = s.BriefIfNoneMatch(to, ctx.String("scenario"), ctx.String("channel"), ctx.String("if-none-match"), identityRequest(ctx))
				default:
					out, err = s.BriefFor(to, ctx.String("scenario"), ctx.String("channel"), identityRequest(ctx))
				}
				if b, ok := out.(*resolve.Brief); ok && ctx.Bool("compact") {
					return resolve.Compact(b), err
				}
				return out, err
			})
		},
	}}
}

// identityFlags ask for a signature for this message only.
func identityFlags() []Flag {
	return []Flag{
		{Name: "identity", Type: FlagString, Description: "Sign this message only as agent or as_user (ghostwritten, important ones shown to the user first), when the user said so; never as_user_direct"},
		{Name: "said", Type: FlagString, Sensitive: true, Description: "The user's words asking for it; required to switch to as_user when the settings do not ghostwrite"},
		{Name: "via", Type: FlagString, Default: "cli", Enum: []string{"cli", "web", "chat"}, Description: "Where the user said it"},
	}
}

// identityRequest is the signature asked for with --identity, or nil.
func identityRequest(ctx *Context) *app.IdentityRequest {
	if ctx.String("identity") == "" {
		return nil
	}
	return &app.IdentityRequest{Mode: ctx.String("identity"), Said: ctx.String("said"), Via: ctx.String("via")}
}

// publicTarget reports whether the only recipient is a public place (a
// public post needs no scenario).
func publicTarget(ctx *Context, to []string) bool {
	if len(to) != 1 {
		return false
	}
	is := false
	withService(ctx, func(s svc) (any, error) {
		g, err := s.GetGroup(to[0], false)
		is = err == nil && g != nil && g.Kind == "public"
		return nil, nil
	})
	return is
}
