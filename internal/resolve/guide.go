package resolve

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
)

// GuideLine is one plain sentence of what to keep in mind when writing to
// someone, with where it comes from.
type GuideLine struct {
	Text string     `json:"text"`
	Why  []GuideWhy `json:"why"`
}

// GuideWhy is one source of a guide line: a rule, a setting (knob), the
// recipient's clearance, or the approval gate.
type GuideWhy struct {
	From   string `json:"from"` // the layer: global, role:boss, tag:VIP, contact:c_zhang, clearance, a2h
	RuleID string `json:"rule_id,omitempty"`
	Knob   string `json:"knob,omitempty"`
}

// Guide turns a brief into five to eight plain sentences in the brief's
// language, most specific first: how to address them, structure and
// length, tone, emoji, what needs the user's look first, what not to
// bring up, timing, then the person's own rules. It is deterministic.
func Guide(p *domain.Policy, b *Brief) []GuideLine {
	lang := i18n.ForBrief(b.Locale, b.Knobs["language"].Value)
	var out []GuideLine
	add := func(text string, why ...GuideWhy) {
		out = append(out, GuideLine{Text: capitalize(text), Why: why})
	}
	knob := func(path string) (any, GuideWhy, bool) {
		k, ok := b.Knobs[path]
		return k.Value, GuideWhy{From: k.From, Knob: path}, ok
	}
	ruleWhy := func(id string) []GuideWhy {
		for _, list := range [][]Item{b.Must, b.Should, b.Avoid} {
			for _, it := range list {
				if it.RuleID == id {
					return []GuideWhy{{From: it.From, RuleID: id}}
				}
			}
		}
		return nil
	}

	// 0. A signature asked for this message only.
	if c := b.Format.IdentityConfigured; c != nil {
		add(i18n.T(lang, "guide.identity_override", i18n.T(lang, "identity.name."+b.Format.Identity), i18n.T(lang, "identity.name."+c.Mode)),
			GuideWhy{From: "request", Knob: "identity.mode"})
	}

	// 1. Address.
	var names []string
	var nameWhy []GuideWhy
	for _, to := range b.To {
		if to.Honorific != "" && !to.Mention {
			names = append(names, to.Honorific)
			nameWhy = append(nameWhy, GuideWhy{From: "contact:" + to.ID, Knob: "honorific"})
		}
	}
	if len(names) > 0 {
		add(i18n.T(lang, "guide.address", i18n.List(lang, names)), nameWhy...)
	}

	// 2. Structure and length.
	var parts []string
	var why []GuideWhy
	if v, w, ok := knob("structure"); ok {
		parts = append(parts, i18n.T(lang, "guide.structure."+fmt.Sprint(v)))
		why = append(why, w)
		why = append(why, ruleWhy("conclusion_first")...)
	}
	if t := b.Format.Template; t != nil && t.LengthNote != "" {
		// A format's slots carry the length limits instead.
		parts = append(parts, t.LengthNote)
		why = append(why, GuideWhy{From: t.From, Knob: "format.template"})
	} else if v, w, ok := knob("length.max_lines"); ok {
		parts = append(parts, i18n.T(lang, "guide.max_lines", num(v)))
		why = append(why, w)
	} else if v, w, ok := knob("length.level"); ok {
		parts = append(parts, i18n.T(lang, "guide.length."+fmt.Sprint(v)))
		why = append(why, w)
	}
	if len(parts) > 0 {
		add(strings.Join(parts, i18n.T(lang, "guide.sep")), why...)
	}

	// 3. Tone and emoji.
	parts, why = nil, nil
	if v, w, ok := knob("formality"); ok {
		switch f := num(v); {
		case f >= 4:
			parts, why = append(parts, i18n.T(lang, "guide.formal")), append(why, w)
		case f <= 2:
			parts, why = append(parts, i18n.T(lang, "guide.casual")), append(why, w)
		}
	}
	if v, w, ok := knob("emoji"); ok {
		parts, why = append(parts, i18n.T(lang, "guide.emoji."+fmt.Sprint(v))), append(why, w)
	}
	if len(parts) > 0 {
		add(strings.Join(parts, i18n.T(lang, "guide.sep")), why...)
	}

	// 4. The user looks first.
	if b.Gate.Approval == "required" {
		var whys []GuideWhy
		for _, r := range b.Gate.Reasons {
			whys = append(whys, GuideWhy{From: r.From, RuleID: r.RuleID})
		}
		what := i18n.T(lang, "guide.gate.any")
		if len(b.To) > 0 && b.To[0].Kind == "chat" {
			what = i18n.T(lang, "guide.gate.group")
		}
		if b.Scenario.Name != "" && len(whys) > 0 && strings.HasPrefix(whys[0].From, "scenario:") {
			what = b.Scenario.Name
		}
		add(i18n.T(lang, "guide.gate", what), whys...)
	}

	// 5. What not to bring up.
	var topics []string
	var topicWhy []GuideWhy
	for _, w := range b.Disclosure.Withheld {
		topics = append(topics, w.Name)
	}
	if len(topics) > 0 {
		for _, c := range b.Checks {
			if c.Type == "disclosure" {
				topicWhy = append(topicWhy, GuideWhy{From: c.From, RuleID: c.RuleID})
			}
		}
	}
	for i := range p.Rules {
		r := &p.Rules[i]
		if r.Kind() == "no_topic" && inBrief(b, r.ID) && !strings.HasPrefix(r.Scope, "global") {
			topics = append(topics, strings.TrimSuffix(r.Statement, "。"))
			topicWhy = append(topicWhy, GuideWhy{From: r.Scope, RuleID: r.ID})
		}
	}
	if len(topics) > 0 {
		add(i18n.T(lang, "guide.no_topics", i18n.List(lang, topics)), topicWhy...)
	}

	// 6. Timing.
	if v, w, ok := knob("timing.quiet_hours"); ok {
		add(i18n.T(lang, "guide.quiet", v), w)
	}

	// 7. What this message is about, then their own rules: the person's,
	// then tags', groups' and roles'.
	kinds := []struct {
		kind string
		list []Item
	}{{"must", b.Must}, {"should", b.Should}, {"avoid", b.Avoid}}
	for _, layer := range []string{"scenario:", "contact:", "tag:", "group:", "role:"} {
		for _, k := range kinds {
			for _, it := range k.list {
				if len(out) >= 8 || !strings.HasPrefix(it.From, layer) || alreadySaid(out, it.RuleID) || isNoTopic(p, it.RuleID) || isApproval(b, it.RuleID) || saidByKnobs(p, it.RuleID) {
					continue
				}
				add(sentence(lang, k.kind, it.Text), GuideWhy{From: it.From, RuleID: it.RuleID})
			}
		}
	}

	// 8. Format, when the channel folds details.
	if len(out) < 8 && b.Format.Layout == "layered" {
		add(i18n.T(lang, "guide.layered"), GuideWhy{From: b.Knobs["format.layout"].From, Knob: "format.layout"})
	}
	if len(out) < 8 && domain.IsGhostwrite(b.Format.Identity) {
		add(i18n.T(lang, "guide.as_user"), GuideWhy{From: b.Knobs["identity.mode"].From, Knob: "identity.mode"})
	}

	// At least five: the general rules everyone gets.
	for _, k := range kinds {
		for _, it := range k.list {
			if len(out) >= 5 {
				break
			}
			if isDisclosure(p, it.RuleID) || alreadySaid(out, it.RuleID) || isNoTopic(p, it.RuleID) || isApproval(b, it.RuleID) || saidByKnobs(p, it.RuleID) {
				continue
			}
			add(sentence(lang, k.kind, it.Text), GuideWhy{From: it.From, RuleID: it.RuleID})
		}
	}
	if len(out) > 8 {
		out = out[:8]
	}
	return out
}

func inBrief(b *Brief, id string) bool {
	for _, list := range [][]Item{b.Must, b.Should, b.Avoid} {
		for _, it := range list {
			if it.RuleID == id {
				return true
			}
		}
	}
	return false
}

// saidByKnobs reports whether a rule only restates a setting a guide line
// already gives (no emoji, a line or character limit).
func saidByKnobs(p *domain.Policy, id string) bool {
	r := p.Rule(id)
	if r == nil || r.Check == nil {
		return false
	}
	switch r.Check["type"] {
	case "emoji_max", "max_lines", "max_chars":
		return true
	}
	return false
}

func isNoTopic(p *domain.Policy, id string) bool {
	r := p.Rule(id)
	return r != nil && r.Kind() == "no_topic"
}

func alreadySaid(lines []GuideLine, id string) bool {
	for _, l := range lines {
		for _, w := range l.Why {
			if w.RuleID == id {
				return true
			}
		}
	}
	return false
}

func isApproval(b *Brief, id string) bool {
	for _, r := range b.Gate.Reasons {
		if r.RuleID == id {
			return true
		}
	}
	return false
}

// sentence renders a rule as a plain sentence: must rules as they are,
// should rules as advice, avoid rules as something to stay away from.
func sentence(lang, kind, text string) string {
	return i18n.T(lang, "guide.rule."+kind, strings.TrimRight(text, "。."))
}

// capitalize starts a line with a capital letter: a part such as "no emoji"
// can stand alone when the parts before it are missing.
func capitalize(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 || !unicode.IsLower(r) {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

// isDisclosure reports whether the rule checks what the recipients may not
// know: the topics line already says what it means for them.
func isDisclosure(p *domain.Policy, id string) bool {
	r := p.Rule(id)
	return r != nil && r.Check != nil && r.Check["type"] == "disclosure"
}
