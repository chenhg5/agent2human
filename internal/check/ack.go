package check

import (
	"sort"
	"strings"
	"unicode"

	"github.com/chenhg5/agent2human/internal/i18n"
)

// AckInput is what AckOnly looks at.
type AckInput struct {
	Text       string
	Lang       string   // zh or en
	Words      []string // acknowledgement words; nil uses i18n.AckWords(Lang)
	Honorifics []string // how the recipients are addressed (张总, Dana)
	Promise    bool     // a promise word was found (commitment_terms failed)
}

// AckOnly reports whether a reply is a bare acknowledgement ("好的张总",
// "收到～", "Thanks!", "Got it"): after dropping punctuation, symbols and
// emoji it consists only of acknowledgement words, honorifics and
// particles, with at least one acknowledgement word; it has no digits and
// no date or time words, no promise word, and at most 12 Chinese
// characters or 6 English words. It is a hint, not a verdict.
func AckOnly(in AckInput) bool {
	if in.Promise {
		return false
	}
	lower := strings.ToLower(in.Text)
	han, words := 0, 0
	var b strings.Builder
	inWord := false
	for _, r := range lower {
		switch {
		case unicode.IsDigit(r):
			return false
		case unicode.Is(unicode.Han, r):
			han++
			b.WriteRune(r)
			inWord = false
		case unicode.IsLetter(r) || r == '\'' || r == '’':
			if !inWord {
				words++
				b.WriteRune(' ')
			}
			if r != '\'' && r != '’' {
				b.WriteRune(r)
			}
			inWord = true
		default:
			if inWord {
				b.WriteRune(' ')
			}
			inWord = false
		}
	}
	if han > 12 || words > 6 || han+words == 0 {
		return false
	}
	core := b.String()
	for _, lang := range []string{"zh", "en"} {
		for _, t := range i18n.TimeWords(lang) {
			if containsWord(core, t) {
				return false
			}
		}
	}
	ack := in.Words
	if ack == nil {
		ack = append(i18n.AckWords("zh"), i18n.AckWords("en")...)
	}
	fill := append(i18n.AckParticles("zh"), i18n.AckParticles("en")...)
	for _, h := range in.Honorifics {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			fill = append(fill, h)
		}
	}
	return consume(strings.Join(strings.Fields(core), ""), squash(ack), squash(fill))
}

// squash drops spaces ("got it" → "gotit") and sorts longest first, so a
// greedy match prefers "好嘞" over "好".
func squash(list []string) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		if s = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), " ", ""); s != "" {
			out = append(out, s)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
}

// consume reports whether s splits fully into acknowledgement words and
// fillers, with at least one acknowledgement word.
func consume(s string, ack, fill []string) bool {
	var try func(rest string, seen bool) bool
	try = func(rest string, seen bool) bool {
		if rest == "" {
			return seen
		}
		for _, a := range ack {
			if strings.HasPrefix(rest, a) && try(rest[len(a):], true) {
				return true
			}
		}
		for _, f := range fill {
			if strings.HasPrefix(rest, f) && try(rest[len(f):], seen) {
				return true
			}
		}
		return false
	}
	return try(s, false)
}

// containsWord reports whether core (words separated by spaces, Han runs
// together) contains term: Han terms as substrings, others as whole words.
func containsWord(core, term string) bool {
	for _, r := range term {
		if unicode.Is(unicode.Han, r) {
			return strings.Contains(core, term)
		}
	}
	for _, w := range strings.Fields(core) {
		if w == term {
			return true
		}
	}
	return false
}
