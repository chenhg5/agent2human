package resolve

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/chenhg5/agent2human/internal/domain"
)

// Scores of the ways a contact can match a question in About, highest
// first. A contact's score is the sum over its reasons.
const (
	ScoreGroupRole      = 100 // role in a group the question names
	ScoreResponsibility = 60
	ScoreGroupMember    = 30 // member of a group the question names, role not named
	ScoreTitle          = 25
	ScoreOrg            = 20
	ScoreName           = 15 // name or alias
	ScoreAttr           = 10 // searchable custom attribute
	ScoreNotes          = 5
)

// AboutMatch is one contact About found.
type AboutMatch struct {
	Contact  string        `json:"contact"`
	Score    int           `json:"score"`
	Reasons  []AboutReason `json:"reasons"`
	Fallback []Fallback    `json:"fallback,omitempty"` // who to ask when the contact is away
}

// AboutReason is one reason a contact matched.
type AboutReason struct {
	Kind  string `json:"kind"`            // group_role | responsibility | group_member | title | org | name | alias | attr | notes
	Group string `json:"group,omitempty"` // for group_role and group_member
	Term  string `json:"term"`            // what matched
	Score int    `json:"score"`
}

// Fallback is someone to turn to when a matched contact is away.
type Fallback struct {
	Contact string `json:"contact"`
	Why     string `json:"why"` // reports_to
}

// AboutGroup is a group the question names, with the chats an agent could
// write to instead of a person.
type AboutGroup struct {
	ID    string   `json:"id"`
	Kind  string   `json:"kind"`
	Term  string   `json:"term"` // name, alias or purpose phrase that matched
	Chats []string `json:"chats"`
}

// AboutResult is what About found: contacts best first, and the groups
// the question names.
type AboutResult struct {
	Matches []AboutMatch `json:"matches"`
	Groups  []AboutGroup `json:"groups"`
}

// About finds who to turn to for a matter described in free text, without
// a model: deterministic matching of the question against groups (name,
// aliases, purpose) and the roles members hold in them, then contacts'
// responsibilities, title, org, name and aliases, searchable attributes
// and notes. CJK terms match as substrings, others as whole words, case
// ignored.
func About(p *domain.Policy, question string) AboutResult {
	q := strings.ToLower(question)
	res := AboutResult{Matches: []AboutMatch{}, Groups: []AboutGroup{}}
	matches := map[string]*AboutMatch{}
	add := func(contact string, r AboutReason) {
		m := matches[contact]
		if m == nil {
			m = &AboutMatch{Contact: contact}
			matches[contact] = m
		}
		for _, have := range m.Reasons {
			if have.Kind == r.Kind && have.Term == r.Term && have.Group == r.Group {
				return
			}
		}
		m.Reasons = append(m.Reasons, r)
		m.Score += r.Score
	}

	// 1. Groups the question names, and the roles in them it names.
	for i := range p.Groups {
		g := &p.Groups[i]
		term := groupTerm(g, q)
		if term == "" {
			continue
		}
		res.Groups = append(res.Groups, AboutGroup{ID: g.ID, Kind: g.Kind, Term: term, Chats: chatsOf(p, g)})
		roleHit := false
		for _, m := range g.Members {
			if m.Role != "" && contains(q, m.Role) {
				add(m.Contact, AboutReason{Kind: "group_role", Group: g.ID, Term: m.Role, Score: ScoreGroupRole})
				roleHit = true
			}
		}
		if !roleHit {
			for _, m := range g.Members {
				add(m.Contact, AboutReason{Kind: "group_member", Group: g.ID, Term: m.Role, Score: ScoreGroupMember})
			}
		}
	}

	// Terms of the policy's own vocabulary the question uses; titles and
	// notes are matched against them.
	var vocab []string
	for _, c := range p.Contacts {
		for _, r := range c.Responsibilities {
			if contains(q, r) {
				vocab = append(vocab, r)
			}
		}
	}
	for _, g := range p.Groups {
		for _, m := range g.Members {
			if m.Role != "" && contains(q, m.Role) {
				vocab = append(vocab, m.Role)
			}
		}
	}

	// 2-3. Each contact's own fields.
	for i := range p.Contacts {
		c := &p.Contacts[i]
		for _, r := range c.Responsibilities {
			if contains(q, r) {
				add(c.ID, AboutReason{Kind: "responsibility", Term: r, Score: ScoreResponsibility})
			}
		}
		if c.Title != "" {
			if contains(q, c.Title) {
				add(c.ID, AboutReason{Kind: "title", Term: c.Title, Score: ScoreTitle})
			} else if t := firstIn(c.Title, vocab); t != "" {
				add(c.ID, AboutReason{Kind: "title", Term: t, Score: ScoreTitle})
			}
		}
		if c.Org != "" && contains(q, c.Org) {
			add(c.ID, AboutReason{Kind: "org", Term: c.Org, Score: ScoreOrg})
		}
		if contains(q, c.Name) {
			add(c.ID, AboutReason{Kind: "name", Term: c.Name, Score: ScoreName})
		}
		for _, a := range c.Aliases {
			if contains(q, a) {
				add(c.ID, AboutReason{Kind: "alias", Term: a, Score: ScoreName})
			}
		}
		for _, name := range sortedNames(c.Attrs) {
			if d := p.Attribute(name); d != nil && d.Searchable && contains(q, c.Attrs[name]) && len([]rune(c.Attrs[name])) > 1 {
				add(c.ID, AboutReason{Kind: "attr", Term: name + "=" + c.Attrs[name], Score: ScoreAttr})
			}
		}
		if t := firstIn(c.Notes, vocab); t != "" {
			add(c.ID, AboutReason{Kind: "notes", Term: t, Score: ScoreNotes})
		}
	}

	for _, m := range matches {
		if c := p.Contact(m.Contact); c != nil && c.ReportsTo != "" && p.Contact(c.ReportsTo) != nil {
			m.Fallback = []Fallback{{Contact: c.ReportsTo, Why: "reports_to"}}
		}
		res.Matches = append(res.Matches, *m)
	}
	sort.SliceStable(res.Matches, func(i, j int) bool {
		if res.Matches[i].Score != res.Matches[j].Score {
			return res.Matches[i].Score > res.Matches[j].Score
		}
		return res.Matches[i].Contact < res.Matches[j].Contact
	})
	return res
}

// groupTerm returns the name, alias or purpose phrase of g that occurs in
// the lower-cased question q, or "".
func groupTerm(g *domain.Group, q string) string {
	for _, t := range append([]string{g.Name}, g.Aliases...) {
		if contains(q, t) {
			return t
		}
	}
	for _, phrase := range phrases(g.Purpose) {
		if len([]rune(phrase)) >= 2 && contains(q, phrase) {
			return phrase
		}
	}
	return ""
}

// phrases splits text at punctuation and spaces.
func phrases(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSpace(r) })
}

// chatsOf lists the chats a group is or links with.
func chatsOf(p *domain.Policy, g *domain.Group) []string {
	out := []string{}
	if g.Kind == domain.GroupChat {
		out = append(out, g.ID)
	}
	for _, o := range p.Groups {
		if o.Kind == domain.GroupChat && o.ID != g.ID && (domain.Contains(g.Links, o.ID) || domain.Contains(o.Links, g.ID)) {
			out = append(out, o.ID)
		}
	}
	return out
}

// contains reports whether the lower-cased question q mentions term: as a
// substring when term has CJK characters, else as whole words.
func contains(q, term string) bool {
	term = strings.ToLower(strings.TrimSpace(term))
	if term == "" {
		return false
	}
	for _, r := range term {
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) {
			return strings.Contains(q, term)
		}
	}
	for i := 0; ; {
		j := strings.Index(q[i:], term)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(term)
		if wordEdge(q, start-1) && wordEdge(q, end) {
			return true
		}
		i = start + 1
	}
}

func wordEdge(s string, i int) bool {
	if i < 0 || i >= len(s) {
		return true
	}
	c := rune(s[i])
	return !(unicode.IsLetter(c) || unicode.IsDigit(c) || c == '_')
}

// firstIn returns the first of terms that text contains, or "".
func firstIn(text string, terms []string) string {
	lt := strings.ToLower(text)
	for _, t := range terms {
		if contains(lt, t) {
			return t
		}
	}
	return ""
}

func sortedNames(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// String renders a reason for people, e.g. "role 运维 in g_pay".
func (r AboutReason) String() string {
	switch r.Kind {
	case "group_role":
		return fmt.Sprintf("role %s in %s", r.Term, r.Group)
	case "group_member":
		return "member of " + r.Group
	}
	return r.Kind + " " + r.Term
}
