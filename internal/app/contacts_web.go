package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/setup"
)

// AccountJSON is a platform account in a request body.
type AccountJSON struct {
	Platform string            `json:"platform"`
	Label    string            `json:"label,omitempty"`
	Fields   map[string]string `json:"fields"`
	Primary  bool              `json:"primary,omitempty"`
}

// ContactCreate is a new contact from the web form; only name is required
// and the id is made from it when left out.
type ContactCreate struct {
	ID               string        `json:"id,omitempty"`
	Name             string        `json:"name"`
	Honorific        string        `json:"honorific,omitempty"`
	Title            string        `json:"title,omitempty"`
	Org              string        `json:"org,omitempty"`
	Roles            []string      `json:"roles,omitempty"`
	PrimaryRole      string        `json:"primary_role,omitempty"`
	Tags             []string      `json:"tags,omitempty"`
	Familiarity      string        `json:"familiarity,omitempty"`
	Clearance        string        `json:"clearance,omitempty"`
	Locale           string        `json:"locale,omitempty"`
	Notes            string        `json:"notes,omitempty"`
	Aliases          []string      `json:"aliases,omitempty"`
	Responsibilities []string      `json:"responsibilities,omitempty"`
	Accounts         []AccountJSON `json:"accounts,omitempty"`
}

// CreateContact adds a contact in one policy version.
func (s *Service) CreateContact(in ContactCreate, dryRun bool) (*ContactResult, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, Invalid("missing_name", "give the contact a name", "the name cannot be empty")
	}
	var id string
	res, p, err := s.mutate("contact add", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		id = in.ID
		if id == "" {
			id = setup.NewID(p, "c_", name, fmt.Sprintf("n%d", len(p.Contacts)+1))
		}
		if p.Contact(id) != nil || p.Group(id) != nil {
			return nil, Conflict("contact_exists", "pick another id, or leave it out", "%q is already taken", id)
		}
		c := domain.Contact{ID: id, Name: name, Title: in.Title, Org: in.Org, Notes: in.Notes, Locale: in.Locale,
			Familiarity: in.Familiarity, Tags: uniq(in.Tags), Aliases: uniq(in.Aliases), Responsibilities: uniq(in.Responsibilities)}
		primary := in.PrimaryRole
		if primary == "" && len(in.Roles) > 0 {
			primary = in.Roles[0]
		}
		for _, r := range uniq(append(append([]string{}, in.Roles...), primary)) {
			if r != "" {
				c.Roles = append(c.Roles, domain.ContactRole{Role: r, Primary: r == primary})
			}
		}
		if err := checkRoles(p, c.Roles); err != nil {
			return nil, err
		}
		if h := strings.TrimSpace(in.Honorific); h != "" {
			c.Knobs = &domain.Knobs{Honorific: &h}
		}
		if in.Clearance != "" {
			if err := setClearance(&c, &in.Clearance); err != nil {
				return nil, err
			}
		}
		for _, a := range in.Accounts {
			c.Accounts = append(c.Accounts, domain.Account{Platform: domain.CanonicalPlatform(a.Platform), Label: a.Label, Fields: a.Fields, Primary: a.Primary})
		}
		p.Contacts = append(p.Contacts, c)
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	return s.contactResult(res, p, id), nil
}

// ContactRemoval is what deleting a contact removes and keeps.
type ContactRemoval struct {
	Removed       string                `json:"removed"`
	RulesRemoved  []string              `json:"rules_removed"`
	MessagesKept  int                   `json:"messages_kept"`
	Changes       []Change              `json:"changes"`
	PolicyVersion *domain.PolicyVersion `json:"policy_version"`
	DryRun        bool                  `json:"dry_run,omitempty"`
}

// RemoveContact deletes a contact and the rules only for them; the
// message log is kept.
func (s *Service) RemoveContact(id string, dryRun bool) (*ContactRemoval, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	out := &ContactRemoval{Removed: id, RulesRemoved: scopedRules(p, "contact:"+id)}
	res, err := s.DeleteContact(id, dryRun)
	if err != nil {
		return nil, err
	}
	out.Changes, out.PolicyVersion, out.DryRun = res.Changes, res.PolicyVersion, res.DryRun
	if st, err := s.open(); err == nil {
		defer st.Close()
		if ms, err := st.ListMessages(context.Background(), domain.MessageFilter{To: id}); err == nil {
			out.MessagesKept = len(ms)
		}
	}
	return out, nil
}

// ContactBatch changes tags and roles of several contacts at once.
type ContactBatch struct {
	IDs         []string `json:"ids"`
	AddTags     []string `json:"add_tags,omitempty"`
	RemoveTags  []string `json:"remove_tags,omitempty"`
	AddRoles    []string `json:"add_roles,omitempty"`
	RemoveRoles []string `json:"remove_roles,omitempty"`
}

// BatchResult lists the contacts a batch changed.
type BatchResult struct {
	Updated       []PersonRef           `json:"updated"`
	Changes       []Change              `json:"changes"`
	PolicyVersion *domain.PolicyVersion `json:"policy_version"`
	DryRun        bool                  `json:"dry_run,omitempty"`
}

// BatchContacts adds and removes tags and roles on several contacts in
// one policy version. Removing what a contact does not have is no error.
func (s *Service) BatchContacts(in ContactBatch, dryRun bool) (*BatchResult, error) {
	if len(in.IDs) == 0 {
		return nil, Invalid("missing_ids", "pass the contact ids in ids", "no contacts given")
	}
	if len(in.AddTags)+len(in.RemoveTags)+len(in.AddRoles)+len(in.RemoveRoles) == 0 {
		return nil, Invalid("nothing_to_update", "pass add_tags, remove_tags, add_roles or remove_roles", "no change given")
	}
	out := &BatchResult{Updated: []PersonRef{}}
	g := s.guesses()
	res, _, err := s.mutate("contact batch", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		var add []domain.ContactRole
		for _, r := range in.AddRoles {
			add = append(add, domain.ContactRole{Role: r})
		}
		if err := checkRoles(p, add); err != nil {
			return nil, err
		}
		for _, id := range uniq(in.IDs) {
			c := p.Contact(id)
			if c == nil {
				return nil, contactNotFound(id)
			}
			c.Tags = uniq(removeAll(append(c.Tags, in.AddTags...), in.RemoveTags))
			c.Roles = filter(c.Roles, func(r domain.ContactRole) bool { return !domain.Contains(in.RemoveRoles, r.Role) })
			for _, r := range in.AddRoles {
				has := false
				for _, cr := range c.Roles {
					has = has || cr.Role == r
				}
				if !has {
					c.Roles = append(c.Roles, domain.ContactRole{Role: r, Primary: c.PrimaryRole() == ""})
				}
			}
			if len(c.Roles) > 0 && c.PrimaryRole() == "" {
				c.Roles[0].Primary = true
			}
			out.Updated = append(out.Updated, s.personRef(g, c))
		}
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	out.Changes, out.PolicyVersion, out.DryRun = res.Changes, res.PolicyVersion, res.DryRun
	return out, nil
}

// GroupCreate is a new group from the web form.
type GroupCreate struct {
	ID        string `json:"id,omitempty"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Purpose   string `json:"purpose,omitempty"`
	Locale    string `json:"locale,omitempty"`
	Clearance string `json:"clearance,omitempty"`
	// A public place (kind public): its platform (a channel id), who reads
	// it, and optionally the user's handle there (an account).
	Platform     string `json:"platform,omitempty"`
	AudienceNote string `json:"audience_note,omitempty"`
	Handle       string `json:"handle,omitempty"`
}

// CreateGroup adds a group, making its id from the name when left out.
func (s *Service) CreateGroup(in GroupCreate, dryRun bool) (*GroupResult, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, Invalid("missing_name", "give the group a name", "the name cannot be empty")
	}
	id := in.ID
	if id == "" {
		p, err := s.load()
		if err != nil {
			return nil, err
		}
		id = setup.NewID(p, "g_", name, fmt.Sprintf("n%d", len(p.Groups)+1))
	}
	gi := GroupInput{ID: id, Name: &name, Kind: &in.Kind}
	if in.Purpose != "" {
		gi.Purpose = &in.Purpose
	}
	if in.Locale != "" {
		gi.Locale = &in.Locale
	}
	if in.Clearance != "" {
		gi.Clearance = &in.Clearance
	}
	if in.Platform != "" {
		gi.Platform = &in.Platform
	}
	if in.AudienceNote != "" {
		gi.AudienceNote = &in.AudienceNote
	}
	if h := strings.TrimSpace(in.Handle); h != "" {
		gi.Handle = &h
	}
	return s.AddGroup(gi, dryRun)
}

// GroupEdit is a web form edit of a group; nil fields stay.
type GroupEdit struct {
	Name      *string  `json:"name,omitempty"`
	Kind      *string  `json:"kind,omitempty"`
	Purpose   *string  `json:"purpose,omitempty"`
	Locale    *string  `json:"locale,omitempty"`
	Clearance *string  `json:"clearance,omitempty"`
	Aliases   []string `json:"aliases,omitempty"` // replaces the list
	// IdentityMode: agent, as_user, as_user_direct or "" (turning on
	// ghostwriting needs confirm).
	IdentityMode *string `json:"identity_mode,omitempty"`
	Platform     *string `json:"platform,omitempty"`      // public places
	AudienceNote *string `json:"audience_note,omitempty"` // public places
}

// EditGroup saves a web form edit of a group.
func (s *Service) EditGroup(id string, e GroupEdit, dryRun, confirm bool) (*GroupResult, error) {
	gi := GroupInput{ID: id, Name: e.Name, Kind: e.Kind, Purpose: e.Purpose, Locale: e.Locale, Clearance: e.Clearance, IdentityMode: e.IdentityMode, Confirm: confirm, Platform: e.Platform, AudienceNote: e.AudienceNote}
	if e.Aliases != nil {
		p, err := s.load()
		if err != nil {
			return nil, err
		}
		g := p.Group(id)
		if g == nil {
			return nil, groupNotFound(id)
		}
		gi.AddAliases, gi.RemoveAliases = listChange(g.Aliases, e.Aliases)
	}
	return s.UpdateGroup(gi, dryRun)
}

// GroupRemoval is what deleting a group removes.
type GroupRemoval struct {
	Removed       string                `json:"removed"`
	RulesRemoved  []string              `json:"rules_removed"`
	Changes       []Change              `json:"changes"`
	PolicyVersion *domain.PolicyVersion `json:"policy_version"`
	DryRun        bool                  `json:"dry_run,omitempty"`
}

// RemoveGroup deletes a group and its rules.
func (s *Service) RemoveGroup(id string, dryRun bool) (*GroupRemoval, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	out := &GroupRemoval{Removed: id, RulesRemoved: scopedRules(p, "group:"+id)}
	res, err := s.DeleteGroup(id, dryRun)
	if err != nil {
		return nil, err
	}
	out.Changes, out.PolicyVersion, out.DryRun = res.Changes, res.PolicyVersion, res.DryRun
	return out, nil
}
