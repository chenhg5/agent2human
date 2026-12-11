package app

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/resolve"
)

// IdentityView is an identity as shown to callers: phone numbers and emails
// are masked unless revealed.
type IdentityView struct {
	Kind   string `json:"kind"`
	Value  string `json:"value"`
	Masked bool   `json:"masked"`
}

// AccountView is a platform account as shown to callers: identifier fields
// are masked unless revealed (Masked lists them); descriptive fields are
// shown as they are.
type AccountView struct {
	Platform string            `json:"platform"`
	Label    string            `json:"label,omitempty"`
	Primary  bool              `json:"primary"`
	Fields   map[string]string `json:"fields"`
	Masked   []string          `json:"masked,omitempty"`
}

func viewAccount(a domain.Account, reveal bool) AccountView {
	v := AccountView{Platform: a.Platform, Label: a.Label, Primary: a.Primary, Fields: map[string]string{}}
	for _, k := range a.FieldNames() {
		val := a.Fields[k]
		if !reveal && domain.IsIDField(a.Platform, k) {
			if m := domain.MaskField(a.Platform, k, val); m != val {
				val = m
				v.Masked = append(v.Masked, k)
			}
		}
		v.Fields[k] = val
	}
	return v
}

// ContactView is a contact as shown to callers.
type ContactView struct {
	ID               string               `json:"id"`
	Name             string               `json:"name"`
	Locale           string               `json:"locale,omitempty"`
	Org              string               `json:"org,omitempty"`
	Title            string               `json:"title,omitempty"`
	Notes            string               `json:"notes,omitempty"`
	PrimaryRole      string               `json:"primary_role,omitempty"`
	Roles            []domain.ContactRole `json:"roles"`
	Identities       []IdentityView       `json:"identities"`
	Accounts         []AccountView        `json:"accounts"`
	Tags             []string             `json:"tags"`
	Aliases          []string             `json:"aliases"`
	Responsibilities []string             `json:"responsibilities"`
	Familiarity      string               `json:"familiarity,omitempty"`
	ReportsTo        string               `json:"reports_to,omitempty"`
	DirectReports    []string             `json:"direct_reports"`
	Groups           []domain.Membership  `json:"groups"` // groups the contact is in, with their role there
	Attrs            map[string]string    `json:"attrs,omitempty"`
	Clearance        string               `json:"clearance"`      // effective: the contact's, else their role's, else public
	ClearanceFrom    string               `json:"clearance_from"` // the layer that sets it
	Knobs            *domain.Knobs        `json:"knobs,omitempty"`
	DisableRules     []string             `json:"disable_rules,omitempty"`
	Rules            []string             `json:"rules"` // ids of rules scoped to this contact
	Warnings         []string             `json:"warnings,omitempty"`
	// ConfirmedByUser is false while a value setup guessed is still in
	// place (Guessed names them, Evidence says why).
	ConfirmedByUser bool `json:"confirmed_by_user"`
	HasAvatar       bool `json:"has_avatar"` // GET /api/contacts/{id}/avatar
	// External is a customer or partner: ghostwriting to them needs their
	// own contact entry to turn it on.
	External bool              `json:"external,omitempty"`
	Guessed  map[string]string `json:"guessed,omitempty"`
	Evidence []string          `json:"evidence,omitempty"`
	// StyleObserved is how the user writes to this contact, from setup
	// (read only; contact get only).
	StyleObserved *domain.UserStyle `json:"style_observed,omitempty"`
}

// viewCtx is what contact views need besides the policy: setup's guess
// marks and which contacts have an avatar.
type viewCtx struct {
	marks  map[string]domain.GuessMark
	avatar func(id string) bool
}

// guesses loads the view context; without marks (none, or an error) a view
// reads as confirmed, the state before setup.
func (s *Service) guesses() *viewCtx {
	v := &viewCtx{marks: map[string]domain.GuessMark{}, avatar: func(id string) bool { return s.avatarPath(id) != "" }}
	st, err := s.open()
	if err != nil {
		return v
	}
	defer st.Close()
	marks, err := st.GuessMarks(context.Background())
	if err != nil {
		return v
	}
	for _, m := range marks {
		if m.Kind == "contact" {
			v.marks[m.ID] = m
		}
	}
	return v
}

// liveGuesses returns the fields of contact id still holding setup's guess.
func liveGuesses(p *domain.Policy, g *viewCtx, id string) (map[string]string, []string) {
	if g == nil {
		return nil, nil
	}
	m, ok := g.marks[id]
	if !ok {
		return nil, nil
	}
	live := m.Live(p)
	if len(live) == 0 {
		return nil, nil
	}
	return live, m.Evidence
}

func viewContact(p *domain.Policy, g *viewCtx, c *domain.Contact, reveal bool) ContactView {
	v := ContactView{ID: c.ID, Name: c.Name, Locale: c.Locale, Org: c.Org, Title: c.Title, Notes: c.Notes, PrimaryRole: c.PrimaryRole(),
		Roles: c.Roles, Tags: c.Tags, Knobs: c.Knobs, DisableRules: c.DisableRules, Rules: scopedRules(p, "contact:"+c.ID),
		Identities: []IdentityView{}, Accounts: []AccountView{},
		Aliases: nonNilStrings(c.Aliases), Responsibilities: nonNilStrings(c.Responsibilities), Familiarity: c.Familiarity, ReportsTo: c.ReportsTo,
		DirectReports: nonNilStrings(directReports(p, c.ID)), Groups: p.MembershipsOf(c.ID), Attrs: c.Attrs}
	if v.Groups == nil {
		v.Groups = []domain.Membership{}
	}
	v.Clearance, v.ClearanceFrom = resolve.ContactClearance(p, c)
	v.Guessed, v.Evidence = liveGuesses(p, g, c.ID)
	v.ConfirmedByUser = len(v.Guessed) == 0
	v.HasAvatar = g != nil && g.avatar(c.ID)
	v.External = resolve.IsExternal(p, c)
	if v.Roles == nil {
		v.Roles = []domain.ContactRole{}
	}
	if v.Tags == nil {
		v.Tags = []string{}
	}
	for _, id := range c.Identities {
		iv := IdentityView{Kind: id.Kind, Value: id.Value}
		if !reveal && domain.Sensitive(id.Kind) {
			iv.Value, iv.Masked = domain.MaskValue(id.Kind, id.Value), true
		}
		v.Identities = append(v.Identities, iv)
	}
	for _, a := range c.Accounts {
		v.Accounts = append(v.Accounts, viewAccount(a, reveal))
	}
	if len(c.Roles) == 0 {
		v.Warnings = append(v.Warnings, "no role: briefs fall back to global defaults")
	} else if c.PrimaryRole() == "" {
		v.Warnings = append(v.Warnings, "no primary role: set one with a2h contact update --add-role <role>:primary")
	}
	return v
}

// ListContacts returns contacts, optionally only those whose roles include
// role or a role that extends it.
func (s *Service) ListContacts(role string, reveal bool) ([]ContactView, error) {
	g := s.guesses()
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	if role != "" && p.Role(role) == nil {
		return nil, NotFound("role_not_found", "run a2h role list to see role ids", "no role %q", role)
	}
	out := []ContactView{}
	for i := range p.Contacts {
		c := &p.Contacts[i]
		if role == "" || roleMatch(p, c, role) != "" {
			out = append(out, viewContact(p, g, c, reveal))
		}
	}
	return out, nil
}

// roleMatch explains how contact c counts as role, or returns "".
func roleMatch(p *domain.Policy, c *domain.Contact, role string) string {
	for _, cr := range c.Roles {
		if cr.Role == role {
			return "role " + role
		}
	}
	for _, cr := range c.Roles {
		if p.HasRole(cr.Role, role) {
			return "role " + cr.Role + " extends " + role
		}
	}
	return ""
}

// GetContact returns one contact.
func (s *Service) GetContact(id string, reveal bool) (*ContactView, error) {
	g := s.guesses()
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	c := p.Contact(id)
	if c == nil {
		return nil, contactNotFound(id)
	}
	v := viewContact(p, g, c, reveal)
	if st, err := s.open(); err == nil {
		v.StyleObserved, _ = st.StyleObserved(context.Background(), c.ID)
		st.Close()
	}
	return &v, nil
}

func contactNotFound(id string) *Error {
	return NotFound("contact_not_found", "find the id with a2h contact find --query <name> or a2h contact list", "no contact %q", id)
}

// Candidate is one result of FindContacts.
type Candidate struct {
	ContactView
	Reasons []string `json:"reasons"`
}

// FindContacts matches contacts by role (including roles that extend it),
// a case-insensitive substring of name, tags, title, org, notes, aliases,
// responsibilities, searchable attributes or a descriptive account field
// (remark, nickname, ...), and/or an exact
// account identifier (platform.field=value). All given criteria must match.
// Results are ordered by number of reasons, then id.
func (s *Service) FindContacts(role, query, account string) ([]Candidate, error) {
	g := s.guesses()
	if role == "" && strings.TrimSpace(query) == "" && account == "" {
		return nil, Invalid("missing_criteria", "pass --role <role>, --query <text> or --account <platform.field=value>", "contact find needs --role, --query or --account")
	}
	owner := ""
	if account != "" {
		ref, err := domain.ParseAccountRef(account)
		if err != nil {
			return nil, Invalid("invalid_account", "write --account platform.field=value with an identifier field, e.g. lark.open_id=ou_xxx; see a2h platform list", "%s", err.Error())
		}
		if owner, err = s.contactByAccount(ref); err != nil {
			return nil, err
		}
		if owner == "" {
			return []Candidate{}, nil
		}
	}
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	if role != "" && p.Role(role) == nil {
		return nil, NotFound("role_not_found", "run a2h role list to see role ids", "no role %q", role)
	}
	q := strings.ToLower(strings.TrimSpace(query))
	out := []Candidate{}
	for i := range p.Contacts {
		c := &p.Contacts[i]
		var reasons []string
		if owner != "" {
			if c.ID != owner {
				continue
			}
			ref, _ := domain.ParseAccountRef(account)
			reasons = append(reasons, "account "+ref.Platform+"."+ref.Field+" matches")
		}
		if role != "" {
			r := roleMatch(p, c, role)
			if r == "" {
				continue
			}
			reasons = append(reasons, r)
		}
		if q != "" {
			n := len(reasons)
			match := func(field, value string) {
				if value != "" && strings.Contains(strings.ToLower(value), q) {
					reasons = append(reasons, field+" contains \""+query+"\"")
				}
			}
			match("name", c.Name)
			for _, t := range c.Tags {
				match("tag "+t, t)
			}
			match("title", c.Title)
			match("org", c.Org)
			match("notes", c.Notes)
			for _, a := range c.Aliases {
				match("alias "+a, a)
			}
			for _, r := range c.Responsibilities {
				match("responsibility "+r, r)
			}
			for _, name := range sortedAttrs(c.Attrs) {
				if d := p.Attribute(name); d != nil && d.Searchable {
					match("attr "+name, c.Attrs[name])
				}
			}
			reasons = append(reasons, accountMatches(c, q, query)...)
			if len(reasons) == n {
				continue
			}
		}
		out = append(out, Candidate{ContactView: viewContact(p, g, c, false), Reasons: reasons})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if len(out[i].Reasons) != len(out[j].Reasons) {
			return len(out[i].Reasons) > len(out[j].Reasons)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// ContactResult is the outcome of a contact write.
type ContactResult struct {
	*MutationResult
	Contact  *ContactView `json:"contact,omitempty"`
	Warnings []string     `json:"warnings,omitempty"` // e.g. deprecated identity kinds
}

func (s *Service) contactResult(res *MutationResult, p *domain.Policy, id string) *ContactResult {
	g := s.guesses()
	out := &ContactResult{MutationResult: res}
	if c := p.Contact(id); c != nil {
		v := viewContact(p, g, c, false)
		out.Contact = &v
	}
	return out
}

// NewContact is the input of AddContact.
type NewContact struct {
	ID, Name, Org, Title, Notes string
	Locale                      string // BCP 47; empty: the policy default
	Roles                       []domain.ContactRole
	Identities                  []string // kind:value
	Accounts                    []string // platform:field=value,...
	Tags                        []string
	Aliases, Responsibilities   []string
	Familiarity, ReportsTo      string
	Attrs                       []string // name=value
	Clearance                   string   // "" keeps the role's
}

// AddContact creates a contact. With exactly one role and none marked
// primary, that role becomes primary.
func (s *Service) AddContact(in NewContact, dryRun bool) (*ContactResult, error) {
	var warnings []string
	res, p, err := s.mutate("contact add", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		if p.Contact(in.ID) != nil {
			return nil, Conflict("contact_exists", "use a2h contact update --id "+in.ID+", or pick another id", "contact %q already exists", in.ID)
		}
		if err := checkRoles(p, in.Roles); err != nil {
			return nil, err
		}
		if p.Group(in.ID) != nil {
			return nil, Conflict("id_taken", "contacts and groups share ids; pick another id", "%q is a group id", in.ID)
		}
		c := domain.Contact{ID: in.ID, Name: in.Name, Locale: in.Locale, Org: in.Org, Title: in.Title, Notes: in.Notes, Roles: in.Roles, Tags: in.Tags,
			Aliases: in.Aliases, Responsibilities: in.Responsibilities}
		if err := setFacts(p, &c, &in.Familiarity, &in.ReportsTo); err != nil {
			return nil, err
		}
		attrs, err := applyAttrs(p, nil, in.Attrs, nil, "contact")
		if err != nil {
			return nil, err
		}
		c.Attrs = attrs
		if len(c.Roles) == 1 {
			c.Roles[0].Primary = true
		}
		if in.Clearance != "" {
			before := clearanceOf(p, &c)
			if err := setClearance(&c, &in.Clearance); err != nil {
				return nil, err
			}
			warnings = append(warnings, raisedWarning(c.ID, before, clearanceOf(p, &c))...)
		}
		if len(c.Roles) == 1 {
			c.Roles[0].Primary = true
		}
		for _, raw := range in.Identities {
			id, err := parseIdentity(raw)
			if err != nil {
				return nil, err
			}
			if owner := p.IdentityOwner(id); owner != "" {
				return nil, identityConflict(id, []string{owner})
			}
			c.Identities = append(c.Identities, id)
		}
		accounts, err := parseAccounts(in.Accounts)
		if err != nil {
			return nil, err
		}
		if err := addAccounts(p, &c, accounts); err != nil {
			return nil, err
		}
		p.Contacts = append(p.Contacts, c)
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	out := s.contactResult(res, p, in.ID)
	out.Warnings = append(legacyWarnings(in.Identities), warnings...)
	return out, nil
}

// clearanceOf resolves a contact's effective clearance.
func clearanceOf(p *domain.Policy, c *domain.Contact) string {
	v, _ := resolve.ContactClearance(p, c)
	return v
}

// setClearance sets (or, with "", clears) the contact's own clearance.
func setClearance(c *domain.Contact, level *string) error {
	if level == nil {
		return nil
	}
	l := strings.TrimSpace(*level)
	if l != "" && !domain.Contains(domain.ClearanceLevels, l) {
		return Invalid("invalid_clearance", "use one of: "+strings.Join(domain.ClearanceLevels, ", "), "unknown clearance %q", l)
	}
	if c.Knobs == nil {
		c.Knobs = &domain.Knobs{}
	}
	if l == "" {
		c.Knobs.Clearance = nil
	} else {
		c.Knobs.Clearance = &l
	}
	return nil
}

// raisedWarning is the clearance_raised warning when after ranks above
// before. Raising what someone may be told needs the user's explicit OK.
func raisedWarning(id, before, after string) []string {
	if domain.ClearanceRank(after) <= domain.ClearanceRank(before) {
		return nil
	}
	return []string{"clearance_raised: " + id + " goes from " + before + " to " + after + "; only write this after the user explicitly confirmed it"}
}

func checkRoles(p *domain.Policy, roles []domain.ContactRole) error {
	for _, r := range roles {
		if p.Role(r.Role) == nil {
			return NotFound("role_not_found", "run a2h role list to see role ids", "no role %q", r.Role)
		}
	}
	return nil
}

func parseIdentity(raw string) (domain.Identity, error) {
	id, err := domain.ParseIdentity(raw)
	if err != nil {
		return id, Invalid("invalid_identity", "write it as kind:value, e.g. phone:+86-138-0000-0000 or email:zhang@example.com", "%s", err.Error())
	}
	return id, nil
}

// ContactUpdate is the input of UpdateContact; nil or empty fields are left alone.
type ContactUpdate struct {
	ID                                          string
	AvatarFile                                  string  // an image to use as the avatar
	AvatarData                                  []byte  // the image itself (the web UI); not with AvatarFile
	IdentityMode                                *string // agent | as_user | "" (back to the layers above)
	Honorific                                   *string // how to address them; "" clears
	AvatarClear                                 bool
	Name, Org, Title, Notes                     *string
	Locale                                      *string              // "" resets to the policy default
	AddRoles                                    []domain.ContactRole // a role marked primary becomes the only primary
	RemoveRoles                                 []string
	AddTags, RemoveTags                         []string
	Accounts                                    []string // platform:field=value,...; merged into the account with that platform and label
	AddAliases, RemoveAliases                   []string
	AddResponsibilities, RemoveResponsibilities []string
	Familiarity, ReportsTo                      *string  // "" clears
	Attrs                                       []string // name=value
	RemoveAttrs                                 []string
	Clearance                                   *string // "" clears: back to the role's
}

// Empty reports whether the update changes nothing.
func (in ContactUpdate) Empty() bool {
	return in.AvatarFile == "" && in.AvatarData == nil && !in.AvatarClear && in.IdentityMode == nil && in.Honorific == nil && in.Name == nil && in.Locale == nil && in.Org == nil && in.Title == nil && in.Notes == nil && in.Familiarity == nil && in.ReportsTo == nil && in.Clearance == nil &&
		len(in.AddRoles)+len(in.RemoveRoles)+len(in.AddTags)+len(in.RemoveTags)+len(in.Accounts)+len(in.AddAliases)+len(in.RemoveAliases)+
			len(in.AddResponsibilities)+len(in.RemoveResponsibilities)+len(in.Attrs)+len(in.RemoveAttrs) == 0
}

// setFacts checks and sets familiarity and reports_to (nil: unchanged).
func setFacts(p *domain.Policy, c *domain.Contact, familiarity, reportsTo *string) error {
	if familiarity != nil {
		f := strings.TrimSpace(*familiarity)
		if f != "" && !domain.Contains(domain.FamiliarityLevels, f) {
			return Invalid("invalid_familiarity", "use one of: "+strings.Join(domain.FamiliarityLevels, ", ")+"; ask the user how well they know the person", "unknown familiarity %q", f)
		}
		c.Familiarity = f
	}
	if reportsTo != nil {
		r := strings.TrimSpace(*reportsTo)
		if r != "" {
			if r == c.ID {
				return Invalid("invalid_reports_to", "pass the id of the person's manager", "a contact cannot report to themselves")
			}
			if p.Contact(r) == nil {
				return contactNotFound(r)
			}
			for cur := p.Contact(r); cur != nil && cur.ReportsTo != ""; cur = p.Contact(cur.ReportsTo) {
				if cur.ReportsTo == c.ID {
					return Invalid("reports_to_cycle", "check who reports to whom with a2h contact get --id "+r, "%s already reports (directly or not) to %s", r, c.ID)
				}
				if cur.ReportsTo == r {
					break
				}
			}
		}
		c.ReportsTo = r
	}
	return nil
}

// UpdateContact edits a contact's profile, roles and tags.
func (s *Service) UpdateContact(in ContactUpdate, dryRun bool) (*ContactResult, error) {
	var warnings []string
	var avatar []byte
	if (in.AvatarFile != "" || in.AvatarData != nil) && in.AvatarClear {
		return nil, Invalid("conflicting_flags", "pass --avatar or --avatar-clear, not both", "both an avatar and clearing it were requested")
	}
	if in.AvatarData != nil {
		if err := checkAvatar(in.AvatarData); err != nil {
			return nil, Invalid("invalid_avatar", fmt.Sprintf("use a PNG, JPEG or WebP image of at most %d KB", domain.MaxAvatarBytes>>10), "avatar: %v", err)
		}
		avatar = in.AvatarData
	}
	if in.AvatarFile != "" {
		data, err := readAvatar(in.AvatarFile)
		if err != nil {
			return nil, Invalid("invalid_avatar", fmt.Sprintf("use a PNG, JPEG or WebP image of at most %d KB", domain.MaxAvatarBytes>>10), "avatar: %v", err)
		}
		avatar = data
	}
	res, p, err := s.mutate("contact update", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		c := p.Contact(in.ID)
		if c == nil {
			return nil, contactNotFound(in.ID)
		}
		for field, v := range map[*string]*string{&c.Name: in.Name, &c.Org: in.Org, &c.Title: in.Title, &c.Notes: in.Notes, &c.Locale: in.Locale} {
			if v != nil {
				*field = *v
			}
		}
		if err := checkRoles(p, in.AddRoles); err != nil {
			return nil, err
		}
		for _, rm := range in.RemoveRoles {
			found := false
			for i, r := range c.Roles {
				if r.Role == rm {
					c.Roles = append(c.Roles[:i], c.Roles[i+1:]...)
					found = true
					break
				}
			}
			if !found {
				return nil, NotFound("role_not_on_contact", "see the contact's roles with a2h contact get --id "+in.ID, "contact %q does not have role %q", in.ID, rm)
			}
		}
		for _, add := range in.AddRoles {
			if add.Primary {
				for i := range c.Roles {
					c.Roles[i].Primary = false
				}
			}
			replaced := false
			for i := range c.Roles {
				if c.Roles[i].Role == add.Role {
					c.Roles[i].Primary = c.Roles[i].Primary || add.Primary
					replaced = true
				}
			}
			if !replaced {
				c.Roles = append(c.Roles, add)
			}
		}
		c.Tags = removeAll(append(c.Tags, in.AddTags...), in.RemoveTags)
		c.Tags = uniq(c.Tags)
		for _, rm := range in.RemoveAliases {
			if !domain.Contains(c.Aliases, rm) {
				return nil, NotFound("alias_not_found", "see the contact's aliases with a2h contact get --id "+in.ID, "contact %q has no alias %q", in.ID, rm)
			}
		}
		for _, rm := range in.RemoveResponsibilities {
			if !domain.Contains(c.Responsibilities, rm) {
				return nil, NotFound("responsibility_not_found", "see the contact's responsibilities with a2h contact get --id "+in.ID, "contact %q has no responsibility %q", in.ID, rm)
			}
		}
		c.Aliases = uniq(removeAll(append(c.Aliases, in.AddAliases...), in.RemoveAliases))
		c.Responsibilities = uniq(removeAll(append(c.Responsibilities, in.AddResponsibilities...), in.RemoveResponsibilities))
		if err := setFacts(p, c, in.Familiarity, in.ReportsTo); err != nil {
			return nil, err
		}
		attrs, err := applyAttrs(p, c.Attrs, in.Attrs, in.RemoveAttrs, "contact")
		if err != nil {
			return nil, err
		}
		c.Attrs = attrs
		accounts, err := parseAccounts(in.Accounts)
		if err != nil {
			return nil, err
		}
		if err := addAccounts(p, c, accounts); err != nil {
			return nil, err
		}
		before := clearanceOf(p, c)
		if err := setClearance(c, in.Clearance); err != nil {
			return nil, err
		}
		if in.Honorific != nil {
			h := strings.TrimSpace(*in.Honorific)
			if c.Knobs == nil {
				c.Knobs = &domain.Knobs{}
			}
			c.Knobs.Honorific = nil
			if h != "" {
				c.Knobs.Honorific = &h
			}
			if c.Knobs.IsZero() {
				c.Knobs = nil
			}
		}
		if in.IdentityMode != nil {
			m := strings.TrimSpace(*in.IdentityMode)
			if m != "" && !domain.Contains(domain.IdentityModes, m) {
				return nil, Invalid("invalid_identity", "use agent, as_user (ghostwriting in the user's voice) or \"\" to clear", "unknown identity mode %q", m)
			}
			if c.Knobs == nil {
				c.Knobs = &domain.Knobs{}
			}
			if m == "" {
				if c.Knobs.Identity != nil {
					c.Knobs.Identity.Mode = nil
					if c.Knobs.Identity.Footer == nil {
						c.Knobs.Identity = nil
					}
				}
			} else {
				if c.Knobs.Identity == nil {
					c.Knobs.Identity = &domain.IdentityFormat{}
				}
				c.Knobs.Identity.Mode = &m
				if m == "as_user" && resolve.IsExternal(p, c) {
					warnings = append(warnings, fmt.Sprintf("as_user_external: %s is external (customer or partner); ghostwriting to them needs the user's explicit wish for this person", c.ID))
				}
			}
		}
		if c.Knobs.IsZero() {
			c.Knobs = nil
		}
		warnings = append(warnings, raisedWarning(c.ID, before, clearanceOf(p, c))...)
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	if avatar != nil || (in.AvatarClear && s.avatarPath(in.ID) != "") {
		op := "update"
		if in.AvatarClear {
			op = "delete"
		}
		res.Changes = append(res.Changes, Change{Op: op, Kind: "avatar", Target: in.ID, Detail: "kept on this machine only; not in the policy"})
		res.Changed = true
		if !dryRun {
			if in.AvatarClear {
				s.removeAvatar(in.ID)
			} else if _, err := s.writeAvatar(in.ID, avatar); err != nil {
				return nil, Internal(err, "check that "+s.avatarDir()+" is writable")
			}
		}
	}
	out := s.contactResult(res, p, in.ID)
	out.Warnings = warnings
	return out, nil
}

// DeleteContact deletes a contact, its identities, its group memberships
// and the rules scoped to it; contacts reporting to it no longer report to
// anyone.
func (s *Service) DeleteContact(id string, dryRun bool) (*MutationResult, error) {
	res, _, err := s.mutate("contact delete", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		if p.Contact(id) == nil {
			return nil, contactNotFound(id)
		}
		p.Contacts = filter(p.Contacts, func(c domain.Contact) bool { return c.ID != id })
		for _, rid := range scopedRules(p, "contact:"+id) {
			removeDisables(p, rid)
		}
		p.Rules = filter(p.Rules, func(r domain.Rule) bool { return r.Scope != "contact:"+id })
		for i := range p.Contacts {
			if p.Contacts[i].ReportsTo == id {
				p.Contacts[i].ReportsTo = ""
			}
		}
		for i := range p.Groups {
			p.Groups[i].Members = filter(p.Groups[i].Members, func(m domain.GroupMember) bool { return m.Contact != id })
		}
		return nil, nil
	})
	if err == nil && !dryRun {
		s.removeAvatar(id)
	}
	return res, err
}

// LinkIdentity adds an identity to a contact. Linking one the contact
// already has changes nothing; one owned by another contact is a conflict.
func (s *Service) LinkIdentity(contactID, raw string, dryRun bool) (*ContactResult, error) {
	res, p, err := s.mutate("contact link", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		c := p.Contact(contactID)
		if c == nil {
			return nil, contactNotFound(contactID)
		}
		id, err := parseIdentity(raw)
		if err != nil {
			return nil, err
		}
		switch owner := p.IdentityOwner(id); owner {
		case contactID:
			return nil, nil
		case "":
		default:
			return nil, identityConflict(id, []string{owner})
		}
		before := *c
		c.Identities = append(c.Identities, id)
		return identityEvent("link", before, id), nil
	})
	if err != nil {
		return nil, err
	}
	out := s.contactResult(res, p, contactID)
	out.Warnings = legacyWarnings([]string{raw})
	return out, nil
}

// UnlinkIdentity removes an identity from a contact (even its last one).
func (s *Service) UnlinkIdentity(contactID, raw string, dryRun bool) (*ContactResult, error) {
	res, p, err := s.mutate("contact unlink", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		c := p.Contact(contactID)
		if c == nil {
			return nil, contactNotFound(contactID)
		}
		id, err := parseIdentity(raw)
		if err != nil {
			return nil, err
		}
		before := *c
		kept := filter(c.Identities, func(i domain.Identity) bool { return i != id })
		if platform, field, ok := domain.LegacyAccountField(id.Kind); ok && c.RemoveAccountValue(domain.AccountRef{Platform: platform, Field: field, Value: id.Value}) {
			return identityEvent("unlink", before, id), nil
		}
		if len(kept) == len(c.Identities) {
			return nil, NotFound("identity_not_linked", "see the contact's identities with a2h contact get --id "+contactID+" --reveal",
				"contact %q has no identity %s:%s", contactID, id.Kind, domain.MaskValue(id.Kind, id.Value))
		}
		c.Identities = kept
		return identityEvent("unlink", before, id), nil
	})
	if err != nil {
		return nil, err
	}
	out := s.contactResult(res, p, contactID)
	out.Warnings = legacyWarnings([]string{raw})
	return out, nil
}

func identityEvent(kind string, before domain.Contact, id domain.Identity) *domain.MergeEvent {
	snap, _ := json.Marshal(map[string]any{"contact": before})
	return &domain.MergeEvent{Kind: kind, ContactIDs: []string{before.ID}, Identities: []domain.Identity{id}, Snapshot: snap}
}

// MergeResult is the outcome of MergeContacts.
type MergeResult struct {
	*MutationResult
	From       string            `json:"from"`
	Into       string            `json:"into"`
	Contact    *ContactView      `json:"contact,omitempty"`
	Conflicts  []domain.Conflict `json:"conflicts"`   // fields both set; the target's value was kept
	MovedRules []string          `json:"moved_rules"` // contact rules re-scoped to the target
	Event      string            `json:"event,omitempty"`
}

// MergeContacts merges contact `from` into `into` and deletes `from`. Its
// identities, roles, tags, knobs and contact-scoped rules move to `into`;
// conflicting values keep `into`'s and are listed. A merge event with a
// snapshot of both contacts and the moved rules is recorded for unmerge.
func (s *Service) MergeContacts(from, into string, dryRun bool) (*MergeResult, error) {
	g := s.guesses()
	if from == into {
		return nil, Invalid("same_contact", "pass two different contact ids", "cannot merge %q into itself", from)
	}
	out := &MergeResult{From: from, Into: into, Conflicts: []domain.Conflict{}, MovedRules: []string{}}
	var ev *domain.MergeEvent
	res, p, err := s.mutate("contact merge", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		a, b := p.Contact(from), p.Contact(into)
		if a == nil {
			return nil, contactNotFound(from)
		}
		if b == nil {
			return nil, contactNotFound(into)
		}
		var moved []domain.Rule
		for i := range p.Rules {
			if p.Rules[i].Scope == "contact:"+from {
				moved = append(moved, p.Rules[i])
				p.Rules[i].Scope = "contact:" + into
				out.MovedRules = append(out.MovedRules, p.Rules[i].ID)
			}
		}
		snap, _ := json.Marshal(map[string]any{"from": *a, "into": *b, "rules": moved})
		merged, conflicts := domain.MergeContacts(*a, *b)
		out.Conflicts = append(out.Conflicts, conflicts...)
		*b = merged
		p.Contacts = filter(p.Contacts, func(c domain.Contact) bool { return c.ID != from })
		for i := range p.Contacts {
			if p.Contacts[i].ReportsTo == from {
				p.Contacts[i].ReportsTo = into
				if p.Contacts[i].ID == into {
					p.Contacts[i].ReportsTo = ""
				}
			}
		}
		for i := range p.Groups {
			g := &p.Groups[i]
			fm := g.Member(from)
			if fm == nil {
				continue
			}
			if im := g.Member(into); im != nil {
				im.Key = im.Key || fm.Key
				if im.Role == "" {
					im.Role = fm.Role
				}
				g.Members = filter(g.Members, func(m domain.GroupMember) bool { return m.Contact != from })
			} else {
				fm.Contact = into
			}
		}
		ev = &domain.MergeEvent{Kind: "merge", ContactIDs: []string{from, into}, Identities: merged.Identities, Snapshot: snap}
		return ev, nil
	})
	if err != nil {
		return nil, err
	}
	out.MutationResult = res
	if c := p.Contact(into); c != nil {
		v := viewContact(p, g, c, false)
		out.Contact = &v
	}
	if ev != nil && ev.ID != "" {
		out.Event = ev.ID
	}
	return out, nil
}

func filter[T any](in []T, keep func(T) bool) []T {
	out := in[:0:0]
	for _, v := range in {
		if keep(v) {
			out = append(out, v)
		}
	}
	return out
}

func removeAll(in, drop []string) []string {
	return filter(in, func(s string) bool {
		for _, d := range drop {
			if s == d {
				return false
			}
		}
		return true
	})
}

func uniq(in []string) []string {
	seen := map[string]bool{}
	return filter(in, func(s string) bool {
		if seen[s] {
			return false
		}
		seen[s] = true
		return true
	})
}

func sortedAttrs(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
