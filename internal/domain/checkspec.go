package domain

import (
	"fmt"
	"regexp"
	"sort"
)

// CheckTypes are the programmatic checkers available in M0 and the params
// each one takes. The checkers themselves live in internal/check (T5).
var CheckTypes = map[string]map[string]string{
	"max_chars":         {"value": "int"},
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
