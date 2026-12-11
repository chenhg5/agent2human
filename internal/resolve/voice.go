package resolve

import (
	"unicode/utf8"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
)

// VoiceInput is how the user writes, for ghostwriting: observed statistics
// (overall and per contact) and the example sentences the user chose.
type VoiceInput struct {
	Overall    *domain.UserStyle
	PerContact map[string]*domain.UserStyle
	Examples   []domain.StyleExample
	// Corrections are the user's voice corrections for the one recipient
	// (a contact or a group), newest first; content corrections are left
	// out by the caller.
	Corrections []domain.VoiceCorrection
}

// Voice tells the agent how the user writes; present only when the brief
// ghostwrites (identity.mode as_user).
type Voice struct {
	For         string         `json:"for,omitempty"` // the contact whose own style is used
	AvgChars    int            `json:"avg_chars,omitempty"`
	P90Chars    int            `json:"p90_chars,omitempty"`
	Punctuation string         `json:"punctuation,omitempty"`
	Emoji       string         `json:"emoji,omitempty"`
	EmojiCommon []string       `json:"emoji_common,omitempty"`
	Openings    []string       `json:"openings,omitempty"`
	Closings    []string       `json:"closings,omitempty"`
	Phrases     []string       `json:"phrases,omitempty"`
	Address     string         `json:"address,omitempty"`
	Examples    []VoiceExample `json:"examples"`
	// Corrections are the user's latest rewrites of what an agent wrote to
	// this recipient: write the way they went.
	Corrections []VoiceCorrectionView `json:"corrections,omitempty"`
	Sources     map[string]string     `json:"sources"` // field → overall | contact:<id> | examples
	Advice      string                `json:"advice"`
}

// VoiceCorrectionView is one rewrite: what the agent wrote, what the user
// would say, and why.
type VoiceCorrectionView struct {
	Original string `json:"original"`
	Text     string `json:"text"`
	Reason   string `json:"reason,omitempty"`
	Note     string `json:"note,omitempty"`
	When     string `json:"when"`
}

// Corrections in a brief: the latest few, within a total length.
const (
	maxBriefCorrections     = 5
	maxBriefCorrectionRunes = 1500
	// minHabit is how often a habit must show before the check hints at it.
	minHabit = 2
)

// VoiceExample is one sentence the user chose.
type VoiceExample struct {
	Text   string `json:"text"`
	Source string `json:"source"` // overall | contact:<id>
}

// VoiceRuleID is the hint check of ghostwriting briefs.
const VoiceRuleID = "voice_match"

// GhostwriteRuleID is the default packs' rule asking for approval of risky
// ghostwritten messages (a rule like any other).
const GhostwriteRuleID = "as_user_high_risk"

// ghostwrite adds the voice section, its hint check and the approvals
// ghostwriting needs, when the brief's identity is as_user.
func ghostwrite(b *Brief, in Input) {
	if !domain.IsGhostwrite(b.Format.Identity) {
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
		// What the user wrote to this person first, then their examples
		// for everyone.
		for _, e := range in.Voice.Examples {
			if person != "" && e.Contact == person {
				v.Examples = append(v.Examples, VoiceExample{Text: e.Text, Source: "contact:" + person})
			}
		}
		for _, e := range in.Voice.Examples {
			if e.Contact == "" {
				v.Examples = append(v.Examples, VoiceExample{Text: e.Text, Source: "overall"})
			}
		}
	}
	if own != nil {
		v.For = person
	}
	var replaced, dropped []string
	userAvg := 0
	if in.Voice != nil {
		total := 0
		for _, c := range in.Voice.Corrections {
			if c.Kind == "content" {
				continue
			}
			n := utf8.RuneCountInString(c.Original) + utf8.RuneCountInString(c.Text) + utf8.RuneCountInString(c.Note)
			if len(v.Corrections) == maxBriefCorrections || total+n > maxBriefCorrectionRunes {
				break
			}
			total += n
			v.Corrections = append(v.Corrections, VoiceCorrectionView{Original: c.Original, Text: c.Text, Reason: c.Reason, Note: c.Note, When: c.CreatedAt})
		}
		for _, pt := range domain.VoicePatterns(in.Voice.Corrections) {
			switch {
			case pt.Count < minHabit && pt.Kind != "shorter":
			case pt.Kind == "address":
				replaced = append(replaced, pt.From+"=>"+pt.To)
			case pt.Kind == "drop_opening" || pt.Kind == "drop_closing":
				dropped = append(dropped, pt.From)
			case pt.Kind == "shorter" && pt.Count >= minHabit:
				userAvg = pt.UserAvg
			}
		}
	}
	b.Voice = v
	params := map[string]any{}
	if len(replaced) > 0 {
		params["replaced"] = replaced
	}
	if len(dropped) > 0 {
		params["dropped"] = dropped
	}
	if userAvg > 0 {
		params["user_avg_chars"] = userAvg
	}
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
}
