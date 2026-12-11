package resolve

import (
	"sort"

	"github.com/chenhg5/agent2human/internal/domain"
)

// Explanation is everything that applies to one person in a one-to-one
// message, before any scenario or channel: the layers, each rule with its
// status, and each knob with the values it overrides.
type Explanation struct {
	Layers []string    // scopes from widest to narrowest: global, locale:…, role:…, tag:…, contact:…
	Rules  []RuleState // by layer, then rule id; group rules (OnlyIn) last
	Knobs  []KnobState // by path
}

// RuleState is a rule and whether it applies.
type RuleState struct {
	Rule   *domain.Rule
	Status string // active | off (the person's own disable_rules) | overridden (a narrower shared layer's)
	By     string // the layer that turned it off
	OnlyIn string // group:<id> for rules of a group the person is in
	Pack   string // the pack the rule comes from, if any
	Via    string // the layer it applies at: its scope, or where its pack is attached
}

// KnobState is a knob's effective value and source, and the values of
// wider layers it overrides.
type KnobState struct {
	Path       string
	Value      any
	From       string
	Overridden []KnobValue
}

// KnobValue is one layer's value of a knob.
type KnobValue struct {
	Value any
	From  string
}

// Explain lists a contact's layers, rules and knobs.
func Explain(p *domain.Policy, contactID string) (*Explanation, error) {
	c := p.Contact(contactID)
	if c == nil {
		return nil, &NotFoundError{"contact", contactID}
	}
	ls := layersFor(p, c, nil, nil, domain.AudienceDM)
	e := &Explanation{}
	order := map[string]int{}
	for i, l := range ls {
		if _, seen := order[l.name]; seen {
			continue // a pack's knobs share their layer's name
		}
		e.Layers = append(e.Layers, l.name)
		order[l.name] = i
	}
	applies, disabled, _ := resolveRules(p, ls)
	for i := range p.Rules {
		r := &p.Rules[i]
		via, in := ruleScopeIn(p, r, order)
		if !in || !r.IsEnabled() {
			continue
		}
		st := RuleState{Rule: r, Status: "active", Via: via}
		if r.ScopeType() == "pack" {
			st.Pack = r.ScopeID()
		}
		if _, ok := applies[r.ID]; !ok {
			st.By = disabled[r.ID]
			st.Status = "overridden"
			if st.By == "contact:"+c.ID {
				st.Status = "off"
			}
		}
		e.Rules = append(e.Rules, st)
	}
	sort.SliceStable(e.Rules, func(i, j int) bool {
		a, b := e.Rules[i], e.Rules[j]
		if order[a.Via] != order[b.Via] {
			return order[a.Via] < order[b.Via]
		}
		return a.Rule.ID < b.Rule.ID
	})
	for _, m := range p.MembershipsOf(c.ID) {
		for i := range p.Rules {
			if r := &p.Rules[i]; r.Scope == "group:"+m.Group && r.IsEnabled() {
				e.Rules = append(e.Rules, RuleState{Rule: r, Status: "active", OnlyIn: r.Scope, Via: r.Scope})
			}
		}
	}
	effective := resolveKnobs(ls)
	history := map[string][]KnobValue{}
	for _, l := range ls {
		for path, v := range flatten(l.knobs) {
			history[path] = append(history[path], KnobValue{Value: v, From: l.name})
		}
	}
	for path, k := range effective {
		st := KnobState{Path: path, Value: k.Value, From: k.From}
		for _, h := range history[path] {
			if h.From != k.From {
				st.Overridden = append(st.Overridden, h)
			}
		}
		e.Knobs = append(e.Knobs, st)
	}
	sort.Slice(e.Knobs, func(i, j int) bool { return e.Knobs[i].Path < e.Knobs[j].Path })
	return e, nil
}
