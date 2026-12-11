package app

import (
	"sort"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
)

// PackView is a pack as people see it: where it is attached and its rules.
type PackView struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description,omitempty"`
	Off         bool          `json:"off"`
	Scopes      []Source      `json:"scopes"` // where it is attached
	Knobs       *domain.Knobs `json:"knobs,omitempty"`
	Rules       []RuleView    `json:"rules"`
	Affects     int           `json:"affects"` // people it reaches
}

func packView(p *domain.Policy, pk *domain.Pack) PackView {
	lang := policyLang(p)
	v := PackView{ID: pk.ID, Name: pk.Name, Description: pk.Description, Off: pk.Off, Knobs: pk.Knobs, Scopes: []Source{}, Rules: []RuleView{}}
	for _, s := range pk.Scopes {
		v.Scopes = append(v.Scopes, sourceOf(p, s, lang))
	}
	for i := range p.Rules {
		if p.Rules[i].Scope == "pack:"+pk.ID {
			v.Rules = append(v.Rules, ruleView(p, &p.Rules[i], lang))
		}
	}
	if !pk.Off {
		v.Affects = len(membersOf(p, "pack:"+pk.ID))
	}
	return v
}

// ListPacks lists the packs.
func (s *Service) ListPacks() ([]PackView, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	out := []PackView{}
	for i := range p.Packs {
		out = append(out, packView(p, &p.Packs[i]))
	}
	return out, nil
}

// GetPack shows one pack.
func (s *Service) GetPack(id string) (*PackView, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	pk := p.Pack(id)
	if pk == nil {
		return nil, packNotFound(id)
	}
	v := packView(p, pk)
	return &v, nil
}

func packNotFound(id string) *Error {
	return NotFound("pack_not_found", "list packs with a2h pack list", "no pack %q", id)
}

// PackInput is a pack written by a person (pack add, pack update).
type PackInput struct {
	ID          string
	Name        *string
	Description *string
	Scopes      []string // pack add: where to attach it
	Off         *bool    // pack update: turn the whole pack off or on
	Confirm     bool     // the user agreed to turn off must, no_topic or approve rules
}

// PackResult is a pack after a change, with who it reaches.
type PackResult struct {
	Pack *PackView `json:"pack,omitempty"`
	// Removed is set by pack remove.
	Removed string `json:"removed,omitempty"`
	// Warning is set when the change stops rules that must hold (must,
	// no_topic, approve) from applying to some people.
	Warning string `json:"warning,omitempty"`
	// Affects and People are who the change reaches.
	Affects        int                   `json:"affects"`
	People         []PersonRef           `json:"people"`
	MaybeConflicts []MaybeConflict       `json:"maybe_conflicts,omitempty"`
	Changes        []Change              `json:"changes"`
	PolicyVersion  *domain.PolicyVersion `json:"policy_version"`
	DryRun         bool                  `json:"dry_run,omitempty"`
}

// mustRulesIn lists the pack's rules that must hold (must, no_topic,
// approve).
func mustRulesIn(p *domain.Policy, id string) []string {
	var out []string
	for i := range p.Rules {
		if r := &p.Rules[i]; r.Scope == "pack:"+id && r.IsEnabled() && r.TurnOffNeedsConfirm() {
			out = append(out, r.ID)
		}
	}
	return out
}

// confirmDrop asks for confirmation before must rules stop applying.
func confirmDrop(p *domain.Policy, id, what string, confirm, dryRun bool) (string, error) {
	must := mustRulesIn(p, id)
	if len(must) == 0 {
		return "", nil
	}
	warning := i18n.T(policyLang(p), "pack.drop_warning", strings.Join(must, ", "))
	if !confirm && !dryRun {
		return "", Invalid("confirmation_required", "tell the user: "+warning+"; once they agree, repeat with confirm (CLI --yes, HTTP ?confirm=1)",
			"%s pack %s stops rules that must hold (%s); it needs confirmation", what, id, strings.Join(must, ", "))
	}
	return warning, nil
}

func (s *Service) packResult(res *MutationResult, p *domain.Policy, id, reach, warning string) *PackResult {
	out := &PackResult{Warning: warning, People: []PersonRef{}, Changes: res.Changes, PolicyVersion: res.PolicyVersion, DryRun: res.DryRun}
	if pk := p.Pack(id); pk != nil {
		v := packView(p, pk)
		out.Pack = &v
	}
	g := s.guesses()
	for _, c := range membersOf(p, reach) {
		out.People = append(out.People, s.personRef(g, c))
	}
	out.Affects = len(out.People)
	return out
}

// AddPack creates a pack, attached to in.Scopes (none: attach it later).
func (s *Service) AddPack(in PackInput, dryRun bool) (*PackResult, error) {
	if in.Name == nil || strings.TrimSpace(*in.Name) == "" {
		return nil, Invalid("missing_field", "pass --name", "a pack needs a name")
	}
	res, p, err := s.mutate("pack add", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		if !domain.ValidID(in.ID) {
			return nil, Invalid("invalid_id", "use lowercase letters, digits and _ and start with a letter, e.g. customer_house_rules", "%q is not a pack id", in.ID)
		}
		if p.Pack(in.ID) != nil {
			return nil, Conflict("pack_exists", "pick another id, or use a2h pack update --id "+in.ID, "pack %q already exists", in.ID)
		}
		pk := domain.Pack{ID: in.ID, Name: strings.TrimSpace(*in.Name)}
		if in.Description != nil {
			pk.Description = strings.TrimSpace(*in.Description)
		}
		for _, sc := range in.Scopes {
			sc = domain.CanonicalScope(sc)
			if err := checkAttachScope(p, sc); err != nil {
				return nil, err
			}
			pk.Scopes = append(pk.Scopes, sc)
		}
		p.Packs = append(p.Packs, pk)
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	return s.packResult(res, p, in.ID, "pack:"+in.ID, ""), nil
}

// UpdatePack renames a pack, changes its description, or turns it off or
// on as a whole.
func (s *Service) UpdatePack(in PackInput, dryRun bool) (*PackResult, error) {
	if in.Name == nil && in.Description == nil && in.Off == nil {
		return nil, Invalid("nothing_to_update", "pass --name, --description, --off or --on", "no change given")
	}
	var warning string
	var offScopes []string // where a pack turned off stops applying
	dec := &domain.Decision{PackID: in.ID}
	if in.Off != nil {
		dec.Action = map[bool]string{true: "pack_off", false: "pack_on"}[*in.Off]
	}
	res, p, err := s.mutateConsent("pack update", dryRun, &warning, dec, func(p *domain.Policy) (*domain.MergeEvent, error) {
		pk := p.Pack(in.ID)
		if pk == nil {
			return nil, packNotFound(in.ID)
		}
		if in.Off != nil && *in.Off && !pk.Off && len(pk.Scopes) > 0 {
			w, err := confirmDrop(p, in.ID, "turning off", in.Confirm, dryRun)
			if err != nil {
				return nil, err
			}
			warning, offScopes = w, pk.Scopes
		}
		if in.Name != nil {
			if strings.TrimSpace(*in.Name) == "" {
				return nil, Invalid("missing_field", "pass a non-empty --name", "a pack needs a name")
			}
			pk.Name = strings.TrimSpace(*in.Name)
		}
		if in.Description != nil {
			pk.Description = strings.TrimSpace(*in.Description)
		}
		if in.Off != nil {
			pk.Off = *in.Off
		}
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	out := s.packResult(res, p, in.ID, "pack:"+in.ID, warning)
	if offScopes != nil {
		// Turned off: who it no longer reaches.
		out.People = s.peopleOfScopes(p, offScopes)
		out.Affects = len(out.People)
	}
	return out, nil
}

func (s *Service) peopleOfScopes(p *domain.Policy, scopes []string) []PersonRef {
	g := s.guesses()
	seen := map[string]bool{}
	out := []PersonRef{}
	for _, sc := range scopes {
		for _, c := range membersOf(p, sc) {
			if !seen[c.ID] {
				seen[c.ID] = true
				out = append(out, s.personRef(g, c))
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// RemovePack deletes a pack and its rules.
func (s *Service) RemovePack(id string, confirm, dryRun bool) (*PackResult, error) {
	var warning string
	var reached []PersonRef
	res, _, err := s.mutateConsent("pack remove", dryRun, &warning, &domain.Decision{PackID: id}, func(p *domain.Policy) (*domain.MergeEvent, error) {
		pk := p.Pack(id)
		if pk == nil {
			return nil, packNotFound(id)
		}
		if !pk.Off && len(pk.Scopes) > 0 {
			w, err := confirmDrop(p, id, "removing", confirm, dryRun)
			if err != nil {
				return nil, err
			}
			warning = w
			reached = s.peopleOfScopes(p, pk.Scopes)
		}
		var ruleIDs []string
		for _, r := range p.Rules {
			if r.Scope == "pack:"+id {
				ruleIDs = append(ruleIDs, r.ID)
			}
		}
		p.Rules = filter(p.Rules, func(r domain.Rule) bool { return r.Scope != "pack:"+id })
		for _, rid := range ruleIDs {
			removeDisables(p, rid)
			for i := range p.Rules {
				if p.Rules[i].ExceptionOf == rid {
					p.Rules[i].ExceptionOf = ""
				}
			}
		}
		p.Packs = filter(p.Packs, func(pk domain.Pack) bool { return pk.ID != id })
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	if reached == nil {
		reached = []PersonRef{}
	}
	return &PackResult{Removed: id, Warning: warning, People: reached, Affects: len(reached), Changes: res.Changes, PolicyVersion: res.PolicyVersion, DryRun: res.DryRun}, nil
}

// AttachPack attaches a pack to a scope (audience:dm, tag:客户, ...).
func (s *Service) AttachPack(id, scope string, dryRun bool) (*PackResult, error) {
	scope = domain.CanonicalScope(scope)
	res, p, err := s.mutate("pack attach", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		pk := p.Pack(id)
		if pk == nil {
			return nil, packNotFound(id)
		}
		if err := checkAttachScope(p, scope); err != nil {
			return nil, err
		}
		if !domain.Contains(pk.Scopes, scope) {
			pk.Scopes = append(pk.Scopes, scope)
		}
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	out := s.packResult(res, p, id, scope, "")
	// The pack's rules may meet related rules already on there.
	for i := range p.Rules {
		if r := &p.Rules[i]; r.Scope == "pack:"+id {
			out.MaybeConflicts = append(out.MaybeConflicts, maybeConflicts(p, r)...)
		}
	}
	return out, nil
}

// DetachPack takes a pack off a scope; must, no_topic and approve rules
// stopping there need confirm.
func (s *Service) DetachPack(id, scope string, confirm, dryRun bool) (*PackResult, error) {
	scope = domain.CanonicalScope(scope)
	var warning string
	res, p, err := s.mutateConsent("pack detach", dryRun, &warning, &domain.Decision{PackID: id, Scope: scope}, func(p *domain.Policy) (*domain.MergeEvent, error) {
		pk := p.Pack(id)
		if pk == nil {
			return nil, packNotFound(id)
		}
		if !domain.Contains(pk.Scopes, scope) {
			return nil, NotFound("pack_not_attached", "see where it is attached with a2h pack show --id "+id, "pack %s is not attached to %s", id, scope)
		}
		if !pk.Off {
			w, err := confirmDrop(p, id, "detaching", confirm, dryRun)
			if err != nil {
				return nil, err
			}
			warning = w
		}
		pk.Scopes = filter(pk.Scopes, func(s string) bool { return s != scope })
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	return s.packResult(res, p, id, scope, warning), nil
}

// checkAttachScope checks a scope a pack can be attached to.
func checkAttachScope(p *domain.Policy, scope string) error {
	if !domain.AttachableScope(scope) {
		return Invalid("invalid_scope", "attach a pack to audience:<dm|group|public>, platform:<name>, role:<id>, tag:<name>, group:<id> or contact:<id>", "a pack cannot be attached to %q", scope)
	}
	return checkRuleScope(p, scope)
}
