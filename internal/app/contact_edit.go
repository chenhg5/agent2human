package app

import (
	"slices"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
)

// ContactEdit is a contact as an editing form holds it: each field that is
// set replaces the contact's value; nil fields stay as they are. Lists are
// the whole new list.
type ContactEdit struct {
	Name             *string  `json:"name,omitempty"`
	Title            *string  `json:"title,omitempty"`
	Org              *string  `json:"org,omitempty"`
	Locale           *string  `json:"locale,omitempty"`
	Notes            *string  `json:"notes,omitempty"`
	PrimaryRole      *string  `json:"primary_role,omitempty"` // replaces the primary role; other roles stay
	Familiarity      *string  `json:"familiarity,omitempty"`  // "" clears
	ReportsTo        *string  `json:"reports_to,omitempty"`   // "" clears
	Clearance        *string  `json:"clearance,omitempty"`    // "" goes back to the role's
	Aliases          []string `json:"aliases,omitempty"`
	Responsibilities []string `json:"responsibilities,omitempty"`
}

// EditContact saves a form edit of contact id as one contact update (one
// policy version), with the same checks as a2h contact update.
func (s *Service) EditContact(id string, e ContactEdit) (*ContactResult, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	c := p.Contact(id)
	if c == nil {
		return nil, contactNotFound(id)
	}
	in := ContactUpdate{ID: id, Name: e.Name, Title: e.Title, Org: e.Org, Locale: e.Locale, Notes: e.Notes,
		Familiarity: e.Familiarity, ReportsTo: e.ReportsTo, Clearance: e.Clearance}
	if e.Name != nil && strings.TrimSpace(*e.Name) == "" {
		return nil, Invalid("missing_name", "give the contact a name", "the name cannot be empty")
	}
	if e.PrimaryRole != nil {
		role := strings.TrimSpace(*e.PrimaryRole)
		old := c.PrimaryRole()
		if role != old {
			if role != "" {
				in.AddRoles = []domain.ContactRole{{Role: role, Primary: true}}
			}
			if old != "" {
				in.RemoveRoles = []string{old}
			}
		}
	}
	if e.Aliases != nil {
		in.AddAliases, in.RemoveAliases = listChange(c.Aliases, e.Aliases)
	}
	if e.Responsibilities != nil {
		in.AddResponsibilities, in.RemoveResponsibilities = listChange(c.Responsibilities, e.Responsibilities)
	}
	if in.Empty() {
		return s.contactResult(&MutationResult{Changes: []Change{}}, p, id), nil
	}
	return s.UpdateContact(in, false)
}

// listChange returns what to add to and remove from before to get after.
func listChange(before, after []string) (add, remove []string) {
	seen := map[string]bool{}
	for _, v := range after {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		if !slices.Contains(before, v) {
			add = append(add, v)
		}
	}
	for _, v := range before {
		if !seen[v] {
			remove = append(remove, v)
		}
	}
	return add, remove
}

// SetContactAvatar stores data as contact id's avatar, or removes the avatar
// when data is nil.
func (s *Service) SetContactAvatar(id string, data []byte) (*ContactResult, error) {
	if data == nil {
		return s.UpdateContact(ContactUpdate{ID: id, AvatarClear: true}, false)
	}
	return s.UpdateContact(ContactUpdate{ID: id, AvatarData: data}, false)
}
