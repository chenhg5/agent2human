package app

import (
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/chenhg5/agent2human/internal/domain"
)

// MaybeConflict is a wider rule, still on in a rule's layer, that looks
// related to it. It is a hint for the user (should the wider rule be
// turned off here?); nothing is blocked.
type MaybeConflict struct {
	RuleID string `json:"rule_id"`
	Text   string `json:"text"`
	Reason string `json:"reason"` // same_check:<type> | quoted_terms:<term> | sensitivity:<id> | opposite_kind:<word>
}

// checkTopics are words that tie a sentence to a program check, so a rule
// written in words relates to a rule checked by program.
var checkTopics = map[string][]string{
	"secret_patterns":   {"密码", "密钥", "口令", "令牌", "凭证", "token", "password", "passcode", "secret", "credential", "api key"},
	"commitment_terms":  {"承诺", "保证", "答应", "guarantee", "promise", "commit"},
	"emoji_max":         {"表情", "emoji"},
	"link_domain_allow": {"链接", "网址", "link", "url"},
	"disclosure":        {"敏感", "保密", "机密", "confidential", "sensitive"},
}

var (
	permissiveWords = []string{"可以", "允许", "能发", "能说", "可发", "can", "may", "allowed", "allow", "ok to"}
	negativeWords   = []string{"不", "别", "禁止", "勿", "never", "don't", "do not", "no ", "not "}
	quotedRE        = regexp.MustCompile(`[「“"']([^」”"']{1,40})[」”"']`)
)

// maybeConflicts lists the wider rules still on in r's layer that look
// related to r, deterministically: the same program check (or a check
// the text is about), overlapping quoted words, the same sensitivity
// category, or opposite kinds over the same words.
func maybeConflicts(p *domain.Policy, r *domain.Rule) []MaybeConflict {
	out := []MaybeConflict{}
	var off []string
	if list, err := layerDisables(p, r.Scope); err == nil {
		off = *list
	}
	for i := range p.Rules {
		w := &p.Rules[i]
		if w.ID == r.ID || !w.IsEnabled() || w.ID == r.ExceptionOf || domain.Contains(off, w.ID) || !widerThanRule(p, w, r) {
			continue
		}
		if reason := related(p, w, r); reason != "" {
			out = append(out, MaybeConflict{RuleID: w.ID, Text: w.Statement, Reason: reason})
		}
	}
	return out
}

func related(p *domain.Policy, a, b *domain.Rule) string {
	ta, tb := checksOf(a), checksOf(b)
	for _, t := range ta {
		if domain.Contains(tb, t) {
			return "same_check:" + t
		}
	}
	qa, qb := quoted(a.Statement), quoted(b.Statement)
	for _, q := range qa {
		for _, q2 := range qb {
			if strings.Contains(q, q2) || strings.Contains(q2, q) {
				return "quoted_terms:" + q2
			}
		}
	}
	for _, c := range p.Sensitivity {
		if mentions(a.Statement, c.Terms) && mentions(b.Statement, c.Terms) {
			return "sensitivity:" + c.ID
		}
	}
	if w := sharedWord(a.Statement, b.Statement); w != "" && opposite(a, b) {
		return "opposite_kind:" + w
	}
	return ""
}

// checksOf is the check a rule has and the checks its text is about.
func checksOf(r *domain.Rule) []string {
	var out []string
	if r.Check != nil {
		if t, _ := r.Check["type"].(string); t != "" {
			out = append(out, t)
		}
	}
	for t, words := range checkTopics {
		if mentions(r.Statement, words) && !domain.Contains(out, t) {
			out = append(out, t)
		}
	}
	sort.Strings(out)
	return out
}

func mentions(text string, terms []string) bool {
	low := strings.ToLower(text)
	for _, t := range terms {
		if t != "" && strings.Contains(low, strings.ToLower(t)) {
			return true
		}
	}
	return false
}

func quoted(text string) []string {
	var out []string
	for _, m := range quotedRE.FindAllStringSubmatch(text, -1) {
		out = append(out, strings.ToLower(strings.TrimSpace(m[1])))
	}
	return out
}

// opposite reports whether one rule forbids (avoid, no_topic, or a must
// worded as a prohibition) and the other permits.
func opposite(a, b *domain.Rule) bool {
	forbids := func(r *domain.Rule) bool {
		k := r.Kind()
		return k == "avoid" || k == "no_topic" || (k == "must" && mentions(r.Statement, negativeWords))
	}
	permits := func(r *domain.Rule) bool { return mentions(r.Statement, permissiveWords) }
	return forbids(a) && permits(b) || forbids(b) && permits(a)
}

// keywords are the words of a text: Chinese character pairs and Latin
// words of three letters or more, without the permissive and negative
// words themselves.
func keywords(text string) map[string]bool {
	out := map[string]bool{}
	low := strings.ToLower(text)
	for _, w := range append(append([]string{}, permissiveWords...), negativeWords...) {
		low = strings.ReplaceAll(low, w, " ")
	}
	var han []rune
	flush := func() {
		for i := 0; i+1 < len(han); i++ {
			out[string(han[i:i+2])] = true
		}
		han = han[:0]
	}
	for _, f := range strings.FieldsFunc(low, func(r rune) bool { return !unicode.Is(unicode.Han, r) && !unicode.IsLetter(r) }) {
		for _, r := range f {
			if unicode.Is(unicode.Han, r) {
				han = append(han, r)
			} else {
				flush()
			}
		}
		flush()
		if latin := strings.Map(func(r rune) rune {
			if unicode.Is(unicode.Han, r) {
				return -1
			}
			return r
		}, f); len(latin) >= 3 {
			out[latin] = true
		}
	}
	return out
}

func sharedWord(a, b string) string {
	ka, kb := keywords(a), keywords(b)
	var shared []string
	for w := range ka {
		if kb[w] {
			shared = append(shared, w)
		}
	}
	sort.Strings(shared)
	if len(shared) == 0 {
		return ""
	}
	return shared[0]
}

// widerThanRule reports whether w hangs on a layer wider than one of r's.
func widerThanRule(p *domain.Policy, w, r *domain.Rule) bool {
	for _, s := range p.RuleScopes(r) {
		if p.RuleWider(w, s) {
			return true
		}
	}
	return false
}
