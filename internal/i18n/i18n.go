// Package i18n renders user-facing messages (domain.Message) in zh or en.
// Templates use fmt verbs; a []string argument is rendered as a quoted
// list in the language's style (「a」、「b」 or "a", "b"). It is a pure
// core package: no I/O.
package i18n

import (
	"fmt"
	"sort"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
)

// Languages a2h renders.
const (
	ZH = "zh"
	EN = "en"
)

// Default is used when the language is unknown or "mixed".
const Default = ZH

// Lang normalizes a language knob value to zh or en.
func Lang(v any) string {
	if s, _ := v.(string); s == EN {
		return EN
	}
	return Default
}

// ForBrief picks the output language from a brief's locale (en-US → en,
// zh-CN → zh), falling back to its language knob for other locales.
func ForBrief(locale string, language any) string {
	l, _, _ := strings.Cut(strings.ToLower(locale), "-")
	switch l {
	case EN, ZH:
		return l
	}
	return Lang(language)
}

// T renders key in lang. A missing key renders as "[missing:<key>]" so a
// test can catch it.
func T(lang, key string, args ...any) string {
	lang = Lang(lang)
	tmpl, ok := catalog[lang][key]
	if !ok {
		return "[missing:" + key + "]"
	}
	if len(args) == 0 {
		return tmpl
	}
	formatted := make([]any, len(args))
	for i, a := range args {
		formatted[i] = format(lang, a)
	}
	return fmt.Sprintf(tmpl, formatted...)
}

// Has reports whether lang has a template for key.
func Has(lang, key string) bool {
	_, ok := catalog[Lang(lang)][key]
	return ok
}

// Render renders a domain.Message.
func Render(lang string, m domain.Message) string {
	if m.IsZero() {
		return ""
	}
	return T(lang, m.Key, m.Args...)
}

func format(lang string, a any) any {
	switch v := a.(type) {
	case []string:
		return List(lang, v)
	case domain.Message:
		return Render(lang, v)
	case domain.MessageList:
		parts := make([]string, len(v))
		for i, m := range v {
			parts[i] = Render(lang, m)
		}
		if Lang(lang) == EN {
			return strings.Join(parts, ", ")
		}
		return strings.Join(parts, "、")
	}
	return a
}

// List quotes and joins items in the language's style.
func List(lang string, items []string) string {
	q := make([]string, len(items))
	for i, s := range items {
		if Lang(lang) == EN {
			q[i] = `"` + s + `"`
		} else {
			q[i] = "「" + s + "」"
		}
	}
	if Lang(lang) == EN {
		return strings.Join(q, ", ")
	}
	return strings.Join(q, "、")
}

// Keys lists every key of a language, sorted (for tests).
func Keys(lang string) []string {
	var out []string
	for k := range catalog[Lang(lang)] {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
