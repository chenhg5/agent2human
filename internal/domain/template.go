package domain

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// FormatDef is a message format the user defines (policy formats): named
// slots the agent fills in, and how it looks on platforms that can show
// cards. A layer picks one with the setting format.template.
type FormatDef struct {
	ID          string                 `yaml:"id" json:"id"`
	Name        string                 `yaml:"name" json:"name"`
	Description string                 `yaml:"description,omitempty" json:"description,omitempty"`
	Slots       []FormatSlot           `yaml:"slots" json:"slots"`
	Look        map[string]*FormatLook `yaml:"look,omitempty" json:"look,omitempty"`
	// Example fills the slots for a preview (a2h format preview).
	Example map[string]any `yaml:"example,omitempty" json:"example,omitempty"`
}

// FormatSlot is one part of a format.
type FormatSlot struct {
	ID       string `yaml:"id" json:"id"`
	Label    string `yaml:"label" json:"label"`
	Kind     string `yaml:"kind" json:"kind"` // line | text | list | ask | links | fields
	Required bool   `yaml:"required,omitempty" json:"required,omitempty"`
	MaxChars int    `yaml:"max_chars,omitempty" json:"max_chars,omitempty"` // per line or item
	MaxItems int    `yaml:"max_items,omitempty" json:"max_items,omitempty"` // list, links, fields
}

// FormatLook is how a format looks on one platform (lark, slack).
type FormatLook struct {
	HeaderColor string   `yaml:"header_color,omitempty" json:"header_color,omitempty"` // lark
	Fold        []string `yaml:"fold,omitempty" json:"fold,omitempty"`                 // slot ids shown folded (lark)
}

// Format values.
var (
	SlotKinds = []string{"line", "text", "list", "ask", "links", "fields"}
	// LookPlatforms are the platforms a format can say how it looks on;
	// every other platform gets plain text.
	LookPlatforms = []string{"lark", "slack"}
	// LarkHeaderColors are the header templates of Feishu/Lark cards.
	LarkHeaderColors = []string{"blue", "wathet", "turquoise", "green", "yellow", "orange", "red", "carmine", "violet", "purple", "indigo", "grey", "default"}
)

// Format returns the format with this id, or nil.
func (p *Policy) Format(id string) *FormatDef {
	for i := range p.Formats {
		if p.Formats[i].ID == id {
			return &p.Formats[i]
		}
	}
	return nil
}

// Slot returns the slot with this id, or nil.
func (f *FormatDef) Slot(id string) *FormatSlot {
	for i := range f.Slots {
		if f.Slots[i].ID == id {
			return &f.Slots[i]
		}
	}
	return nil
}

// Folded reports whether a slot is shown folded on platform.
func (f *FormatDef) Folded(platform, slot string) bool {
	l := f.Look[platform]
	return l != nil && Contains(l.Fold, slot)
}

// ValidateFormat checks one format definition; path prefixes problems.
func ValidateFormat(path string, f FormatDef) []Problem {
	var ps []Problem
	add := func(p, format string, args ...any) { ps = append(ps, Problem{p, fmt.Sprintf(format, args...)}) }
	switch {
	case f.ID == "":
		add(path+".id", "is required")
	case !idRE.MatchString(f.ID):
		add(path+".id", "%q must be lowercase letters, digits and _ and start with a letter", f.ID)
	}
	if strings.TrimSpace(f.Name) == "" {
		add(path+".name", "is required")
	}
	seen := map[string]bool{}
	for i, s := range f.Slots {
		sp := fmt.Sprintf("%s.slots[%d]", path, i)
		switch {
		case s.ID == "":
			add(sp+".id", "is required")
		case !idRE.MatchString(s.ID):
			add(sp+".id", "%q must be lowercase letters, digits and _ and start with a letter", s.ID)
		case seen[s.ID]:
			add(sp+".id", "duplicate slot %q", s.ID)
		}
		seen[s.ID] = true
		if strings.TrimSpace(s.Label) == "" {
			add(sp+".label", "is required")
		}
		if !Contains(SlotKinds, s.Kind) {
			add(sp+".kind", "must be one of %v", SlotKinds)
		}
		if s.MaxChars < 0 || s.MaxItems < 0 {
			add(sp, "max_chars and max_items must be >= 0")
		}
	}
	for platform, l := range f.Look {
		lp := path + ".look." + platform
		if !Contains(LookPlatforms, platform) {
			add(lp, "only %v have a look; other platforms get plain text", LookPlatforms)
			continue
		}
		if l == nil {
			continue
		}
		if l.HeaderColor != "" && !Contains(LarkHeaderColors, l.HeaderColor) {
			add(lp+".header_color", "must be one of %v", LarkHeaderColors)
		}
		for _, id := range l.Fold {
			if !seen[id] {
				add(lp+".fold", "no slot %q", id)
			}
		}
	}
	if f.Example != nil {
		for _, p := range f.CheckSlots(f.Example) {
			if p.Code != "missing" {
				add(path+".example."+p.Slot, "%s", p.Code)
			}
		}
	}
	return ps
}

// SlotProblem is what is wrong with one slot of a draft: missing (a
// required slot is empty), too_long (a line or item over max_chars),
// too_many (more items than max_items), wrong_kind, unknown (no such slot).
type SlotProblem struct {
	Slot  string `json:"slot"`
	Code  string `json:"code"`
	Item  int    `json:"item,omitempty"` // 1-based, for list items
	Count int    `json:"count,omitempty"`
	Limit int    `json:"limit,omitempty"`
}

// SlotValue is a slot's content decoded by kind.
type SlotValue struct {
	Text   string
	Items  []string
	Ask    *Ask
	Links  []Link
	Fields [][2]string
}

// decodeSlot turns a JSON-ish value into a slot's content; ok false when
// the value does not fit the kind.
func decodeSlot(kind string, v any) (SlotValue, bool) {
	var out SlotValue
	raw, _ := json.Marshal(v)
	switch kind {
	case "line", "text":
		s, ok := v.(string)
		out.Text = strings.TrimSpace(s)
		return out, ok
	case "list":
		if s, ok := v.(string); ok { // one item given as a string
			out.Items = []string{strings.TrimSpace(s)}
			return out, true
		}
		var items []string
		if err := json.Unmarshal(raw, &items); err != nil {
			return out, false
		}
		for _, it := range items {
			if it = strings.TrimSpace(it); it != "" {
				out.Items = append(out.Items, it)
			}
		}
		return out, true
	case "ask":
		var a Ask
		if err := json.Unmarshal(raw, &a); err != nil {
			if s, ok := v.(string); ok {
				return SlotValue{Ask: &Ask{Question: strings.TrimSpace(s)}}, true
			}
			return out, false
		}
		a.Question = strings.TrimSpace(a.Question)
		out.Ask = &a
		return out, true
	case "links":
		var ls []Link
		if err := json.Unmarshal(raw, &ls); err != nil {
			return out, false
		}
		out.Links = ls
		return out, true
	case "fields":
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err == nil {
			keys := make([]string, 0, len(m))
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				out.Fields = append(out.Fields, [2]string{k, fmt.Sprint(m[k])})
			}
			return out, true
		}
		var list []struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		}
		if err := json.Unmarshal(raw, &list); err != nil {
			return out, false
		}
		for _, f := range list {
			out.Fields = append(out.Fields, [2]string{f.Key, f.Value})
		}
		return out, true
	}
	return out, false
}

func (v SlotValue) empty() bool {
	return v.Text == "" && len(v.Items) == 0 && (v.Ask == nil || v.Ask.Question == "") && len(v.Links) == 0 && len(v.Fields) == 0
}

// SlotValues decodes a draft's slots for this format, in slot order;
// slots that are missing, empty or of the wrong kind are left out.
func (f *FormatDef) SlotValues(slots map[string]any) []struct {
	Slot  FormatSlot
	Value SlotValue
} {
	var out []struct {
		Slot  FormatSlot
		Value SlotValue
	}
	for _, s := range f.Slots {
		v, present := slots[s.ID]
		if !present {
			continue
		}
		val, ok := decodeSlot(s.Kind, v)
		if !ok || val.empty() {
			continue
		}
		out = append(out, struct {
			Slot  FormatSlot
			Value SlotValue
		}{s, val})
	}
	return out
}

// CheckSlots lists what is wrong with a draft's slots for this format.
func (f *FormatDef) CheckSlots(slots map[string]any) []SlotProblem {
	var ps []SlotProblem
	for id := range slots {
		if f.Slot(id) == nil {
			ps = append(ps, SlotProblem{Slot: id, Code: "unknown"})
		}
	}
	for _, s := range f.Slots {
		v, present := slots[s.ID]
		if !present || v == nil {
			if s.Required {
				ps = append(ps, SlotProblem{Slot: s.ID, Code: "missing"})
			}
			continue
		}
		val, ok := decodeSlot(s.Kind, v)
		if !ok {
			ps = append(ps, SlotProblem{Slot: s.ID, Code: "wrong_kind"})
			continue
		}
		if val.empty() {
			if s.Required {
				ps = append(ps, SlotProblem{Slot: s.ID, Code: "missing"})
			}
			continue
		}
		if s.Kind == "line" && strings.Contains(val.Text, "\n") {
			ps = append(ps, SlotProblem{Slot: s.ID, Code: "wrong_kind"})
		}
		count := len(val.Items) + len(val.Links) + len(val.Fields)
		if s.MaxItems > 0 && count > s.MaxItems {
			ps = append(ps, SlotProblem{Slot: s.ID, Code: "too_many", Count: count, Limit: s.MaxItems})
		}
		if s.MaxChars > 0 {
			texts := append([]string{val.Text}, val.Items...)
			if val.Ask != nil {
				texts = append(texts, val.Ask.Question)
			}
			for i, t := range texts {
				if n := utf8.RuneCountInString(t); n > s.MaxChars {
					item := 0
					if i > 0 {
						item = i
					}
					ps = append(ps, SlotProblem{Slot: s.ID, Code: "too_long", Item: item, Count: n, Limit: s.MaxChars})
				}
			}
		}
	}
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].Slot < ps[j].Slot })
	return ps
}

// SlotsText is the slots as plain text, slot by slot with its label: what
// a platform without cards shows, and what the other rules check.
func (f *FormatDef) SlotsText(slots map[string]any, lang string) string {
	colon := ": "
	if lang == "zh" {
		colon = "："
	}
	var parts []string
	for _, sv := range f.SlotValues(slots) {
		body := sv.Value.PlainText(lang)
		if sv.Slot.Kind == "line" && sv.Slot.ID == f.TitleSlot() {
			parts = append(parts, body)
			continue
		}
		if sv.Slot.Kind == "line" || sv.Slot.Kind == "text" && !strings.Contains(body, "\n") {
			parts = append(parts, sv.Slot.Label+colon+body)
			continue
		}
		parts = append(parts, strings.TrimRight(sv.Slot.Label+colon, " ")+"\n"+body)
	}
	return strings.Join(parts, "\n\n")
}

// TitleSlot is the slot shown as the card's header: the first line slot,
// or "" when there is none.
func (f *FormatDef) TitleSlot() string {
	if len(f.Slots) > 0 && f.Slots[0].Kind == "line" {
		return f.Slots[0].ID
	}
	return ""
}

// PlainText is a slot value as plain text.
func (v SlotValue) PlainText(lang string) string {
	var lines []string
	switch {
	case v.Text != "":
		return v.Text
	case len(v.Items) > 0:
		for _, it := range v.Items {
			lines = append(lines, "- "+it)
		}
	case v.Ask != nil:
		q := v.Ask.Question
		if v.Ask.Deadline != "" {
			if lang == "zh" {
				q += "（截止：" + v.Ask.Deadline + "）"
			} else {
				q += " (due: " + v.Ask.Deadline + ")"
			}
		}
		lines = append(lines, q)
		for i, o := range v.Ask.Options {
			lines = append(lines, fmt.Sprintf("%d. %s", i+1, o))
		}
	case len(v.Links) > 0:
		for _, l := range v.Links {
			if l.Title != "" {
				lines = append(lines, l.Title+": "+l.URL)
			} else {
				lines = append(lines, l.URL)
			}
		}
	case len(v.Fields) > 0:
		colon := ": "
		if lang == "zh" {
			colon = "："
		}
		for _, kv := range v.Fields {
			lines = append(lines, kv[0]+colon+kv[1])
		}
	}
	return strings.Join(lines, "\n")
}

// TemplateUsers lists the layers (as scopes) whose format.template picks
// format id, sorted.
func (p *Policy) TemplateUsers(id string) []string {
	var out []string
	check := func(scope string, k *Knobs) {
		if k != nil && k.Format != nil && k.Format.Template != nil && *k.Format.Template == id {
			out = append(out, scope)
		}
	}
	check("global", p.Knobs)
	for tag, l := range p.Locales {
		if l != nil {
			check("locale:"+tag, l.Knobs)
		}
	}
	for k, l := range p.Audiences {
		if l != nil {
			check("audience:"+k, l.Knobs)
		}
	}
	for _, r := range p.Roles {
		check("role:"+r.ID, r.Knobs)
	}
	for _, s := range p.Scenarios {
		check("scenario:"+s.ID, s.Knobs)
	}
	for _, pl := range p.Platforms {
		check("platform:"+pl.Name, pl.Knobs)
	}
	for _, c := range p.Contacts {
		check("contact:"+c.ID, c.Knobs)
	}
	for _, g := range p.Groups {
		check("group:"+g.ID, g.Knobs)
	}
	for _, pk := range p.Packs {
		check("pack:"+pk.ID, pk.Knobs)
	}
	for _, t := range p.Tags {
		check("tag:"+t.Name, t.Knobs)
	}
	for _, a := range p.Attributes {
		for v, l := range a.Layers {
			if l != nil {
				check("attr:"+a.Name+"="+v, l.Knobs)
			}
		}
	}
	sort.Strings(out)
	return out
}

// ClearTemplate removes format.template = id from every layer.
func (p *Policy) ClearTemplate(id string) {
	for _, k := range p.allKnobs() {
		if *k.v != nil && (*k.v).Format != nil && (*k.v).Format.Template != nil && *(*k.v).Format.Template == id {
			(*k.v).Format.Template = nil
			if *(*k.v).Format == (Format{}) {
				(*k.v).Format = nil
			}
			if (*k.v).IsZero() {
				*k.v = nil
			}
		}
	}
}

// MinSlotsText is the shortest text this format can show: every required
// slot holding a single character, labels included. Policy validation
// compares it with character limits.
func (f *FormatDef) MinSlotsText(lang string) string {
	slots := map[string]any{}
	for _, s := range f.Slots {
		if !s.Required {
			continue
		}
		switch s.Kind {
		case "list":
			slots[s.ID] = []any{"x"}
		case "ask":
			slots[s.ID] = map[string]any{"question": "x"}
		case "links":
			slots[s.ID] = []any{map[string]any{"url": "x"}}
		case "fields":
			slots[s.ID] = map[string]any{"x": "x"}
		default:
			slots[s.ID] = "x"
		}
	}
	return f.SlotsText(slots, lang)
}
