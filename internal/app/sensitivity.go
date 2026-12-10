package app

import (
	"errors"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
	"github.com/chenhg5/agent2human/internal/policy"
	"github.com/chenhg5/agent2human/internal/resolve"
)

// ListSensitivity returns the sensitivity categories, by id.
func (s *Service) ListSensitivity() ([]domain.Sensitivity, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	out := p.Sensitivity
	if out == nil {
		out = []domain.Sensitivity{}
	}
	return out, nil
}

// SensitivityInput is the input of SetSensitivity; nil fields of an update
// are left alone.
type SensitivityInput struct {
	ID                    string
	Name, Level, Desc     *string
	AddTerms, RemoveTerms []string
}

// SensitivityResult is the outcome of a sensitivity write.
type SensitivityResult struct {
	*MutationResult
	Category *domain.Sensitivity `json:"category,omitempty"`
}

func sensitivityNotFound(id string) *Error {
	return NotFound("sensitivity_not_found", "list categories with a2h sensitivity list", "no sensitivity category %q", id)
}

// SetSensitivity adds a category (create) or changes one (!create).
func (s *Service) SetSensitivity(in SensitivityInput, create, dryRun bool) (*SensitivityResult, error) {
	cmd := "sensitivity update"
	if create {
		cmd = "sensitivity add"
	}
	res, p, err := s.mutate(cmd, dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		c := p.SensitivityCategory(in.ID)
		switch {
		case create && c != nil:
			return nil, Conflict("sensitivity_exists", "use a2h sensitivity update --id "+in.ID, "sensitivity category %q already exists", in.ID)
		case !create && c == nil:
			return nil, sensitivityNotFound(in.ID)
		case create:
			p.Sensitivity = append(p.Sensitivity, domain.Sensitivity{ID: in.ID})
			c = &p.Sensitivity[len(p.Sensitivity)-1]
		}
		for field, v := range map[*string]*string{&c.Name: in.Name, &c.Level: in.Level, &c.Description: in.Desc} {
			if v != nil {
				*field = strings.TrimSpace(*v)
			}
		}
		if c.Level != "" && !domain.Contains(domain.ClearanceLevels[1:], c.Level) {
			return nil, Invalid("invalid_level", "use one of: "+strings.Join(domain.ClearanceLevels[1:], ", ")+" (public information needs no category)", "unknown level %q", c.Level)
		}
		for _, t := range in.RemoveTerms {
			if !domain.Contains(c.Terms, t) {
				return nil, NotFound("term_not_found", "see the terms with a2h sensitivity list", "category %q has no term %q", in.ID, t)
			}
		}
		c.Terms = uniq(removeAll(append(c.Terms, cleanValues(in.AddTerms)...), in.RemoveTerms))
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	out := &SensitivityResult{MutationResult: res}
	if c := p.SensitivityCategory(in.ID); c != nil {
		cp := *c
		out.Category = &cp
	}
	return out, nil
}

// RemoveSensitivity deletes a category.
func (s *Service) RemoveSensitivity(id string, dryRun bool) (*MutationResult, error) {
	res, _, err := s.mutate("sensitivity remove", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		if p.SensitivityCategory(id) == nil {
			return nil, sensitivityNotFound(id)
		}
		p.Sensitivity = filter(p.Sensitivity, func(c domain.Sensitivity) bool { return c.ID != id })
		return nil, nil
	})
	return res, err
}

// DisclosureMatch is one category a topic touches.
type DisclosureMatch struct {
	Category string `json:"category"`
	Name     string `json:"name"`
	Level    string `json:"level"`
	Term     string `json:"term"`
	Above    bool   `json:"above"` // above the recipients' clearance
}

// DisclosureResult is the answer of DisclosureCheck.
type DisclosureResult struct {
	To         []string           `json:"to"`
	Allowed    bool               `json:"allowed"`
	Clearance  string             `json:"clearance"`
	LimitedBy  *resolve.LimitedBy `json:"limited_by,omitempty"`
	Matched    []DisclosureMatch  `json:"matched"`
	Reason     string             `json:"reason"`
	Suggestion string             `json:"suggestion"`
	Warnings   []string           `json:"warnings,omitempty"`
}

// DisclosureCheck says whether a topic may be discussed with the
// recipients: it matches the topic against the sensitivity categories'
// terms and compares their levels with the lowest clearance among them.
// Keyword matching can miss things; a match is reliable, no match is not
// proof.
func (s *Service) DisclosureCheck(to []string, topic string) (*DisclosureResult, error) {
	topic = strings.TrimSpace(topic)
	if len(to) == 0 || topic == "" {
		return nil, Invalid("missing_input", "pass --to <contact or chat id> and --topic \"<question or keywords>\"", "disclosure check needs --to and --topic")
	}
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	level, lim, err := resolve.ClearanceFor(p, to)
	var nf *resolve.NotFoundError
	if errors.As(err, &nf) {
		if nf.Kind == "chat" {
			return nil, notAChat(p, p.Group(nf.ID))
		}
		return nil, contactNotFound(nf.ID)
	}
	lang := "zh"
	if !strings.HasPrefix(p.Locale, "zh") && p.Locale != "" {
		lang = "en"
	}
	out := &DisclosureResult{To: to, Allowed: true, Clearance: level, LimitedBy: lim, Matched: []DisclosureMatch{}}
	if len(p.Sensitivity) == 0 {
		out.Warnings = append(out.Warnings, "no_sensitivity_categories: the policy has no sensitivity categories, so this check cannot find anything; add the defaults with a2h sensitivity add --defaults --dry-run")
	}
	lt := strings.ToLower(topic)
	var above []string
	for _, c := range p.Sensitivity {
		for _, t := range c.Terms {
			if strings.Contains(lt, strings.ToLower(t)) {
				m := DisclosureMatch{Category: c.ID, Name: c.Name, Level: c.Level, Term: t, Above: domain.ClearanceRank(c.Level) > domain.ClearanceRank(level)}
				out.Matched = append(out.Matched, m)
				if m.Above {
					out.Allowed = false
					if !domain.Contains(above, c.Name) {
						above = append(above, c.Name)
					}
				}
				break
			}
		}
	}
	who := ""
	if lim != nil {
		who = lim.Name
	}
	switch {
	case len(p.Sensitivity) == 0:
		out.Reason = i18n.T(lang, "disclosure.no_categories")
		out.Suggestion = out.Reason
	case !out.Allowed:
		out.Reason = i18n.T(lang, "disclosure.denied", above, who, i18n.T(lang, "clearance."+level))
		out.Suggestion = i18n.T(lang, "disclosure.decline")
	case len(out.Matched) > 0:
		out.Reason = i18n.T(lang, "disclosure.allowed", i18n.T(lang, "clearance."+level), level)
		out.Suggestion = out.Reason
	default:
		out.Reason = i18n.T(lang, "disclosure.allowed_none")
		out.Suggestion = out.Reason
	}
	return out, nil
}

// DefaultsResult is the outcome of AddDefaultSensitivity.
type DefaultsResult struct {
	*MutationResult
	Lang    string   `json:"lang"`
	Added   []string `json:"added"`
	Skipped []string `json:"skipped"` // ids that already exist; left as they are
}

// AddDefaultSensitivity adds the default pack's sensitivity categories in
// lang (zh or en; "" picks the policy's language). Ids that already exist
// are skipped, never overwritten.
func (s *Service) AddDefaultSensitivity(lang string, dryRun bool) (*DefaultsResult, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	if lang == "" {
		lang = "zh"
		if strings.HasPrefix(p.Locale, "en") {
			lang = "en"
		}
	}
	if lang != "zh" && lang != "en" {
		return nil, Invalid("invalid_language", "use --lang zh or --lang en", "unknown language %q", lang)
	}
	pack, err := policy.Parse(policy.DefaultPackFor(lang))
	if err != nil {
		return nil, Internal(err, "report this as a bug")
	}
	out := &DefaultsResult{Lang: lang, Added: []string{}, Skipped: []string{}}
	res, _, err := s.mutate("sensitivity add", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		for _, c := range pack.Policy.Sensitivity {
			if p.SensitivityCategory(c.ID) != nil {
				out.Skipped = append(out.Skipped, c.ID)
				continue
			}
			p.Sensitivity = append(p.Sensitivity, c)
			out.Added = append(out.Added, c.ID)
		}
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	out.MutationResult = res
	return out, nil
}
