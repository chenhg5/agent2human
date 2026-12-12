package app

import (
	"context"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
)

// logInbound records the sender and hash even when inbound_text is none.
// The raw text is used only to construct prompts in that mode.
func (s *Service) logInbound(in MessageInput, dryRun bool) (*MessageResult, error) {
	if in.From == "" {
		return nil, Invalid("missing_sender", "pass --from <contact id>", "incoming messages need a sender")
	}
	if strings.TrimSpace(in.Text) == "" {
		return nil, Invalid("missing_text", "pass --text-file <file> or --text <text>", "incoming messages need text for the hash and prompts")
	}
	if in.CheckID != "" || len(in.To) > 0 || in.Account != "" || in.Scenario != "" || in.Layout != "" || in.Identity != "" ||
		in.ApprovedBy != "" || in.ApprovedAt != "" || in.Error != "" || in.NoText {
		return nil, Invalid("invalid_inbound_flags", "use --from, --reply-to and --text-file for an incoming message", "outgoing-only flags were given for an incoming message")
	}
	if in.Status != "" && in.Status != "received" {
		return nil, Invalid("invalid_status", "incoming status is received", "incoming message status must be received")
	}
	if in.Method != "" && !domain.Contains(domain.MessageMethods, in.Method) {
		return nil, Invalid("invalid_method", "use --method "+strings.Join(domain.MessageMethods, "|"), "unknown method")
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	p, err := st.LoadPolicy(ctx)
	if err != nil {
		return nil, Internal(err, "")
	}
	if err := checkRecipient(p, in.From); err != nil {
		return nil, err
	}
	mode, err := st.RelationshipSetting(ctx, "inbound_text")
	if err != nil {
		return nil, Internal(err, "")
	}
	if mode == "" {
		mode = "none"
	}
	if mode == "summary" && strings.TrimSpace(in.Summary) == "" {
		return nil, Invalid("missing_summary", "pass --summary with a short summary when inbound_text is summary", "incoming summary is required by the setting")
	}
	now := time.Now()
	at, err := messageTimestamp(in.SentAt, now)
	if err != nil {
		return nil, err
	}
	m := &domain.MessageRecord{CreatedAt: at, Direction: "in", From: in.From, To: []string{}, Actor: in.Actor, Platform: domain.CanonicalPlatform(in.Platform),
		Channel: in.Channel, TextSHA256: domain.TextHash(in.Text), Method: in.Method, Status: "received", Approval: "none",
		ExternalRef: in.ExternalRef, InReplyTo: in.InReplyTo, Notes: in.Notes}
	if m.Method == "" {
		m.Method = "api"
	}
	if mode == "text" {
		t := in.Text
		m.Text = &t
	} else if mode == "summary" {
		t := in.Summary
		m.Text = &t
	}
	var out *domain.MessageRecord
	if seq, ok := domain.ParseSeq("ml", in.InReplyTo); ok {
		_ = seq
		out, err = st.GetMessage(ctx, in.InReplyTo)
		if err != nil {
			return nil, Internal(err, "")
		}
		if out == nil || out.Direction != "out" || !domain.Contains(out.To, in.From) {
			return nil, Invalid("invalid_reply_to", "use an outgoing message id for this contact or an external message id", "reply-to does not name an outgoing message to this sender")
		}
	}
	if out == nil && in.InReplyTo != "" {
		all, e := st.ListMessages(ctx, domain.MessageFilter{To: in.From, Direction: "out"})
		if e != nil {
			return nil, Internal(e, "")
		}
		for i := range all {
			if all[i].ExternalRef == in.InReplyTo {
				out = &all[i]
				break
			}
		}
	}
	kinds, err := st.ListMemoryKinds(ctx)
	if err != nil {
		return nil, Internal(err, "")
	}
	info, err := relationshipContext(ctx, st, p, m, now)
	if err != nil {
		return nil, Internal(err, "")
	}
	res := &MessageResult{Message: m, Flags: []string{}, Warnings: []string{}, DryRun: dryRun}
	if out != nil {
		res.OutcomePrompt = relationshipOutcomePrompt(policyLang(p), in.Text, out, info)
	}
	if !dryRun {
		if err := st.AddMessage(ctx, m); err != nil {
			return nil, Internal(err, "")
		}
	}
	res.MemoryPrompt = relationshipMemoryPrompt(policyLang(p), in.Text, kinds, m.ID, info)
	if dryRun {
		return res, nil
	}
	if out != nil {
		o, err := st.GetOutcome(ctx, out.ID)
		if err != nil {
			return nil, Internal(err, "")
		}
		if o == nil {
			o = &domain.Outcome{MessageID: out.ID, Tags: []string{}, SetBy: "auto"}
		}
		if o.Result == "no_reply" {
			o.Result = ""
		}
		o.ReplyMessageID, o.LatencySeconds = m.ID, replyLatency(out.CreatedAt, m.CreatedAt)
		if err := st.SaveOutcome(ctx, o); err != nil {
			return nil, Internal(err, "")
		}
	}
	return res, nil
}
