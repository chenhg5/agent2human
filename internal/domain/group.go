package domain

import (
	"fmt"
	"strings"
)

// Group kinds. Only a chat can receive messages; a team or project groups
// people and links to the chats where they talk.
const (
	GroupChat    = "chat"
	GroupTeam    = "team"
	GroupProject = "project"
	// GroupPublic is a public place (a Twitter account's followers, WeChat
	// Moments, a Xiaohongshu account): readers are not known in advance,
	// so it has no members and only public information goes there.
	GroupPublic = "public"
)

// GroupKinds lists the group kinds.
var GroupKinds = []string{GroupChat, GroupTeam, GroupProject, GroupPublic}

// Sendable reports whether a draft can be addressed to the group: a chat
// or a public place.
func (g *Group) Sendable() bool { return g.Kind == GroupChat || g.Kind == GroupPublic }

// Audience is the audience kind a group is written to: public for a
// public place, group otherwise.
func (g *Group) Audience() string {
	if g.Kind == GroupPublic {
		return AudiencePublic
	}
	return AudienceGroup
}

// Group is a set of contacts: a chat (a group conversation on a platform),
// a team or a project. Members carry their role within the group; key
// members take part in a chat's brief.
type Group struct {
	ID       string        `yaml:"id" json:"id"`
	Name     string        `yaml:"name" json:"name"`
	Kind     string        `yaml:"kind" json:"kind"`
	Purpose  string        `yaml:"purpose,omitempty" json:"purpose,omitempty"`
	Locale   string        `yaml:"locale,omitempty" json:"locale,omitempty"`
	Aliases  []string      `yaml:"aliases,omitempty" json:"aliases,omitempty"`
	Members  []GroupMember `yaml:"members,omitempty" json:"members,omitempty"`
	Links    []string      `yaml:"links,omitempty" json:"links,omitempty"`       // related groups, e.g. a project's chats
	Accounts Accounts      `yaml:"accounts,omitempty" json:"accounts,omitempty"` // chats: where the chat lives; public: the user's handle
	// Platform is the platform a public place is on, any name (twitter,
	// 小红书, mastodon): rules on platform:<name> apply to every draft.
	Platform string `yaml:"platform,omitempty" json:"platform,omitempty"`
	// AudienceNote says who reads a public place ("推特关注者，多是开发者").
	AudienceNote string            `yaml:"audience_note,omitempty" json:"audience_note,omitempty"`
	Attrs        map[string]string `yaml:"attrs,omitempty" json:"attrs,omitempty"`
	Knobs        *Knobs            `yaml:"knobs,omitempty" json:"knobs,omitempty"`
	DisableRules []string          `yaml:"disable_rules,omitempty" json:"disable_rules,omitempty"`
}

// GroupMember is a contact in a group, with their role in it.
type GroupMember struct {
	Contact string `yaml:"contact" json:"contact"`
	Role    string `yaml:"role,omitempty" json:"role,omitempty"` // free text: 运维, backend lead
	Key     bool   `yaml:"key,omitempty" json:"key,omitempty"`
}

// Group returns the group with id, or nil.
func (p *Policy) Group(id string) *Group {
	for i := range p.Groups {
		if p.Groups[i].ID == id {
			return &p.Groups[i]
		}
	}
	return nil
}

// Member returns the group's member entry for contact, or nil.
func (g *Group) Member(contact string) *GroupMember {
	for i := range g.Members {
		if g.Members[i].Contact == contact {
			return &g.Members[i]
		}
	}
	return nil
}

// KeyMembers returns the ids of the group's key members, in order.
func (g *Group) KeyMembers() []string {
	var out []string
	for _, m := range g.Members {
		if m.Key {
			out = append(out, m.Contact)
		}
	}
	return out
}

// Membership is one group a contact belongs to.
type Membership struct {
	Group string `json:"group"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Role  string `json:"role,omitempty"`
	Key   bool   `json:"key,omitempty"`
}

// MembershipsOf lists the groups contact belongs to, by group id.
func (p *Policy) MembershipsOf(contact string) []Membership {
	var out []Membership
	for _, g := range p.Groups {
		if m := g.Member(contact); m != nil {
			out = append(out, Membership{Group: g.ID, Name: g.Name, Kind: g.Kind, Role: m.Role, Key: m.Key})
		}
	}
	return out
}

// GroupAccountOwner returns the id of the group with an account whose
// identifier field matches ref, or "".
func (p *Policy) GroupAccountOwner(ref AccountRef) string {
	for _, g := range p.Groups {
		for _, a := range g.Accounts {
			if a.Platform == ref.Platform && a.Fields[ref.Field] == ref.Value && IsIDField(a.Platform, ref.Field) {
				return g.ID
			}
		}
	}
	return ""
}

// validateGroups checks groups on their own (see Policy.Validate).
func (p *Policy) validateGroups(add func(path, format string, args ...any), contactIDs map[string]bool) {
	seen := map[string]bool{}
	owners := map[string]string{}
	for i, g := range p.Groups {
		path := fmt.Sprintf("groups[%d]", i)
		switch {
		case g.ID == "":
			add(path+".id", "is required")
		case !idRE.MatchString(g.ID):
			add(path+".id", "%q must be lowercase letters, digits and _ and start with a letter", g.ID)
		case seen[g.ID]:
			add(path+".id", "duplicate id %q", g.ID)
		case contactIDs[g.ID]:
			add(path+".id", "id %q is also a contact; contacts and groups share one id space", g.ID)
		}
		seen[g.ID] = true
		if strings.TrimSpace(g.Name) == "" {
			add(path+".name", "is required")
		}
		if !Contains(GroupKinds, g.Kind) {
			add(path+".kind", "must be one of %v, got %q", GroupKinds, g.Kind)
		}
		if g.Locale != "" && !ValidLocale(CanonicalLocale(g.Locale)) {
			add(path+".locale", "%q is not a BCP 47 locale such as zh-CN or en-US", g.Locale)
		}
		for j, a := range g.Aliases {
			if strings.TrimSpace(a) == "" {
				add(fmt.Sprintf("%s.aliases[%d]", path, j), "must not be empty")
			}
		}
		members := map[string]bool{}
		for j, m := range g.Members {
			mp := fmt.Sprintf("%s.members[%d]", path, j)
			if strings.TrimSpace(m.Contact) == "" {
				add(mp+".contact", "is required")
				continue
			}
			if members[m.Contact] {
				add(mp+".contact", "contact %q listed twice", m.Contact)
			}
			members[m.Contact] = true
		}
		for j, l := range g.Links {
			if l == g.ID {
				add(fmt.Sprintf("%s.links[%d]", path, j), "a group cannot link to itself")
			}
		}
		if g.Kind == GroupPublic {
			if len(g.Members) > 0 {
				add(path+".members", "a public place has no members: its readers are not known in advance")
			}
			if strings.TrimSpace(g.Platform) == "" {
				add(path+".platform", "is required for a public place: the platform it is posted on, any name (twitter, 小红书, mastodon, ...)")
			} else if err := ValidatePlatformName(g.Platform); err != nil {
				add(path+".platform", "%s", err.Error())
			}
			if g.Knobs != nil && g.Knobs.Clearance != nil && *g.Knobs.Clearance != DefaultClearance {
				add(path+".knobs.clearance", "a public place is always %s", DefaultClearance)
			}
		} else if g.Platform != "" || g.AudienceNote != "" {
			add(path+".platform", "platform and audience_note are for public places (kind public)")
		}
		if len(g.Accounts) > 0 && g.Kind != GroupChat && g.Kind != GroupPublic {
			add(path+".accounts", "only a chat has platform accounts; put them on the %s's chat and link it", g.Kind)
		}
		keys, primaries := map[string]bool{}, 0
		for j, a := range g.Accounts {
			ap := fmt.Sprintf("%s.accounts[%d]", path, j)
			n, err := NormalizeAccount(a)
			if err != nil {
				add(ap, "%s", err.Error())
				continue
			}
			if keys[n.Key()] {
				add(ap, "a second %s account needs a label to tell it apart", n.Platform)
			}
			keys[n.Key()] = true
			if n.Primary {
				primaries++
			}
			for _, ref := range n.IDRefs() {
				if owner, dup := owners[ref.String()]; dup && owner != g.ID {
					add(ap+"."+ref.Field, "%s.%s %s also belongs to group %q", ref.Platform, ref.Field, MaskField(ref.Platform, ref.Field, ref.Value), owner)
				}
				owners[ref.String()] = g.ID
			}
		}
		if primaries > 1 {
			add(path+".accounts", "at most one account can be primary, got %d", primaries)
		}
	}
}

// validateGroupRefs checks references from groups (see ValidateRefs).
func (p *Policy) validateGroupRefs(add func(path, format string, args ...any)) {
	contacts := map[string]bool{}
	for _, c := range p.Contacts {
		contacts[c.ID] = true
	}
	groups := map[string]bool{}
	for _, g := range p.Groups {
		groups[g.ID] = true
		if contacts[g.ID] {
			add("groups["+g.ID+"].id", "id %q is also a contact; contacts and groups share one id space", g.ID)
		}
	}
	for _, g := range p.Groups {
		for _, m := range g.Members {
			if !contacts[m.Contact] {
				add("groups["+g.ID+"].members", "unknown contact %q", m.Contact)
			}
		}
		for _, l := range g.Links {
			if !groups[l] {
				add("groups["+g.ID+"].links", "unknown group %q", l)
			}
		}
	}
}

func normalizeGroup(path string, g *Group) []Problem {
	var errs []Problem
	g.Locale = CanonicalLocale(g.Locale)
	g.Purpose = strings.TrimSpace(g.Purpose)
	g.Aliases = cleanList(g.Aliases)
	for i := range g.Members {
		g.Members[i].Role = strings.TrimSpace(g.Members[i].Role)
	}
	g.Links = cleanList(g.Links)
	sortStrings(g.Links)
	for j, a := range g.Accounts {
		n, err := NormalizeAccount(a)
		if err != nil {
			errs = append(errs, Problem{fmt.Sprintf("%s.accounts[%d]", path, j), err.Error()})
			continue
		}
		g.Accounts[j] = n
	}
	SortAccounts(g.Accounts)
	if len(g.Accounts) == 0 {
		g.Accounts = nil
	}
	if len(g.Attrs) == 0 {
		g.Attrs = nil
	}
	return errs
}

// cleanList trims entries, drops empty ones and duplicates, keeps order.
func cleanList(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
