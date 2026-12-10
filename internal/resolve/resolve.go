// Package resolve merges policy layers into a communication brief for
// `a2h brief get`. It is pure: a policy snapshot and a request in, a Brief
// out; no I/O. Merge rules (a2h-design 2.3):
//
//  1. Knobs (except honorific, which stays on each recipient): layers apply
//     global → locale (the recipient's BCP 47 locale) → role chain (parent
//     → child; secondary roles first, the primary role last so it wins) →
//     scenario → channel → contact; the most specific layer that sets a
//     knob wins.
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
	"sort"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
)

// Input selects what to resolve.
type Input struct {
	To            []string // contact ids, in the caller's order
	Scenario      string
	Channel       string // optional
	PolicyVersion string // copied into the brief
}

// NotFoundError reports an unknown contact, scenario or channel.
type NotFoundError struct {
	Kind string // contact | scenario | channel
	ID   string
}

func (e *NotFoundError) Error() string { return fmt.Sprintf("no %s %q", e.Kind, e.ID) }

// Brief is the effective policy for writing to To in Scenario.
type Brief struct {
	To            []Recipient     `json:"to"`
	Locale        string          `json:"locale"` // the recipients' locale (the first one's if they differ)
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
	Disabled      []Disabled      `json:"disabled"`
	Warnings      []string        `json:"warnings"`
}

// Recipient is one addressee.
type Recipient struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Roles       []string `json:"roles"`
	PrimaryRole string   `json:"primary_role,omitempty"`
	Locale      string   `json:"locale"`              // BCP 47; the contact's, else the policy default
	Honorific   string   `json:"honorific,omitempty"` // how to address this person; per recipient, never merged
	// Reach lists the recipient's accounts on the brief's channel platform
	// (when the channel id names a platform, e.g. lark or wechat), unmasked.
	Reach []domain.Account `json:"reach,omitempty"`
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
	RuleID   string         `json:"rule_id"`
	Text     string         `json:"text"`
	Strength string         `json:"strength"`
	From     string         `json:"from"`
	Rubric   map[string]any `json:"rubric,omitempty"`
	Status   string         `json:"status"` // not_evaluated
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
}

// Numeric knobs that only tighten.
var (
	minKnobs = map[string]bool{"length.max_chars": true, "length.max_lines": true}
	maxKnobs = map[string]bool{"timing.cooldown_minutes": true}
)

// Resolve builds the brief.
func Resolve(p *domain.Policy, in Input) (*Brief, error) {
	sc := p.Scenario(in.Scenario)
	if sc == nil {
		return nil, &NotFoundError{"scenario", in.Scenario}
	}
	var ch *domain.Channel
	if in.Channel != "" {
		for i := range p.Channels {
			if p.Channels[i].ID == in.Channel {
				ch = &p.Channels[i]
			}
		}
		if ch == nil {
			return nil, &NotFoundError{"channel", in.Channel}
		}
	}
	if len(in.To) == 0 {
		return nil, &NotFoundError{"contact", ""}
	}
	b := &Brief{Scenario: Ref{sc.ID, sc.Name}, PolicyVersion: in.PolicyVersion, Template: sc.Template,
		Must: []Item{}, Should: []Item{}, Avoid: []Item{}, Checks: []Check{}, JudgeItems: []JudgeItem{}, Disabled: []Disabled{}, Warnings: []string{},
		Gate: Gate{Approval: "none", Reasons: []GateReason{}}}
	if b.Template == nil {
		b.Template = []string{}
	}
	if ch != nil {
		b.Channel = &Ref{ch.ID, ch.Name}
	}

	var perKnobs []map[string]Knob
	order := map[string]int{} // layer name → first position seen, for output order
	active := map[string]*domain.Rule{}
	disabledBy := map[string]string{}
	seen := map[string]bool{}
	for _, id := range in.To {
		if seen[id] {
			continue
		}
		seen[id] = true
		c := p.Contact(id)
		if c == nil {
			return nil, &NotFoundError{"contact", id}
		}
		roles := make([]string, 0, len(c.Roles))
		for _, r := range c.Roles {
			roles = append(roles, r.Role)
		}
		b.To = append(b.To, Recipient{ID: c.ID, Name: c.Name, Roles: roles, PrimaryRole: c.PrimaryRole(), Locale: p.EffectiveLocale(c)})
		if ch != nil {
			b.To[len(b.To)-1].Reach = accountsOn(c, domain.CanonicalPlatform(ch.ID))
		}
		switch {
		case len(c.Roles) == 0:
			b.Warnings = append(b.Warnings, fmt.Sprintf("%s has no role: only global, scenario, channel and contact layers apply", c.ID))
		case c.PrimaryRole() == "" && len(c.Roles) > 1:
			b.Warnings = append(b.Warnings, fmt.Sprintf("%s has several roles and none is primary: the last listed role (%s) takes precedence", c.ID, roles[len(roles)-1]))
		}

		layers := layersFor(p, c, sc, ch)
		for _, l := range layers {
			if _, ok := order[l.name]; !ok {
				order[l.name] = len(order)
			}
		}
		knobs := resolveKnobs(layers)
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
		b.Warnings = append(b.Warnings, fmt.Sprintf("several recipients (%s): each was resolved alone, then knobs combined to the strictest and most formal values, rules and approvals unioned", strings.Join(ids, ", ")))
	}
	var warns []string
	b.Knobs, warns = combineKnobs(b.To, perKnobs)
	b.Warnings = append(b.Warnings, warns...)

	rules := make([]*domain.Rule, 0, len(active))
	for _, r := range active {
		rules = append(rules, r)
	}
	sortRules(rules, order)
	for _, r := range rules {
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
		if r.Has("check") && r.Check != nil {
			params := map[string]any{}
			typ, _ := r.Check["type"].(string)
			for k, v := range r.Check {
				if k != "type" {
					params[k] = v
				}
			}
			b.Checks = append(b.Checks, Check{RuleID: r.ID, Type: typ, Params: params, Strength: r.Strength, From: r.Scope})
		}
		if r.Has("judge") {
			b.JudgeItems = append(b.JudgeItems, JudgeItem{RuleID: r.ID, Text: r.Statement, Strength: r.Strength, From: r.Scope, Rubric: r.Rubric, Status: "not_evaluated"})
		}
		if r.Has("approval") {
			b.Gate.Approval = "required"
			b.Gate.Reasons = append(b.Gate.Reasons, GateReason{RuleID: r.ID, Text: r.Statement, From: r.Scope})
		}
	}
	b.Checks = append(b.Checks, knobChecks(b.Knobs)...)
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
	return b, nil
}

// layersFor lists a recipient's layers from least to most specific.
func layersFor(p *domain.Policy, c *domain.Contact, sc *domain.Scenario, ch *domain.Channel) []layer {
	ls := []layer{{name: "global", knobs: p.Knobs}}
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
	if sc != nil {
		ls = append(ls, layer{name: "scenario:" + sc.ID, knobs: sc.Knobs, disable: sc.DisableRules})
	}
	if ch != nil {
		ls = append(ls, layer{name: "channel:" + ch.ID, knobs: ch.Knobs, disable: ch.DisableRules})
	}
	ls = append(ls, layer{name: "contact:" + c.ID, knobs: c.Knobs, disable: c.DisableRules})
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
		if _, ok := idx[r.Scope]; ok && r.IsEnabled() {
			applies[r.ID] = r
		}
	}
	disabled := map[string]string{}
	var warns []string
	for _, l := range ls {
		for _, id := range l.disable {
			r := applies[id]
			switch {
			case r == nil:
				// The rule does not apply to this recipient; nothing to turn off.
			case !r.IsOverridable():
				warns = append(warns, fmt.Sprintf("%s cannot disable %s: %s rules are not overridable", l.name, id, r.Strength))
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
		if differ && !minKnobs[path] && !maxKnobs[path] && path != "formality" && path != "emoji" && path != "length.level" {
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

var layerRank = map[string]int{"global": 0, "locale": 1, "role": 2, "scenario": 3, "channel": 4, "contact": 5}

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
