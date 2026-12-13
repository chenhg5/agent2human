// Package resolve merges policy layers into a communication brief for
// `a2h brief get`. It is pure: a policy snapshot and a request in, a Brief
// out; no I/O. Merge rules (a2h-design 2.3):
//
//  1. Knobs (except honorific, which stays on each recipient): layers apply
//     global → locale (the recipient's BCP 47 locale) → role chain (parent
//     → child; secondary roles first, the primary role last so it wins) →
//     familiarity → attributes → tags (by name) → scenario → channel →
//     contact; the most specific layer that sets a knob wins.
//  2. Rules: union of every layer's rules. A layer's disable_rules turns
//     off an overridable rule from the same or a less specific layer; must
//     rules cannot be turned off. Turned-off rules are listed in Disabled.
//  3. Numeric limits only tighten: length.max_chars and length.max_lines
//     take the smallest value, timing.cooldown_minutes the largest; From
//     names the layer that decided.
//  4. Several recipients: each is resolved alone, then knobs combine to the
//     strictest (smallest limits, highest formality, most conservative
//     emoji, shortest length level; quiet hours are unioned, and other knobs
//     come from the most formal recipient). Rules and approval requirements are unioned.
//  5. Output order is deterministic: by layer type (global, role,
//     scenario, channel, contact), then layer position (role chains parent
//     → child, recipients in the order given), then rule id.
package resolve

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
)

// Input selects what to resolve.
type Input struct {
	To            []string // contact ids, in the caller's order
	Channel       string   // optional
	PolicyVersion string   // copied into the brief
	// Guessed maps contact ids to the fields whose value setup guessed and
	// the user has not confirmed; the brief warns about them.
	Guessed map[string]map[string]string
	// Voice is how the user writes, used when the brief ghostwrites.
	Voice *VoiceInput
	// Identity is the signature asked for this message only (agent or
	// as_user); empty keeps the configured one. The caller checks that it
	// is allowed and that the user said so.
	Identity string
}

// NotFoundError reports an unknown contact, scenario or channel.
type NotFoundError struct {
	Kind string // contact | scenario | channel
	ID   string
}

func (e *NotFoundError) Error() string { return fmt.Sprintf("no %s %q", e.Kind, e.ID) }

// Brief is the effective policy for writing to To.
type Brief struct {
	*domain.ReviewDecision
	// Audience is who the text is for: dm (contacts), group (a chat) or
	// public (a public place).
	Audience string        `json:"audience"`
	Format   MessageFormat `json:"format"`
	Voice    *Voice        `json:"voice,omitempty"` // only when ghostwriting (format.identity as_user)
	To       []Recipient   `json:"to"`
	Locale   string        `json:"locale"` // the recipients' locale (the first one's if they differ)
	// Scenario and Template are kept for older clients and always empty:
	// scenarios were removed in v0.11 (the message format says what a
	// message looks like).
	Scenario      Ref             `json:"scenario"`
	Channel       *Ref            `json:"channel"`
	PolicyVersion string          `json:"policy_version"`
	Knobs         map[string]Knob `json:"knobs"` // dotted path → value and source
	Must          []Item          `json:"must"`  // rules by strength; approval-only rules are in Gate
	Should        []Item          `json:"should"`
	Avoid         []Item          `json:"avoid"`
	Template      []string        `json:"template"`
	Checks        []Check         `json:"checks"`
	JudgeItems    []JudgeItem     `json:"judge_items"`
	Gate          Gate            `json:"gate"`
	Disclosure    Disclosure      `json:"disclosure"`
	Disabled      []Disabled      `json:"disabled"`
	Warnings      []string        `json:"warnings"`
	Relationship  []Relationship  `json:"relationship,omitempty"`
	// BriefEtag identifies what this brief says (not when it was made):
	// equal for equal content, so an agent can keep it and ask whether it
	// changed (brief get --if-none-match, draft check --brief).
	BriefEtag string `json:"brief_etag"`
}

// Recipient is one addressee.
type Recipient struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Roles       []string `json:"roles"`
	PrimaryRole string   `json:"primary_role,omitempty"`
	Locale      string   `json:"locale"`              // BCP 47; the contact's, else the policy default
	Honorific   string   `json:"honorific,omitempty"` // how to address this person; per recipient, never merged
	Familiarity string   `json:"familiarity,omitempty"`
	// Kind is "chat" for a group chat. A chat's key members follow it in
	// To with Mention set: @ them in the chat and address them by
	// Honorific; Via names the chat and GroupRole their role in it.
	Kind      string `json:"kind,omitempty"`
	Mention   bool   `json:"mention,omitempty"`
	Via       string `json:"via,omitempty"`
	GroupRole string `json:"group_role,omitempty"`
	// Clearance is the highest sensitivity level this recipient may be
	// told about; for a chat, the lowest of the chat's own setting and all
	// its members'.
	Clearance string     `json:"clearance"`
	limit     *LimitedBy // who sets Clearance; for the brief's disclosure
	// Reach lists the recipient's accounts on the brief's channel platform
	// (when the channel id names a platform, e.g. lark or wechat), unmasked.
	Reach []domain.Account `json:"reach,omitempty"`
}

// Disclosure says what the brief's recipients may be told: the lowest
// clearance among them, who sets it, and the sensitivity categories above
// it that the message must not touch.
type Disclosure struct {
	Clearance string     `json:"clearance"`
	LimitedBy *LimitedBy `json:"limited_by,omitempty"`
	Withheld  []Withheld `json:"withheld"`
}

// LimitedBy names the recipient (or chat member) with the lowest clearance.
type LimitedBy struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Via  string `json:"via,omitempty"` // the chat they are a member of
	From string `json:"from"`          // the layer that set their clearance
}

// Withheld is a sensitivity category above the brief's clearance.
type Withheld struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Level string `json:"level"`
}

// Ref names a scenario or channel.
type Ref struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Knob is one resolved knob value and the layer it came from.
type Knob struct {
	Value     any          `json:"value"`
	From      string       `json:"from"`
	Recipient string       `json:"recipient,omitempty"` // selected recipient when one value wins
	Sources   []KnobSource `json:"sources,omitempty"`   // contributing layers and recipients when a value is combined
}

// Item is one rule in the brief's must/should/avoid lists.
type Item struct {
	RuleID      string   `json:"rule_id"`
	RuleVersion int      `json:"rule_version"`
	Text        string   `json:"text"`
	From        string   `json:"from"`
	Enforcement []string `json:"enforcement"`
}

// Check is one programmatic check draft check will run.
type Check struct {
	RuleID   string         `json:"rule_id"` // "knob:<path>" for checks derived from knobs
	Type     string         `json:"type"`
	Params   map[string]any `json:"params"`
	Strength string         `json:"strength"`
	From     string         `json:"from"`
	Covers   []string       `json:"covers,omitempty"` // looser checks of the same type folded into this one
}

// JudgeItem is a rule for model review; M0 lists them without evaluating.
type JudgeItem struct {
	RuleID string `json:"rule_id"`
	Text   string `json:"text"`
	// Question is what a judge (the check model or the agent) answers:
	// yes (ok) means the draft meets the rule.
	Question string         `json:"question"`
	Strength string         `json:"strength"`
	From     string         `json:"from"`
	Rubric   map[string]any `json:"rubric,omitempty"`
}

// Gate says whether a human must approve before sending.
type Gate struct {
	Approval string       `json:"approval"` // required | none
	Reasons  []GateReason `json:"reasons"`
}

// GateReason is a rule that requires approval.
type GateReason struct {
	RuleID string `json:"rule_id"`
	Text   string `json:"text"`
	From   string `json:"from"`
}

// Disabled is a rule turned off by a lower layer's disable_rules.
type Disabled struct {
	RuleID string `json:"rule_id"`
	Text   string `json:"text"`
	Scope  string `json:"scope"` // where the rule is defined
	From   string `json:"from"`  // the layer that disabled it
}

// layer is one policy layer for one recipient.
type layer struct {
	name    string // global, role:boss, scenario:bad_news, channel:lark, contact:c_zhang
	knobs   *domain.Knobs
	disable []string
	adjust  *domain.Adjust // familiarity layers: relative change to earlier values
	pack    string         // a pack's knobs at the layer it is attached to
}

// audienceLayer is the layer of an audience kind, right after global.
func audienceLayer(p *domain.Policy, kind string) layer {
	l := layer{name: "audience:" + kind}
	if a := p.Audiences[kind]; a != nil {
		l.knobs, l.disable = a.Knobs, a.DisableRules
	}
	return l
}

// withPacks puts each pack's knobs just before the layer it is attached
// to, under that layer's name, so the layer's own settings win.
func withPacks(p *domain.Policy, ls []layer) []layer {
	if len(p.Packs) == 0 {
		return ls
	}
	out := make([]layer, 0, len(ls))
	for _, l := range ls {
		if l.pack == "" {
			for _, pk := range p.PacksAt(l.name) {
				out = append(out, layer{name: l.name, knobs: pk.Knobs, pack: pk.ID})
			}
		}
		out = append(out, l)
	}
	return out
}

// ruleScopeIn is where rule r hangs among the layers in idx: its scope,
// or for a pack's rule the widest attached scope present.
func ruleScopeIn(p *domain.Policy, r *domain.Rule, idx map[string]int) (string, bool) {
	if r.ScopeType() != "pack" {
		_, ok := idx[r.Scope]
		return r.Scope, ok
	}
	best, found := "", false
	for _, s := range p.PackScopes(r.ScopeID()) {
		if i, ok := idx[s]; ok && (!found || i < idx[best]) {
			best, found = s, true
		}
	}
	return best, found
}

// Numeric knobs that only tighten.
var (
	minKnobs = map[string]bool{"length.max_chars": true, "length.max_lines": true, "format.details_max_lines": true}
	maxKnobs = map[string]bool{"timing.cooldown_minutes": true}
)

// External roles: ghostwriting to them needs the contact's own consent.
var externalRoles = []string{"customer", "partner"}

// IsExternal reports whether a contact's roles are, or extend, customer
// or partner.
func IsExternal(p *domain.Policy, c *domain.Contact) bool {
	for _, r := range c.Roles {
		for _, id := range p.RoleChain(r.Role) {
			if domain.Contains(externalRoles, id) {
				return true
			}
		}
	}
	return false
}

// externalIdentity keeps ghostwriting away from external people unless
// their own contact entry turns it on; it rewrites knobs and returns a
// warning, or "".
func externalIdentity(p *domain.Policy, c *domain.Contact, knobs map[string]Knob) string {
	k, ok := knobs["identity.mode"]
	if !ok || !domain.IsGhostwrite(k.Value) || !IsExternal(p, c) {
		return ""
	}
	if k.From == "contact:"+c.ID {
		return fmt.Sprintf("as_user_external: %s is external and ghostwriting is turned on for them explicitly; make sure the user wants that", c.ID)
	}
	knobs["identity.mode"] = Knob{Value: "agent", From: "a2h:external"}
	return fmt.Sprintf("as_user_blocked_external: %s is external, so %s's ghostwriting does not apply; write as the agent (to ghostwrite, turn it on in %s's own contact entry)", c.ID, k.From, c.ID)
}

// combineIdentity ghostwrites only when every direct recipient (a chat,
// or a contact not reached through a chat) is set to as_user; otherwise
// the brief writes as the agent.
func combineIdentity(b *Brief, per []map[string]Knob) string {
	var modes []Knob
	for i, r := range b.To {
		if r.Via != "" {
			continue
		}
		k, ok := per[i]["identity.mode"]
		if !ok {
			k = Knob{Value: "agent", From: "default"}
		}
		modes = append(modes, k)
	}
	asUser, agent, review := 0, -1, -1
	for i, k := range modes {
		if domain.IsGhostwrite(k.Value) {
			asUser++
			if k.Value == "as_user" && review < 0 {
				review = i
			}
		} else if agent < 0 {
			agent = i
		}
	}
	switch {
	case asUser == 0:
		if _, ok := b.Knobs["identity.mode"]; ok {
			b.Knobs["identity.mode"] = modes[0]
		}
		return ""
	case asUser == len(modes):
		// as_user (the user sees important ones) wins over as_user_direct.
		b.Knobs["identity.mode"] = modes[0]
		if review >= 0 {
			b.Knobs["identity.mode"] = modes[review]
		}
		return ""
	}
	b.Knobs["identity.mode"] = Knob{Value: "agent", From: "a2h:mixed"}
	return "as_user_mixed: only some recipients are set to as_user; one message cannot be both, so it is written as the agent"
}

// IdentityRef is a signature and the layer it comes from.
type IdentityRef struct {
	Mode string `json:"mode"`
	From string `json:"from"`
}

// overrideIdentity signs the whole message as asked (knob from
// "request"), whatever each recipient is set to, and returns what the
// settings gave. Warnings the request settles (mixed recipients, external
// people kept as the agent) give way to one saying it was asked for; an
// external recipient is still pointed out.
func overrideIdentity(p *domain.Policy, b *Brief, mode string) *IdentityRef {
	cfg, ok := b.Knobs["identity.mode"]
	if !ok {
		cfg = Knob{Value: "agent", From: "default"}
	}
	ref := &IdentityRef{Mode: fmt.Sprint(cfg.Value), From: cfg.From}
	b.Knobs["identity.mode"] = Knob{Value: mode, From: "request"}
	var kept []string
	for _, w := range b.Warnings {
		if strings.HasPrefix(w, "as_user_mixed:") || strings.HasPrefix(w, "as_user_blocked_external:") ||
			strings.HasPrefix(w, "as_user_external:") && !domain.IsGhostwrite(mode) {
			continue
		}
		kept = append(kept, w)
	}
	if domain.IsGhostwrite(mode) {
		for _, r := range b.To {
			c := p.Contact(r.ID)
			if r.Via != "" || c == nil || !IsExternal(p, c) {
				continue
			}
			w := fmt.Sprintf("as_user_external: %s is external and this message is ghostwritten at the user's request; make sure the user wants that", c.ID)
			dup := false
			for _, k := range kept {
				dup = dup || strings.HasPrefix(k, "as_user_external: "+c.ID+" ")
			}
			if !dup {
				kept = append(kept, w)
			}
		}
	}
	kept = append(kept, fmt.Sprintf("identity_override: this message is signed %s as the user asked, for this message only; the settings give %s (from %s)", mode, ref.Mode, ref.From))
	b.Warnings = kept
	return ref
}

// guessedContact is a recipient with values setup guessed.
type guessedContact struct {
	name   string
	fields map[string]string
}

// Resolve builds the brief.
func Resolve(p *domain.Policy, in Input) (*Brief, error) {
	var guessedFor []guessedContact
	if len(in.To) == 0 {
		return nil, &NotFoundError{"contact", ""}
	}
	// A public place is written to on its own, on its platform.
	var public *domain.Group
	for _, id := range in.To {
		if g := p.Group(id); g != nil && g.Kind == domain.GroupPublic {
			public = g
		}
	}
	if public != nil && len(in.To) > 1 {
		return nil, &NotFoundError{"public_alone", public.ID}
	}
	channelID := in.Channel
	if public != nil && channelID == "" {
		channelID = public.Platform
	}
	// Any platform name works: its layer applies (rules with scope
	// platform:<name>, settings when it has any); nothing is "unknown".
	var ch *domain.PlatformLayer
	if channelID = domain.CanonicalPlatform(channelID); channelID != "" {
		if err := domain.ValidatePlatformName(channelID); err != nil {
			return nil, &NotFoundError{"invalid_platform", channelID}
		}
		ch = p.Platform(channelID)
		if ch == nil {
			ch = &domain.PlatformLayer{Name: channelID}
		}
	}
	b := &Brief{PolicyVersion: in.PolicyVersion,
		Must: []Item{}, Should: []Item{}, Avoid: []Item{}, Checks: []Check{}, JudgeItems: []JudgeItem{}, Disabled: []Disabled{}, Warnings: []string{},
		Gate: Gate{Approval: "none", Reasons: []GateReason{}}}
	// Scenarios are gone (a2h v0.11): what a message looks like is the
	// message format's business. Rules and settings still attached to one
	// no longer apply; say so.
	if w := ScenarioLeftovers(p); w != "" {
		b.Warnings = append(b.Warnings, w)
	}
	if b.Template == nil {
		b.Template = []string{}
	}
	if ch != nil {
		lang := "en"
		if strings.HasPrefix(p.Locale, "zh") {
			lang = "zh"
		}
		b.Channel = &Ref{ch.Name, domain.PlatformName(ch.Name, lang)}
	}

	var perKnobs []map[string]Knob
	order := map[string]int{} // layer name → first position seen, for output order
	active := map[string]*domain.Rule{}
	disabledBy := map[string]string{}
	seen := map[string]bool{}
	// A chat is followed by its key members, each resolved on their own.
	type target struct {
		id      string
		via     *domain.Group
		chatFor bool // id is a chat
	}
	var targets []target
	var chats []string
	b.Audience = domain.AudienceDM
	for _, id := range in.To {
		if g := p.Group(id); g != nil {
			if !g.Sendable() {
				return nil, &NotFoundError{"chat", id}
			}
			b.Audience = g.Audience()
			targets = append(targets, target{id: id, chatFor: true})
			chats = append(chats, id)
			for _, m := range g.KeyMembers() {
				targets = append(targets, target{id: m, via: g})
			}
			continue
		}
		targets = append(targets, target{id: id})
	}
	contacts := 0
	for _, t := range targets {
		id := t.id
		if seen[id] {
			continue
		}
		seen[id] = true
		var layers []layer
		if t.chatFor {
			g := p.Group(id)
			r := Recipient{ID: g.ID, Name: g.Name, Kind: g.Kind, Roles: []string{}, Locale: chatLocale(p, g)}
			if ch != nil {
				r.Reach = groupAccountsOn(g, ch.Name)
			}
			b.To = append(b.To, r)
			layers = chatLayers(p, g, ch)
		} else {
			c := p.Contact(id)
			if c == nil {
				return nil, &NotFoundError{"contact", id}
			}
			contacts++
			roles := make([]string, 0, len(c.Roles))
			for _, r := range c.Roles {
				roles = append(roles, r.Role)
			}
			r := Recipient{ID: c.ID, Name: c.Name, Roles: roles, PrimaryRole: c.PrimaryRole(), Locale: p.EffectiveLocale(c), Familiarity: c.Familiarity}
			if t.via != nil {
				r.Mention, r.Via = true, t.via.ID
				if m := t.via.Member(c.ID); m != nil {
					r.GroupRole = m.Role
				}
			}
			if ch != nil {
				r.Reach = accountsOn(c, ch.Name)
			}
			b.To = append(b.To, r)
			switch {
			case len(c.Roles) == 0:
				b.Warnings = append(b.Warnings, fmt.Sprintf("%s has no role: only global, scenario, channel and contact layers apply", c.ID))
			case c.PrimaryRole() == "" && len(c.Roles) > 1:
				b.Warnings = append(b.Warnings, fmt.Sprintf("%s has several roles and none is primary: the last listed role (%s) takes precedence", c.ID, roles[len(roles)-1]))
			}
			if c.Familiarity == "" {
				b.Warnings = append(b.Warnings, fmt.Sprintf("%s has no familiarity: the familiarity layer is skipped; ask the user how well they know %s (stranger, acquaintance, familiar or close) and record it with a2h contact update --id %s --familiarity ... --dry-run", c.ID, c.Name, c.ID))
			}
			if f := in.Guessed[c.ID]; len(f) > 0 {
				guessedFor = append(guessedFor, guessedContact{c.Name, f})
			}
			audience := domain.AudienceDM
			if t.via != nil {
				audience = domain.AudienceGroup
			}
			layers = layersFor(p, c, ch, audience)
		}
		for _, l := range layers {
			if _, ok := order[l.name]; !ok {
				order[l.name] = len(order)
			}
		}
		knobs := resolveKnobs(layers)
		cur := &b.To[len(b.To)-1]
		if !t.chatFor {
			if c := p.Contact(id); c != nil {
				if w := externalIdentity(p, c, knobs); w != "" {
					b.Warnings = append(b.Warnings, w)
				}
			}
		}
		if t.chatFor {
			knobs["clearance"], cur.limit = ChatClearance(p, p.Group(id))
			if g := p.Group(id); g.Kind == domain.GroupPublic {
				// Only public information goes to a public place, and the
				// user is the one posting: as_user unless the place itself
				// says otherwise.
				knobs["clearance"] = Knob{Value: domain.DefaultClearance, From: "audience:public"}
				cur.limit = &LimitedBy{ID: g.ID, Name: g.Name, From: "audience:public"}
				if k, ok := knobs["identity.mode"]; !ok || k.From != "group:"+g.ID {
					knobs["identity.mode"] = Knob{Value: "as_user", From: "audience:public"}
				}
			}
		} else {
			if _, ok := knobs["clearance"]; !ok {
				knobs["clearance"] = Knob{Value: domain.DefaultClearance, From: "default"}
			}
			cur.limit = &LimitedBy{ID: id, Name: cur.Name, From: knobs["clearance"].From}
		}
		cur.Clearance, _ = knobs["clearance"].Value.(string)
		// The honorific addresses one person: it goes on the recipient and
		// never merges across recipients.
		if h, ok := knobs["honorific"]; ok {
			b.To[len(b.To)-1].Honorific, _ = h.Value.(string)
			delete(knobs, "honorific")
		}
		perKnobs = append(perKnobs, knobs)
		act, dis, warns := resolveRules(p, layers)
		b.Warnings = append(b.Warnings, warns...)
		for id, r := range act {
			active[id] = r
		}
		for id, from := range dis {
			if _, ok := disabledBy[id]; !ok {
				disabledBy[id] = from
			}
		}
	}

	b.Locale = b.To[0].Locale
	var locales []string
	seenLocale := map[string]bool{}
	for _, r := range b.To {
		if !seenLocale[r.Locale] {
			seenLocale[r.Locale] = true
			locales = append(locales, r.Locale)
		}
	}
	if len(locales) > 1 {
		b.Warnings = append(b.Warnings, fmt.Sprintf("recipients use different locales (%s): one message rarely fits both ways of writing; consider sending a separate message per locale", strings.Join(locales, ", ")))
	}
	if len(b.To) > 1 {
		ids := make([]string, len(b.To))
		for i, r := range b.To {
			ids[i] = r.ID
		}
		if len(chats) > 0 {
			b.Warnings = append(b.Warnings, fmt.Sprintf("writing to the chat %s: the chat and its key members (%s) were each resolved alone, then knobs combined to the strictest values, rules and approvals unioned; @ the recipients marked mention when they need to act",
				strings.Join(chats, ", "), strings.Join(ids[1:], ", ")))
		} else {
			b.Warnings = append(b.Warnings, fmt.Sprintf("several recipients (%s): each was resolved alone, then knobs combined to the strictest and most formal values, rules and approvals unioned", strings.Join(ids, ", ")))
		}
	}
	var warns []string
	b.Knobs, warns = combineKnobs(b.To, perKnobs)
	if w := combineIdentity(b, perKnobs); w != "" {
		warns = append(warns, w)
	}
	b.Warnings = append(b.Warnings, warns...)
	var configured *IdentityRef
	if in.Identity != "" {
		configured = overrideIdentity(p, b, in.Identity)
	}

	rules := make([]*domain.Rule, 0, len(active))
	for _, r := range active {
		rules = append(rules, r)
	}
	sortRules(rules, order)
	var disclosureRules, riskRules []*domain.Rule
	mode := b.Knobs["identity.mode"].Value
	for _, r := range rules {
		if r.When == "as_user" && !domain.IsGhostwrite(mode) {
			continue // only for ghostwritten messages
		}
		if r.Has("check") && r.Check != nil && r.Check["type"] == "ghostwrite_risk" {
			// Approval when risky, below; as_user_direct turns it off.
			if mode == "as_user_direct" {
				b.Disabled = append(b.Disabled, Disabled{RuleID: r.ID, Text: r.Statement, Scope: r.Scope, From: "identity:as_user_direct"})
			} else {
				riskRules = append(riskRules, r)
			}
			continue
		}
		if r.Has("check") && r.Check != nil && r.Check["type"] == "disclosure" {
			// Its parameters come from the recipients' clearance, below.
			disclosureRules = append(disclosureRules, r)
		}
		approvalOnly := len(r.Enforcement) == 1 && r.Has("approval")
		if !approvalOnly {
			it := Item{RuleID: r.ID, RuleVersion: r.Version, Text: r.Statement, From: r.Scope, Enforcement: r.Enforcement}
			switch r.Strength {
			case "must":
				b.Must = append(b.Must, it)
			case "avoid":
				b.Avoid = append(b.Avoid, it)
			default:
				b.Should = append(b.Should, it)
			}
		}
		if r.Has("check") && r.Check != nil && r.Check["type"] != "disclosure" {
			params := map[string]any{}
			if r.Check["type"] == "contact_names" {
				// The address book, as the brief knows it.
				params["names"] = contactNames(p)
			}
			typ, _ := r.Check["type"].(string)
			for k, v := range r.Check {
				if k != "type" {
					params[k] = v
				}
			}
			b.Checks = append(b.Checks, Check{RuleID: r.ID, Type: typ, Params: params, Strength: r.Strength, From: r.Scope})
		}
		if r.Has("judge") && !domain.Contains(idsOf(disclosureRules), r.ID) {
			lang := i18n.ForBrief(b.Locale, b.Knobs["language"].Value)
			b.JudgeItems = append(b.JudgeItems, JudgeItem{RuleID: r.ID, Text: r.Statement, Question: i18n.T(lang, "judge.q."+r.Kind(), r.Statement),
				Strength: r.Strength, From: r.Scope, Rubric: r.Rubric})
		}
		if r.Has("approval") {
			b.Gate.Approval = "required"
			b.Gate.Reasons = append(b.Gate.Reasons, GateReason{RuleID: r.ID, Text: r.Statement, From: r.Scope})
		}
	}
	b.Disclosure = disclosure(p, b)
	if len(guessedFor) > 0 {
		lang := i18n.ForBrief(b.Locale, b.Knobs["language"].Value)
		for _, gc := range guessedFor {
			var names []string
			for _, f := range []string{domain.GuessRole, domain.GuessFamiliarity, domain.GuessClearance} {
				if _, ok := gc.fields[f]; ok {
					names = append(names, i18n.T(lang, "setup.field_"+f))
				}
			}
			sep := ", "
			if lang == "zh" {
				sep = "、"
			}
			b.Warnings = append(b.Warnings, "guessed_values: "+i18n.T(lang, "setup.warn_guessed", gc.name, strings.Join(names, sep))+"; a2h setup review")
		}
	}
	if len(p.Sensitivity) == 0 {
		b.Warnings = append(b.Warnings, "no_sensitivity_categories: the policy has no sensitivity categories, so nothing is withheld and the disclosure check finds nothing; add the defaults with a2h sensitivity add --defaults --dry-run")
	}
	// A rule with a ghostwrite_risk check asks for the user's approval of a
	// ghostwritten message whose text is risky: bad news, push-back, an
	// apology, a decision asked for, a commitment, money, personnel or a
	// sensitive topic (draft check turns the failing hint into gate reasons).
	for _, r := range riskRules {
		params := map[string]any{"categories": categoriesOf(p)}
		b.Checks = append(b.Checks, Check{RuleID: r.ID, Type: "ghostwrite_risk", Params: params, Strength: "hint", From: r.Scope})
	}
	// A rule with a disclosure check stands for the recipients' clearance:
	// it checks the categories withheld from them (and asks about them), and
	// has nothing to check when nothing is withheld.
	if len(b.Disclosure.Withheld) > 0 {
		lang := i18n.ForBrief(b.Locale, b.Knobs["language"].Value)
		for _, r := range disclosureRules {
			c := disclosureCheck(p, b)
			c.RuleID, c.Strength, c.From = r.ID, r.Strength, r.Scope
			for k, v := range r.Check {
				if _, set := c.Params[k]; !set && k != "type" {
					c.Params[k] = v // e.g. negations written on the rule
				}
			}
			b.Checks = append(b.Checks, c)
			if r.Has("judge") {
				b.JudgeItems = append(b.JudgeItems, JudgeItem{RuleID: r.ID, Text: r.Statement,
					Question: i18n.T(lang, "judge.q.disclosure", i18n.List(lang, withheldNames(b.Disclosure.Withheld))), Strength: r.Strength, From: r.Scope})
			}
		}
	}
	b.Checks = append(b.Checks, knobChecks(b.Knobs)...)
	untightened := append([]Check(nil), b.Checks...)
	b.Checks = tightenChecks(b.Checks)

	var dis []*domain.Rule
	for id := range disabledBy {
		if active[id] == nil {
			dis = append(dis, p.Rule(id))
		}
	}
	sortRules(dis, order)
	for _, r := range dis {
		b.Disabled = append(b.Disabled, Disabled{RuleID: r.ID, Text: r.Statement, Scope: r.Scope, From: disabledBy[r.ID]})
	}
	b.Format = messageFormat(b, ch)
	if configured != nil {
		b.Format.IdentityFrom, b.Format.IdentityConfigured = "request", configured
	}
	ghostwrite(b, in)
	messageTemplate(b, p, untightened)
	if b.Format.Layout == "layered" && b.Format.DetailsMaxLines > 0 {
		b.Checks = append(b.Checks, Check{RuleID: DetailsLimitRule, Type: "max_lines", Strength: "must",
			From:   b.Knobs["format.details_max_lines"].From,
			Params: map[string]any{"value": b.Format.DetailsMaxLines}})
	}
	b.BriefEtag = Etag(b)
	return b, nil
}

// layersFor lists a recipient's layers from least to most specific.
func layersFor(p *domain.Policy, c *domain.Contact, ch *domain.PlatformLayer, audience string) []layer {
	ls := []layer{{name: "global", knobs: p.Knobs}, audienceLayer(p, audience)}
	tag := p.EffectiveLocale(c)
	loc := layer{name: "locale:" + tag}
	if l := p.Locales[tag]; l != nil {
		loc.knobs, loc.disable = l.Knobs, l.DisableRules
	}
	ls = append(ls, loc)
	// Secondary roles first, the primary role last, so it takes precedence.
	var order []string
	for _, r := range c.Roles {
		if !r.Primary {
			order = append(order, r.Role)
		}
	}
	if pr := c.PrimaryRole(); pr != "" {
		order = append(order, pr)
	}
	added := map[string]bool{}
	for _, rid := range order {
		for _, id := range p.RoleChain(rid) {
			if added[id] {
				continue
			}
			added[id] = true
			r := p.Role(id)
			ls = append(ls, layer{name: "role:" + id, knobs: r.Knobs, disable: r.DisableRules})
		}
	}
	if c.Familiarity != "" {
		l := layer{name: "familiarity:" + c.Familiarity}
		if f := p.Familiarity[c.Familiarity]; f != nil {
			l.adjust, l.disable = f.Adjust, f.DisableRules
		}
		ls = append(ls, l)
	}
	ls = append(ls, attrLayers(p, c.Attrs)...)
	ls = append(ls, tagLayers(p, c.Tags)...)
	if ch != nil {
		ls = append(ls, layer{name: "platform:" + ch.Name, knobs: ch.Knobs, disable: ch.DisableRules})
	}
	ls = append(ls, layer{name: "contact:" + c.ID, knobs: c.Knobs, disable: c.DisableRules})
	return withPacks(p, ls)
}

// tagLayers returns a contact's tag layers, by tag name: after roles and
// before groups and the contact itself.
func tagLayers(p *domain.Policy, tags []string) []layer {
	sorted := append([]string{}, tags...)
	sort.Strings(sorted)
	var ls []layer
	for i, t := range sorted {
		if i > 0 && t == sorted[i-1] {
			continue
		}
		l := layer{name: "tag:" + t}
		if tl := p.Tag(t); tl != nil {
			l.knobs, l.disable = tl.Knobs, tl.DisableRules
		}
		ls = append(ls, l)
	}
	return ls
}

// flatten turns knobs into dotted leaf paths.
func flatten(k *domain.Knobs) map[string]any {
	out := map[string]any{}
	if k == nil {
		return out
	}
	raw, _ := json.Marshal(k)
	var m map[string]any
	json.Unmarshal(raw, &m)
	var walk func(prefix string, m map[string]any)
	walk = func(prefix string, m map[string]any) {
		for key, v := range m {
			if sub, ok := v.(map[string]any); ok {
				walk(prefix+key+".", sub)
				continue
			}
			out[prefix+key] = v
		}
	}
	walk("", m)
	return out
}

// resolveKnobs applies one recipient's layers in order.
func resolveKnobs(ls []layer) map[string]Knob {
	out := map[string]Knob{}
	for _, l := range ls {
		for path, d := range l.adjust.Fields() {
			// A relative change shifts the value the earlier layers set;
			// with no value yet there is nothing to shift.
			if prev, had := out[path]; had {
				out[path] = Knob{Value: clamp(num(prev.Value)+float64(d), 1, 5), From: prev.From + " + " + l.name}
			}
		}
		for path, v := range flatten(l.knobs) {
			prev, had := out[path]
			switch {
			case !had:
				out[path] = Knob{Value: v, From: l.name}
			case minKnobs[path]:
				if num(v) < num(prev.Value) {
					out[path] = Knob{Value: v, From: l.name}
				}
			case maxKnobs[path]:
				if num(v) > num(prev.Value) {
					out[path] = Knob{Value: v, From: l.name}
				}
			default:
				out[path] = Knob{Value: v, From: l.name}
			}
		}
	}
	return out
}

func clamp(v, lo, hi float64) float64 {
	return math.Max(lo, math.Min(hi, v))
}

func num(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	}
	return 0
}

// resolveRules returns a recipient's active rules and the rules its layers
// disabled (rule id → disabling layer).
func resolveRules(p *domain.Policy, ls []layer) (map[string]*domain.Rule, map[string]string, []string) {
	idx := map[string]int{}
	for i, l := range ls {
		idx[l.name] = i
	}
	applies := map[string]*domain.Rule{}
	for i := range p.Rules {
		r := &p.Rules[i]
		scope, ok := ruleScopeIn(p, r, idx)
		if !ok || !r.IsEnabled() {
			continue
		}
		if scope != r.Scope {
			// A pack's rule applies at the layer the pack is attached to.
			at := *r
			at.Scope = scope
			r = &at
		}
		applies[r.ID] = r
	}
	disabled := map[string]string{}
	var warns []string
	for _, l := range ls {
		for _, id := range l.disable {
			r := applies[id]
			switch {
			case r == nil:
				// The rule does not apply to this recipient; nothing to turn off.
			case idx[l.name] < idx[r.Scope]:
				warns = append(warns, fmt.Sprintf("%s cannot disable %s: it is set by the more specific layer %s", l.name, id, r.Scope))
			default:
				if _, done := disabled[id]; !done {
					disabled[id] = l.name
				}
			}
		}
	}
	for id := range disabled {
		delete(applies, id)
	}
	return applies, disabled, warns
}

// Orders for combining several recipients: earlier is stricter.
var (
	emojiOrder = []string{"none", "few", "free"}
	levelOrder = []string{"very_short", "short", "medium", "long"}
)

// combineKnobs merges per-recipient knobs into the strictest set.
func combineKnobs(to []Recipient, per []map[string]Knob) (map[string]Knob, []string) {
	if len(per) == 1 {
		return per[0], nil
	}
	// The most formal recipient decides knobs without a strictness order.
	formal := 0
	for i := range per {
		if num(per[i]["formality"].Value) > num(per[formal]["formality"].Value) {
			formal = i
		}
	}
	paths := map[string]bool{}
	for _, m := range per {
		for p := range m {
			paths[p] = true
		}
	}
	out := map[string]Knob{}
	var warns []string
	keys := make([]string, 0, len(paths))
	for p := range paths {
		keys = append(keys, p)
	}
	sort.Strings(keys)
	for _, path := range keys {
		if path == quietHoursPath {
			knob, warning := combineQuietHours(to, per)
			out[path] = knob
			if warning != "" {
				warns = append(warns, warning)
			}
			continue
		}
		var best Knob
		set, differ := false, false
		for recipient, m := range per {
			k, ok := m[path]
			if !ok {
				continue
			}
			k.Recipient = to[recipient].ID
			if !set {
				best, set = k, true
				continue
			}
			if fmt.Sprint(k.Value) != fmt.Sprint(best.Value) {
				differ = true
			}
			switch {
			case minKnobs[path]:
				if num(k.Value) < num(best.Value) {
					best = k
				}
			case path == "clearance":
				if domain.ClearanceRank(fmt.Sprint(k.Value)) < domain.ClearanceRank(fmt.Sprint(best.Value)) {
					best = k
				}
			case maxKnobs[path], path == "formality":
				if num(k.Value) > num(best.Value) {
					best = k
				}
			case path == "emoji":
				if rank(emojiOrder, k.Value) < rank(emojiOrder, best.Value) {
					best = k
				}
			case path == "length.level":
				if rank(levelOrder, k.Value) < rank(levelOrder, best.Value) {
					best = k
				}
			}
		}
		if differ && !minKnobs[path] && !maxKnobs[path] && path != "formality" && path != "emoji" && path != "length.level" && path != "clearance" {
			if k, ok := per[formal][path]; ok {
				k.Recipient = to[formal].ID
				best = k
			}
			warns = append(warns, fmt.Sprintf("knob %s differs between recipients; using %s's value (most formal)", path, to[formal].ID))
		}
		out[path] = best
	}
	return out, warns
}

func rank(order []string, v any) int {
	for i, o := range order {
		if o == v {
			return i
		}
	}
	return len(order)
}

// knobChecks turns knob limits into checks so draft check enforces them.
func knobChecks(knobs map[string]Knob) []Check {
	var out []Check
	for _, kc := range []struct{ path, typ string }{{"length.max_chars", "max_chars"}, {"length.max_lines", "max_lines"}} {
		if k, ok := knobs[kc.path]; ok {
			out = append(out, Check{RuleID: "knob:" + kc.path, Type: kc.typ, Params: map[string]any{"value": k.Value}, Strength: "should", From: k.From})
		}
	}
	if k, ok := knobs["emoji"]; ok && k.Value == "none" {
		out = append(out, Check{RuleID: "knob:emoji", Type: "emoji_max", Params: map[string]any{"value": 0}, Strength: "should", From: k.From})
	}
	return out
}

var strengthRank = map[string]int{"avoid": 0, "should": 1, "must": 2}

// numericChecks take a single "value" limit; several of one type tighten.
var numericChecks = map[string]bool{"max_chars": true, "max_lines": true, "emoji_max": true, "question_max": true, "mention_max": true}

// tightenChecks folds numeric checks of the same type: the smallest limit
// is kept, and a looser one survives only if it is stronger (e.g. should
// ≤300 and must ≤600 both stay). Folded checks are listed in Covers.
func tightenChecks(checks []Check) []Check {
	groups := map[string][]Check{}
	var out []Check
	for _, c := range checks {
		if numericChecks[c.Type] {
			groups[c.Type] = append(groups[c.Type], c)
		} else {
			out = append(out, c)
		}
	}
	for _, g := range groups {
		sort.SliceStable(g, func(i, j int) bool {
			vi, vj := num(g[i].Params["value"]), num(g[j].Params["value"])
			if vi != vj {
				return vi < vj
			}
			if strengthRank[g[i].Strength] != strengthRank[g[j].Strength] {
				return strengthRank[g[i].Strength] > strengthRank[g[j].Strength]
			}
			return g[i].RuleID < g[j].RuleID
		})
		var kept []Check
		for _, c := range g {
			if len(kept) == 0 || strengthRank[c.Strength] > strengthRank[kept[len(kept)-1].Strength] {
				kept = append(kept, c)
				continue
			}
			for i := range kept {
				if strengthRank[kept[i].Strength] >= strengthRank[c.Strength] {
					kept[i].Covers = append(kept[i].Covers, c.RuleID)
					break
				}
			}
		}
		out = append(out, kept...)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		if strengthRank[out[i].Strength] != strengthRank[out[j].Strength] {
			return strengthRank[out[i].Strength] > strengthRank[out[j].Strength]
		}
		return out[i].RuleID < out[j].RuleID
	})
	return out
}

var layerRank = map[string]int{"global": 0, "audience": 1, "locale": 2, "role": 3, "familiarity": 4, "attr": 5, "group_kind": 6, "tag": 7, "scenario": 8, "platform": 9, "group": 10, "contact": 11}

// sortRules orders rules by layer type (global, role, scenario, channel,
// contact), then by layer position (role chains parent → child, recipients
// in the order given), then by rule id.
func sortRules(rs []*domain.Rule, order map[string]int) {
	sort.SliceStable(rs, func(i, j int) bool {
		a, b := rs[i], rs[j]
		if layerRank[a.ScopeType()] != layerRank[b.ScopeType()] {
			return layerRank[a.ScopeType()] < layerRank[b.ScopeType()]
		}
		if order[a.Scope] != order[b.Scope] {
			return order[a.Scope] < order[b.Scope]
		}
		return a.ID < b.ID
	})
}

// attrLayers returns one layer per attribute value, by attribute name. A
// value's layer carries the knobs and disable_rules its definition gives
// it; rules reach it by scope attr:<name>=<value>.
func attrLayers(p *domain.Policy, attrs map[string]string) []layer {
	names := make([]string, 0, len(attrs))
	for k := range attrs {
		names = append(names, k)
	}
	sort.Strings(names)
	var out []layer
	for _, name := range names {
		l := layer{name: "attr:" + name + "=" + attrs[name]}
		if d := p.Attribute(name); d != nil {
			if al := d.Layers[attrs[name]]; al != nil {
				l.knobs, l.disable = al.Knobs, al.DisableRules
			}
		}
		out = append(out, l)
	}
	return out
}

// chatLayers lists a chat's (or public place's) own layers: global →
// audience:group|public → locale → group_kind:<kind> → attributes →
// platform → group:<id>.
func chatLayers(p *domain.Policy, g *domain.Group, ch *domain.PlatformLayer) []layer {
	ls := []layer{{name: "global", knobs: p.Knobs}, audienceLayer(p, g.Audience())}
	tag := chatLocale(p, g)
	loc := layer{name: "locale:" + tag}
	if l := p.Locales[tag]; l != nil {
		loc.knobs, loc.disable = l.Knobs, l.DisableRules
	}
	ls = append(ls, loc, layer{name: "group_kind:" + g.Kind})
	ls = append(ls, attrLayers(p, g.Attrs)...)
	if ch != nil {
		ls = append(ls, layer{name: "platform:" + ch.Name, knobs: ch.Knobs, disable: ch.DisableRules})
	}
	return withPacks(p, append(ls, layer{name: "group:" + g.ID, knobs: g.Knobs, disable: g.DisableRules}))
}

func chatLocale(p *domain.Policy, g *domain.Group) string {
	if g.Locale != "" {
		return g.Locale
	}
	return p.EffectiveLocale(&domain.Contact{})
}

// groupAccountsOn returns a chat's accounts on platform, primary first.
func groupAccountsOn(g *domain.Group, platform string) []domain.Account {
	var out []domain.Account
	for _, a := range domain.ByPreference(g.Accounts) {
		if a.Platform == platform {
			out = append(out, a)
		}
	}
	return out
}

// AgentDenialRuleID is the default packs' rule against denying being an
// agent (a rule like any other; the user may change or remove it):
// never deny being an agent or claim to be the user in person.
const AgentDenialRuleID = "no_denying_agent"

// InsultsRuleID is the default packs' rule against insults and belittling.
const InsultsRuleID = "no_insults"

// DisclosureRuleID is the default packs' disclosure rule; every brief with withheld
// sensitivity categories carries.
const DisclosureRuleID = "no_disclosure_above_clearance"

// ContactClearance resolves one contact's clearance and the layer that
// sets it ("default" when none does).
func ContactClearance(p *domain.Policy, c *domain.Contact) (string, string) {
	k, ok := resolveKnobs(layersFor(p, c, nil, domain.AudienceDM))["clearance"]
	if !ok {
		return domain.DefaultClearance, "default"
	}
	v, _ := k.Value.(string)
	return v, k.From
}

// ChatClearance is the lowest of the chat's own clearance (when it sets
// one) and every member's, key or not.
func ChatClearance(p *domain.Policy, g *domain.Group) (Knob, *LimitedBy) {
	var best Knob
	var lim *LimitedBy
	set := false
	if g.Knobs != nil && g.Knobs.Clearance != nil {
		best, set = Knob{Value: *g.Knobs.Clearance, From: "group:" + g.ID}, true
		lim = &LimitedBy{ID: g.ID, Name: g.Name, From: "group:" + g.ID}
	}
	for _, m := range g.Members {
		c := p.Contact(m.Contact)
		if c == nil {
			continue
		}
		v, from := ContactClearance(p, c)
		if !set || domain.ClearanceRank(v) < domain.ClearanceRank(best.Value.(string)) {
			best, set = Knob{Value: v, From: from, Recipient: c.ID}, true
			lim = &LimitedBy{ID: c.ID, Name: c.Name, Via: g.ID, From: from}
		}
	}
	if !set {
		return Knob{Value: domain.DefaultClearance, From: "default"}, &LimitedBy{ID: g.ID, Name: g.Name, From: "default"}
	}
	return best, lim
}

// disclosure fills the brief's disclosure from its combined clearance.
func disclosure(p *domain.Policy, b *Brief) Disclosure {
	level, _ := b.Knobs["clearance"].Value.(string)
	if level == "" {
		level = domain.DefaultClearance
	}
	d := Disclosure{Clearance: level, Withheld: []Withheld{}}
	for _, r := range b.To {
		if r.Clearance == level && r.limit != nil {
			l := *r.limit
			d.LimitedBy = &l
			break
		}
	}
	for _, s := range p.Withheld(level) {
		d.Withheld = append(d.Withheld, Withheld{ID: s.ID, Name: s.Name, Level: s.Level})
	}
	return d
}

// disclosureCheck is the disclosure check for the brief: the withheld
// categories with their terms, and who limits the clearance.
func disclosureCheck(p *domain.Policy, b *Brief) Check {
	var cats []any
	for _, w := range b.Disclosure.Withheld {
		s := p.SensitivityCategory(w.ID)
		terms := make([]any, len(s.Terms))
		for i, t := range s.Terms {
			terms[i] = t
		}
		cats = append(cats, map[string]any{"id": s.ID, "name": s.Name, "level": s.Level, "terms": terms})
	}
	params := map[string]any{"clearance": b.Disclosure.Clearance, "categories": cats}
	if lb := b.Disclosure.LimitedBy; lb != nil {
		params["recipient"] = lb.Name
		if lb.Via != "" {
			if g := p.Group(lb.Via); g != nil {
				params["via"] = g.Name
			}
		}
	}
	return Check{RuleID: DisclosureRuleID, Type: "disclosure", Params: params, Strength: "must", From: "clearance"}
}

// ClearanceFor is the lowest clearance among contacts and chats ids, and
// who sets it. Unknown ids are a *NotFoundError; a team or project is
// kind "chat".
func ClearanceFor(p *domain.Policy, ids []string) (string, *LimitedBy, error) {
	level, lowest := "", (*LimitedBy)(nil)
	for _, id := range ids {
		var v string
		var lim *LimitedBy
		switch g, c := p.Group(id), p.Contact(id); {
		case g != nil && g.Kind != domain.GroupChat:
			return "", nil, &NotFoundError{"chat", id}
		case g != nil:
			k, l := ChatClearance(p, g)
			v, lim = k.Value.(string), l
		case c != nil:
			from := ""
			v, from = ContactClearance(p, c)
			lim = &LimitedBy{ID: c.ID, Name: c.Name, From: from}
		default:
			return "", nil, &NotFoundError{"contact", id}
		}
		if level == "" || domain.ClearanceRank(v) < domain.ClearanceRank(level) {
			level, lowest = v, lim
		}
	}
	return level, lowest, nil
}

func withheldNames(ws []Withheld) []string {
	out := make([]string, 0, len(ws))
	for _, w := range ws {
		out = append(out, w.Name)
	}
	return out
}

func idsOf(rs []*domain.Rule) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.ID
	}
	return out
}

// categoriesOf is every sensitivity category as check params.
func categoriesOf(p *domain.Policy) []any {
	var cats []any
	for _, s := range p.Sensitivity {
		terms := make([]any, len(s.Terms))
		for i, t := range s.Terms {
			terms[i] = t
		}
		cats = append(cats, map[string]any{"id": s.ID, "name": s.Name, "level": s.Level, "terms": terms})
	}
	return cats
}

// stringList reads a check param that is a list of strings.
func stringList(v any) []string {
	switch l := v.(type) {
	case []string:
		return l
	case []any:
		out := make([]string, 0, len(l))
		for _, x := range l {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// contactNames lists every contact's name and aliases, longest first, for
// the contact_names check.
func contactNames(p *domain.Policy) []any {
	seen := map[string]bool{}
	var names []string
	for _, c := range p.Contacts {
		for _, n := range append([]string{c.Name}, c.Aliases...) {
			n = strings.TrimSpace(n)
			if len([]rune(n)) >= 2 && !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
		}
	}
	sort.SliceStable(names, func(i, j int) bool {
		if len([]rune(names[i])) != len([]rune(names[j])) {
			return len([]rune(names[i])) > len([]rune(names[j]))
		}
		return names[i] < names[j]
	})
	out := make([]any, len(names))
	for i, n := range names {
		out[i] = n
	}
	return out
}

// ScenarioLeftovers is a warning naming the rules and scenario settings
// that still sit on scenarios (removed in v0.11) and so no longer apply,
// or "" when there are none.
func ScenarioLeftovers(p *domain.Policy) string {
	var rules, scenarios []string
	for _, r := range p.Rules {
		if strings.HasPrefix(r.Scope, "scenario:") {
			rules = append(rules, r.ID)
		}
	}
	for _, sc := range p.Scenarios {
		if !sc.Knobs.IsZero() || len(sc.DisableRules) > 0 {
			scenarios = append(scenarios, "scenario:"+sc.ID)
		}
	}
	if len(rules) == 0 && len(scenarios) == 0 {
		return ""
	}
	var parts []string
	if len(rules) > 0 {
		parts = append(parts, "rules "+strings.Join(rules, ", "))
	}
	if len(scenarios) > 0 {
		parts = append(parts, "the settings on "+strings.Join(scenarios, ", "))
	}
	return "scenario_leftovers: scenarios were removed, so " + strings.Join(parts, " and ") + " no longer apply; move them to a person, chat, tag or message format"
}
