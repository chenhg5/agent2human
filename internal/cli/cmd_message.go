package cli

import (
	"strings"

	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/domain"
)

func splitIDs(v string) []string {
	var out []string
	for _, id := range strings.Split(v, ",") {
		if id = strings.TrimSpace(id); id != "" {
			out = append(out, id)
		}
	}
	return out
}

func messageCommands() []*Command {
	return []*Command{
		{
			Name: "message log add", Summary: "Record an outgoing or incoming message without sending it",
			Examples: []Example{
				{"a2h message log add --check-id ck_0007 --to c_zhang --platform wechat --account wechat.wxid=wxid_xxx --method computer_use --status sent --text-file final.txt", ""},
				{"a2h message log add --to c_li --platform lark --method api --status failed --error 'rate limited' --text-file final.txt --no-text", "no check: marked unchecked"},
				{"a2h message log add --direction in --from c_li --reply-to ml_0001 --text-file -", "incoming text is hashed and discarded by default"},
			},
			Flags: []Flag{
				{Name: "sent-at", Type: FlagString, Description: "Message time in RFC 3339 (default: now)"},
				{Name: "direction", Type: FlagString, Default: "out", Description: "out (default) or in"},
				{Name: "to", Type: FlagString, Description: "Outgoing contact or chat id(s), comma-separated"},
				{Name: "from", Type: FlagString, Description: "Incoming sender contact or chat id"},
				{Name: "method", Type: FlagString, Description: "How it was sent or received: " + strings.Join(domain.MessageMethods, "|")},
				{Name: "status", Type: FlagString, Description: strings.Join(domain.MessageStatuses, "|") + "; incoming defaults to received"},
				{Name: "text-file", Type: FlagString, Description: "The final text as sent; - reads stdin"},
				{Name: "text", Type: FlagString, Sensitive: true, Description: "The final text inline (instead of --text-file)"},
				{Name: "no-text", Type: FlagBool, Default: false, Description: "Store only the text's SHA-256, not the text"},
				{Name: "check-id", Type: FlagString, Description: "check_id from a2h draft check; without it the entry is marked unchecked"},
				{Name: "platform", Type: FlagString, Description: "Platform it went out on, e.g. wechat"},
				{Name: "account", Type: FlagString, Identity: true, Description: "Account it went to: platform.field=value (from a2h contact reach)"},
				scenarioFlag,
				{Name: "channel", Type: FlagString, Description: "Platform it went out on (default: the check's)"},
				{Name: "approved-by", Type: FlagString, Description: "Who approved it, when the brief's gate required approval"},
				{Name: "approved-at", Type: FlagString, Description: "RFC 3339 time of approval (default: now, when --approved-by is given)"},
				{Name: "error", Type: FlagString, Description: "What went wrong, for status failed"},
				{Name: "external-ref", Type: FlagString, Description: "The platform's message id"},
				{Name: "in-reply-to", Type: FlagString, Description: "Log entry id (ml_...) or external message id this answers"},
				{Name: "reply-to", Type: FlagString, Description: "Log entry id (ml_...) or external message id this answers; alias of --in-reply-to"},
				{Name: "summary", Type: FlagString, Sensitive: true, Description: "Summary to store when inbound_text is summary"},
				{Name: "actor", Type: FlagString, Description: "Which agent or person sent it"},
				{Name: "layout", Type: FlagString, Description: "plain or layered (default: the check's)"},
				{Name: "identity", Type: FlagString, Description: "agent or as_user (default: the check's)"},
				{Name: "notes", Type: FlagString, Description: "Free-form notes"},
			},
			Mutates: true, ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound, ExitDryRun},
			Output: "{message{direction, ...}, flags[], warnings[], memory_prompt, outcome_prompt?}; incoming text storage follows inbound_text",
			Run: func(ctx *Context) (any, error) {
				text := ctx.String("text")
				if f := ctx.String("text-file"); f != "" {
					if text != "" {
						return nil, usageError("conflicting_flags", "pass the text once: --text-file <file> or --text <text>", "--text and --text-file both given")
					}
					data, err := readInput(f)
					if err != nil {
						return nil, err
					}
					text = string(data)
				}
				if ctx.String("reply-to") != "" && ctx.String("in-reply-to") != "" {
					return nil, usageError("conflicting_flags", "pass only one of --reply-to or --in-reply-to", "both reply flags given")
				}
				replyTo := ctx.String("reply-to")
				if replyTo == "" {
					replyTo = ctx.String("in-reply-to")
				}
				in := app.MessageInput{SentAt: ctx.String("sent-at"), Direction: ctx.String("direction"), From: ctx.String("from"), Summary: ctx.String("summary"), Layout: ctx.String("layout"), Identity: ctx.String("identity"), Actor: ctx.String("actor"), To: splitIDs(ctx.String("to")), Platform: ctx.String("platform"), Account: ctx.String("account"),
					Scenario: ctx.String("scenario"), Channel: ctx.String("channel"), Text: text, NoText: ctx.Bool("no-text"), CheckID: ctx.String("check-id"),
					ApprovedBy: ctx.String("approved-by"), ApprovedAt: ctx.String("approved-at"), Method: ctx.String("method"), Status: ctx.String("status"),
					Error: ctx.String("error"), ExternalRef: ctx.String("external-ref"), InReplyTo: replyTo, Notes: ctx.String("notes")}
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.LogMessage(in, ctx.DryRun)
					if err != nil {
						return nil, err
					}
					if ctx.DryRun {
						return &DryRun{DryRun: true, Command: ctx.Command.Name, Changes: []Change{{Op: "create", Kind: "message", Target: "(new)"}}, Details: res}, nil
					}
					return res, nil
				})
			},
		},
		{
			Name: "message log list", Summary: "List recorded messages, newest first",
			Examples: []Example{
				{"a2h message log list --to c_zhang --since 2026-05-01", ""},
				{"a2h message log list --flag text_changed", "sent text differs from the checked text"},
				{"a2h message log list --text rollback --to c_zhang", "messages whose text contains rollback, any case"},
			},
			Flags: []Flag{
				{Name: "to", Type: FlagString, Description: "Only messages to this contact or chat"},
				{Name: "from", Type: FlagString, Description: "Only incoming messages from this contact or chat"},
				{Name: "direction", Type: FlagString, Description: "out or in"},
				{Name: "platform", Type: FlagString, Description: "Only this platform"},
				{Name: "status", Type: FlagString, Description: strings.Join(domain.MessageStatuses, "|")},
				{Name: "flag", Type: FlagString, Description: "text_changed|unchecked|approval_missing"},
				{Name: "identity", Type: FlagString, Description: "agent|as_user|as_user_direct|ghostwritten: who the message was sent as; ghostwritten is either ghostwriting mode"},
				{Name: "since", Type: FlagString, Description: "Date (2026-05-01) or RFC 3339 time"},
				{Name: "text", Type: FlagString, Description: "Only messages whose text contains this, ignoring case; entries kept without text never match"},
				{Name: "limit", Type: FlagInt, Default: 50, Description: "At most this many matches (0: all)"},
			},
			ExitCodes: []int{ExitOK, ExitUsage},
			Output:    "[{id, created_at, to[], platform, account, method, status, check_id, verdict, text, text_sha256, text_changed_after_check, unchecked, approval_missing, preview, ...}]",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					return s.ListMessages(domain.MessageFilter{To: ctx.String("to"), From: ctx.String("from"), Direction: ctx.String("direction"), Platform: ctx.String("platform"), Status: ctx.String("status"),
						Flag: ctx.String("flag"), Identity: ctx.String("identity"), Since: ctx.String("since"), Text: ctx.String("text"), Limit: ctx.Int("limit")})
				})
			},
		},
		{
			Name: "message log get", Summary: "Show one recorded message",
			Examples:  []Example{{"a2h message log get --id ml_0001", ""}, {"a2h message log get --id ml_0001 --format text", ""}},
			Flags:     []Flag{{Name: "id", Type: FlagString, Required: true, Description: "Entry id, e.g. ml_0001"}},
			ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound},
			Output:    "{id, created_at, actor, to[], platform, account, scenario, channel, text, text_sha256, check_id, verdict, policy_version, approval, approved_by, approved_at, method, status, error, external_ref, in_reply_to, notes, text_changed_after_check, unchecked, approval_missing}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.GetMessage(ctx.String("id")) })
			},
		},
		{
			Name: "message log prune", Summary: "Delete recorded messages older than a date",
			Examples: []Example{
				{"a2h message log prune --before 2026-01-01 --dry-run", "how many would go"},
				{"a2h message log prune --before 2026-01-01", ""},
			},
			Flags:   []Flag{{Name: "before", Type: FlagString, Required: true, Description: "Date (2026-01-01) or RFC 3339 time; older entries are deleted"}},
			Mutates: true, ExitCodes: []int{ExitOK, ExitUsage, ExitDryRun},
			Output: "{before, deleted}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.PruneMessages(ctx.String("before"), ctx.DryRun)
					if err != nil {
						return nil, err
					}
					if ctx.DryRun {
						return &DryRun{DryRun: true, Command: ctx.Command.Name, Changes: []Change{}, Details: res}, nil
					}
					return res, nil
				})
			},
		},
	}
}
