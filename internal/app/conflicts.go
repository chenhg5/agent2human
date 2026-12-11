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
	// permissiveZH are Chinese permissions as verb phrases: a bare 能 is
	// also in 功能, 可能, 能力, 性能, 智能, so it does not count alone.
	permissiveZH = []string{"可以", "允许", "能发", "能说", "能提", "能给", "能写", "能谈", "能告诉", "能直接", "能把", "可发", "可提", "可直接"}
	// permissiveEN are English permissions, matched as whole words (can,
	// not canary; may, not mayor; allowed, not allowance).
	permissiveEN = []string{"can", "may", "allowed", "allow", "ok to", "okay to", "permitted"}
	// negativeZH and negativeEN make a sentence a prohibition; a sentence
	// with any of them is never a permission ("不可以", "never paste").
	negativeZH = []string{"不", "别", "禁止", "勿", "没有", "无需"}
	negativeEN = []string{"never", "don't", "do not", "dont", "not", "no", "cannot", "can't", "mustn't", "must not", "avoid", "without"}
	quotedRE   = regexp.MustCompile(`[「“"']([^」”"']{1,40})[」”"']`)
)

// latinWords are the lowercase Latin words of a text, apostrophes kept.
func latinWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !(r < unicode.MaxASCII && (unicode.IsLetter(r) || r == '\'')) && r != '’'
	})
}

// mentionsWord: one of terms appears as whole words (a phrase of several
// words matches consecutive words).
func mentionsWord(text string, terms []string) bool {
	words := latinWords(strings.ReplaceAll(text, "’", "'"))
	for _, t := range terms {
		tw := latinWords(t)
		for i := 0; i+len(tw) <= len(words); i++ {
			match := len(tw) > 0
			for j := range tw {
				if words[i+j] != tw[j] {
					match = false
					break
				}
			}
			if match {
				return true
			}
		}
	}
	return false
}

// negated: the sentence contains a negation (不要, 别, never, don't, not).
func negated(text string) bool {
	return mentions(text, negativeZH) || mentionsWord(text, negativeEN)
}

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
		if w.ID == r.ID || !w.IsEnabled() || w.ID == r.ExceptionOf || domain.Contains(off, w.ID) {
			continue
		}
		var c MaybeConflict
		switch {
		case widerThanRule(p, w, r):
			c = related(p, w, r, lang, false)
		case sameLayer(p, w, r):
			// In the same layer neither rule is more specific, so a
			// permission or requirement against a restriction leaves the
			// agent stuck; a looser limit simply never applies.
			c = related(p, w, r, lang, true)
			if c.Reason != "" && !strings.HasPrefix(c.Reason, "looser_limit:") {
				c.Note = i18n.T(lang, "conflict.same_layer", w.Statement)
			}
		}
		if c.Reason != "" {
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

// related says how r conflicts with w. same: w is in r's own layer, where
// a permission in either rule counts against a prohibition in the other;
// from a wider layer only r's permission does (a narrower prohibition wins
// over a wider permission and is safe).
func related(p *domain.Policy, w, r *domain.Rule, lang string, same bool) MaybeConflict {
	// (c) Limits of the same check: only a looser new limit matters.
	tw, _, okw := limitOf(w)
	if tr, _, okr := limitOf(r); okw && okr && tr == tw {
		return looserLimit(p, w, r, lang)
	}
	// (a) A permission against a wider restriction on the same thing.
	if permits(r) && restricts(w) {
		if reason := sameSubject(p, w, r); reason != "" {
			return MaybeConflict{Reason: reason}
		}
	}
	// (b) A requirement or permission against a prohibition, over shared
	// words.
	if forbids(w) != forbids(r) && (requires(w) || requires(r) || permits(r) || (same && permits(w))) {
		if word := sharedWord(w.Statement, r.Statement, nameWords(p)); word != "" {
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

// permits: worded as a permission ("may", 可以, 能发) with no negation
// anywhere in it (不可以, 别, never).
func permits(r *domain.Rule) bool {
	return (mentions(r.Statement, permissiveZH) || mentionsWord(r.Statement, permissiveEN)) && !negated(r.Statement)
}

// forbids: avoid or no_topic, or a must or should worded as a prohibition.
func forbids(r *domain.Rule) bool {
	switch r.Kind() {
	case "avoid", "no_topic":
		return true
	case "must", "should":
		return negated(r.Statement)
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
// stopHan are function characters (的, 了, 给, 事, ...): a character pair
// with one of them is not a keyword ("板的", "的事", "给老").
const stopHan = "的了是在给和对把被让这那事个要不有就也都很能说会与及或我你他她它们时吗呢吧啊将从向以之而等其此该各每一两几多少些中里上下后前再还又才只"

// stopPairs are whole Chinese words that say how or to whom, not what:
// sharing them does not make two rules about the same thing.
var stopPairs = map[string]bool{"必须": true, "一定": true, "应该": true, "尽量": true, "可以": true, "务必": true, "总是": true,
	"消息": true, "内容": true, "对方": true, "老板": true, "用户": true, "联系": true, "回复": true, "使用": true, "提到": true}

// stopLatin are English words that say how or to whom, not what.
var stopLatin = map[string]bool{"the": true, "and": true, "for": true, "with": true, "about": true, "from": true, "into": true, "this": true,
	"that": true, "these": true, "those": true, "them": true, "they": true, "their": true, "you": true, "your": true, "our": true,
	"always": true, "must": true, "should": true, "any": true, "all": true, "some": true, "every": true, "each": true, "when": true,
	"message": true, "messages": true, "reply": true, "replies": true, "boss": true, "user": true, "users": true, "people": true,
	"person": true, "contact": true, "contacts": true, "recipient": true, "recipients": true, "someone": true, "anyone": true,
	"don": true, "doesn": true, "isn": true, "aren": true, "won": true, "please": true, "make": true, "sure": true, "use": true,
	"give": true, "send": true, "write": true, "mention": true, "include": true, "keep": true, "via": true, "than": true}

func keywords(text string) map[string]bool {
	out := map[string]bool{}
	low := strings.ToLower(text)
	for _, w := range append(append([]string{}, permissiveZH...), negativeZH...) {
		low = strings.ReplaceAll(low, w, " ")
	}
	stop := map[string]bool{}
	for _, w := range append(append([]string{}, permissiveEN...), negativeEN...) {
		stop[w] = true
	}
	var han []rune
	flush := func() {
		for i := 0; i+1 < len(han); i++ {
			pair := string(han[i : i+2])
			if !strings.ContainsAny(pair, stopHan) && !stopPairs[pair] {
				out[pair] = true
			}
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
		}, f); len(latin) >= 3 && !stop[latin] && !stopLatin[latin] {
			out[latin] = true
		}
	}
	return out
}

// nameWords are the words of people's and groups' names: whom a rule is
// about, not what it says.
func nameWords(p *domain.Policy) map[string]bool {
	out := map[string]bool{}
	for _, c := range p.Contacts {
		for w := range keywords(c.Name) {
			out[w] = true
		}
	}
	for _, g := range p.Groups {
		for w := range keywords(g.Name) {
			out[w] = true
		}
	}
	return out
}

func sharedWord(a, b string, skip map[string]bool) string {
	ka, kb := keywords(a), keywords(b)
	var shared []string
	for w := range ka {
		if kb[w] && !skip[w] {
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

// looserLimit reports r's limit when it is looser than w's limit of the
// same check. The note says where r will not take effect: everywhere when
// w covers every place r applies, otherwise only where w applies (a
// platform, an audience, a group chat).
func looserLimit(p *domain.Policy, w, r *domain.Rule, lang string) MaybeConflict {
	tw, vw, okw := limitOf(w)
	tr, vr, okr := limitOf(r)
	if !okw || !okr || tw != tr || vr <= vw {
		return MaybeConflict{}
	}
	c := MaybeConflict{Reason: "looser_limit:" + tr}
	if where, all := covers(p, w, r, lang); all {
		c.Note = i18n.T(lang, "conflict.looser_limit", w.Statement, vw)
	} else {
		c.Note = i18n.T(lang, "conflict.looser_limit_in", spaced(lang, where), w.Statement, vw)
	}
	return c
}

// whoLayers are layers about the person written to: a wider one of these
// applies wherever a narrower one for that person does. Other layers
// (platform, audience, group, scenario, locale) depend on where and why a
// message is written.
var whoLayers = []string{"role", "tag", "familiarity", "attr", "contact"}

// covers reports whether w applies everywhere r does: the same layer,
// global, or a person layer wider than r's person layer. Otherwise it
// names the place w is tied to.
func covers(p *domain.Policy, w, r *domain.Rule, lang string) (string, bool) {
	rs := p.RuleScopes(r)
	allWho := len(rs) > 0
	for _, s := range rs {
		t, _, _ := strings.Cut(s, ":")
		allWho = allWho && domain.Contains(whoLayers, t)
	}
	where := ""
	for _, s := range p.RuleScopes(w) {
		t, _, _ := strings.Cut(s, ":")
		if s == "global" || domain.Contains(rs, s) || (allWho && domain.Contains(whoLayers, t)) {
			return "", true
		}
		if where == "" {
			where = sourceOf(p, s, lang).Name
		}
	}
	return where, false
}

// sameLayer reports whether w and r hang on the same layer.
func sameLayer(p *domain.Policy, w, r *domain.Rule) bool {
	rs := p.RuleScopes(r)
	for _, s := range p.RuleScopes(w) {
		if domain.Contains(rs, s) {
			return true
		}
	}
	return false
}

// spaced pads a name set inside Chinese text with spaces where it begins
// or ends with a Latin letter or digit ("在 mastodon 上", not
// "在mastodon上"). Other languages get the name as is.
func spaced(lang, name string) string {
	if i18n.Lang(lang) != i18n.ZH || name == "" {
		return name
	}
	latin := func(r rune) bool { return r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) }
	rs := []rune(name)
	if latin(rs[0]) {
		name = " " + name
	}
	if latin(rs[len(rs)-1]) {
		name += " "
	}
	return name
}
