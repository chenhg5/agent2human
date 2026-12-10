package domain

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Account is a contact's account on one platform. Platform fields are either
// identifier fields (open_id, wxid, email, ...) or descriptive fields (name,
// remark, ...); see IsIDField. Label tells apart several accounts on the same
// platform; Primary marks the platform to use by default.
//
// In YAML and JSON an account is one flat mapping:
//
//	{platform: wechat, label: work, primary: true, wxid: wxid_x, remark: 张总}
type Account struct {
	Platform string
	Label    string
	Primary  bool
	Fields   map[string]string
}

// AccountRef names one identifier field value: lark.open_id=ou_x.
type AccountRef struct {
	Platform string `json:"platform"`
	Field    string `json:"field"`
	Value    string `json:"value"`
}

// String renders the reference as platform.field=value.
func (r AccountRef) String() string { return r.Platform + "." + r.Field + "=" + r.Value }

// Key identifies an account within a contact: platform, or platform/label.
func (a Account) Key() string {
	if a.Label == "" {
		return a.Platform
	}
	return a.Platform + "/" + a.Label
}

// FieldNames returns the account's field names, identifier fields first,
// each group sorted.
func (a Account) FieldNames() []string {
	names := make([]string, 0, len(a.Fields))
	for k := range a.Fields {
		names = append(names, k)
	}
	sort.Slice(names, func(i, j int) bool {
		ii, ij := IsIDField(a.Platform, names[i]), IsIDField(a.Platform, names[j])
		if ii != ij {
			return ii
		}
		return names[i] < names[j]
	})
	return names
}

// IDRefs returns the account's identifier field values.
func (a Account) IDRefs() []AccountRef {
	var out []AccountRef
	for _, k := range a.FieldNames() {
		if IsIDField(a.Platform, k) {
			out = append(out, AccountRef{a.Platform, k, a.Fields[k]})
		}
	}
	return out
}

// Clone deep-copies the account.
func (a Account) Clone() Account {
	out := a
	out.Fields = make(map[string]string, len(a.Fields))
	for k, v := range a.Fields {
		out.Fields[k] = v
	}
	return out
}

// NormalizeAccount canonicalizes the platform (feishu → lark), trims every
// field, normalizes identifier fields (email lower-cased, phone E.164, Slack
// IDs upper-cased) and drops empty fields. Errors name the field but never
// repeat its value.
func NormalizeAccount(a Account) (Account, error) {
	out := Account{Platform: CanonicalPlatform(a.Platform), Label: strings.TrimSpace(a.Label), Primary: a.Primary, Fields: map[string]string{}}
	if out.Platform == "" {
		return out, fmt.Errorf("platform is required; known platforms: %s", strings.Join(PlatformIDs(), ", "))
	}
	if !platformRE.MatchString(out.Platform) {
		return out, fmt.Errorf("platform %q must be lowercase letters, digits and _ and start with a letter", out.Platform)
	}
	for k, v := range a.Fields {
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if !fieldRE.MatchString(k) {
			return out, fmt.Errorf("field %q must be lowercase letters, digits and _ and start with a letter", k)
		}
		if Contains(accountKeys, k) {
			return out, fmt.Errorf("%q is not a platform field", k)
		}
		if v == "" {
			continue
		}
		if IsIDField(out.Platform, k) {
			n, err := normalizeIDField(out.Platform, k, v)
			if err != nil {
				return out, fmt.Errorf("%s.%s: %v", out.Platform, k, err)
			}
			v = n
		}
		out.Fields[k] = v
	}
	if len(out.Fields) == 0 {
		return out, fmt.Errorf("account on %s has no fields; give at least one, e.g. name or an ID", out.Platform)
	}
	return out, nil
}

func normalizeIDField(platform, field, v string) (string, error) {
	switch field {
	case "email":
		return normalizeEmail(v)
	case "phone":
		return NormalizePhone(v)
	}
	if strings.ContainsAny(v, " \t\n") {
		return "", fmt.Errorf("must not contain spaces")
	}
	if platform == "slack" && (field == "user_id" || field == "channel_id") {
		v = strings.ToUpper(v)
	}
	return v, nil
}

// ParseAccountRef parses "platform.field=value" (lark.open_id=ou_x) and
// normalizes the value. The field must be an identifier field.
func ParseAccountRef(s string) (AccountRef, error) {
	key, value, ok := strings.Cut(strings.TrimSpace(s), "=")
	platform, field, ok2 := strings.Cut(key, ".")
	if !ok || !ok2 || platform == "" || field == "" || strings.TrimSpace(value) == "" {
		return AccountRef{}, fmt.Errorf("an account reference is platform.field=value, e.g. lark.open_id=ou_xxx or wechat.wxid=wxid_xxx")
	}
	platform, field = CanonicalPlatform(platform), strings.ToLower(strings.TrimSpace(field))
	if !IsIDField(platform, field) {
		return AccountRef{}, fmt.Errorf("%s.%s is a descriptive field; look it up with --query, or use an identifier field (%s)", platform, field, strings.Join(idFieldNames(platform), ", "))
	}
	v, err := normalizeIDField(platform, field, strings.TrimSpace(value))
	if err != nil {
		return AccountRef{}, fmt.Errorf("%s.%s: %v", platform, field, err)
	}
	return AccountRef{platform, field, v}, nil
}

func idFieldNames(platform string) []string {
	var out []string
	if pl := LookupPlatform(platform); pl != nil {
		for _, fs := range pl.Fields {
			if fs.ID {
				out = append(out, fs.Name)
			}
		}
		return out
	}
	return []string{"id", "email", "phone", "*_id"}
}

// ParseAccountSpec parses the CLI form "platform:field=value,field=value"
// (wechat:wxid=wxid_x,remark=张总). Label and primary may be given as fields
// (label=work, primary=true). The result is not normalized.
func ParseAccountSpec(s string) (Account, error) {
	platform, rest, ok := strings.Cut(strings.TrimSpace(s), ":")
	if !ok || strings.TrimSpace(platform) == "" || strings.TrimSpace(rest) == "" {
		return Account{}, fmt.Errorf("an account is platform:field=value[,field=value...], e.g. wechat:wxid=wxid_xxx,remark=张总")
	}
	a := Account{Platform: platform, Fields: map[string]string{}}
	for _, kv := range strings.Split(rest, ",") {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			return Account{}, fmt.Errorf("account field %q must be field=value", strings.TrimSpace(k))
		}
		if err := a.set(strings.TrimSpace(k), v); err != nil {
			return Account{}, err
		}
	}
	return a, nil
}

// set assigns one key of the flat form.
func (a *Account) set(k, v string) error {
	switch k {
	case "platform":
		a.Platform = v
	case "label":
		a.Label = v
	case "primary":
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			return fmt.Errorf("primary must be true or false")
		}
		a.Primary = b
	default:
		if a.Fields == nil {
			a.Fields = map[string]string{}
		}
		a.Fields[k] = v
	}
	return nil
}

// MaskField masks an identifier field value for display: emails and phone
// numbers as MaskValue does, other IDs keep their first 3 and last 2
// characters. Descriptive fields are returned as is.
func MaskField(platform, field, value string) string {
	if !IsIDField(platform, field) {
		return value
	}
	switch field {
	case "email":
		return MaskValue(KindEmail, value)
	case "phone":
		return MaskValue(KindPhone, value)
	}
	r := []rune(value)
	if len(r) <= 6 {
		return "***"
	}
	return string(r[:3]) + "***" + string(r[len(r)-2:])
}

// flat returns the account as ordered key/value pairs: platform, label,
// primary, then fields (identifier fields first).
func (a Account) flat() [][2]any {
	out := [][2]any{{"platform", a.Platform}}
	if a.Label != "" {
		out = append(out, [2]any{"label", a.Label})
	}
	if a.Primary {
		out = append(out, [2]any{"primary", true})
	}
	for _, k := range a.FieldNames() {
		out = append(out, [2]any{k, a.Fields[k]})
	}
	return out
}

// MarshalJSON writes the flat form with keys in a stable, readable order.
func (a Account) MarshalJSON() ([]byte, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, kv := range a.flat() {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(kv[0])
		v, _ := json.Marshal(kv[1])
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return []byte(b.String()), nil
}

// UnmarshalJSON reads the flat form.
func (a *Account) UnmarshalJSON(data []byte) error {
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	return a.fromMap(m)
}

// MarshalYAML writes the flat form with keys in a stable, readable order.
func (a Account) MarshalYAML() (any, error) {
	n := &yaml.Node{Kind: yaml.MappingNode}
	for _, kv := range a.flat() {
		var v yaml.Node
		if err := v.Encode(kv[1]); err != nil {
			return nil, err
		}
		n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: kv[0].(string)}, &v)
	}
	return n, nil
}

// UnmarshalYAML reads the flat form without normalizing; Validate
// normalizes so problems carry their field path.
func (a *Account) UnmarshalYAML(n *yaml.Node) error {
	var m map[string]any
	if err := n.Decode(&m); err != nil {
		return err
	}
	return a.fromMap(m)
}

func (a *Account) fromMap(m map[string]any) error {
	*a = Account{Fields: map[string]string{}}
	for k, v := range m {
		switch x := v.(type) {
		case string:
			if err := a.set(k, x); err != nil {
				return err
			}
		case bool:
			if k != "primary" {
				return fmt.Errorf("account field %s must be a string", k)
			}
			a.Primary = x
		case int, int64, uint64, float64:
			// IDs such as Telegram user IDs may be written unquoted.
			if err := a.set(k, fmt.Sprint(x)); err != nil {
				return err
			}
		case nil:
		default:
			return fmt.Errorf("account field %s must be a string", k)
		}
	}
	return nil
}

// Accounts is a contact's account list. Besides a list, YAML input may use
// the map form keyed by platform ({lark: {open_id: ou_x}}); output is
// always a list.
type Accounts []Account

// UnmarshalYAML reads either a list of accounts or a map platform → account.
func (as *Accounts) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.MappingNode {
		var out Accounts
		for i := 0; i+1 < len(n.Content); i += 2 {
			var a Account
			if err := n.Content[i+1].Decode(&a); err != nil {
				return err
			}
			if a.Platform != "" && CanonicalPlatform(a.Platform) != CanonicalPlatform(n.Content[i].Value) {
				return fmt.Errorf("line %d: account under %s says platform %s", n.Content[i+1].Line, n.Content[i].Value, a.Platform)
			}
			a.Platform = n.Content[i].Value
			out = append(out, a)
		}
		*as = out
		return nil
	}
	var list []Account
	if err := n.Decode(&list); err != nil {
		return err
	}
	*as = list
	return nil
}

// SortAccounts orders accounts by platform, then label.
func SortAccounts(as []Account) {
	sort.SliceStable(as, func(i, j int) bool {
		if as[i].Platform != as[j].Platform {
			return as[i].Platform < as[j].Platform
		}
		return as[i].Label < as[j].Label
	})
}

// ByPreference returns a copy of the accounts with the primary account
// first, the rest in their stored order.
func ByPreference(as []Account) []Account {
	out := append([]Account{}, as...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Primary && !out[j].Primary })
	return out
}

// AccountOwner returns the id of the contact with an account whose
// identifier field matches ref, or "".
func (p *Policy) AccountOwner(ref AccountRef) string {
	for _, c := range p.Contacts {
		for _, a := range c.Accounts {
			if a.Platform == ref.Platform && IsIDField(a.Platform, ref.Field) && a.Fields[ref.Field] == ref.Value {
				return c.ID
			}
		}
	}
	return ""
}

// migrateLegacyIdentities moves v0.1 identity kinds (lark_open_id,
// lark_union_id, slack_user_id) into platform accounts. The n-th value of a
// kind goes to the n-th account of its platform (label "", then
// "migrated_2", ...), so a lark open_id and union_id share one account.
func (c *Contact) migrateLegacyIdentities() {
	var kept []Identity
	seen := map[string]int{}
	for _, id := range c.Identities {
		platform, field, ok := LegacyAccountField(id.Kind)
		if !ok {
			kept = append(kept, id)
			continue
		}
		seen[id.Kind]++
		label := ""
		if n := seen[id.Kind]; n > 1 {
			label = fmt.Sprintf("migrated_%d", n)
		}
		for n := 1; ; n++ {
			if n > 1 {
				label = fmt.Sprintf("migrated_%s_%d", field, n)
			}
			a := c.account(platform, label)
			if a == nil {
				c.Accounts = append(c.Accounts, Account{Platform: platform, Label: label, Fields: map[string]string{field: id.Value}})
				break
			}
			if cur, has := a.Fields[field]; !has || cur == id.Value {
				if a.Fields == nil {
					a.Fields = map[string]string{}
				}
				a.Fields[field] = id.Value
				break
			}
		}
	}
	c.Identities = kept
}

// account returns the contact's account on platform with label, or nil.
func (c *Contact) account(platform, label string) *Account {
	for i := range c.Accounts {
		if CanonicalPlatform(c.Accounts[i].Platform) == platform && c.Accounts[i].Label == label {
			return &c.Accounts[i]
		}
	}
	return nil
}

// RemoveAccountValue removes the identifier field value ref from the
// contact's accounts, dropping accounts left without fields. It reports
// whether anything was removed.
func (c *Contact) RemoveAccountValue(ref AccountRef) bool {
	removed := false
	var kept Accounts
	for _, a := range c.Accounts {
		if a.Platform == ref.Platform && a.Fields[ref.Field] == ref.Value {
			a = a.Clone()
			delete(a.Fields, ref.Field)
			removed = true
			if len(a.Fields) == 0 {
				continue
			}
		}
		kept = append(kept, a)
	}
	c.Accounts = kept
	return removed
}
