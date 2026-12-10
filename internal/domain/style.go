package domain

import (
	"fmt"
	"unicode/utf8"
)

// Limits on observed style: short phrases only, never a message.
const (
	MaxStylePhraseRunes = 10 // an opening, closing, catchphrase or form of address
	MaxStylePhrases     = 10 // per list
)

// Limits on example sentences the user chose as typical of them.
const (
	MaxStyleExampleRunes      = 50
	MaxStyleExamplesOverall   = 10
	MaxStyleExamplesPerPerson = 5
)

// StyleExample is a sentence the user picked as "this is how I write",
// overall (Contact empty) or to one person. Kept on this machine only.
type StyleExample struct {
	ID        string `json:"id"` // se_0001
	Contact   string `json:"contact,omitempty"`
	Text      string `json:"text"`
	CreatedAt string `json:"created_at"`
}

// Punctuation and emoji habits.
var (
	StylePunctuation = []string{"none", "light", "standard"}
	StyleEmoji       = []string{"never", "sometimes", "often"}
)

// UserStyle is statistics of how the user writes, overall or to one
// person, collected by the agent during setup from the user's own sent
// messages. It holds counts and short phrases, never message text.
type UserStyle struct {
	Messages    int      `json:"messages"`              // how many sent messages the statistics come from
	AvgChars    int      `json:"avg_chars,omitempty"`   // average length in characters
	P90Chars    int      `json:"p90_chars,omitempty"`   // 90% of messages are at most this long
	Punctuation string   `json:"punctuation,omitempty"` // none | light | standard
	Emoji       string   `json:"emoji,omitempty"`       // never | sometimes | often
	EmojiCommon []string `json:"emoji_common,omitempty"`
	Openings    []string `json:"openings,omitempty"` // e.g. 在吗, Hi
	Closings    []string `json:"closings,omitempty"` // e.g. 辛苦了, thanks
	Phrases     []string `json:"phrases,omitempty"`  // catchphrases
	Address     string   `json:"address,omitempty"`  // per person: how the user addresses them, e.g. 王总
}

// ValidateUserStyle checks style statistics under path.
func ValidateUserStyle(path string, s *UserStyle) []Problem {
	if s == nil {
		return nil
	}
	var ps []Problem
	add := func(p, format string, args ...any) { ps = append(ps, Problem{p, fmt.Sprintf(format, args...)}) }
	if s.Messages < 0 || s.AvgChars < 0 || s.P90Chars < 0 {
		add(path, "counts must be >= 0")
	}
	if s.Punctuation != "" && !Contains(StylePunctuation, s.Punctuation) {
		add(path+".punctuation", "must be one of %v", StylePunctuation)
	}
	if s.Emoji != "" && !Contains(StyleEmoji, s.Emoji) {
		add(path+".emoji", "must be one of %v", StyleEmoji)
	}
	for _, l := range []struct {
		name string
		list []string
	}{{"emoji_common", s.EmojiCommon}, {"openings", s.Openings}, {"closings", s.Closings}, {"phrases", s.Phrases}} {
		name, list := l.name, l.list
		if len(list) > MaxStylePhrases {
			add(path+"."+name, "at most %d entries", MaxStylePhrases)
		}
		for i, v := range list {
			if utf8.RuneCountInString(v) > MaxStylePhraseRunes {
				add(fmt.Sprintf("%s.%s[%d]", path, name, i), "longer than %d characters: a short phrase, never a message", MaxStylePhraseRunes)
			}
		}
	}
	if utf8.RuneCountInString(s.Address) > MaxStylePhraseRunes {
		add(path+".address", "longer than %d characters", MaxStylePhraseRunes)
	}
	return ps
}

// MergeStyle combines the overall style with the style towards one
// person: a field the person's style sets wins. sources names, per field,
// "contact" or "overall".
func MergeStyle(overall, person *UserStyle) (*UserStyle, map[string]string) {
	if overall == nil && person == nil {
		return nil, nil
	}
	out, src := &UserStyle{}, map[string]string{}
	pick := func(field string, set func(*UserStyle) bool) {
		switch {
		case person != nil && set(person):
			src[field] = "contact"
		case overall != nil && set(overall):
			src[field] = "overall"
		}
	}
	from := func(field string) *UserStyle {
		if src[field] == "contact" {
			return person
		}
		return overall
	}
	pick("length", func(s *UserStyle) bool { return s.AvgChars > 0 })
	pick("punctuation", func(s *UserStyle) bool { return s.Punctuation != "" })
	pick("emoji", func(s *UserStyle) bool { return s.Emoji != "" })
	pick("openings", func(s *UserStyle) bool { return len(s.Openings) > 0 })
	pick("closings", func(s *UserStyle) bool { return len(s.Closings) > 0 })
	pick("phrases", func(s *UserStyle) bool { return len(s.Phrases) > 0 })
	pick("address", func(s *UserStyle) bool { return s.Address != "" })
	if s := from("length"); src["length"] != "" {
		out.Messages, out.AvgChars, out.P90Chars = s.Messages, s.AvgChars, s.P90Chars
	}
	if s := from("punctuation"); src["punctuation"] != "" {
		out.Punctuation = s.Punctuation
	}
	if s := from("emoji"); src["emoji"] != "" {
		out.Emoji, out.EmojiCommon = s.Emoji, s.EmojiCommon
	}
	if s := from("openings"); src["openings"] != "" {
		out.Openings = s.Openings
	}
	if s := from("closings"); src["closings"] != "" {
		out.Closings = s.Closings
	}
	if s := from("phrases"); src["phrases"] != "" {
		out.Phrases = s.Phrases
	}
	if src["address"] == "contact" { // an address is never overall
		out.Address = person.Address
	} else {
		delete(src, "address")
	}
	return out, src
}
