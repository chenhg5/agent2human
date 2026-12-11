package app

import (
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
)

// MaybeConflict is a wider rule, still on in a rule's layer, that looks
// related to it. It is a hint for the user (should the wider rule be
// turned off here?); nothing is blocked.
type MaybeConflict struct {
	RuleID string `json:"rule_id"`
	Text   string `json:"text"`
	Reason string `json:"reason"` // same_check:<type> | quoted_terms:<term> | sensitivity:<id> | opposite_kind:<word> | looser_limit:<type>
	// Note explains a looser limit: the new rule will not take effect
	// because the wider one is stricter.
	Note string `json:"note,omitempty"`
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
	permissiveWords = []string{"可以", "允许", "能发", "能说", "可发", "能", "can", "may", "allowed", "allow", "ok to"}
	// notPermissive are negated permissions: "不可以" forbids.
	notPermissive = []string{"不可以", "不允许", "不能", "不得", "不可", "cannot", "can't", "can not", "may not", "not allowed", "not ok"}
	negativeWords = []string{"不", "别", "禁止", "勿", "never", "don't", "do not", "no ", "not "}
	quotedRE      = regexp.MustCompile(`[「“"']([^」”"']{1,40})[」”"']`)
)

// maybeConflicts lists the wider rules still on in r's layer that may
// really conflict with r, deterministically. Two restrictions pointing the
// same way (two limits, two prohibitions) are never reported: they add up.
// Reported are (a) r is worded as a permission ("may", 可以) and touches
// what a wider restriction covers (the same program check, quoted words or
// sensitivity category); (b) the kinds point opposite ways (a requirement
// against a prohibition) over shared words; (c) r's numeric limit is looser
// than a wider limit of the same check, so the smaller one wins and r will
// not take effect.
func maybeConflicts(p *domain.Policy, r *domain.Rule) []MaybeConflict {
	out := []MaybeConflict{}
	var off []string
	if list, err := layerDisables(p, r.Scope); err == nil {
		off = *list
	}
	lang := policyLang(p)
	for i := range p.Rules {
		w := &p.Rules[i]
		if w.ID == r.ID || !w.IsEnabled() || w.ID == r.ExceptionOf || domain.Contains(off, w.ID) || !widerThanRule(p, w, r) {
			continue
		}
		if c := related(p, w, r, lang); c.Reason != "" {
			c.RuleID, c.Text = w.ID, w.Statement
			out = append(out, c)
		}
	}
	return out
}

// limitChecks are the checks whose limits combine by taking the smallest.
var limitChecks = []string{"max_chars", "max_lines", "emoji_max", "question_max", "mention_max", "title_max_chars"}

var (
	charsRE = regexp.MustCompile(`(\d+)\s*(个字|字|characters|chars)`)
	linesRE = regexp.MustCompile(`(\d+)\s*(行|lines)`)
)

// limitOf is a rule's numeric limit: its check's value, or a number of
// characters or lines its text names ("可以写到 2000 字").
func limitOf(r *domain.Rule) (string, int, bool) {
	if r.Check != nil {
		t, _ := r.Check["type"].(string)
		if domain.Contains(limitChecks, t) {
			switch v := r.Check["value"].(type) {
			case int:
				return t, v, true
			case float64:
				return t, int(v), true
			}
		}
	}
	for _, x := range []struct {
		re *regexp.Regexp
		t  string
	}{{charsRE, "max_chars"}, {linesRE, "max_lines"}} {
		if m := x.re.FindStringSubmatch(strings.ToLower(r.Statement)); m != nil {
			n := 0
			for _, c := range m[1] {
				n = n*10 + int(c-'0')
			}
			return x.t, n, true
		}
	}
	return "", 0, false
}

func related(p *domain.Policy, w, r *domain.Rule, lang string) MaybeConflict {
	// (c) Limits of the same check: only a looser new limit matters.
	if tw, vw, okw := limitOf(w); okw {
		if tr, vr, okr := limitOf(r); okr && tr == tw {
			if vr > vw {
				return MaybeConflict{Reason: "looser_limit:" + tr, Note: i18n.T(lang, "conflict.looser_limit", w.Statement, vw)}
			}
			return MaybeConflict{}
		}
	}
	// (a) A permission against a wider restriction on the same thing.
	if permits(r) && restricts(w) {
		if reason := sameSubject(p, w, r); reason != "" {
			return MaybeConflict{Reason: reason}
		}
	}
	// (b) A requirement against a prohibition, over shared words.
	if forbids(w) != forbids(r) && (requires(w) || requires(r)) {
		if word := sharedWord(w.Statement, r.Statement); word != "" {
			return MaybeConflict{Reason: "opposite_kind:" + word}
		}
	}
	return MaybeConflict{}
}

// sameSubject says what two rules both cover: the same program check (or a
// check their text is about), overlapping quoted words, or the same
// sensitivity category.
func sameSubject(p *domain.Policy, a, b *domain.Rule) string {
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
	return ""
}

// permits: worded as a permission ("may", 可以), not a negated one (不可以).
func permits(r *domain.Rule) bool {
	return mentions(r.Statement, permissiveWords) && !mentions(r.Statement, notPermissive)
}

// forbids: avoid or no_topic, or a must or should worded as a prohibition.
func forbids(r *domain.Rule) bool {
	switch r.Kind() {
	case "avoid", "no_topic":
		return true
	case "must", "should":
		return mentions(r.Statement, negativeWords) && !permits(r)
	}
	return false
}

// requires: a must or should that asks for something (not a prohibition,
// not a permission).
func requires(r *domain.Rule) bool {
	k := r.Kind()
	return (k == "must" || k == "should") && !forbids(r) && !permits(r)
}

// restricts: a rule that limits what may be written (a prohibition, a
// program check, or a rule for the user's approval).
func restricts(r *domain.Rule) bool {
	return forbids(r) || r.Check != nil || r.Kind() == "approve" || r.Kind() == "must"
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
