package app

import (
	"context"
	"strings"

	"github.com/chenhg5/agent2human/internal/check"
	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
)

// RenderedDraft contains the checked message and its offline transport payload.
// Thread replies are Slack message bodies to send with the parent response's ts.
type RenderedDraft struct {
	Channel       string           `json:"channel"`
	Layout        string           `json:"layout"`
	Identity      string           `json:"identity"`
	Payload       any              `json:"payload"`
	Text          string           `json:"text"`
	VisibleText   string           `json:"visible_text"`
	DetailsText   string           `json:"details_text"`
	Footer        string           `json:"footer"`
	Format        string           `json:"format,omitempty"` // the message format, when written in one
	ThreadReplies []map[string]any `json:"thread_replies,omitempty"`
}

func (s *Service) RenderDraft(id, channel string) (*RenderedDraft, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	ck, err := st.GetCheck(ctx, id)
	if err != nil {
		return nil, Internal(err, "")
	}
	if ck == nil {
		return nil, NotFound("check_not_found", "use the check_id printed by draft check", "no check %q", id)
	}
	switch ck.Verdict {
	case check.OK:
	case "unjudged":
		return nil, Conflict("check_not_judged", "have a subagent judge it with judge_prompt, then a2h draft judge --check-id "+id+" --file answers.json", "check %s still has items of tone to judge", id)
	default:
		return nil, Conflict("check_not_passed", "revise the draft and run draft check again", "check %s did not pass", id)
	}
	if ck.Render == nil {
		return nil, Conflict("check_not_renderable", "run draft check again to save a renderable copy", "check %s predates stored draft rendering", id)
	}
	if channel == "" {
		channel = ck.Channel
	} else if !domain.Contains([]string{"lark", "slack", "text"}, channel) {
		return nil, Invalid("invalid_channel", "use --channel lark, slack or text", "unknown render channel")
	}
	channel = domain.CanonicalPlatform(channel)
	caps := ck.Render.Capabilities
	if channel != domain.CanonicalPlatform(ck.Channel) {
		caps = domain.ChannelCapabilities(channel)
	}
	if channel != "lark" && channel != "slack" || domain.IsGhostwrite(ck.Render.Identity) {
		// Ghostwritten messages are plain text, as the user would type them.
		channel = "text"
	}
	return renderDraft(*ck.Render, channel, caps)
}

func joinMessage(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			out = append(out, part)
		}
	}
	return strings.Join(out, "\n\n")
}

func renderText(p domain.RenderPlan) string {
	body := p.Visible
	if p.Details != "" {
		colon := ":"
		if p.Lang == i18n.ZH {
			colon = "："
		}
		body = joinMessage(body, i18n.T(p.Lang, "format.details_label")+colon+"\n"+p.Details)
	}
	return joinMessage(body, p.Footer)
}

func renderDraft(p domain.RenderPlan, channel string, caps domain.Capabilities) (*RenderedDraft, error) {
	switch {
	case p.Card != nil:
		return renderCard(p, channel), nil
	case p.Format != nil:
		return renderFormat(p, channel, caps)
	}
	text := renderText(p)
	r := &RenderedDraft{Channel: channel, Layout: p.Layout, Identity: p.Identity, Text: text,
		VisibleText: p.Visible, DetailsText: p.Details, Footer: p.Footer, Payload: map[string]any{"text": text}}
	switch {
	case channel == "lark" && caps.Card:
		r.Payload = larkCard(p, caps)
	case channel == "slack":
		main := p.Visible
		if !caps.Footer {
			main = joinMessage(main, p.Footer)
		}
		blocks := slackSections(main)
		if caps.Footer && p.Footer != "" {
			if len([]rune(p.Footer)) > 3000 {
				return nil, Invalid("render_too_long", "shorten the identity footer and check the draft again", "Slack context text exceeds 3000 characters")
			}
			blocks = append(blocks, map[string]any{"type": "context", "elements": []any{slackText(p.Footer)}})
		}
		details := slackSections(p.Details)
		if len(blocks) > 50 || len(details) > 50 || len([]rune(main)) > 40000 || len([]rune(p.Details)) > 40000 {
			return nil, Invalid("render_too_long", "shorten the draft and check it again", "Slack message exceeds the transport limit")
		}
		fallback := joinMessage(p.Visible, p.Footer)
		r.Payload = map[string]any{"text": fallback, "mrkdwn": false, "blocks": blocks}
		if len(details) > 0 {
			r.ThreadReplies = []map[string]any{{"text": p.Details, "mrkdwn": false, "blocks": details}}
		}
	}
	return r, nil
}

// Card Markdown treats angle-bracket tags as active mentions and other
// components. Escape them in checked text so they display as written.
var larkBodyText = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

var larkFooterText = strings.NewReplacer(
	"&", "&amp;", "<", "&lt;", ">", "&gt;", "\\", "\\\\", "*", "\\*", "_", "\\_", "~", "\\~", "`", "\\`",
	"[", "\\[", "]", "\\]", "#", "\\#", "-", "\\-", "!", "\\!",
)

func larkCard(p domain.RenderPlan, caps domain.Capabilities) map[string]any {
	markdown := func(content string) map[string]any {
		if !caps.Markdown {
			return map[string]any{"tag": "div", "text": map[string]any{"tag": "plain_text", "content": content}}
		}
		return map[string]any{"tag": "markdown", "content": larkBodyText.Replace(content)}
	}
	elements := []any{markdown(p.Visible)}
	if p.Details != "" {
		if caps.Collapsible {
			elements = append(elements, map[string]any{"tag": "collapsible_panel", "expanded": false,
				"header":   map[string]any{"title": map[string]any{"tag": "plain_text", "content": i18n.T(p.Lang, "format.expand")}},
				"elements": []any{markdown(p.Details)}})
		} else {
			elements = append(elements, markdown(p.Details))
		}
	}
	if p.Footer != "" {
		footer := map[string]any{"tag": "div", "text": map[string]any{"tag": "plain_text", "content": p.Footer}}
		if caps.Footer && caps.Markdown {
			footer = map[string]any{"tag": "markdown", "content": larkFooterText.Replace(p.Footer), "text_align": "right", "text_size": "notation"}
		}
		elements = append(elements, footer)
	}
	return map[string]any{"schema": "2.0", "body": map[string]any{"elements": elements}}
}

func slackText(text string) map[string]any {
	return map[string]any{"type": "plain_text", "text": text}
}

func slackSections(text string) []any {
	out := []any{}
	for runes := []rune(text); len(runes) > 0; {
		n := min(len(runes), 3000)
		out = append(out, map[string]any{"type": "section", "text": slackText(string(runes[:n]))})
		runes = runes[n:]
	}
	return out
}
