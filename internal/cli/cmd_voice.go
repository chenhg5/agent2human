package cli

import (
	"strings"

	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/domain"
)

// voiceDryRun turns a voice write into a DryRun when --dry-run was given.
func voiceDryRun(ctx *Context, res *app.VoiceResult, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	if ctx.DryRun {
		return &DryRun{DryRun: true, Command: ctx.Command.Name, Changes: res.Changes, Details: res}, nil
	}
	return res, nil
}

func optString(ctx *Context, name string) *string {
	if !ctx.set[name] {
		return nil
	}
	v := ctx.String(name)
	return &v
}

func voiceCommands() []*Command {
	write := []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict, ExitDryRun}
	reasons := "Why: " + strings.Join(domain.VoiceReasons, ", ") + "; content means the facts were wrong, not the voice"
	return []*Command{
		{
			Name: "voice correct", Summary: "Record how the user would have said something: a sent message or a line from the conversation",
			Examples: []Example{
				{`a2h voice correct --message ml_0012 --text "老李，文档下午发你" --reason too_formal --via chat --said "太客气了，我不会这么说"`, "after sending"},
				{`a2h voice correct --to c_li --original "您好，李工，…" --text "老李，…" --via chat`, "from the conversation, no message logged"},
			},
			Flags: []Flag{
				{Name: "message", Type: FlagString, Description: "A sent message (ml_...): its text is what the agent wrote"},
				{Name: "to", Type: FlagString, Description: "Contact or group, when there is no message"},
				{Name: "original", Type: FlagString, Description: "What the agent wrote, with --to"},
				{Name: "text", Type: FlagString, Required: true, Description: "The user's version"},
				{Name: "reason", Type: FlagString, Enum: domain.VoiceReasons, Description: reasons},
				{Name: "note", Type: FlagString, Description: "One sentence on why"},
				{Name: "kind", Type: FlagString, Enum: domain.VoiceKinds, Description: "voice (how it is said) or content (what is said); from --reason by default"},
				{Name: "scenario", Type: FlagString, Description: "Scenario id, when known"},
				{Name: "channel", Type: FlagString, Description: "Platform, when known"},
			},
			Mutates: true, Decides: true, ExitCodes: write,
			Output: "{changed, changes[], correction{id, contact|group, message_id, original, text, reason, note, kind, source, via, said, created_at}}; kept on this machine only",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.CorrectVoice(app.VoiceCorrectInput{Message: ctx.String("message"), To: ctx.String("to"), Original: ctx.String("original"),
						Text: ctx.String("text"), Reason: ctx.String("reason"), Note: ctx.String("note"), Kind: ctx.String("kind"),
						Scenario: ctx.String("scenario"), Channel: ctx.String("channel")}, ctx.DryRun)
					return voiceDryRun(ctx, res, err)
				})
			},
		},
		{
			Name: "voice list", Summary: "List the user's voice corrections, newest first",
			Examples: []Example{
				{"a2h voice list --contact c_li", ""},
				{"a2h voice list --kind content --limit 20", "facts the user corrected"},
			},
			Flags: []Flag{
				{Name: "contact", Type: FlagString, Description: "Contact or group id"},
				{Name: "kind", Type: FlagString, Enum: domain.VoiceKinds, Description: "voice or content"},
				{Name: "limit", Type: FlagInt, Description: "At most this many"},
			},
			ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound},
			Output:    "[{id, contact|group, message_id, approval_id, scenario, channel, original, text, reason, note, kind, source, via, said, created_at}]",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					n, _ := ctx.Flags["limit"].(int)
					return s.ListVoice(ctx.String("contact"), ctx.String("kind"), n)
				})
			},
		},
		{
			Name: "voice update", Summary: "Change a correction's kind or reason",
			Examples: []Example{
				{"a2h voice update --id vc_0003 --kind content", "it was about the facts"},
				{"a2h voice update --id vc_0003 --reason address", ""},
			},
			Flags: []Flag{
				{Name: "id", Type: FlagString, Required: true, Description: "Correction id (vc_...)"},
				{Name: "kind", Type: FlagString, Enum: domain.VoiceKinds, Description: "voice or content"},
				{Name: "reason", Type: FlagString, Enum: domain.VoiceReasons, Description: reasons},
			},
			Mutates: true, ExitCodes: write,
			Output: "{changed, changes[], correction}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.UpdateVoice(ctx.String("id"), optString(ctx, "kind"), optString(ctx, "reason"), ctx.DryRun)
					return voiceDryRun(ctx, res, err)
				})
			},
		},
		{
			Name: "voice remove", Summary: "Delete a correction, all of a contact's, or all of them",
			Examples: []Example{
				{"a2h voice remove --id vc_0003", ""},
				{"a2h voice remove --contact c_li --all --yes", "after asking the user"},
				{"a2h voice remove --all --yes", "everything"},
			},
			Flags: []Flag{
				{Name: "id", Type: FlagString, Description: "Correction id (vc_...)"},
				{Name: "contact", Type: FlagString, Description: "Contact or group id, with --all"},
				{Name: "all", Type: FlagBool, Default: false, Description: "All of --contact's, or all of them"},
				{Name: "yes", Type: FlagBool, Default: false, Description: "Confirm removing more than one"},
			},
			Mutates: true, ExitCodes: write,
			Output: "{changed, changes[], removed}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.RemoveVoice(ctx.String("id"), ctx.String("contact"), ctx.Bool("all"), ctx.Bool("yes"), ctx.DryRun)
					return voiceDryRun(ctx, res, err)
				})
			},
		},
		{
			Name: "voice suggest", Summary: "Propose rules from habits the user's corrections show three times or more",
			Examples: []Example{
				{"a2h voice suggest", "everyone"},
				{"a2h voice suggest --contact c_li", "then ask the user; add one with a2h rule add --via chat --said"},
			},
			Flags:     []Flag{{Name: "contact", Type: FlagString, Description: "Contact or group id"}},
			ExitCodes: []int{ExitOK, ExitNotFound},
			Output:    "[{text, kind, scope, evidence[], count, pattern{kind, from, to, count, user_avg, agent_avg}}]; proposals only, nothing is written",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.SuggestVoice(ctx.String("contact")) })
			},
		},
	}
}
