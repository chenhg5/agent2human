package app

import (
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
)

// TagView is a tag with how many people have it and how many rules hang
// on it.
type TagView struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Members     int    `json:"members"`
	Rules       int    `json:"rules"`
	Knobs       bool   `json:"knobs"` // the tag has settings of its own
}

func tagView(p *domain.Policy, name string) TagView {
	v := TagView{Name: name, Members: len(membersOf(p, "tag:"+name)), Rules: len(scopedRules(p, "tag:"+name))}
	if t := p.Tag(name); t != nil {
		v.Description, v.Knobs = t.Description, !t.Knobs.IsZero()
	}
	return v
}

// ListTags returns every tag.
func (s *Service) ListTags() ([]TagView, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	out := []TagView{}
	for _, t := range p.AllTags() {
		out = append(out, tagView(p, t))
	}
	return out, nil
}

// TagResult is a tag after a change.
type TagResult struct {
	Tag           TagView               `json:"tag"`
	Changes       []Change              `json:"changes"`
	PolicyVersion *domain.PolicyVersion `json:"policy_version"`
	DryRun        bool                  `json:"dry_run,omitempty"`
}

func invalidTag(err error) *Error {
	return Invalid("invalid_tag", "use up to 40 characters without ':' or ','", "%s", err.Error())
}

// AddTag creates a tag (its layer), optionally with a description.
func (s *Service) AddTag(name, description string, dryRun bool) (*TagResult, error) {
	name = strings.TrimSpace(name)
	if err := domain.CheckTag(name); err != nil {
		return nil, invalidTag(err)
	}
	res, p, err := s.mutate("tag add", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		if domain.Contains(p.AllTags(), name) {
			return nil, Conflict("tag_exists", "pick another name, or use a2h tag update", "tag %q already exists", name)
		}
		p.Tags = append(p.Tags, domain.TagLayer{Name: name, Description: strings.TrimSpace(description)})
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	return &TagResult{Tag: tagView(p, name), Changes: res.Changes, PolicyVersion: res.PolicyVersion, DryRun: res.DryRun}, nil
}

// UpdateTag renames a tag everywhere (contacts, rule scopes, its layer)
// and/or changes its description.
func (s *Service) UpdateTag(name string, newName, description *string, dryRun bool) (*TagResult, error) {
	if newName == nil && description == nil {
		return nil, Invalid("nothing_to_update", "pass --to or --description", "no change given")
	}
	target := name
	if newName != nil {
		target = strings.TrimSpace(*newName)
		if err := domain.CheckTag(target); err != nil {
			return nil, invalidTag(err)
		}
	}
	res, p, err := s.mutate("tag update", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		if !domain.Contains(p.AllTags(), name) {
			return nil, tagNotFound(name)
		}
		if target != name {
			if domain.Contains(p.AllTags(), target) {
				return nil, Conflict("tag_exists", "pick another name; tags are not merged", "tag %q already exists", target)
			}
			renameTag(p, name, target)
		}
		if description != nil {
			if p.Tag(target) == nil {
				p.Tags = append(p.Tags, domain.TagLayer{Name: target})
			}
			p.Tag(target).Description = strings.TrimSpace(*description)
		}
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	return &TagResult{Tag: tagView(p, target), Changes: res.Changes, PolicyVersion: res.PolicyVersion, DryRun: res.DryRun}, nil
}

func tagNotFound(name string) *Error {
	return NotFound("tag_not_found", "list tags with a2h tag list", "no tag %q", name)
}

func renameTag(p *domain.Policy, from, to string) {
	for i := range p.Contacts {
		for j, t := range p.Contacts[i].Tags {
			if t == from {
				p.Contacts[i].Tags[j] = to
			}
		}
	}
	for i := range p.Rules {
		if p.Rules[i].Scope == "tag:"+from {
			p.Rules[i].Scope = "tag:" + to
		}
	}
	if t := p.Tag(from); t != nil {
		t.Name = to
	}
}

// TagRemoval is the result of tag remove.
type TagRemoval struct {
	Removed       string                `json:"removed"`
	Untagged      []PersonRef           `json:"untagged"`
	RulesRemoved  []string              `json:"rules_removed"`
	Changes       []Change              `json:"changes"`
	PolicyVersion *domain.PolicyVersion `json:"policy_version"`
	DryRun        bool                  `json:"dry_run,omitempty"`
}

// RemoveTag takes a tag off every contact and deletes its rules and layer.
func (s *Service) RemoveTag(name string, dryRun bool) (*TagRemoval, error) {
	out := &TagRemoval{Removed: name, Untagged: []PersonRef{}, RulesRemoved: []string{}}
	g := s.guesses()
	res, _, err := s.mutate("tag remove", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		if !domain.Contains(p.AllTags(), name) {
			return nil, tagNotFound(name)
		}
		for i := range p.Contacts {
			c := &p.Contacts[i]
			if domain.Contains(c.Tags, name) {
				out.Untagged = append(out.Untagged, s.personRef(g, c))
				c.Tags = filter(c.Tags, func(t string) bool { return t != name })
			}
		}
		for _, r := range p.Rules {
			if r.Scope == "tag:"+name {
				out.RulesRemoved = append(out.RulesRemoved, r.ID)
			}
		}
		p.Rules = filter(p.Rules, func(r domain.Rule) bool { return r.Scope != "tag:"+name })
		for _, id := range out.RulesRemoved {
			removeDisables(p, id)
		}
		p.Tags = filter(p.Tags, func(t domain.TagLayer) bool { return t.Name != name })
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	out.Changes, out.PolicyVersion, out.DryRun = res.Changes, res.PolicyVersion, res.DryRun
	return out, nil
}
