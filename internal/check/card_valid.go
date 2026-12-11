package check

import (
	"encoding/json"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("card_valid", cardValid{}) }

// cardValid checks a card the agent wrote itself (draft card: {platform,
// payload}). Lark (Feishu): a JSON 2.0 card (schema "2.0", body.elements)
// or a 1.0 card (elements), with header.title, only known element tags,
// at most 30 KB. Slack: at most 50 blocks of known types, header text at
// most 150 characters, section text at most 3000, at most 10 fields.
// With a format, every required slot must be in the card: its label
// appears in the card's text (the title slot: the card has a header
// title). A card written in the user's voice fails (cards are not how a
// person types); the caller makes that a should.
type cardValid struct{}

func (cardValid) Name() string { return "card_valid" }

// Known Feishu/Lark card element tags (JSON 2.0 and 1.0).
var larkTags = map[string]bool{
	"markdown": true, "div": true, "hr": true, "img": true, "note": true, "action": true, "button": true,
	"column_set": true, "column": true, "collapsible_panel": true, "form": true, "table": true, "chart": true,
	"person": true, "person_list": true, "img_combination": true, "interactive_container": true,
	"select_static": true, "multi_select_static": true, "select_person": true, "multi_select_person": true,
	"input": true, "date_picker": true, "picker_time": true, "picker_datetime": true, "overflow": true,
	"checker": true, "audio": true, "text_tag": true, "plain_text": true, "lark_md": true,
}

// Known Slack block types.
var slackBlocks = map[string]bool{
	"section": true, "header": true, "divider": true, "context": true, "actions": true, "image": true,
	"input": true, "rich_text": true, "file": true, "video": true, "markdown": true,
}

const (
	larkMaxBytes     = 30 << 10
	slackMaxBlocks   = 50
	slackMaxHeader   = 150
	slackMaxSection  = 3000
	slackMaxFields   = 10
	cardSnippetRunes = 40
)

func (cardValid) Check(in port.CheckInput) port.CheckResult {
	card, _ := in.Params["card"].(map[string]any)
	if card == nil {
		return port.CheckResult{Pass: true}
	}
	if g, _ := in.Params["ghostwrite"].(bool); g {
		return port.CheckResult{Evidence: []port.Evidence{{Snippet: "card", Note: domain.Msg("card.as_user_note")}}, Suggestion: domain.Msg("card.as_user")}
	}
	platform, _ := card["platform"].(string)
	payload := card["payload"]
	var ev []port.Evidence
	bad := func(snippet string, msg domain.Message) {
		if r := []rune(snippet); len(r) > cardSnippetRunes {
			snippet = string(r[:cardSnippetRunes]) + "…"
		}
		ev = append(ev, port.Evidence{Snippet: snippet, In: "card", Note: msg})
	}
	var title string
	switch domain.CanonicalPlatform(platform) {
	case "lark":
		title = checkLarkCard(payload, bad)
	case "slack":
		title = checkSlackCard(payload, bad)
	default:
		bad(platform, domain.Msg("card.platform_note", platform))
	}
	if f := formatParam(in.Params, "format"); f != nil && len(ev) == 0 {
		text := CardText(payload)
		for _, s := range f.Slots {
			if !s.Required {
				continue
			}
			if s.ID == f.TitleSlot() {
				if title == "" {
					bad(s.Label, domain.Msg("card.missing_slot_note", s.Label))
				}
				continue
			}
			if !strings.Contains(text, s.Label) {
				bad(s.Label, domain.Msg("card.missing_slot_note", s.Label))
			}
		}
	}
	if len(ev) == 0 {
		return port.CheckResult{Pass: true}
	}
	return port.CheckResult{Evidence: ev, Suggestion: domain.Msg("card.fix")}
}

// checkLarkCard reports what is wrong with a Lark card and returns its
// header title.
func checkLarkCard(payload any, bad func(string, domain.Message)) string {
	m, ok := payload.(map[string]any)
	if !ok {
		bad("payload", domain.Msg("card.not_object_note"))
		return ""
	}
	raw, _ := json.Marshal(m)
	if len(raw) > larkMaxBytes {
		bad("payload", domain.Msg("card.too_big_note", len(raw)>>10, larkMaxBytes>>10))
	}
	var title string
	if h, _ := m["header"].(map[string]any); h != nil {
		if t, _ := h["title"].(map[string]any); t != nil {
			title, _ = t["content"].(string)
		}
	}
	if strings.TrimSpace(title) == "" {
		bad("header.title", domain.Msg("card.no_title_note"))
	}
	var elements []any
	if s, _ := m["schema"].(string); s == "2.0" {
		body, _ := m["body"].(map[string]any)
		elements, ok = body["elements"].([]any)
		if body == nil || !ok {
			bad("body.elements", domain.Msg("card.no_elements_note", "body.elements"))
			return title
		}
	} else {
		elements, ok = m["elements"].([]any)
		if !ok {
			bad("elements", domain.Msg("card.no_elements_note", "elements"))
			return title
		}
	}
	var walk func(list []any)
	walk = func(list []any) {
		for _, e := range list {
			em, _ := e.(map[string]any)
			tag, _ := em["tag"].(string)
			if !larkTags[tag] {
				bad(tag, domain.Msg("card.unknown_element_note", tag))
				continue
			}
			for _, key := range []string{"elements", "columns", "actions"} {
				if sub, ok := em[key].([]any); ok {
					walk(sub)
				}
			}
		}
	}
	walk(elements)
	return title
}

// checkSlackCard reports what is wrong with Slack blocks ({blocks: [...]}
// or the list itself) and returns the header text.
func checkSlackCard(payload any, bad func(string, domain.Message)) string {
	var blocks []any
	switch v := payload.(type) {
	case []any:
		blocks = v
	case map[string]any:
		blocks, _ = v["blocks"].([]any)
	}
	if blocks == nil {
		bad("blocks", domain.Msg("card.no_elements_note", "blocks"))
		return ""
	}
	if len(blocks) > slackMaxBlocks {
		bad("blocks", domain.Msg("card.too_many_blocks_note", len(blocks), slackMaxBlocks))
	}
	var title string
	for _, b := range blocks {
		bm, _ := b.(map[string]any)
		typ, _ := bm["type"].(string)
		if !slackBlocks[typ] {
			bad(typ, domain.Msg("card.unknown_element_note", typ))
			continue
		}
		text := blockText(bm["text"])
		switch typ {
		case "header":
			title = text
			if n := utf8.RuneCountInString(text); n > slackMaxHeader {
				bad(text, domain.Msg("card.text_too_long_note", "header", n, slackMaxHeader))
			}
		case "section":
			if n := utf8.RuneCountInString(text); n > slackMaxSection {
				bad(text, domain.Msg("card.text_too_long_note", "section", n, slackMaxSection))
			}
			if fields, _ := bm["fields"].([]any); len(fields) > slackMaxFields {
				bad("fields", domain.Msg("card.too_many_fields_note", len(fields), slackMaxFields))
			}
		}
	}
	return title
}

func blockText(v any) string {
	if m, ok := v.(map[string]any); ok {
		s, _ := m["text"].(string)
		return s
	}
	s, _ := v.(string)
	return s
}

// CardText is all the text in a card a person would read (Lark content
// and text, Slack text), joined by line breaks in document order, for the
// other checks.
func CardText(payload any) string {
	var out []string
	var walk func(v any)
	walk = func(v any) {
		switch t := v.(type) {
		case map[string]any:
			keys := make([]string, 0, len(t))
			for k := range t {
				keys = append(keys, k)
			}
			sort.Slice(keys, func(i, j int) bool {
				return cardKeyOrder(keys[i]) < cardKeyOrder(keys[j]) || cardKeyOrder(keys[i]) == cardKeyOrder(keys[j]) && keys[i] < keys[j]
			})
			for _, k := range keys {
				switch k {
				case "content", "text":
					if s, ok := t[k].(string); ok {
						if s = strings.TrimSpace(s); s != "" {
							out = append(out, s)
						}
						continue
					}
				case "url", "default_url", "image_key", "img_key", "action_id", "value", "type", "tag", "template", "schema":
					continue
				}
				walk(t[k])
			}
		case []any:
			for _, x := range t {
				walk(x)
			}
		}
	}
	walk(payload)
	return strings.Join(out, "\n")
}

// cardKeyOrder reads the header before the body.
func cardKeyOrder(k string) int {
	switch k {
	case "header":
		return 0
	case "text", "content", "title":
		return 1
	}
	return 2
}
