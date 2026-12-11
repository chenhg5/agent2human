package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
	"github.com/chenhg5/agent2human/internal/resolve"
)

// PersonRules is everything that applies to a person, by source.
type PersonRules struct {
	Person  PersonRef             `json:"person"`
	Sources []SourceAffects       `json:"sources"`
	Rules   []PersonRule          `json:"rules"`
	Knobs   []PersonKnob          `json:"knobs"`
	Changes []Change              `json:"changes,omitempty"`
	Version *domain.PolicyVersion `json:"policy_version,omitempty"`
	DryRun  bool                  `json:"dry_run,omitempty"`
	// Warning is set on a dry run that turns off a must, no_topic or
	// approve rule: the real call needs confirm.
	Warning string `json:"warning,omitempty"`
}

// SourceAffects is a layer and how many people it covers.
type SourceAffects struct {
	Source  Source `json:"source"`
	Affects int    `json:"affects"`
}

// PersonRule is a rule and its status for one person.
type PersonRule struct {
	Rule   RuleView `json:"rule"`
	Status string   `json:"status"` // active | off | overridden
	By     *Source  `json:"by,omitempty"`
	OnlyIn *Source  `json:"only_in,omitempty"`
	// Pack is the pack the rule comes from; Via is where that pack is
	// attached (the layer the rule applies at).
	Pack string  `json:"pack,omitempty"`
	Via  *Source `json:"via,omitempty"`
}

// PersonKnob is a setting's effective value for a person.
type PersonKnob struct {
	Path       string           `json:"path"`
	Value      any              `json:"value"`
	Source     Source           `json:"source"`
	Overridden []PersonKnobPrev `json:"overridden"`
}

// PersonKnobPrev is a wider layer's value that a setting overrides.
type PersonKnobPrev struct {
	Value  any    `json:"value"`
	Source Source `json:"source"`
}

// PersonRulesOf lists a person's rules and settings with their sources.
func (s *Service) PersonRulesOf(id string) (*PersonRules, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	return s.personRules(p, id)
}

func (s *Service) personRules(p *domain.Policy, id string) (*PersonRules, error) {
	e, err := resolve.Explain(p, id)
	if err != nil {
		return nil, contactNotFound(id)
	}
	lang := policyLang(p)
	c := p.Contact(id)
	out := &PersonRules{Person: s.personRef(s.guesses(), c), Sources: []SourceAffects{}, Rules: []PersonRule{}, Knobs: []PersonKnob{}}
	for _, l := range e.Layers {
		out.Sources = append(out.Sources, SourceAffects{Source: sourceOf(p, l, lang), Affects: len(membersOf(p, l))})
	}
	for _, st := range e.Rules {
		pr := PersonRule{Rule: ruleView(p, st.Rule, lang), Status: st.Status, Pack: st.Pack}
		if st.Pack != "" {
			src := sourceOf(p, st.Via, lang)
			pr.Via = &src
		}
		if st.By != "" {
			src := sourceOf(p, st.By, lang)
			pr.By = &src
		}
		if st.OnlyIn != "" {
			src := sourceOf(p, st.OnlyIn, lang)
			pr.OnlyIn = &src
		}
		out.Rules = append(out.Rules, pr)
	}
	for _, k := range e.Knobs {
		pk := PersonKnob{Path: k.Path, Value: k.Value, Source: sourceOf(p, knobLayer(k.From), lang), Overridden: []PersonKnobPrev{}}
		for _, o := range k.Overridden {
			pk.Overridden = append(pk.Overridden, PersonKnobPrev{Value: o.Value, Source: sourceOf(p, o.From, lang)})
		}
		out.Knobs = append(out.Knobs, pk)
	}
	return out, nil
}

// knobLayer is the layer a knob's From names; an adjusted value
// ("role:boss + familiarity:close") is credited to the last layer.
func knobLayer(from string) string {
	if i := strings.LastIndex(from, " + "); i >= 0 {
		return from[i+3:]
	}
	return from
}

// TurnRule turns an inherited rule off for one person (off true) or back
// on, through the person's disable_rules.
// Turning off a must, no_topic or approve rule needs confirm (a dry run
// returns the warning instead).
func (s *Service) TurnRule(personID, ruleID string, off, confirm, dryRun bool) (*PersonRules, error) {
	var warning string
	cmd := "rule on"
	if off {
		cmd = "rule off"
	}
	dec := &domain.Decision{RuleID: ruleID, Scope: "contact:" + personID}
	res, p, err := s.mutateConsent(cmd, dryRun, &warning, dec, func(p *domain.Policy) (*domain.MergeEvent, error) {
		c := p.Contact(personID)
		if c == nil {
			return nil, contactNotFound(personID)
		}
		r := p.Rule(ruleID)
		if r == nil {
			return nil, ruleNotFound(ruleID)
		}
		dec.RuleText = r.Statement
		if !off {
			c.DisableRules = filter(c.DisableRules, func(id string) bool { return id != ruleID })
			return nil, nil
		}
		if r.TurnOffNeedsConfirm() {
			warning = i18n.T(policyLang(p), "rule.off_must_warning")
			if !confirm && !dryRun {
				return nil, Invalid("confirmation_required", "tell the user: "+warning+"; once they agree, repeat with confirm (CLI --yes, HTTP ?confirm=1)",
					"rule %s is a %s rule; turning it off for %s needs confirmation", ruleID, r.Kind(), personID)
			}
		}
		if r.Scope == "contact:"+personID {
			return nil, Invalid("own_rule", "remove it with a2h rule remove --id "+ruleID, "rule %s is only for %s; remove it instead", ruleID, personID)
		}
		e, _ := resolve.Explain(p, personID)
		applies := false
		for _, st := range e.Rules {
			applies = applies || (st.Rule.ID == ruleID && st.OnlyIn == "")
		}
		if !applies {
			return nil, Invalid("rule_not_applicable", "list what applies with GET /api/people/"+personID+"/rules", "rule %s does not apply to %s", ruleID, personID)
		}
		if !domain.Contains(c.DisableRules, ruleID) {
			c.DisableRules = append(c.DisableRules, ruleID)
		}
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	out, err := s.personRules(p, personID)
	if err != nil {
		return nil, err
	}
	out.Changes, out.Version, out.DryRun = res.Changes, res.PolicyVersion, res.DryRun
	if res.DryRun {
		out.Warning = warning
	}
	return out, nil
}

// ScopeMembers is who a scope covers.
type ScopeMembers struct {
	Scope   string      `json:"scope"`
	Source  Source      `json:"source"`
	Count   int         `json:"count"`
	Members []PersonRef `json:"members"`
	// TurnedOff lists the wider rules this layer turns off (its exceptions).
	TurnedOff []RuleView `json:"turned_off"`
}

// MembersOf lists the people a scope covers.
func (s *Service) MembersOf(scope string) (*ScopeMembers, error) {
	scope = domain.CanonicalScope(scope)
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	if err := checkScopeExists(p, scope); err != nil {
		return nil, err
	}
	g := s.guesses()
	out := &ScopeMembers{Scope: scope, Source: sourceOf(p, scope, policyLang(p)), Members: []PersonRef{}}
	for _, c := range membersOf(p, scope) {
		out.Members = append(out.Members, s.personRef(g, c))
	}
	out.Count = len(out.Members)
	out.TurnedOff = []RuleView{}
	if list := disableLists(p)[scope]; list != nil {
		for _, id := range *list {
			if r := p.Rule(id); r != nil {
				out.TurnedOff = append(out.TurnedOff, ruleView(p, r, policyLang(p)))
			}
		}
	}
	return out, nil
}

func checkScopeExists(p *domain.Policy, scope string) error {
	if err := checkRuleScope(p, scope); err != nil {
		return err
	}
	t, id, _ := strings.Cut(scope, ":")
	found := true
	switch t {
	case "role":
		found = p.Role(id) != nil
	case "group":
		found = p.Group(id) != nil
	case "contact":
		found = p.Contact(id) != nil
	case "scenario":
		return scopeRemoved(scope)
	case "platform":
		found = domain.ValidatePlatformName(id) == nil // any platform name is a layer
	}
	if !found {
		return NotFound("scope_not_found", "check the id with a2h "+t+" list", "no %s %q", t, id)
	}
	return nil
}

// KnobsResult is a layer's settings after a change.
type KnobsResult struct {
	Scope         string                `json:"scope"`
	Source        Source                `json:"source"`
	Knobs         *domain.Knobs         `json:"knobs"`
	Changes       []Change              `json:"changes"`
	PolicyVersion *domain.PolicyVersion `json:"policy_version"`
	DryRun        bool                  `json:"dry_run,omitempty"`
	Warnings      []string              `json:"warnings,omitempty"`
	StillApprove  []ApproveRule         `json:"still_approve,omitempty"`
}

// layerKnobs returns the knobs field of a scope's layer, creating a tag
// or locale layer when needed.
func layerKnobs(p *domain.Policy, scope string) (**domain.Knobs, error) {
	t, id, _ := strings.Cut(scope, ":")
	switch t {
	case "global":
		if id == "" {
			return &p.Knobs, nil
		}
	case "role":
		if r := p.Role(id); r != nil {
			return &r.Knobs, nil
		}
	case "tag":
		if !domain.Contains(p.DeclaredTags(), id) {
			return nil, NotFound("tag_not_found", "create it first with a2h tag add --name "+id, "no tag %q", id)
		}
		if p.Tag(id) == nil {
			p.Tags = append(p.Tags, domain.TagLayer{Name: id})
		}
		return &p.Tag(id).Knobs, nil
	case "group":
		if g := p.Group(id); g != nil {
			return &g.Knobs, nil
		}
	case "contact":
		if c := p.Contact(id); c != nil {
			return &c.Knobs, nil
		}
	case "scenario":
		return nil, scopeRemoved(scope)
	case "platform":
		if domain.ValidatePlatformName(id) == nil {
			return &p.PlatformLayerFor(id).Knobs, nil
		}
	case "audience":
		if !domain.Contains(domain.AudienceKinds, id) {
			break
		}
		if p.Audiences == nil {
			p.Audiences = map[string]*domain.AudienceLayer{}
		}
		if p.Audiences[id] == nil {
			p.Audiences[id] = &domain.AudienceLayer{}
		}
		return &p.Audiences[id].Knobs, nil
	case "pack":
		if pk := p.Pack(id); pk != nil {
			return &pk.Knobs, nil
		}
		return nil, packNotFound(id)
	case "locale":
		tag := domain.CanonicalLocale(id)
		if !domain.ValidLocale(tag) {
			break
		}
		if p.Locales == nil {
			p.Locales = map[string]*domain.LocaleLayer{}
		}
		if p.Locales[tag] == nil {
			p.Locales[tag] = &domain.LocaleLayer{}
		}
		return &p.Locales[tag].Knobs, nil
	default:
		return nil, Invalid("invalid_scope", "settings hang on global, role:<id>, tag:<name>, group:<id>, contact:<id>, locale:<tag> or platform:<name>", "%q has no settings", scope)
	}
	return nil, NotFound("scope_not_found", "check the id with a2h "+t+" list", "no %s %q", t, id)
}

// PatchKnobs applies a JSON merge patch (RFC 7386) to a layer's settings:
// a value sets a setting, null clears it.
func (s *Service) PatchKnobs(scope string, patch []byte, dryRun, confirm bool) (*KnobsResult, error) {
	scope = domain.CanonicalScope(scope)
	var patchMap map[string]any
	if err := json.Unmarshal(patch, &patchMap); err != nil || patchMap == nil {
		return nil, Invalid("invalid_patch", "send a JSON object such as {\"formality\": 4, \"emoji\": null}", "the settings change is not a JSON object")
	}
	res, p, err := s.mutateConfirmed("knob set", dryRun, confirm, func(p *domain.Policy) (*domain.MergeEvent, error) {
		k, err := layerKnobs(p, scope)
		if err != nil {
			return nil, err
		}
		cur := map[string]any{}
		if *k != nil {
			raw, _ := json.Marshal(*k)
			json.Unmarshal(raw, &cur)
		}
		merged := mergePatch(cur, patchMap)
		raw, _ := json.Marshal(merged)
		var next domain.Knobs
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&next); err != nil {
			var typeErr *json.UnmarshalTypeError
			if errors.As(err, &typeErr) {
				return nil, Invalid("invalid_knob", "see docs/policy.md for the settings and their values", "%s has the wrong type", typeErr.Field)
			}
			return nil, Invalid("invalid_knob", "see docs/policy.md for the settings and their values", "%s", strings.TrimPrefix(err.Error(), "json: "))
		}
		if next.IsZero() {
			*k = nil
		} else {
			*k = &next
		}
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	out := &KnobsResult{Scope: scope, Source: sourceOf(p, scope, policyLang(p)), Changes: res.Changes, PolicyVersion: res.PolicyVersion, DryRun: res.DryRun,
		Warnings: res.Warnings, StillApprove: res.StillApprove}
	if k, err := layerKnobs(p, scope); err == nil {
		out.Knobs = *k
	}
	return out, nil
}

// mergePatch applies an RFC 7386 merge patch to target.
func mergePatch(target, patch map[string]any) map[string]any {
	for k, v := range patch {
		if v == nil {
			delete(target, k)
			continue
		}
		if pv, ok := v.(map[string]any); ok {
			tv, _ := target[k].(map[string]any)
			if tv == nil {
				tv = map[string]any{}
			}
			if m := mergePatch(tv, pv); len(m) > 0 {
				target[k] = m
			} else {
				delete(target, k)
			}
			continue
		}
		target[k] = v
	}
	return target
}

// scopeRemoved refuses new rules and settings on a scenario (removed in
// v0.11).
func scopeRemoved(scope string) *Error {
	return Invalid("scope_removed", "put it on a person (contact:<id>), a chat (group:<id>), a tag (tag:<name>) or a message format (format.template) instead",
		"%s: scenarios were removed in a2h v0.11; nothing new can be put on one", scope)
}
