package resolve

import (
	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
)

// VoiceInput is how the user writes, for ghostwriting: observed statistics
// (overall and per contact) and the example sentences the user chose.
type VoiceInput struct {
	Overall    *domain.UserStyle
	PerContact map[string]*domain.UserStyle
	Examples   []domain.StyleExample
}

// Voice tells the agent how the user writes; present only when the brief
// ghostwrites (identity.mode as_user).
type Voice struct {
	For         string            `json:"for,omitempty"` // the contact whose own style is used
	AvgChars    int               `json:"avg_chars,omitempty"`
	P90Chars    int               `json:"p90_chars,omitempty"`
	Punctuation string            `json:"punctuation,omitempty"`
	Emoji       string            `json:"emoji,omitempty"`
	EmojiCommon []string          `json:"emoji_common,omitempty"`
	Openings    []string          `json:"openings,omitempty"`
	Closings    []string          `json:"closings,omitempty"`
	Phrases     []string          `json:"phrases,omitempty"`
	Address     string            `json:"address,omitempty"`
	Examples    []VoiceExample    `json:"examples"`
	Sources     map[string]string `json:"sources"` // field → overall | contact:<id> | examples
	Advice      string            `json:"advice"`
}

// VoiceExample is one sentence the user chose.
type VoiceExample struct {
	Text   string `json:"text"`
	Source string `json:"source"` // overall | contact:<id>
}

// VoiceRuleID is the hint check of ghostwriting briefs.
const VoiceRuleID = "voice_match"

// GhostwriteRuleID marks approvals ghostwriting requires.
const GhostwriteRuleID = "as_user_high_risk"

// HighRiskScenarios need the user's approval when ghostwritten.
var HighRiskScenarios = []string{"bad_news", "push_back", "apologize", "request_decision"}

// ghostwrite adds the voice section, its hint check and the approvals
// ghostwriting needs, when the brief's identity is as_user.
func ghostwrite(b *Brief, in Input) {
	if b.Format.Identity != "as_user" {
		return
	}
	lang := i18n.ForBrief(b.Locale, b.Knobs["language"].Value)
	// The contact's own style counts when exactly one person is addressed.
	person := ""
	for _, r := range b.To {
		if r.Via == "" && r.Kind == "" {
			if person != "" {
				person = ""
				break
			}
			person = r.ID
		}
	}
	v := &Voice{Examples: []VoiceExample{}, Sources: map[string]string{}, Advice: i18n.T(lang, "voice.advice")}
	var own *domain.UserStyle
	if in.Voice != nil {
		own = in.Voice.PerContact[person]
		st, src := domain.MergeStyle(in.Voice.Overall, own)
		if st != nil {
			v.AvgChars, v.P90Chars, v.Punctuation, v.Emoji, v.EmojiCommon = st.AvgChars, st.P90Chars, st.Punctuation, st.Emoji, st.EmojiCommon
			v.Openings, v.Closings, v.Phrases, v.Address = st.Openings, st.Closings, st.Phrases, st.Address
		}
		for f, s := range src {
			if s == "contact" {
				s = "contact:" + person
			}
			v.Sources[f] = s
		}
		for _, e := range in.Voice.Examples {
			switch {
			case e.Contact == "":
				v.Examples = append(v.Examples, VoiceExample{Text: e.Text, Source: "overall"})
			case e.Contact == person:
				v.Examples = append(v.Examples, VoiceExample{Text: e.Text, Source: "contact:" + person})
			}
		}
	}
	if own != nil {
		v.For = person
	}
	b.Voice = v
	params := map[string]any{}
	if v.AvgChars > 0 {
		params["avg_chars"] = v.AvgChars
	}
	if v.Emoji != "" {
		params["emoji"] = v.Emoji
	}
	if v.Address != "" {
		params["address"] = v.Address
	}
	if len(params) > 0 {
		b.Checks = append(b.Checks, Check{RuleID: VoiceRuleID, Type: "voice_match", Params: params, Strength: "hint", From: "a2h"})
	}
	if domain.Contains(HighRiskScenarios, b.Scenario.ID) {
		b.Gate.Approval = "required"
		b.Gate.Reasons = append(b.Gate.Reasons, GateReason{RuleID: GhostwriteRuleID, Text: i18n.T(lang, "ghostwrite.scenario", b.Scenario.ID), From: "identity:as_user"})
	}
}
