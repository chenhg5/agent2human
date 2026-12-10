package domain

import "strings"

// Sensitive reports whether an identity kind holds personal contact data
// that is masked by default (phone numbers and emails).
func Sensitive(kind string) bool { return kind == KindPhone || kind == KindEmail }

// MaskValue masks a sensitive identity value; other kinds are returned as
// is. A kind written platform.field (lark.open_id) is masked by MaskField.
//
//	phone +8613800000000      → +86138****0000
//	email zhang@example.com   → z***@example.com
func MaskValue(kind, value string) string {
	switch kind {
	case KindPhone:
		if len(value) < 10 {
			return strings.Repeat("*", len(value))
		}
		return value[:len(value)-8] + "****" + value[len(value)-4:]
	case KindEmail:
		local, domain, ok := strings.Cut(value, "@")
		if !ok || local == "" {
			return "***"
		}
		return local[:1] + "***@" + domain
	}
	if platform, field, ok := strings.Cut(kind, "."); ok {
		return MaskField(platform, field, value)
	}
	return value
}
