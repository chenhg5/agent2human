package domain

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// FieldSpec describes one account field of a platform.
type FieldSpec struct {
	Name  string            `json:"name"`
	ID    bool              `json:"id"`              // identifier field: normalized, unique per platform, masked by default
	Group bool              `json:"group,omitempty"` // identifies a group chat, not a person
	Desc  map[string]string `json:"desc"`            // by language: en, zh
}

// Platform is one messaging platform contacts can have accounts on. The
// registry only describes fields; a2h never talks to the platform.
type Platform struct {
	ID      string            `json:"id"`
	Aliases []string          `json:"aliases,omitempty"`
	Name    map[string]string `json:"name"` // by language: en, zh
	Fields  []FieldSpec       `json:"fields"`
}

func fieldSpec(name string, id bool, en, zh string) FieldSpec {
	return FieldSpec{Name: name, ID: id, Desc: map[string]string{"en": en, "zh": zh}}
}

// groupField is a group chat identifier field.
func groupField(name, en, zh string) FieldSpec {
	return FieldSpec{Name: name, ID: true, Group: true, Desc: map[string]string{"en": en, "zh": zh}}
}

var (
	fEmail       = fieldSpec("email", true, "Email address on the platform", "平台上登记的邮箱")
	fPhone       = fieldSpec("phone", true, "Phone number on the platform, E.164", "平台上登记的手机号，E.164 格式")
	fName        = fieldSpec("name", false, "Name as shown on the platform", "平台上显示的名字")
	fNickname    = fieldSpec("nickname", false, "Nickname the person set", "对方自己设置的昵称")
	fRemark      = fieldSpec("remark", false, "Remark name you gave them (what you search for in your contact list)", "你给对方设置的备注名，在通讯录里搜索时用")
	fDisplayName = fieldSpec("display_name", false, "Display name", "显示名")
	fHandle      = fieldSpec("handle", false, "Handle or username", "用户名")
	fWorkspace   = fieldSpec("workspace", false, "Workspace, tenant or organization the account lives in", "账号所在的工作区、租户或组织")
)

// KnownPlatforms describes some common messaging platforms: their aliases
// and usual account fields. It is a hint, never a list of what is allowed:
// any platform name can be used anywhere (accounts, public places, rules
// with scope platform:<name>, message log). It only folds case and aliases
// (feishu and 飞书 → lark) and suggests fields; see IsIDField for how the
// fields of other platforms are classified.
var KnownPlatforms = []Platform{
	{ID: "dingtalk", Name: map[string]string{"en": "DingTalk", "zh": "钉钉"}, Fields: []FieldSpec{
		fieldSpec("user_id", true, "User ID within the organization", "组织内的 userid"),
		fieldSpec("union_id", true, "Union ID across apps", "跨应用的 unionid"),
		fEmail, fPhone, fName, fNickname, fWorkspace,
		groupField("open_conversation_id", "Group chat openConversationId", "群聊的 openConversationId")}},
	{ID: "discord", Name: map[string]string{"en": "Discord", "zh": "Discord"}, Fields: []FieldSpec{
		fieldSpec("user_id", true, "Numeric user ID (snowflake)", "数字用户 ID"),
		fHandle, fDisplayName, fieldSpec("server", false, "Server you share with them", "共同所在的服务器"),
		groupField("channel_id", "Channel ID of a server channel or group DM", "服务器频道或群私信的频道 ID")}},
	{ID: "lark", Aliases: []string{"feishu"}, Name: map[string]string{"en": "Lark / Feishu", "zh": "飞书"}, Fields: []FieldSpec{
		fieldSpec("open_id", true, "open_id (ou_...), per app", "open_id（ou_ 开头），按应用区分"),
		fieldSpec("union_id", true, "union_id (on_...), per developer", "union_id（on_ 开头），按开发者区分"),
		fieldSpec("user_id", true, "user_id within the tenant", "租户内的 user_id"),
		fEmail, fPhone, fName, fNickname, fWorkspace,
		groupField("chat_id", "Group chat chat_id (oc_...)", "群聊的 chat_id（oc_ 开头）")}},
	{ID: "slack", Name: map[string]string{"en": "Slack", "zh": "Slack"}, Fields: []FieldSpec{
		fieldSpec("user_id", true, "Member ID (U...)", "成员 ID（U 开头）"),
		fEmail, fName, fDisplayName, fHandle, fWorkspace,
		groupField("channel_id", "Channel ID (C... or G...)", "频道 ID（C 或 G 开头）")}},
	{ID: "teams", Name: map[string]string{"en": "Microsoft Teams", "zh": "Microsoft Teams"}, Fields: []FieldSpec{
		fieldSpec("user_id", true, "Entra ID object ID", "Entra ID 对象 ID"),
		fEmail, fName, fDisplayName, fWorkspace,
		groupField("channel_id", "Channel ID of a team channel", "团队频道的 ID"),
		groupField("chat_id", "Chat ID of a group chat", "群聊的 ID")}},
	{ID: "telegram", Name: map[string]string{"en": "Telegram", "zh": "Telegram"}, Fields: []FieldSpec{
		fieldSpec("user_id", true, "Numeric user ID", "数字用户 ID"),
		fPhone, fHandle, fName,
		groupField("chat_id", "Group or channel chat ID (negative number)", "群组或频道的 chat ID（负数）")}},
	{ID: "wechat", Name: map[string]string{"en": "WeChat", "zh": "微信"}, Fields: []FieldSpec{
		fieldSpec("wxid", true, "Internal wxid (wxid_...)", "内部 wxid（wxid_ 开头）"),
		fieldSpec("wechat_id", true, "WeChat ID the person chose (searchable)", "对方设置的微信号，可以搜索"),
		fPhone, fName, fNickname, fRemark,
		groupField("chatroom_id", "Group chat ID (...@chatroom)", "群聊 ID（@chatroom 结尾）")}},
	{ID: "wecom", Name: map[string]string{"en": "WeCom", "zh": "企业微信"}, Fields: []FieldSpec{
		fieldSpec("user_id", true, "userid within the company", "企业内的 userid"),
		fieldSpec("external_userid", true, "external_userid of an external contact", "外部联系人的 external_userid"),
		fEmail, fPhone, fName, fRemark, fieldSpec("corp", false, "Company name shown after the name", "名字后面显示的企业名"),
		groupField("chat_id", "Group chat chatid", "群聊的 chatid")}},
	{ID: "whatsapp", Name: map[string]string{"en": "WhatsApp", "zh": "WhatsApp"}, Fields: []FieldSpec{
		fPhone, fieldSpec("wa_id", true, "WhatsApp ID (usually the number without +)", "WhatsApp ID（通常是不带 + 的号码）"),
		fName,
		groupField("group_id", "Group ID", "群组 ID")}},
}

// Account fields that are part of the account itself, not platform fields.
var accountKeys = []string{"platform", "label", "primary"}

var fieldRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// MaxPlatformLen is the longest platform name, in characters.
const MaxPlatformLen = 40

// CanonicalPlatform is the form a platform name is kept in: trimmed, lower
// case, and a known platform's alias or display name folded to its id
// (Feishu, feishu, 飞书 → lark). Any other name stays as written.
func CanonicalPlatform(p string) string {
	p = strings.ToLower(strings.TrimSpace(p))
	for _, pl := range KnownPlatforms {
		if p == pl.ID {
			return p
		}
		for _, a := range pl.Aliases {
			if a == p {
				return pl.ID
			}
		}
		for _, n := range pl.Name {
			if strings.ToLower(n) == p {
				return pl.ID
			}
		}
	}
	return p
}

// ValidatePlatformName checks a platform name: any script, at most
// MaxPlatformLen characters, without spaces, colons or commas (they
// separate scopes and lists).
func ValidatePlatformName(name string) error {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return fmt.Errorf("a platform name is required")
	case utf8.RuneCountInString(name) > MaxPlatformLen:
		return fmt.Errorf("platform name %q is longer than %d characters", name, MaxPlatformLen)
	case strings.ContainsAny(name, ":,") || strings.IndexFunc(name, unicode.IsSpace) >= 0:
		return fmt.Errorf("platform name %q has a space, colon or comma", name)
	}
	return nil
}

// PlatformName is how a platform is shown in lang: a known platform's
// display name, otherwise the name itself.
func PlatformName(name, lang string) string {
	if pl := LookupPlatform(name); pl != nil {
		if n := pl.Name[lang]; n != "" {
			return n
		}
		return pl.Name["en"]
	}
	return name
}

// LookupPlatform returns the known platform (after aliases), or nil.
func LookupPlatform(id string) *Platform {
	id = CanonicalPlatform(id)
	for i := range KnownPlatforms {
		if KnownPlatforms[i].ID == id {
			return &KnownPlatforms[i]
		}
	}
	return nil
}

// PlatformIDs lists the known platform ids.
func PlatformIDs() []string {
	out := make([]string, len(KnownPlatforms))
	for i, p := range KnownPlatforms {
		out[i] = p.ID
	}
	sort.Strings(out)
	return out
}

// IsIDField reports whether field is an identifier field on platform: one the
// registry marks as such, or, for any platform, a field named id, email or
// phone or ending in _id. Every other field is descriptive.
func IsIDField(platform, field string) bool {
	if pl := LookupPlatform(platform); pl != nil {
		for _, fs := range pl.Fields {
			if fs.Name == field {
				return fs.ID
			}
		}
	}
	return field == "id" || field == "email" || field == "phone" || strings.HasSuffix(field, "_id")
}

// legacyKinds maps v0.1 identity kinds to the platform account field they
// became in policy format 2.
var legacyKinds = map[string][2]string{
	KindLarkOpenID:  {"lark", "open_id"},
	KindLarkUnionID: {"lark", "union_id"},
	KindSlackUserID: {"slack", "user_id"},
}

// LegacyAccountField returns the platform and field a v0.1 identity kind
// (lark_open_id, lark_union_id, slack_user_id) maps to; ok is false for
// kinds that stay identities (phone, email).
func LegacyAccountField(kind string) (platform, field string, ok bool) {
	pf, ok := legacyKinds[kind]
	return pf[0], pf[1], ok
}
