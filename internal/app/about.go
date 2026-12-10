package app

import (
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
	"github.com/chenhg5/agent2human/internal/resolve"
)

// AboutCandidate is a contact find --about proposes.
type AboutCandidate struct {
	ContactView
	Score    int                   `json:"score"`
	Reasons  []string              `json:"reasons"` // in the policy's language
	Matched  []resolve.AboutReason `json:"matched"` // the same, structured
	Fallback []FallbackView        `json:"fallback,omitempty"`
}

// FallbackView is who to turn to when a candidate is away.
type FallbackView struct {
	Contact string `json:"contact"`
	Name    string `json:"name"`
	Why     string `json:"why"`
}

// AboutGroupView is a group the question names, with its chats.
type AboutGroupView struct {
	ID    string     `json:"id"`
	Name  string     `json:"name"`
	Kind  string     `json:"kind"`
	Term  string     `json:"term"`
	Chats []GroupRef `json:"chats"` // chats to write to instead of a person
}

// AboutResult is the answer of FindAbout.
type AboutResult struct {
	About      string           `json:"about"`
	Candidates []AboutCandidate `json:"candidates"`
	Groups     []AboutGroupView `json:"groups"`
	Suggestion string           `json:"suggestion"`
}

// FindAbout proposes who to turn to for a matter described in free text
// (see resolve.About), optionally only contacts with role. Nobody
// matching is not an error: the suggestion says to ask the user.
func (s *Service) FindAbout(about, role string) (*AboutResult, error) {
	g := s.guesses()
	about = strings.TrimSpace(about)
	if about == "" {
		return nil, Invalid("missing_criteria", "describe the matter, e.g. --about \"支付项目今晚发版，需要运维值守\"", "--about is empty")
	}
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	if role != "" && p.Role(role) == nil {
		return nil, NotFound("role_not_found", "run a2h role list to see role ids", "no role %q", role)
	}
	lang := i18n.ForBrief(p.Locale, nil)
	if p.Knobs != nil && p.Knobs.Language != nil && !strings.HasPrefix(p.Locale, "zh") && !strings.HasPrefix(p.Locale, "en") {
		lang = i18n.Lang(*p.Knobs.Language)
	}
	groupName := func(id string) string {
		if g := p.Group(id); g != nil {
			return g.Name
		}
		return id
	}
	found := resolve.About(p, about)
	out := &AboutResult{About: about, Candidates: []AboutCandidate{}, Groups: []AboutGroupView{}}
	for _, m := range found.Matches {
		c := p.Contact(m.Contact)
		if c == nil || (role != "" && roleMatch(p, c, role) == "") {
			continue
		}
		ac := AboutCandidate{ContactView: viewContact(p, g, c, false), Score: m.Score, Matched: m.Reasons, Reasons: []string{}}
		for _, r := range m.Reasons {
			switch r.Kind {
			case "group_role":
				ac.Reasons = append(ac.Reasons, i18n.T(lang, "about.group_role", groupName(r.Group), r.Term))
			case "group_member":
				ac.Reasons = append(ac.Reasons, i18n.T(lang, "about.group_member", groupName(r.Group)))
			default:
				ac.Reasons = append(ac.Reasons, i18n.T(lang, "about."+r.Kind, r.Term))
			}
		}
		for _, f := range m.Fallback {
			if fc := p.Contact(f.Contact); fc != nil {
				ac.Fallback = append(ac.Fallback, FallbackView{Contact: fc.ID, Name: fc.Name, Why: i18n.T(lang, "about.fallback", c.Name, fc.Name)})
			}
		}
		out.Candidates = append(out.Candidates, ac)
	}
	var chats []string
	for _, g := range found.Groups {
		gv := AboutGroupView{ID: g.ID, Name: groupName(g.ID), Kind: g.Kind, Term: g.Term, Chats: []GroupRef{}}
		for _, id := range g.Chats {
			if cg := p.Group(id); cg != nil {
				gv.Chats = append(gv.Chats, GroupRef{cg.ID, cg.Name, cg.Kind})
				if !domain.Contains(chats, cg.ID) {
					chats = append(chats, cg.ID)
				}
			}
		}
		out.Groups = append(out.Groups, gv)
	}
	if len(out.Candidates) == 0 {
		out.Suggestion = i18n.T(lang, "about.none")
	} else {
		out.Suggestion = i18n.T(lang, "about.found")
		if len(chats) > 0 {
			out.Suggestion += i18n.T(lang, "about.found_groups", strings.Join(chats, ", "))
		}
	}
	return out, nil
}
