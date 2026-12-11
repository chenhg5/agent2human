package app

import (
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
)

// layerDisables returns the disable_rules list of a layer a rule can be
// turned off in: an audience, a platform or a tag (their layer is created
// when needed), a role, a group or a contact.
func layerDisables(p *domain.Policy, scope string) (*[]string, error) {
	t, id, _ := strings.Cut(scope, ":")
	switch t {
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
		return &p.Audiences[id].DisableRules, nil
	case "role":
		if r := p.Role(id); r != nil {
			return &r.DisableRules, nil
		}
		return nil, NotFound("role_not_found", "list roles with a2h role list", "no role %q", id)
	case "tag":
		if !domain.Contains(p.DeclaredTags(), id) {
			return nil, NotFound("tag_not_found", "create it first with a2h tag add --name "+id, "no tag %q", id)
		}
		if p.Tag(id) == nil {
			p.Tags = append(p.Tags, domain.TagLayer{Name: id})
		}
		return &p.Tag(id).DisableRules, nil
	case "group":
		if g := p.Group(id); g != nil {
			return &g.DisableRules, nil
		}
		return nil, groupNotFound(id)
	case "contact":
		if c := p.Contact(id); c != nil {
			return &c.DisableRules, nil
		}
		return nil, contactNotFound(id)
	case "platform":
		if err := domain.ValidatePlatformName(id); err != nil {
			return nil, Invalid("invalid_scope", "a platform name has no spaces, colons or commas", "%s", err.Error())
		}
		return &p.PlatformLayerFor(id).DisableRules, nil
	}
	return nil, Invalid("invalid_scope", "turn a rule off in audience:<dm|group|public>, platform:<name>, role:<id>, tag:<name>, group:<id> or contact:<id>", "rules cannot be turned off in %q", scope)
}

// turnOffIn turns wider rule w off in layer scope. confirm is the user's
// consent, which must, no_topic and approve rules need unless dryRun; the
// returned warning says what turning it off means.
func turnOffIn(p *domain.Policy, scope string, w *domain.Rule, confirm, dryRun bool) (string, error) {
	if !p.CanTurnOffIn(w, scope) {
		return "", Invalid("invalid_scope", "a layer can only turn off rules from wider layers (anywhere, an audience, a role it extends, ...) or from a pack attached to it; change or remove the rule itself instead",
			"rule %s hangs on %s, which is not wider than %s", w.ID, w.Scope, scope)
	}
	list, err := layerDisables(p, scope)
	if err != nil {
		return "", err
	}
	var warning string
	if w.TurnOffNeedsConfirm() {
		warning = i18n.T(policyLang(p), "rule.off_must_warning")
		if !confirm && !dryRun {
			return "", Invalid("confirmation_required", "tell the user: "+warning+"; once they agree, repeat with confirm (CLI --yes, HTTP ?confirm=1)",
				"rule %s is a %s rule; turning it off for %s needs confirmation", w.ID, w.Kind(), scope)
		}
	}
	if !domain.Contains(*list, w.ID) {
		*list = append(*list, w.ID)
	}
	return warning, nil
}

// turnOnIn takes rule id off layer scope's disable_rules.
func turnOnIn(p *domain.Policy, scope, id string) error {
	list, err := layerDisables(p, scope)
	if err != nil {
		return err
	}
	*list = filter(*list, func(r string) bool { return r != id })
	if len(*list) == 0 {
		*list = nil
	}
	return nil
}

// LayerRuleResult is a rule turned off or on for a whole layer.
type LayerRuleResult struct {
	Scope   string      `json:"scope"`
	Source  Source      `json:"source"`
	RuleID  string      `json:"rule_id"`
	Off     bool        `json:"off"`
	Affects int         `json:"affects"` // people in the layer
	People  []PersonRef `json:"people"`
	// Warning is set when turning off a must, no_topic or approve rule.
	Warning       string                `json:"warning,omitempty"`
	Changes       []Change              `json:"changes"`
	PolicyVersion *domain.PolicyVersion `json:"policy_version"`
	DryRun        bool                  `json:"dry_run,omitempty"`
}

// TurnRuleIn turns a wider rule off (or back on) for a whole layer: a
// role, a tag, a group or a contact.
func (s *Service) TurnRuleIn(scope, ruleID string, off, confirm, dryRun bool) (*LayerRuleResult, error) {
	scope = domain.CanonicalScope(scope)
	var warning string
	dec := &domain.Decision{Action: "rule_on", RuleID: ruleID, Scope: scope}
	if off {
		dec.Action = "rule_off"
	}
	res, p, err := s.mutateConsent("rule off", dryRun, &warning, dec, func(p *domain.Policy) (*domain.MergeEvent, error) {
		r := p.Rule(ruleID)
		if r == nil {
			return nil, ruleNotFound(ruleID)
		}
		dec.RuleText = r.Statement
		if !off {
			return nil, turnOnIn(p, scope, ruleID)
		}
		w, err := turnOffIn(p, scope, r, confirm, dryRun)
		warning = w
		return nil, err
	})
	if err != nil {
		return nil, err
	}
	out := &LayerRuleResult{Scope: scope, Source: sourceOf(p, scope, policyLang(p)), RuleID: ruleID, Off: off, People: []PersonRef{},
		Changes: res.Changes, PolicyVersion: res.PolicyVersion, DryRun: res.DryRun}
	g := s.guesses()
	for _, c := range membersOf(p, scope) {
		out.People = append(out.People, s.personRef(g, c))
	}
	out.Affects = len(out.People)
	if off {
		out.Warning = warning
	}
	return out, nil
}

// exceptionsTo lists the rules that are exceptions to rule id.
func exceptionsTo(p *domain.Policy, id string) []RuleRef {
	var out []RuleRef
	for i := range p.Rules {
		if p.Rules[i].ExceptionOf == id {
			out = append(out, RuleRef{RuleID: p.Rules[i].ID, Scope: p.Rules[i].Scope})
		}
	}
	return out
}

// RuleRef names a rule and its layer.
type RuleRef struct {
	RuleID string `json:"rule_id"`
	Scope  string `json:"scope"`
}
