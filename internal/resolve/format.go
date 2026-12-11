package resolve

import (
	"encoding/json"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
)

const DetailsLimitRule = "format_details_max_lines"

type MessageFormat struct {
	Layout          string `json:"layout"`
	MaxLines        int    `json:"max_lines,omitempty"`
	MaxChars        int    `json:"max_chars,omitempty"`
	DetailsMaxLines int    `json:"details_max_lines,omitempty"`
	Identity        string `json:"identity"`
	// IdentityFrom is "request" when the signature was asked for this
	// message only; IdentityConfigured is then what the settings give.
	IdentityFrom       string              `json:"identity_from,omitempty"`
	IdentityConfigured *IdentityRef        `json:"identity_configured,omitempty"`
	Footer             string              `json:"footer"`
	Capabilities       domain.Capabilities `json:"capabilities"`
	Advice             string              `json:"advice"`
	// Template is the message format the layers picked (format.template):
	// write the draft in its slots. Null when none applies; TemplateNote
	// says why when one was picked but does not apply (writing in the
	// user's voice).
	Template     *TemplateView `json:"template"`
	TemplateNote string        `json:"template_note,omitempty"`
}

// TemplateView is a message format as the brief shows it.
type TemplateView struct {
	ID    string     `json:"id"`
	Name  string     `json:"name"`
	From  string     `json:"from"` // the layer that picked it
	Slots []SlotView `json:"slots"`
	How   string     `json:"how"`
	Look  []string   `json:"looks,omitempty"` // platforms with a card look
	// LengthNote says that the length knobs (length.max_lines,
	// length.max_chars) give way to the slots' own limits; empty when no
	// length knob applies.
	LengthNote string `json:"length_note,omitempty"`
}

// SlotView is one slot of a format.
type SlotView struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Kind     string `json:"kind"`
	Required bool   `json:"required"`
	MaxChars int    `json:"max_chars,omitempty"`
	MaxItems int    `json:"max_items,omitempty"`
}

// FormatRuleID is the check a2h adds for a picked message format.
const FormatRuleID = "format_slots"

// messageTemplate fills in the picked message format and its check. Messages
// written in the user's voice never use one: a person types plain text.
func messageTemplate(b *Brief, p *domain.Policy, untightened []Check) {
	k := b.Knobs["format.template"]
	id, _ := k.Value.(string)
	if id == "" {
		return
	}
	lang := i18n.ForBrief(b.Locale, b.Knobs["language"].Value)
	f := p.Format(id)
	if f == nil {
		return
	}
	if domain.IsGhostwrite(b.Format.Identity) {
		b.Format.TemplateNote = i18n.T(lang, "format.template_as_user", f.Name)
		return
	}
	v := &TemplateView{ID: f.ID, Name: f.Name, From: k.From, Slots: []SlotView{}, How: i18n.T(lang, "format.how", f.Name)}
	for _, s := range f.Slots {
		v.Slots = append(v.Slots, SlotView{ID: s.ID, Label: s.Label, Kind: s.Kind, Required: s.Required, MaxChars: s.MaxChars, MaxItems: s.MaxItems})
	}
	for _, pl := range domain.LookPlatforms {
		if f.Look[pl] != nil {
			v.Look = append(v.Look, pl)
		}
	}
	// With a format, length is the slots' business: the length knobs no
	// longer check the joined text (a labelled weekly report never fits a
	// three-line limit). Rules that name max_chars or max_lines still check
	// the text as shown.
	var kept []Check
	var yielded []string
	for _, c := range untightened {
		if c.RuleID == "knob:length.max_lines" || c.RuleID == "knob:length.max_chars" {
			yielded = append(yielded, strings.TrimPrefix(c.RuleID, "knob:"))
			continue
		}
		kept = append(kept, c)
	}
	if len(yielded) > 0 {
		b.Checks = tightenChecks(kept)
		b.Format.MaxLines, b.Format.MaxChars = 0, 0
		for _, c := range b.Checks {
			limit := int(num(c.Params["value"]))
			if c.Type == "max_lines" && (b.Format.MaxLines == 0 || limit < b.Format.MaxLines) {
				b.Format.MaxLines = limit
			}
			if c.Type == "max_chars" && (b.Format.MaxChars == 0 || limit < b.Format.MaxChars) {
				b.Format.MaxChars = limit
			}
		}
		v.LengthNote = i18n.T(lang, "format.length_yields", strings.Join(yielded, ", "))
	}
	b.Format.Template = v
	b.Checks = append(b.Checks, Check{RuleID: FormatRuleID, Type: "format_slots", Strength: "should", From: k.From,
		Params: map[string]any{"format": formatMap(f)}})
}

// formatMap is a format definition as plain JSON values, for check params.
func formatMap(f *domain.FormatDef) map[string]any {
	raw, _ := json.Marshal(f)
	var m map[string]any
	json.Unmarshal(raw, &m)
	return m
}

func messageFormat(b *Brief, channel *domain.PlatformLayer) MessageFormat {
	lang := i18n.ForBrief(b.Locale, b.Knobs["language"].Value)
	layout, _ := b.Knobs["format.layout"].Value.(string)
	footer, hasFooter := b.Knobs["identity.footer"].Value.(string)
	if !hasFooter {
		footer = i18n.T(lang, "format.footer")
	}
	mode, _ := b.Knobs["identity.mode"].Value.(string)
	if mode == "" {
		mode = "agent"
	}
	if domain.IsGhostwrite(mode) {
		footer = ""
	}
	f := MessageFormat{Layout: layout, Identity: mode, Footer: footer,
		DetailsMaxLines: int(num(b.Knobs["format.details_max_lines"].Value))}
	if f.Layout == "" {
		f.Layout = "plain"
	}
	f.Advice = i18n.T(lang, "format."+f.Layout)
	if channel != nil {
		f.Capabilities = domain.ChannelCapabilities(channel.Name)
	}
	if domain.IsGhostwrite(mode) {
		// Written as the user types: plain text, no lists, bold, cards or
		// folded details, whatever the channel can do.
		f.Layout, f.DetailsMaxLines = "plain", 0
		f.Capabilities.Card, f.Capabilities.Collapsible, f.Capabilities.Markdown, f.Capabilities.Footer = false, false, false, false
		f.Advice = i18n.T(lang, "format.as_user")
	}
	for _, c := range b.Checks {
		limit := int(num(c.Params["value"]))
		if c.Type == "max_lines" && (f.MaxLines == 0 || limit < f.MaxLines) {
			f.MaxLines = limit
		}
		if c.Type == "max_chars" && (f.MaxChars == 0 || limit < f.MaxChars) {
			f.MaxChars = limit
		}
	}
	return f
}
