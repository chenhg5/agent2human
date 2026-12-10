package domain

import (
	"regexp"
	"strings"
)

var localeRE = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z]{4})?(-([A-Za-z]{2}|[0-9]{3}))?$`)

// ValidLocale reports whether tag is a BCP 47 language tag of the form
// language[-Script][-REGION], e.g. zh-CN, en-US, zh-Hant-TW, ja.
func ValidLocale(tag string) bool { return localeRE.MatchString(tag) }

// CanonicalLocale writes a locale in canonical case: language lower case,
// script title case, region upper case (zh-cn → zh-CN). Invalid tags are
// returned unchanged so validation can report them.
func CanonicalLocale(tag string) string {
	tag = strings.ReplaceAll(strings.TrimSpace(tag), "_", "-")
	if !ValidLocale(tag) {
		return tag
	}
	parts := strings.Split(tag, "-")
	parts[0] = strings.ToLower(parts[0])
	for i := 1; i < len(parts); i++ {
		switch len(parts[i]) {
		case 4:
			parts[i] = strings.ToUpper(parts[i][:1]) + strings.ToLower(parts[i][1:])
		default:
			parts[i] = strings.ToUpper(parts[i])
		}
	}
	return strings.Join(parts, "-")
}

// LocaleLanguage is the language subtag of a locale: en-US → en.
func LocaleLanguage(tag string) string {
	lang, _, _ := strings.Cut(tag, "-")
	return strings.ToLower(lang)
}

// DefaultLocaleFor maps a language knob value to a default locale.
func DefaultLocaleFor(language string) string {
	switch language {
	case "en":
		return "en-US"
	case "zh", "mixed", "":
		return "zh-CN"
	}
	return language
}

// EffectiveLocale is the locale of a contact: its own, else the policy
// default, else one derived from the global language knob.
func (p *Policy) EffectiveLocale(c *Contact) string {
	if c != nil && c.Locale != "" {
		return c.Locale
	}
	if p.Locale != "" {
		return p.Locale
	}
	lang := ""
	if p.Knobs != nil && p.Knobs.Language != nil {
		lang = *p.Knobs.Language
	}
	return DefaultLocaleFor(lang)
}
