package domain

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// RuleKinds are what a person picks when writing a rule, instead of
// strength, category and enforcement.
var RuleKinds = []string{"must", "should", "avoid", "no_topic", "approve"}

// Kind returns the rule's kind: approve for approval rules, no_topic for
// taboo rules, else its strength.
func (r *Rule) Kind() string {
	switch {
	case r.Has("approval"):
		return "approve"
	case r.Category == "taboo":
		return "no_topic"
	}
	return r.Strength
}

// CanTurnOff reports whether a person's or a narrower layer's
// disable_rules can turn the rule off: every rule can.
func (r *Rule) CanTurnOff() bool { return true }

// TurnOffNeedsConfirm reports whether turning the rule off for someone
// needs the user's explicit confirmation: must, no_topic and approve rules.
func (r *Rule) TurnOffNeedsConfirm() bool {
	switch r.Kind() {
	case "must", "no_topic", "approve":
		return true
	}
	return false
}

// ApplyKind sets the rule's strength, category, enforcement and
// overridable for kind and text, and adds a programmatic check when the
// text names one (see InferCheck). A category other than taboo and
// approval is kept when the kind allows it.
func (r *Rule) ApplyKind(kind, text string) error {
	if !Contains(RuleKinds, kind) {
		return fmt.Errorf("kind must be one of %s, got %q", strings.Join(RuleKinds, ", "), kind)
	}
	keep := r.Category
	if keep == "" || keep == "taboo" || keep == "approval" {
		keep = "content"
	}
	r.Statement = strings.TrimSpace(text)
	r.Check = nil
	r.CheckExplicit = false
	switch kind {
	case "approve":
		r.Strength, r.Category, r.Enforcement = "must", "approval", []string{"guide", "approval"}
	case "no_topic":
		r.Strength, r.Category, r.Enforcement = "must", "taboo", []string{"guide", "judge"}
	default:
		r.Strength, r.Category, r.Enforcement = kind, keep, []string{"guide", "judge"}
	}
	over := r.Strength != "must"
	r.Overridable = &over
	if kind != "approve" {
		if typ, params := InferCheck(kind, r.Statement); typ != "" {
			r.Check = map[string]any{"type": typ}
			for k, v := range params {
				r.Check[k] = v
			}
			r.Enforcement = []string{"guide", "check"}
			if kind == "no_topic" {
				r.Enforcement = append(r.Enforcement, "judge")
			}
		}
	}
	return nil
}

var (
	quotedRE   = regexp.MustCompile(`[“「『"]([^”」』"]{1,30})[”」』"]`)
	maxLinesRE = regexp.MustCompile(`(?i)(?:最多|不超过|at most|no more than|max(?:imum)?)\s*(\d{1,3})\s*(?:行|lines?)`)
	maxCharsRE = regexp.MustCompile(`(?i)(?:最多|不超过|at most|no more than|max(?:imum)?)\s*(\d{1,5})\s*(?:个字|字|characters?|chars?)`)
	noEmojiRE  = regexp.MustCompile(`(?i)(?:不用|不要用|不要|别用|不能用|禁用|no|never use|don't use|do not use|without)\s*(?:任何)?\s*(?:表情|emoji)`)
)

// InferCheck finds a check that a2h can run by program in a rule's text:
// a line or character limit ("at most 3 lines", "最多 200 字"), no emoji
// ("不用表情"), or, for avoid and no_topic rules, words in quotes
// (`Never say "guarantee"`). It returns "" when there is none.
func InferCheck(kind, text string) (string, map[string]any) {
	if m := maxLinesRE.FindStringSubmatch(text); m != nil && kind != "no_topic" {
		n, _ := strconv.Atoi(m[1])
		if n > 0 {
			return "max_lines", map[string]any{"value": n}
		}
	}
	if m := maxCharsRE.FindStringSubmatch(text); m != nil && kind != "no_topic" {
		n, _ := strconv.Atoi(m[1])
		if n > 0 {
			return "max_chars", map[string]any{"value": n}
		}
	}
	if noEmojiRE.MatchString(text) && kind != "no_topic" {
		return "emoji_max", map[string]any{"value": 0}
	}
	if kind == "avoid" || kind == "no_topic" || kind == "must" {
		var terms []string
		for _, m := range quotedRE.FindAllStringSubmatch(text, -1) {
			if t := strings.TrimSpace(m[1]); t != "" && !Contains(terms, t) {
				terms = append(terms, t)
			}
		}
		if len(terms) > 0 && (kind != "must" || negative(text)) {
			return "forbid_terms", map[string]any{"terms": toAny(terms)}
		}
	}
	return "", nil
}

// negative reports whether a must rule forbids something ("不要说", "never say").
func negative(text string) bool {
	t := strings.ToLower(text)
	for _, w := range []string{"不要", "不能", "别", "禁止", "不许", "不得", "never", "don't", "do not", "avoid"} {
		if strings.Contains(t, w) {
			return true
		}
	}
	return false
}

func toAny(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

// NormalizeStatement folds a rule text for duplicate detection: trimmed,
// lower case, runs of spaces as one, trailing punctuation dropped.
func NormalizeStatement(s string) string {
	s = strings.ToLower(strings.Join(strings.Fields(s), " "))
	return strings.TrimRight(s, "。.!！;；")
}
