package app

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
)

// renderFormat renders a draft written in a message format: a Lark card
// (JSON 2.0), Slack blocks, or plain text slot by slot. The footer is
// added the way plain drafts get it.
func renderFormat(p domain.RenderPlan, channel string, caps domain.Capabilities) (*RenderedDraft, error) {
	f := p.Format
	text := joinMessage(f.SlotsText(p.Slots, p.Lang), p.Footer)
	r := &RenderedDraft{Channel: channel, Layout: "format", Identity: p.Identity, Text: text,
		VisibleText: f.SlotsText(p.Slots, p.Lang), Footer: p.Footer, Format: f.ID, Payload: map[string]any{"text": text}}
	switch {
	case channel == "lark" && caps.Card:
		r.Payload = larkFormatCard(f, p.Slots, p.Lang, p.Footer)
	case channel == "slack":
		blocks := slackFormatBlocks(f, p.Slots, p.Lang, p.Footer)
		if len(blocks) > 50 {
			return nil, Invalid("render_too_long", "shorten the slots and check the draft again", "Slack message has more than 50 blocks")
		}
		// The notification text is mrkdwn too: bullets, not "- ".
		r.Payload = map[string]any{"text": slackListItems.ReplaceAllString(text, "• "), "blocks": blocks}
	default:
		r.Channel = "text"
	}
	return r, nil
}

// renderCard sends a card the agent wrote as is, with the footer added at
// the end when there is one.
func renderCard(p domain.RenderPlan, channel string) *RenderedDraft {
	c := p.Card
	r := &RenderedDraft{Channel: channel, Layout: "card", Identity: p.Identity, Text: joinMessage(p.Visible, p.Footer),
		VisibleText: p.Visible, Footer: p.Footer, Payload: map[string]any{"text": joinMessage(p.Visible, p.Footer)}}
	if domain.CanonicalPlatform(c.Platform) != channel {
		r.Channel = "text"
		return r
	}
	payload := cloneJSON(c.Payload)
	if p.Footer != "" {
		switch channel {
		case "lark":
			if m, ok := payload.(map[string]any); ok {
				footer := map[string]any{"tag": "markdown", "content": larkFooterText.Replace(p.Footer), "text_align": "right", "text_size": "notation"}
				if body, ok := m["body"].(map[string]any); ok {
					if els, ok := body["elements"].([]any); ok {
						body["elements"] = append(els, footer)
					}
				} else if els, ok := m["elements"].([]any); ok {
					m["elements"] = append(els, map[string]any{"tag": "note", "elements": []any{map[string]any{"tag": "plain_text", "content": p.Footer}}})
				}
			}
		case "slack":
			ctx := map[string]any{"type": "context", "elements": []any{slackText(p.Footer)}}
			switch v := payload.(type) {
			case map[string]any:
				if bl, ok := v["blocks"].([]any); ok {
					v["blocks"] = append(bl, ctx)
				}
			case []any:
				payload = map[string]any{"blocks": append(v, ctx)}
			}
		}
	}
	r.Payload = payload
	return r
}

func cloneJSON(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			out[k] = cloneJSON(x)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = cloneJSON(x)
		}
		return out
	}
	return v
}

func titleOf(f *domain.FormatDef, slots map[string]any) (string, string) {
	id := f.TitleSlot()
	for _, sv := range f.SlotValues(slots) {
		if sv.Slot.ID == id {
			return id, sv.Value.Text
		}
	}
	return id, f.Name
}

func larkMarkdown(s string) string { return larkBodyText.Replace(s) }

// larkFormatCard is a Feishu/Lark card JSON 2.0: a header with the title
// slot and the format's color, one labelled markdown block per slot,
// folded slots in collapsible panels, links as buttons, the ask as text
// with its options and deadline (no callback buttons), the footer last.
// It can be sent as is as the content of an interactive message.
func larkFormatCard(f *domain.FormatDef, slots map[string]any, lang, footer string) map[string]any {
	titleSlot, title := titleOf(f, slots)
	header := map[string]any{"title": map[string]any{"tag": "plain_text", "content": title}}
	if l := f.Look["lark"]; l != nil && l.HeaderColor != "" {
		header["template"] = l.HeaderColor
	}
	elements := []any{}
	for _, sv := range f.SlotValues(slots) {
		if sv.Slot.ID == titleSlot {
			continue
		}
		// A folded slot's label is the panel's title; it is not repeated
		// inside the panel.
		folded := f.Folded("lark", sv.Slot.ID)
		head := "**" + larkMarkdown(sv.Slot.Label) + "**\n"
		if folded {
			head = ""
		}
		var block []any
		switch sv.Slot.Kind {
		case "links":
			if !folded {
				block = append(block, map[string]any{"tag": "markdown", "content": strings.TrimSuffix(head, "\n")})
			}
			for _, l := range sv.Value.Links {
				label := l.Title
				if label == "" {
					label = l.URL
				}
				block = append(block, map[string]any{"tag": "button", "type": "default",
					"text":      map[string]any{"tag": "plain_text", "content": label},
					"behaviors": []any{map[string]any{"type": "open_url", "default_url": l.URL}}})
			}
		case "fields":
			var lines []string
			for _, kv := range sv.Value.Fields {
				lines = append(lines, "**"+larkMarkdown(kv[0])+"**："+larkMarkdown(kv[1]))
			}
			block = append(block, map[string]any{"tag": "markdown", "content": head + strings.Join(lines, "\n")})
		default:
			block = append(block, map[string]any{"tag": "markdown", "content": head + larkMarkdown(sv.Value.PlainText(lang))})
		}
		if folded {
			elements = append(elements, map[string]any{"tag": "collapsible_panel", "expanded": false,
				"header":   map[string]any{"title": map[string]any{"tag": "plain_text", "content": sv.Slot.Label}},
				"elements": block})
			continue
		}
		elements = append(elements, block...)
	}
	if footer != "" {
		elements = append(elements, map[string]any{"tag": "markdown", "content": larkFooterText.Replace(footer), "text_align": "right", "text_size": "notation"})
	}
	return map[string]any{"schema": "2.0", "header": header, "body": map[string]any{"elements": elements}}
}

// slackMrkdwn escapes the characters Slack treats as markup.
var slackMrkdwn = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

// slackFormatBlocks are Slack blocks: a header with the title slot, a
// section per slot (fields as section fields), links as buttons, the
// footer as context.
func slackFormatBlocks(f *domain.FormatDef, slots map[string]any, lang, footer string) []any {
	titleSlot, title := titleOf(f, slots)
	blocks := []any{map[string]any{"type": "header", "text": map[string]any{"type": "plain_text", "text": cut(title, 150)}}}
	for _, sv := range f.SlotValues(slots) {
		if sv.Slot.ID == titleSlot {
			continue
		}
		label := "*" + slackMrkdwn.Replace(sv.Slot.Label) + "*"
		switch sv.Slot.Kind {
		case "fields":
			var fields []any
			for i, kv := range sv.Value.Fields {
				if i == 10 {
					break
				}
				fields = append(fields, map[string]any{"type": "mrkdwn", "text": cut("*"+slackMrkdwn.Replace(kv[0])+"*\n"+slackMrkdwn.Replace(kv[1]), 2000)})
			}
			blocks = append(blocks, map[string]any{"type": "section", "text": map[string]any{"type": "mrkdwn", "text": label}, "fields": fields})
		case "links":
			blocks = append(blocks, map[string]any{"type": "section", "text": map[string]any{"type": "mrkdwn", "text": label}})
			var buttons []any
			for i, l := range sv.Value.Links {
				if i == 25 {
					break
				}
				text := l.Title
				if text == "" {
					text = l.URL
				}
				buttons = append(buttons, map[string]any{"type": "button", "text": map[string]any{"type": "plain_text", "text": cut(text, 75)}, "url": l.URL})
			}
			blocks = append(blocks, map[string]any{"type": "actions", "elements": buttons})
		default:
			blocks = append(blocks, map[string]any{"type": "section", "text": map[string]any{"type": "mrkdwn",
				"text": cut(label+"\n"+slackMrkdwn.Replace(slackBody(sv.Value, lang)), 3000)}})
		}
	}
	if footer != "" {
		blocks = append(blocks, map[string]any{"type": "context", "elements": []any{slackText(footer)}})
	}
	return blocks
}

var slackListItems = regexp.MustCompile(`(?m)^- `)

// slackBody is a slot value as Slack text. mrkdwn has no list syntax, so
// list items get a bullet instead of "- ".
func slackBody(v domain.SlotValue, lang string) string {
	if len(v.Items) == 0 || v.Text != "" {
		return v.PlainText(lang)
	}
	lines := make([]string, len(v.Items))
	for i, it := range v.Items {
		lines[i] = "• " + it
	}
	return strings.Join(lines, "\n")
}

// PreviewFormat renders a format (saved or not) with slots, or with its
// own example when slots is nil, for platform lark, slack or text.
func (s *Service) PreviewFormat(f domain.FormatDef, platform string, slots map[string]any) (*RenderedDraft, error) {
	if ps := domain.ValidateFormat("format", f); len(ps) > 0 {
		return nil, invalidProblems(ps)
	}
	if platform == "" {
		platform = "lark"
	}
	if !domain.Contains([]string{"lark", "slack", "text"}, platform) {
		return nil, Invalid("invalid_platform", "use lark, slack or text", "cannot preview on %q", platform)
	}
	if slots == nil {
		slots = f.Example
	}
	lang := i18n.Default
	if p, err := s.load(); err == nil {
		lang = policyLang(p)
	}
	plan := domain.RenderPlan{Identity: "agent", Lang: lang, Format: &f, Slots: slots}
	return renderFormat(plan, platform, domain.ChannelCapabilities(platform))
}
