package domain

import (
	"fmt"
	"strings"
)

// Identity kinds a contact can have.
const (
	KindPhone       = "phone"
	KindEmail       = "email"
	KindLarkOpenID  = "lark_open_id"
	KindLarkUnionID = "lark_union_id"
	KindSlackUserID = "slack_user_id"
)

// IdentityKinds lists every supported identity kind.
var IdentityKinds = []string{KindPhone, KindEmail, KindLarkOpenID, KindLarkUnionID, KindSlackUserID}

// Identity is one platform identity of a contact. In YAML and on the
// command line it is written "kind:value", e.g. "phone:+8613800000000".
type Identity struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// String renders the identity as "kind:value".
func (i Identity) String() string { return i.Kind + ":" + i.Value }

// ParseIdentity parses and normalizes "kind:value".
func ParseIdentity(s string) (Identity, error) {
	kind, value, ok := strings.Cut(strings.TrimSpace(s), ":")
	if !ok {
		return Identity{}, fmt.Errorf("identity %q must be kind:value, e.g. phone:+8613800000000; kinds: %s", s, strings.Join(IdentityKinds, ", "))
	}
	return NormalizeIdentity(kind, value)
}

// NormalizeIdentity validates kind and returns value in canonical form:
// phone numbers as E.164, emails lower-cased, Slack IDs upper-cased.
func NormalizeIdentity(kind, value string) (Identity, error) {
	kind = strings.TrimSpace(strings.ToLower(kind))
	value = strings.TrimSpace(value)
	if value == "" {
		return Identity{}, fmt.Errorf("identity %s: empty value", kind)
	}
	var err error
	switch kind {
	case KindPhone:
		value, err = NormalizePhone(value)
	case KindEmail:
		value, err = normalizeEmail(value)
	case KindLarkOpenID, KindLarkUnionID:
		if strings.ContainsAny(value, " \t\n") {
			err = fmt.Errorf("%s must not contain spaces", kind)
		}
	case KindSlackUserID:
		value = strings.ToUpper(value)
		if strings.ContainsAny(value, " \t\n") {
			err = fmt.Errorf("%s must not contain spaces", kind)
		}
	default:
		return Identity{}, fmt.Errorf("unknown identity kind %q; use one of %s", kind, strings.Join(IdentityKinds, ", "))
	}
	if err != nil {
		return Identity{}, err
	}
	return Identity{Kind: kind, Value: value}, nil
}

// NormalizePhone converts a phone number to E.164 (+<country><number>).
// Spaces, dashes, dots and parentheses are dropped; a leading 00 becomes +.
// A number without a country code is accepted only if it is an 11-digit
// mainland China mobile number (1xxxxxxxxxx), which gets +86.
func NormalizePhone(s string) (string, error) {
	var b strings.Builder
	for i, r := range strings.TrimSpace(s) {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' && i == 0:
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '.' || r == '(' || r == ')':
		default:
			return "", fmt.Errorf("phone %q: unexpected character %q", s, r)
		}
	}
	n := b.String()
	switch {
	case strings.HasPrefix(n, "+"):
	case strings.HasPrefix(n, "00"):
		n = "+" + n[2:]
	case len(n) == 11 && n[0] == '1':
		n = "+86" + n
	default:
		return "", fmt.Errorf("phone %q: add the country code, e.g. +86 or +1", s)
	}
	digits := n[1:]
	if len(digits) < 8 || len(digits) > 15 || digits[0] == '0' {
		return "", fmt.Errorf("phone %q: not a valid E.164 number (8-15 digits, no leading 0 after +)", s)
	}
	return n, nil
}

func normalizeEmail(s string) (string, error) {
	s = strings.ToLower(s)
	local, domain, ok := strings.Cut(s, "@")
	if !ok || local == "" || domain == "" || strings.Contains(domain, "@") || !strings.Contains(domain, ".") || strings.ContainsAny(s, " \t") {
		return "", fmt.Errorf("email %q is not a valid address", s)
	}
	return s, nil
}

// MarshalYAML writes the identity as "kind:value".
func (i Identity) MarshalYAML() (any, error) { return i.String(), nil }

// UnmarshalYAML reads "kind:value" (or a {kind, value} mapping, as JSON
// exports write it) without normalizing; Validate normalizes so that
// problems are reported with their field path.
func (i *Identity) UnmarshalYAML(unmarshal func(any) error) error {
	var s string
	if err := unmarshal(&s); err != nil {
		var m struct{ Kind, Value string }
		if unmarshal(&m) != nil {
			return err
		}
		*i = Identity{Kind: m.Kind, Value: m.Value}
		return nil
	}
	kind, value, _ := strings.Cut(s, ":")
	*i = Identity{Kind: kind, Value: value}
	return nil
}
