package app

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
)

// Source says where a rule or setting comes from (docs/api.md).
type Source struct {
	Layer string `json:"layer"` // global | locale | role | familiarity | attr | tag | group | contact | scenario | channel | a2h
	ID    string `json:"id"`
	Scope string `json:"scope"`
	Name  string `json:"name"`
}

// PersonRef names a contact.
type PersonRef struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	HasAvatar bool   `json:"has_avatar"`
}

// RuleView is a rule as people see it: one sentence, a kind and where it
// hangs.
type RuleView struct {
	ID         string         `json:"id"`
	Scope      string         `json:"scope"`
	Source     Source         `json:"source"`
	Text       string         `json:"text"`
	Kind       string         `json:"kind"` // must | should | avoid | no_topic | approve
	Why        string         `json:"why,omitempty"`
	AutoCheck  bool           `json:"auto_check"`
	Check      map[string]any `json:"check,omitempty"` // current program check, if any
	CanTurnOff bool           `json:"can_turn_off"`
	When       string         `json:"when,omitempty"` // as_user: only messages sent in the user's voice
	// ExceptionOf is the wider rule this rule is an exception to (turned
	// off in this rule's layer); ExceptedBy lists this rule's exceptions.
	ExceptionOf string    `json:"exception_of,omitempty"`
	ExceptedBy  []RuleRef `json:"excepted_by,omitempty"`
	Affects     int       `json:"affects"`
}

// policyLang is the language of the policy's own text: its language knob,
// else its locale.
func policyLang(p *domain.Policy) string {
	if p.Knobs != nil && p.Knobs.Language != nil {
		return i18n.Lang(*p.Knobs.Language)
	}
	return i18n.ForBrief(p.Locale, nil)
}

// sourceOf describes a scope (global, role:boss, tag:VIP, ...).
func sourceOf(p *domain.Policy, scope, lang string) Source {
	layer, id, _ := strings.Cut(scope, ":")
	s := Source{Layer: layer, ID: id, Scope: scope, Name: id}
	switch layer {
	case "global":
		s.Name = i18n.T(lang, "scope.global")
	case "audience":
		s.Name = i18n.T(lang, "audience."+id)
	case "pack":
		if pk := p.Pack(id); pk != nil {
			s.Name = pk.Name
		}
	case "role":
		if r := p.Role(id); r != nil {
			s.Name = r.Name
		}
	case "group":
		if g := p.Group(id); g != nil {
			s.Name = g.Name
		}
	case "contact":
		if c := p.Contact(id); c != nil {
			s.Name = c.Name
		}
	case "scenario":
		if sc := p.Scenario(id); sc != nil {
			s.Name = sc.Name
		}
	case "platform":
		s.Name = domain.PlatformName(id, lang)
	case "familiarity":
		s.Name = i18n.T(lang, "familiarity."+id)
	}
	return s
}

// membersOf lists the contacts a scope covers, by id.
func membersOf(p *domain.Policy, scope string) []*domain.Contact {
	layer, id, _ := strings.Cut(scope, ":")
	if layer == "pack" {
		// A pack reaches the people of every scope it is attached to.
		seen := map[string]bool{}
		var out []*domain.Contact
		for _, s := range p.PackScopes(id) {
			for _, c := range membersOf(p, s) {
				if !seen[c.ID] {
					seen[c.ID] = true
					out = append(out, c)
				}
			}
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
		return out
	}
	var out []*domain.Contact
	for i := range p.Contacts {
		c := &p.Contacts[i]
		in := false
		switch layer {
		case "global", "scenario", "platform":
			in = true
		case "audience":
			switch id {
			case domain.AudienceDM:
				in = true
			case domain.AudienceGroup:
				in = len(p.MembershipsOf(c.ID)) > 0
			}
		case "role":
			for _, r := range c.Roles {
				in = in || domain.Contains(p.RoleChain(r.Role), id)
			}
		case "tag":
			in = domain.Contains(c.Tags, id)
		case "contact":
			in = c.ID == id
		case "group":
			if g := p.Group(id); g != nil {
				in = g.Member(c.ID) != nil
			}
		case "familiarity":
			in = c.Familiarity == id
		case "locale":
			in = p.EffectiveLocale(c) == id
		case "attr":
			if name, value, ok := domain.ParseAttrScope(id); ok {
				in = c.Attrs[name] == value
			}
		}
		if in {
			out = append(out, c)
		}
	}
	return out
}

func (s *Service) personRef(g *viewCtx, c *domain.Contact) PersonRef {
	return PersonRef{ID: c.ID, Name: c.Name, HasAvatar: g != nil && g.avatar(c.ID)}
}

func ruleView(p *domain.Policy, r *domain.Rule, lang string) RuleView {
	return RuleView{ID: r.ID, Scope: r.Scope, Source: sourceOf(p, r.Scope, lang), Text: r.Statement, Kind: r.Kind(), Why: r.Why, When: r.When, ExceptionOf: r.ExceptionOf, ExceptedBy: exceptionsTo(p, r.ID),
		AutoCheck: r.Has("check"), Check: r.Check, CanTurnOff: r.CanTurnOff(), Affects: len(membersOf(p, r.Scope))}
}

// RuleInput is a rule written by a person (rule add, rule update, the
// web form). Nil fields are left as they are on update.
type RuleInput struct {
	ID    string
	Scope *string
	Text  *string
	Kind  *string
	Why   *string
	// ExceptionOf makes the rule an exception to a wider rule, which is
	// turned off in the rule's layer in the same change ("" on update
	// clears the mark and leaves the wider rule as it is).
	ExceptionOf *string
	Confirm     bool // the user agreed to turn off a must, no_topic or approve rule
	// Check is a programmatic check for the rule ({type: max_chars, value:
	// 280}). On update, CheckSet distinguishes an omitted check from nil,
	// which removes the check. An explicit check overrides text inference.
	Check    map[string]any
	CheckSet bool
}

// RuleResult is a rule after a change.
type RuleResult struct {
	Rule          *RuleView             `json:"rule"`
	Changes       []Change              `json:"changes"`
	PolicyVersion *domain.PolicyVersion `json:"policy_version"`
	DryRun        bool                  `json:"dry_run,omitempty"`
	// Warning is set when the change turns off a must, no_topic or approve
	// rule (exception_of).
	Warning string `json:"warning,omitempty"`
	// MaybeConflicts are wider rules still on in this layer that look
	// related; the user may want to turn them off here.
	MaybeConflicts []MaybeConflict `json:"maybe_conflicts"`
}

// ListRuleViews returns the rules of one scope, or all, as people see them.
func (s *Service) ListRuleViews(scope string) ([]RuleView, error) {
	scope = domain.CanonicalScope(scope)
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	lang := policyLang(p)
	out := []RuleView{}
	for i := range p.Rules {
		if scope == "" || p.Rules[i].Scope == scope {
			out = append(out, ruleView(p, &p.Rules[i], lang))
		}
	}
	return out, nil
}

func nextRuleID(p *domain.Policy) string {
	for n := len(p.Rules) + 1; ; n++ {
		id := fmt.Sprintf("r_%04d", n)
		if p.Rule(id) == nil {
			return id
		}
	}
}

func checkDuplicate(p *domain.Policy, r *domain.Rule) error {
	key := domain.NormalizeStatement(r.Statement)
	for _, o := range p.Rules {
		if o.ID != r.ID && o.Scope == r.Scope && domain.NormalizeStatement(o.Statement) == key {
			e := Conflict("duplicate_rule", "edit rule "+o.ID+" instead, or say something different", "rule %s in %s already says this", o.ID, r.Scope)
			e.Details = map[string]any{"rule": o.ID}
			return e
		}
	}
	return nil
}

func checkRuleScope(p *domain.Policy, scope string) error {
	t, id, _ := strings.Cut(scope, ":")
	switch {
	case t == "scenario":
		return scopeRemoved(scope)
	case !domain.Contains(domain.ScopeTypes, t) || (t == "global") != (id == ""):
		return Invalid("invalid_scope", "use global, audience:<dm|group|public>, platform:<any name>, role:<id>, tag:<name>, group:<id>, contact:<id> or pack:<id>", "%q is not a scope", scope)
	case t == "platform" && domain.ValidatePlatformName(id) != nil:
		return Invalid("invalid_scope", "a platform name has no spaces, colons or commas, e.g. platform:mastodon or platform:推特", "%s", domain.ValidatePlatformName(id).Error())
	case t == "tag" && !domain.Contains(p.DeclaredTags(), id):
		return NotFound("tag_not_found", "create it first with a2h tag add --name "+id+", or tag a contact with it", "no tag %q", id)
	case t == "pack" && p.Pack(id) == nil:
		return NotFound("pack_not_found", "list packs with a2h pack list, or create one with a2h pack add", "no pack %q", id)
	case t == "audience" && !domain.Contains(domain.AudienceKinds, id):
		return Invalid("invalid_scope", "use audience:dm, audience:group or audience:public", "unknown audience %q", id)
	}
	return nil
}

// AddRule adds a rule written by a person.
func (s *Service) AddRule(in RuleInput, dryRun bool) (*RuleResult, error) {
	if in.Scope == nil || in.Text == nil || in.Kind == nil || strings.TrimSpace(*in.Text) == "" {
		return nil, Invalid("missing_field", "pass scope, text and kind", "a rule needs a scope, a text and a kind")
	}
	scope := domain.CanonicalScope(*in.Scope)
	in.Scope = &scope
	var id, warning string
	res, p, err := s.mutateConsent("rule add", dryRun, &warning, nil, func(p *domain.Policy) (*domain.MergeEvent, error) {
		if err := checkRuleScope(p, *in.Scope); err != nil {
			return nil, err
		}
		r := domain.Rule{ID: in.ID, Scope: *in.Scope, Enabled: boolPtr(true)}
		if r.ID == "" {
			r.ID = nextRuleID(p)
		} else if p.Rule(r.ID) != nil {
			return nil, Conflict("rule_exists", "pick another id, or use a2h rule update --id "+r.ID, "rule %q already exists", r.ID)
		}
		if err := r.ApplyKind(*in.Kind, *in.Text); err != nil {
			return nil, Invalid("invalid_kind", "use must, should, avoid, no_topic or approve", "%s", err.Error())
		}
		if in.Why != nil {
			r.Why = strings.TrimSpace(*in.Why)
		}
		if in.Check != nil {
			if err := validateRuleCheck(in.Check); err != nil {
				return nil, err
			}
			setRuleCheck(&r, in.Check, true)
		}
		if err := checkDuplicate(p, &r); err != nil {
			return nil, err
		}
		if in.ExceptionOf != nil && *in.ExceptionOf != "" {
			w, err := markException(p, &r, *in.ExceptionOf, in.Confirm, dryRun)
			if err != nil {
				return nil, err
			}
			warning = w
		}
		id = r.ID
		p.Rules = append(p.Rules, r)
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	out := ruleResult(res, p, id)
	out.Warning = warning
	return out, nil
}

// markException makes r an exception to the wider rule id: r names it,
// and it is turned off in r's layer.
func markException(p *domain.Policy, r *domain.Rule, id string, confirm, dryRun bool) (string, error) {
	w := p.Rule(id)
	if w == nil {
		return "", ruleNotFound(id)
	}
	warning, err := turnOffIn(p, r.Scope, w, confirm, dryRun)
	if err != nil {
		return "", err
	}
	r.ExceptionOf = id
	return warning, nil
}

func ruleResult(res *MutationResult, p *domain.Policy, id string) *RuleResult {
	out := &RuleResult{Changes: res.Changes, PolicyVersion: res.PolicyVersion, DryRun: res.DryRun, MaybeConflicts: []MaybeConflict{}}
	if r := p.Rule(id); r != nil {
		v := ruleView(p, r, policyLang(p))
		out.Rule = &v
		out.MaybeConflicts = maybeConflicts(p, r)
	}
	return out
}

func validateRuleCheck(check map[string]any) error {
	if ps := domain.ValidateCheckSpec("check", check); len(ps) > 0 {
		return Invalid("invalid_check", "use a check type and its params, e.g. max_chars:280 or title_max_chars:20 (docs/policy.md lists the types)", "%s: %s", ps[0].Path, ps[0].Message)
	}
	return nil
}

// setRuleCheck keeps the rule's kind and approval gate while changing its
// program check. A no_topic rule also keeps judge review with a check.
func setRuleCheck(r *domain.Rule, check map[string]any, explicit bool) {
	r.Check = check
	r.CheckExplicit = check != nil && explicit
	r.Enforcement = filter(r.Enforcement, func(v string) bool { return v != "check" && v != "judge" })
	if check != nil {
		r.Enforcement = append(r.Enforcement, "check")
	}
	if (check == nil && r.Kind() != "approve") || (check != nil && r.Kind() == "no_topic") {
		r.Enforcement = append(r.Enforcement, "judge")
	}
}

// inferredRuleCheck matches the check that ApplyKind would derive from text.
func inferredRuleCheck(kind, text string) map[string]any {
	typ, params := domain.InferCheck(kind, text)
	if typ == "" || kind == "approve" {
		return nil
	}
	check := map[string]any{"type": typ}
	for k, v := range params {
		check[k] = v
	}
	return check
}

func sameRuleCheck(a, b map[string]any) bool {
	aJSON, _ := json.Marshal(a)
	bJSON, _ := json.Marshal(b)
	return string(aJSON) == string(bJSON)
}

// UpdateRule changes a rule's text, kind, scope, why or program check.
func (s *Service) UpdateRule(in RuleInput, dryRun bool) (*RuleResult, error) {
	if in.Scope == nil && in.Text == nil && in.Kind == nil && in.Why == nil && in.ExceptionOf == nil && !in.CheckSet {
		return nil, Invalid("nothing_to_update", "pass --text, --kind, --scope, --why, --check or --exception-of", "no change given")
	}
	if in.CheckSet && in.Check != nil {
		if err := validateRuleCheck(in.Check); err != nil {
			return nil, err
		}
	}
	if in.Scope != nil {
		scope := domain.CanonicalScope(*in.Scope)
		in.Scope = &scope
	}
	var warning string
	res, p, err := s.mutateConsent("rule update", dryRun, &warning, nil, func(p *domain.Policy) (*domain.MergeEvent, error) {
		r := p.Rule(in.ID)
		if r == nil {
			return nil, ruleNotFound(in.ID)
		}
		if in.Scope != nil {
			if err := checkRuleScope(p, *in.Scope); err != nil {
				return nil, err
			}
			r.Scope = *in.Scope
		}
		text, kind := r.Statement, r.Kind()
		if in.Text != nil {
			text = *in.Text
		}
		if in.Kind != nil {
			kind = *in.Kind
		}
		if strings.TrimSpace(text) == "" {
			return nil, Invalid("missing_field", "pass a non-empty --text", "a rule needs a text")
		}
		if in.Text != nil || in.Kind != nil {
			keepCheck := r.Check
			wasManual := keepCheck != nil && (r.CheckExplicit || !sameRuleCheck(keepCheck, inferredRuleCheck(r.Kind(), r.Statement)))
			if err := r.ApplyKind(kind, text); err != nil {
				return nil, Invalid("invalid_kind", "use must, should, avoid, no_topic or approve", "%s", err.Error())
			}
			if r.Check == nil && keepCheck != nil && ((in.Text == nil && kind != "approve") || (in.Text != nil && wasManual)) {
				// A text edit removes an inferred check when the new text no
				// longer describes it, but keeps a check supplied by hand.
				setRuleCheck(r, keepCheck, wasManual)
			}
		}
		if in.CheckSet {
			setRuleCheck(r, in.Check, true)
		}
		if in.Why != nil {
			r.Why = strings.TrimSpace(*in.Why)
		}
		if in.ExceptionOf != nil {
			r.ExceptionOf = ""
			if *in.ExceptionOf != "" {
				w, err := markException(p, r, *in.ExceptionOf, in.Confirm, dryRun)
				if err != nil {
					return nil, err
				}
				warning = w
			}
		}
		return nil, checkDuplicate(p, r)
	})
	if err != nil {
		return nil, err
	}
	out := ruleResult(res, p, in.ID)
	out.Warning = warning
	return out, nil
}

// RuleRemoval is the result of rule remove.
type RuleRemoval struct {
	Removed       string                `json:"removed"`
	TurnedOffFor  []string              `json:"turned_off_for"` // layers whose disable_rules listed it
	Changes       []Change              `json:"changes"`
	PolicyVersion *domain.PolicyVersion `json:"policy_version"`
	DryRun        bool                  `json:"dry_run,omitempty"`
	// ExceptionOf is the wider rule the removed rule was an exception to;
	// Reopened says whether it was turned back on in the layer (reopen),
	// and Hint asks the user whether to when it was not.
	ExceptionOf string `json:"exception_of,omitempty"`
	Reopened    bool   `json:"reopened,omitempty"`
	Hint        string `json:"hint,omitempty"`
}

// RemoveRule deletes a rule and every disable_rules entry naming it. A
// rule that was an exception leaves the wider rule off in its layer
// unless reopen turns it back on there.
func (s *Service) RemoveRule(id string, reopen, dryRun bool) (*RuleRemoval, error) {
	out := &RuleRemoval{Removed: id, TurnedOffFor: []string{}}
	res, _, err := s.mutate("rule remove", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		r := p.Rule(id)
		if r == nil {
			return nil, ruleNotFound(id)
		}
		if out.ExceptionOf = r.ExceptionOf; out.ExceptionOf != "" && reopen {
			if err := turnOnIn(p, r.Scope, r.ExceptionOf); err != nil {
				return nil, err
			}
			out.Reopened = true
		}
		scope := r.Scope
		p.Rules = filter(p.Rules, func(r domain.Rule) bool { return r.ID != id })
		for i := range p.Rules {
			if p.Rules[i].ExceptionOf == id {
				p.Rules[i].ExceptionOf = ""
			}
		}
		out.TurnedOffFor = append(out.TurnedOffFor, removeDisables(p, id)...)
		if out.ExceptionOf != "" && !reopen {
			out.Hint = i18n.T(policyLang(p), "rule.exception_removed", out.ExceptionOf, sourceOf(p, scope, policyLang(p)).Name)
		}
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	out.Changes, out.PolicyVersion, out.DryRun = res.Changes, res.PolicyVersion, res.DryRun
	return out, nil
}

func ruleNotFound(id string) *Error {
	return NotFound("rule_not_found", "list rules with a2h rule list", "no rule %q", id)
}

// disableLists returns every layer's disable_rules with its scope.
func disableLists(p *domain.Policy) map[string]*[]string {
	out := map[string]*[]string{}
	for tag, l := range p.Locales {
		if l != nil {
			out["locale:"+tag] = &l.DisableRules
		}
	}
	for i := range p.Roles {
		out["role:"+p.Roles[i].ID] = &p.Roles[i].DisableRules
	}
	for i := range p.Scenarios {
		out["scenario:"+p.Scenarios[i].ID] = &p.Scenarios[i].DisableRules
	}
	for i := range p.Platforms {
		out["platform:"+p.Platforms[i].Name] = &p.Platforms[i].DisableRules
	}
	for i := range p.Contacts {
		out["contact:"+p.Contacts[i].ID] = &p.Contacts[i].DisableRules
	}
	for i := range p.Groups {
		out["group:"+p.Groups[i].ID] = &p.Groups[i].DisableRules
	}
	for i := range p.Tags {
		out["tag:"+p.Tags[i].Name] = &p.Tags[i].DisableRules
	}
	for lvl, l := range p.Familiarity {
		if l != nil {
			out["familiarity:"+lvl] = &l.DisableRules
		}
	}
	for _, d := range p.Attributes {
		for v, l := range d.Layers {
			if l != nil {
				out["attr:"+d.Name+"="+v] = &l.DisableRules
			}
		}
	}
	return out
}

// removeDisables drops rule id from every disable_rules list and returns
// the scopes that listed it, sorted.
func removeDisables(p *domain.Policy, id string) []string {
	var out []string
	for scope, list := range disableLists(p) {
		if domain.Contains(*list, id) {
			*list = filter(*list, func(r string) bool { return r != id })
			if len(*list) == 0 {
				*list = nil
			}
			out = append(out, scope)
		}
	}
	sort.Strings(out)
	return out
}

func boolPtr(b bool) *bool { return &b }
