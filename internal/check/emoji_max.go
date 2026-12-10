package check

import (
	"unicode/utf8"

	"github.com/chenhg5/agent2human/internal/domain"

	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("emoji_max", emojiMax{}) }

// emojiMax limits the number of emoji. A sequence joined by ZWJ, with
// variation selectors or skin tones, or a regional-indicator flag pair
// counts as one.
type emojiMax struct{}

func (emojiMax) Name() string { return "emoji_max" }

func isEmoji(r rune) bool {
	switch {
	case r >= 0x1F300 && r <= 0x1FAFF, // pictographs, emoticons, transport, symbols & pictographs ext.
		r >= 0x1F000 && r <= 0x1F2FF, // mahjong, dominos, cards, enclosed
		r >= 0x2600 && r <= 0x27BF,   // misc symbols, dingbats
		r >= 0x2B00 && r <= 0x2BFF && (r == 0x2B50 || r == 0x2B55 || (r >= 0x2B05 && r <= 0x2B07) || (r >= 0x2B1B && r <= 0x2B1C)),
		r == 0x203C, r == 0x2049, r == 0x2122, r == 0x2139, r == 0x3030, r == 0x303D, r == 0x3297, r == 0x3299:
		return true
	}
	return false
}

func isEmojiModifier(r rune) bool {
	return r == 0x200D || r == 0xFE0F || r == 0xFE0E || (r >= 0x1F3FB && r <= 0x1F3FF) || (r >= 0xE0020 && r <= 0xE007F)
}

func (emojiMax) Check(in port.CheckInput) port.CheckResult {
	limit := intParam(in.Params, "value")
	var ev []port.Evidence
	s := in.Text
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if !isEmoji(r) && !(r >= 0x1F1E6 && r <= 0x1F1FF) {
			i += size
			continue
		}
		start := i
		i += size
		if r >= 0x1F1E6 && r <= 0x1F1FF { // flag: two regional indicators
			if r2, s2 := utf8.DecodeRuneInString(s[i:]); r2 >= 0x1F1E6 && r2 <= 0x1F1FF {
				i += s2
			}
		}
		// Absorb modifiers and ZWJ-joined emoji into one cluster.
		for i < len(s) {
			r2, s2 := utf8.DecodeRuneInString(s[i:])
			if isEmojiModifier(r2) {
				i += s2
				if r2 == 0x200D && i < len(s) {
					if r3, s3 := utf8.DecodeRuneInString(s[i:]); isEmoji(r3) {
						i += s3
					}
				}
				continue
			}
			break
		}
		ev = append(ev, evidenceAt(s, start, i))
	}
	if len(ev) <= limit {
		return port.CheckResult{Pass: true}
	}
	if limit == 0 {
		return port.CheckResult{Evidence: ev, Suggestion: domain.Msg("emoji.none", len(ev))}
	}
	return port.CheckResult{Evidence: ev, Suggestion: domain.Msg("emoji.max", limit, len(ev))}
}
