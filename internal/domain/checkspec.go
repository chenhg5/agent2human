package domain

import (
	"fmt"
	"regexp"
	"sort"
)

// CheckTypes are the programmatic checkers available in M0 and the params
// each one takes. The checkers themselves live in internal/check (T5).
var CheckTypes = map[string]map[string]string{
	"max_chars": {"value": "int"},
	// title_max_chars limits the draft's title (its optional title field),
	// e.g. a platform's title limit.
	"title_max_chars":   {"value": "int"},
	"max_lines":         {"value": "int"},
	"forbid_terms":      {"terms": "strings"},
	"require_any":       {"terms": "strings"},
	"regex_forbid":      {"patterns": "regexes"},
	"emoji_max":         {"value": "int"},
	"question_max":      {"value": "int"},
	"mention_max":       {"value": "int"},
	"link_domain_allow": {"domains": "strings"},
	"commitment_terms":  {"terms": "strings?", "negations": "locale_strings?"},
	"secret_patterns":   {"patterns": "regexes?"},
	"language_is":       {"value": "language"},
	// disclosure checks what the recipients may not know: a rule declares
	// it bare ({type: disclosure}) and the brief fills in the recipients'
	// clearance and the policy's sensitivity categories.
	"disclosure": {"clearance": "clearance?", "categories": "categories?", "recipient": "text?", "via": "text?", "negations": "locale_strings?"},
	// no_agent_denial: a draft never denies being an agent or claims to be
	// the user in person (the default packs' no_denying_agent rule).
	"no_agent_denial": {},
	// no_insults: no insults, belittling or swearing; reported speech and
	// technical terms pass (the default packs' no_insults rule).
	"no_insults": {},
	// agent_style: markdown, numbered lists or stock agent phrases (the
	// default packs' as_user_no_agent_style rule, for ghostwriting).
	"agent_style": {},
	// contact_names: the draft names a contact from the address book (names
	// filled in by the brief: names and aliases). The default public_post
	// pack's public_no_names rule.
	"contact_names": {"names": "strings?"},
	// internal_links: a link that is not a public web page (other schemes,
	// IPs, one-word or intranet hosts, Lark/Feishu documents). The default
	// public_post pack's public_no_internal_links rule.
	"internal_links": {},
	// ghostwrite_risk: a rule with it asks for approval (never blocks) when
	// a ghostwritten draft brings bad news, pushes back, apologizes, asks for
	// a decision, makes a commitment or touches money, personnel or a
	// sensitivity category (the default packs' as_user_high_risk rule).
	// categories is filled in by the brief; scenarios (before v0.11) is
	// read and ignored.
	"ghostwrite_risk": {"scenarios": "strings?", "categories": "categories?"},
	// voice_match is added by a2h to ghostwriting (as_user) briefs as a
	// hint that never changes the verdict.
	// The user's corrections add replaced ("A=>B": they changed A into B),
	// dropped (openings or closings they removed) and user_avg_chars (the
	// average length of their own, much shorter versions).
	"voice_match": {"avg_chars": "int?", "emoji": "text?", "address": "text?", "replaced": "strings?", "dropped": "strings?", "user_avg_chars": "int?"},
	// format_slots is added by a2h when a layer picks a message format
	// (format.template): format is the definition; the draft's slots and
	// what the draft gave (mode: slots | text | card) are filled in by the
	// draft check.
	"format_slots": {"format": "object?", "slots": "object?", "mode": "text?"},
	// card_valid checks a card the agent wrote itself (draft card): its
	// structure for lark or slack, and with a format, that the required
	// slots are in it; ghostwrite marks a card sent in the user's voice.
	"card_valid": {"card": "object?", "format": "object?", "ghostwrite": "bool?"},
}

// CheckTypeNames returns the checker names, sorted.
func CheckTypeNames() []string {
	names := make([]string, 0, len(CheckTypes))
	for n := range CheckTypes {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// ValidateCheckSpec checks a rule's check spec: a known type and the params
// that type needs, with no unknown params.
func ValidateCheckSpec(path string, spec map[string]any) []Problem {
	var ps []Problem
	add := func(p, format string, args ...any) { ps = append(ps, Problem{p, fmt.Sprintf(format, args...)}) }
	typ, _ := spec["type"].(string)
	params, ok := CheckTypes[typ]
	if !ok {
		add(path+".type", "unknown check type %q; use one of %v", spec["type"], CheckTypeNames())
		return ps
	}
	for k := range spec {
		if _, known := params[k]; !known && k != "type" {
			add(path+"."+k, "unknown param for %s", typ)
		}
	}
	for name, kind := range params {
		v, present := spec[name]
		optional := kind[len(kind)-1] == '?'
		if optional {
			kind = kind[:len(kind)-1]
		}
		if !present {
			if !optional {
				add(path+"."+name, "is required for %s", typ)
			}
			continue
		}
		p := path + "." + name
		switch kind {
		case "int":
			n, ok := asInt(v)
			if !ok || n < 0 {
				add(p, "must be a whole number >= 0")
			}
		case "clearance":
			if s, _ := v.(string); !Contains(ClearanceLevels, s) {
				add(p, "must be one of %v", ClearanceLevels)
			}
		case "text":
			if s, ok := v.(string); !ok || s == "" {
				add(p, "must be a non-empty string")
			}
		case "categories":
			list, ok := v.([]any)
			if !ok {
				add(p, "must be a list of {id, name, level, terms}")
				continue
			}
			for i, item := range list {
				m, _ := item.(map[string]any)
				terms, tok := asStrings(m["terms"])
				if id, _ := m["id"].(string); id == "" || !tok || len(terms) == 0 {
					add(fmt.Sprintf("%s[%d]", p, i), "needs id, name, level and terms")
				}
			}
		case "language":
			if s, _ := v.(string); s != "zh" && s != "en" {
				add(p, "must be zh or en")
			}
		case "locale_strings":
			m, ok := v.(map[string]any)
			if !ok || len(m) == 0 {
				add(p, "must map locales or languages (zh, en, en-US) to lists of strings")
				continue
			}
			for tag, list := range m {
				if !ValidLocale(tag) {
					add(p+"."+tag, "is not a locale or language tag (zh, en, en-US)")
				}
				if l, ok := asStrings(list); !ok || len(l) == 0 {
					add(p+"."+tag, "must be a non-empty list of strings")
				}
			}
		case "object":
			if _, ok := v.(map[string]any); !ok {
				add(p, "must be an object")
			}
		case "bool":
			if _, ok := v.(bool); !ok {
				add(p, "must be true or false")
			}
		case "strings", "regexes":
			list, ok := asStrings(v)
			if !ok || len(list) == 0 {
				add(p, "must be a non-empty list of strings")
				continue
			}
			if kind == "regexes" {
				for i, s := range list {
					if _, err := regexp.Compile(s); err != nil {
						add(fmt.Sprintf("%s[%d]", p, i), "invalid regular expression: %v", err)
					}
				}
			}
		}
	}
	return ps
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), n == float64(int(n))
	}
	return 0, false
}

func asStrings(v any) ([]string, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		s, ok := item.(string)
		if !ok || s == "" {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}
