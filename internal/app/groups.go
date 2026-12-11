package app

import (
	"sort"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/resolve"
)

// MemberView is a group member as shown to callers.
type MemberView struct {
	Contact string `json:"contact"`
	Name    string `json:"name"`
	Role    string `json:"role,omitempty"` // role in this group
	Key     bool   `json:"key"`
}

// GroupRef names a related group.
type GroupRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// GroupView is a group as shown to callers; chat identifiers are masked
// unless revealed.
type GroupView struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Kind         string            `json:"kind"`
	Purpose      string            `json:"purpose,omitempty"`
	Locale       string            `json:"locale,omitempty"`
	Aliases      []string          `json:"aliases"`
	Members      []MemberView      `json:"members"`
	Links        []GroupRef        `json:"links"`       // groups this one links to
	LinkedFrom   []GroupRef        `json:"linked_from"` // groups linking to this one
	Accounts     []AccountView     `json:"accounts"`
	Attrs        map[string]string `json:"attrs,omitempty"`
	Knobs        *domain.Knobs     `json:"knobs,omitempty"`
	DisableRules []string          `json:"disable_rules,omitempty"`
	Rules        []string          `json:"rules"` // ids of rules scoped to this group
	// Clearance is what the group may be told: the lowest of its own
	// setting and every member's; LimitedBy names who sets it.
	Clearance string             `json:"clearance"`
	LimitedBy *resolve.LimitedBy `json:"limited_by,omitempty"`
	// Public places: the platform it is posted on, who reads it, and the
	// fixed guardrails (only public information, posted as the user, the
	// user reviews it unless they turned that off).
	Audience     string `json:"audience"` // group | public
	Platform     string `json:"platform,omitempty"`
	AudienceNote string `json:"audience_note,omitempty"`
}

func viewGroup(p *domain.Policy, g *domain.Group, reveal bool) GroupView {
	v := GroupView{ID: g.ID, Name: g.Name, Kind: g.Kind, Purpose: g.Purpose, Locale: g.Locale, Aliases: g.Aliases,
		Members: []MemberView{}, Links: []GroupRef{}, LinkedFrom: []GroupRef{}, Accounts: []AccountView{},
		Attrs: g.Attrs, Knobs: g.Knobs, DisableRules: g.DisableRules, Rules: scopedRules(p, "group:"+g.ID),
		Audience: g.Audience(), Platform: g.Platform, AudienceNote: g.AudienceNote}
	if v.Aliases == nil {
		v.Aliases = []string{}
	}
	for _, m := range g.Members {
		mv := MemberView{Contact: m.Contact, Role: m.Role, Key: m.Key}
		if c := p.Contact(m.Contact); c != nil {
			mv.Name = c.Name
		}
		v.Members = append(v.Members, mv)
	}
	for _, l := range g.Links {
		if lg := p.Group(l); lg != nil {
			v.Links = append(v.Links, GroupRef{lg.ID, lg.Name, lg.Kind})
		}
	}
	for _, o := range p.Groups {
		if domain.Contains(o.Links, g.ID) {
			v.LinkedFrom = append(v.LinkedFrom, GroupRef{o.ID, o.Name, o.Kind})
		}
	}
	for _, a := range g.Accounts {
		v.Accounts = append(v.Accounts, viewAccount(a, reveal))
	}
	k, lim := resolve.ChatClearance(p, g)
	v.Clearance, _ = k.Value.(string)
	v.LimitedBy = lim
	return v
}

func groupNotFound(id string) *Error {
	return NotFound("group_not_found", "list groups with a2h group list", "no group %q", id)
}

// relatedChats lists the chats a group links to or is linked from.
func relatedChats(p *domain.Policy, g *domain.Group) []string {
	var out []string
	for _, o := range p.Groups {
		if o.Kind == domain.GroupChat && o.ID != g.ID && (domain.Contains(g.Links, o.ID) || domain.Contains(o.Links, g.ID)) {
			out = append(out, o.ID)
		}
	}
	return out
}

// notAChat is the error for a team or project given where only a contact
// or a chat can receive a message. The suggestion names its chats and
// members, the things that can.
func notAChat(p *domain.Policy, g *domain.Group) *Error {
	chats := relatedChats(p, g)
	var members []string
	for _, m := range g.Members {
		s := m.Contact
		if m.Role != "" {
			s += " (" + m.Role + ")"
		}
		members = append(members, s)
	}
	hint := "a " + g.Kind + " cannot receive messages; send to one of its chats or members"
	if len(chats) > 0 {
		hint += "; chats: " + strings.Join(chats, ", ")
	}
	if len(members) > 0 {
		hint += "; members: " + strings.Join(members, ", ")
	}
	if len(chats)+len(members) == 0 {
		hint += "; it has none yet (a2h group member add, a2h group update --add-link)"
	}
	e := NotFound("not_a_chat", hint, "%s is a %s, not a chat", g.ID, g.Kind)
	e.Details = map[string]any{"group": g.ID, "kind": g.Kind, "chats": nonNilStrings(chats), "members": nonNilStrings(memberIDs(g))}
	return e
}

func memberIDs(g *domain.Group) []string {
	var out []string
	for _, m := range g.Members {
		out = append(out, m.Contact)
	}
	return out
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// checkRecipient accepts a contact or a chat id; anything else is exit 3.
func checkRecipient(p *domain.Policy, id string) error {
	if p.Contact(id) != nil {
		return nil
	}
	if g := p.Group(id); g != nil {
		if g.Kind != domain.GroupChat {
			return notAChat(p, g)
		}
		return nil
	}
	return NotFound("contact_not_found", "find the id with a2h contact find --query <name>, or a chat with a2h group list --kind chat", "no contact or chat %q", id)
}

// ListGroups returns groups, optionally of one kind.
func (s *Service) ListGroups(kind string, reveal bool) ([]GroupView, error) {
	if kind != "" && !domain.Contains(domain.GroupKinds, kind) {
		return nil, Invalid("invalid_kind", "use --kind chat, team or project", "unknown group kind %q", kind)
	}
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	out := []GroupView{}
	for i := range p.Groups {
		if kind == "" || p.Groups[i].Kind == kind {
			out = append(out, viewGroup(p, &p.Groups[i], reveal))
		}
	}
	return out, nil
}

// GetGroup returns one group.
func (s *Service) GetGroup(id string, reveal bool) (*GroupView, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	g := p.Group(id)
	if g == nil {
		return nil, groupNotFound(id)
	}
	v := viewGroup(p, g, reveal)
	return &v, nil
}

// GroupResult is the outcome of a group write.
type GroupResult struct {
	*MutationResult
	Group *GroupView `json:"group,omitempty"`
}

func groupResult(res *MutationResult, p *domain.Policy, id string) *GroupResult {
	out := &GroupResult{MutationResult: res}
	if g := p.Group(id); g != nil {
		v := viewGroup(p, g, false)
		out.Group = &v
	}
	return out
}

// GroupInput is the input of AddGroup and UpdateGroup. In an update, nil
// fields are left alone.
type GroupInput struct {
	ID                        string
	Name, Kind, Purpose       *string
	Locale                    *string
	AddAliases, RemoveAliases []string
	AddLinks, RemoveLinks     []string
	Attrs                     []string // name=value
	RemoveAttrs               []string
	Clearance                 *string // the group's own; "" clears
	IdentityMode              *string // agent | as_user | as_user_direct | "" clears
	Confirm                   bool    // the user confirmed turning on ghostwriting
	Platform                  *string // public places: the channel it is posted on
	AudienceNote              *string // public places: who reads it
	Handle                    *string // public places: the user's handle there (an account)
}

// AddGroup creates a group.
func (s *Service) AddGroup(in GroupInput, dryRun bool) (*GroupResult, error) {
	res, p, err := s.mutate("group add", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		if p.Group(in.ID) != nil {
			return nil, Conflict("group_exists", "use a2h group update --id "+in.ID+", or pick another id", "group %q already exists", in.ID)
		}
		if p.Contact(in.ID) != nil {
			return nil, Conflict("id_taken", "contacts and groups share ids; pick another id, e.g. g_"+strings.TrimPrefix(in.ID, "c_"), "%q is a contact id", in.ID)
		}
		g := domain.Group{ID: in.ID}
		if err := applyGroupInput(p, &g, in); err != nil {
			return nil, err
		}
		p.Groups = append(p.Groups, g)
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	return groupResult(res, p, in.ID), nil
}

// UpdateGroup edits a group's profile, aliases, links and attributes.
func (s *Service) UpdateGroup(in GroupInput, dryRun bool) (*GroupResult, error) {
	res, p, err := s.mutateConfirmed("group update", dryRun, in.Confirm, func(p *domain.Policy) (*domain.MergeEvent, error) {
		g := p.Group(in.ID)
		if g == nil {
			return nil, groupNotFound(in.ID)
		}
		return nil, applyGroupInput(p, g, in)
	})
	if err != nil {
		return nil, err
	}
	return groupResult(res, p, in.ID), nil
}

func applyGroupInput(p *domain.Policy, g *domain.Group, in GroupInput) error {
	for field, v := range map[*string]*string{&g.Name: in.Name, &g.Kind: in.Kind, &g.Purpose: in.Purpose, &g.Locale: in.Locale} {
		if v != nil {
			*field = *v
		}
	}
	if !domain.Contains(domain.GroupKinds, g.Kind) {
		return Invalid("invalid_kind", "use --kind chat, team or project", "unknown group kind %q", g.Kind)
	}
	if g.Kind != domain.GroupChat && g.Kind != domain.GroupPublic && len(g.Accounts) > 0 {
		return Invalid("invalid_kind", "only a chat has platform accounts; remove them first (a2h group account remove) or keep kind chat", "group %q has platform accounts", g.ID)
	}
	for _, l := range in.AddLinks {
		if p.Group(l) == nil {
			return groupNotFound(l)
		}
	}
	g.Aliases = uniq(removeAll(append(g.Aliases, in.AddAliases...), in.RemoveAliases))
	g.Links = uniq(removeAll(append(g.Links, in.AddLinks...), in.RemoveLinks))
	attrs, err := applyAttrs(p, g.Attrs, in.Attrs, in.RemoveAttrs, "group")
	if err != nil {
		return err
	}
	g.Attrs = attrs
	if in.Clearance != nil {
		l := strings.TrimSpace(*in.Clearance)
		if l != "" && !domain.Contains(domain.ClearanceLevels, l) {
			return Invalid("invalid_clearance", "use one of: "+strings.Join(domain.ClearanceLevels, ", "), "unknown clearance %q", l)
		}
		if g.Knobs == nil {
			g.Knobs = &domain.Knobs{}
		}
		g.Knobs.Clearance = nil
		if l != "" {
			g.Knobs.Clearance = &l
		}
		if g.Knobs.IsZero() {
			g.Knobs = nil
		}
	}
	if in.Platform != nil {
		g.Platform = strings.TrimSpace(*in.Platform)
	}
	if in.AudienceNote != nil {
		g.AudienceNote = strings.TrimSpace(*in.AudienceNote)
	}
	if in.Handle != nil && g.Platform != "" {
		g.Accounts = domain.Accounts{{Platform: g.Platform, Fields: map[string]string{"handle": *in.Handle}, Primary: true}}
		if *in.Handle == "" {
			g.Accounts = nil
		}
	}
	if in.IdentityMode != nil {
		return setIdentityMode(&g.Knobs, *in.IdentityMode)
	}
	return nil
}

// DeleteGroup deletes a group, links to it and the rules scoped to it.
func (s *Service) DeleteGroup(id string, dryRun bool) (*MutationResult, error) {
	res, _, err := s.mutate("group remove", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		if p.Group(id) == nil {
			return nil, groupNotFound(id)
		}
		p.Groups = filter(p.Groups, func(g domain.Group) bool { return g.ID != id })
		for i := range p.Groups {
			p.Groups[i].Links = removeAll(p.Groups[i].Links, []string{id})
		}
		for _, rid := range scopedRules(p, "group:"+id) {
			removeDisables(p, rid)
		}
		p.Rules = filter(p.Rules, func(r domain.Rule) bool { return r.Scope != "group:"+id })
		return nil, nil
	})
	return res, err
}

// MemberInput is the input of SetMember. Nil Role and Key keep an existing
// member's values (and mean "" and false for a new one).
type MemberInput struct {
	Group, Contact string
	Role           *string
	Key            *bool
}

// SetMember adds a contact to a group or changes their role or key flag.
func (s *Service) SetMember(in MemberInput, dryRun bool) (*GroupResult, error) {
	res, p, err := s.mutate("group member add", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		g := p.Group(in.Group)
		if g == nil {
			return nil, groupNotFound(in.Group)
		}
		if p.Contact(in.Contact) == nil {
			return nil, contactNotFound(in.Contact)
		}
		m := g.Member(in.Contact)
		if m == nil {
			g.Members = append(g.Members, domain.GroupMember{Contact: in.Contact})
			m = &g.Members[len(g.Members)-1]
		}
		if in.Role != nil {
			m.Role = strings.TrimSpace(*in.Role)
		}
		if in.Key != nil {
			m.Key = *in.Key
		}
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	return groupResult(res, p, in.Group), nil
}

// RemoveMember removes a contact from a group.
func (s *Service) RemoveMember(group, contact string, dryRun bool) (*GroupResult, error) {
	res, p, err := s.mutate("group member remove", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		g := p.Group(group)
		if g == nil {
			return nil, groupNotFound(group)
		}
		if g.Member(contact) == nil {
			return nil, NotFound("member_not_found", "see the members with a2h group get --id "+group, "%q is not a member of %q", contact, group)
		}
		g.Members = filter(g.Members, func(m domain.GroupMember) bool { return m.Contact != contact })
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	return groupResult(res, p, group), nil
}

// SetGroupAccount creates or updates a chat's platform account; Fields
// with an empty value are removed.
func (s *Service) SetGroupAccount(in AccountInput, dryRun bool) (*GroupResult, error) {
	res, p, err := s.mutate("group account set", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		g := p.Group(in.Contact)
		if g == nil {
			return nil, groupNotFound(in.Contact)
		}
		if g.Kind != domain.GroupChat {
			return nil, Invalid("not_a_chat", "only a chat has platform accounts; put the account on the "+g.Kind+"'s chat and link it with a2h group update --add-link", "%s is a %s, not a chat", g.ID, g.Kind)
		}
		platform := domain.CanonicalPlatform(in.Platform)
		var acc *domain.Account
		for i := range g.Accounts {
			if g.Accounts[i].Platform == platform && g.Accounts[i].Label == in.Label {
				acc = &g.Accounts[i]
			}
		}
		if acc == nil {
			g.Accounts = append(g.Accounts, domain.Account{Platform: platform, Label: in.Label, Fields: map[string]string{}})
			acc = &g.Accounts[len(g.Accounts)-1]
		}
		for k, v := range in.Fields {
			if strings.TrimSpace(v) == "" {
				delete(acc.Fields, k)
				continue
			}
			acc.Fields[k] = v
		}
		if in.Primary {
			for i := range g.Accounts {
				g.Accounts[i].Primary = false
			}
			acc.Primary = true
		}
		n, err := domain.NormalizeAccount(*acc)
		if err != nil {
			return nil, Invalid("invalid_account", "see the platform's group chat fields with a2h platform list; write --field name=value", "%s", err.Error())
		}
		for _, ref := range n.IDRefs() {
			for _, o := range p.Groups {
				if o.ID == g.ID {
					continue
				}
				for _, b := range o.Accounts {
					if domain.CanonicalPlatform(b.Platform) == ref.Platform && b.Fields[ref.Field] == ref.Value {
						return nil, identityConflict(domain.Identity{Kind: ref.Platform + "." + ref.Field, Value: ref.Value}, []string{o.ID})
					}
				}
			}
		}
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	return groupResult(res, p, in.Contact), nil
}

// RemoveGroupAccount removes a chat's account on platform with label.
func (s *Service) RemoveGroupAccount(id, platform, label string, dryRun bool) (*GroupResult, error) {
	res, p, err := s.mutate("group account remove", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		g := p.Group(id)
		if g == nil {
			return nil, groupNotFound(id)
		}
		platform = domain.CanonicalPlatform(platform)
		kept := filter(g.Accounts, func(a domain.Account) bool { return a.Platform != platform || a.Label != label })
		if len(kept) == len(g.Accounts) {
			var keys []string
			for _, a := range g.Accounts {
				keys = append(keys, a.Key())
			}
			hint := "; it has none"
			if len(keys) > 0 {
				hint = "; it has: " + strings.Join(keys, ", ")
			}
			return nil, NotFound("account_not_found", "see the chat's accounts with a2h group get --id "+id+hint,
				"group %q has no %s account", id, domain.Account{Platform: platform, Label: label}.Key())
		}
		g.Accounts = kept
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	return groupResult(res, p, id), nil
}

// directReports lists the contacts reporting to id, by id.
func directReports(p *domain.Policy, id string) []string {
	var out []string
	for _, c := range p.Contacts {
		if c.ReportsTo == id {
			out = append(out, c.ID)
		}
	}
	sort.Strings(out)
	return out
}

// FamiliarityResult is the answer of SuggestFamiliarity.
type FamiliarityResult struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	domain.FamiliaritySuggestion
	Next string `json:"next,omitempty"` // the command to record the suggestion after the user agrees
}

// SuggestFamiliarity proposes a familiarity level for a contact from the
// messages logged to them. It never writes.
func (s *Service) SuggestFamiliarity(id string) (*FamiliarityResult, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	c := p.Contact(id)
	if c == nil {
		return nil, contactNotFound(id)
	}
	msgs, err := s.ListMessages(domain.MessageFilter{To: id, Status: "sent"})
	if err != nil {
		return nil, err
	}
	var sent []string
	for _, m := range msgs {
		sent = append(sent, m.CreatedAt)
	}
	out := &FamiliarityResult{ID: c.ID, Name: c.Name, FamiliaritySuggestion: domain.SuggestFamiliarity(c.Familiarity, sent, time.Now().UTC().Format(time.RFC3339))}
	if out.Change {
		out.Next = "confirm with the user, then: a2h contact update --id " + c.ID + " --familiarity " + out.Suggestion + " --dry-run"
	}
	return out, nil
}
