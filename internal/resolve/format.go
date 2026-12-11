package resolve

import (
	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
)

const DetailsLimitRule = "format_details_max_lines"

type MessageFormat struct {
	Layout          string              `json:"layout"`
	MaxLines        int                 `json:"max_lines,omitempty"`
	MaxChars        int                 `json:"max_chars,omitempty"`
	DetailsMaxLines int                 `json:"details_max_lines,omitempty"`
	Identity        string              `json:"identity"`
	Footer          string              `json:"footer"`
	Capabilities    domain.Capabilities `json:"capabilities"`
	Advice          string              `json:"advice"`
}

func messageFormat(b *Brief, channel *domain.Channel) MessageFormat {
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
		f.Capabilities = domain.ChannelCapabilities(channel.ID)
		if channel.Capabilities != nil {
			f.Capabilities = *channel.Capabilities
		}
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
