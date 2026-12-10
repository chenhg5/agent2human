// Package setup turns what an agent collected from the user's IM and mail
// (candidates.json) into candidate contacts and groups: it merges the same
// person across platforms, matches existing contacts, ranks by activity,
// guesses role, familiarity and clearance from rules with evidence, plans
// the questions to ask, records answers and builds the policy changes. It
// is pure: data in, data out; no message text ever passes through it.
package setup

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
)

// DefaultIndividual is how many people the plan asks about one by one.
const DefaultIndividual = 15

// Stats summarizes an import.
type Stats struct {
	People   int `json:"people"`   // entries in the file
	Merged   int `json:"merged"`   // entries folded into another (same email, phone or account)
	Matched  int `json:"matched"`  // candidates that update an existing contact or group
	Excluded int `json:"excluded"` // entries skipped by the exclude list
	Groups   int `json:"groups"`
	Kept     int `json:"kept"` // answers carried over from an earlier import
}

// Import builds candidates from the file. prev are the candidates of an
// earlier import, whose answers carry over to the same people; exclude
// lists names, account keys or chat ids to leave out. now dates activity.
func Import(p *domain.Policy, f *domain.SetupFile, prev []domain.SetupCandidate, exclude []string, now time.Time, lang string) ([]domain.SetupCandidate, Stats) {
	st := Stats{People: len(f.People)}
	excluded := map[string]bool{}
	for _, e := range exclude {
		excluded[strings.ToLower(strings.TrimSpace(e))] = true
	}
	isExcluded := func(name string, keys []string) bool {
		if excluded[strings.ToLower(strings.TrimSpace(name))] {
			return true
		}
		for _, k := range keys {
			if excluded[strings.ToLower(k)] {
				return true
			}
		}
		return false
	}

	// People: union-find over shared identifiers.
	var people []domain.SetupPerson
	for _, pe := range f.People {
		if isExcluded(pe.Name, personKeys(pe)) {
			st.Excluded++
			continue
		}
		people = append(people, pe)
	}
	parent := make([]int, len(people))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		if parent[i] != i {
			parent[i] = find(parent[i])
		}
		return parent[i]
	}
	owner := map[string]int{}
	for i, pe := range people {
		for _, k := range personKeys(pe) {
			if j, ok := owner[k]; ok {
				parent[find(i)] = find(j)
			} else {
				owner[k] = i
			}
		}
	}
	byRoot := map[int][]int{}
	var roots []int
	for i := range people {
		r := find(i)
		if _, ok := byRoot[r]; !ok {
			roots = append(roots, r)
		}
		byRoot[r] = append(byRoot[r], i)
	}
	var cands []domain.SetupCandidate
	for _, r := range roots {
		c := mergePeople(people, byRoot[r])
		st.Merged += len(byRoot[r]) - 1
		cands = append(cands, c)
	}
	for i := range cands {
		cands[i].Score = score(&cands[i], now)
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].Score != cands[j].Score {
			return cands[i].Score > cands[j].Score
		}
		return cands[i].Name < cands[j].Name
	})
	keyToCand := map[string]int{}
	for i := range cands {
		cands[i].ID = domain.SetupCandidateID(i + 1)
		for _, k := range candKeys(cands[i]) {
			keyToCand[k] = i
		}
	}

	// Groups, after people so members resolve to candidate ids.
	for _, g := range f.Groups {
		if isExcluded(g.Name, []string{g.ChatID}) {
			st.Excluded++
			continue
		}
		st.Groups++
		c := domain.SetupCandidate{Kind: "group", Name: strings.TrimSpace(g.Name), Status: domain.CandidatePending, Origin: "imported",
			Sources:  []string{domain.CanonicalPlatform(g.Platform)},
			Accounts: []domain.SetupRef{{Platform: domain.CanonicalPlatform(g.Platform), Field: groupField(g.Platform), Value: strings.TrimSpace(g.ChatID)}},
			Messages: g.MessageCount, MemberCount: g.MemberCount, LastContact: g.LastActive}
		for _, m := range g.Members {
			if i, ok := keyToCand[m.Key()]; ok && !domain.Contains(c.Members, cands[i].ID) {
				c.Members = append(c.Members, cands[i].ID)
			}
		}
		c.Score = float64(g.MessageCount)/10 + float64(len(c.Members))
		cands = append(cands, c)
	}
	for i := len(cands) - st.Groups; i < len(cands); i++ {
		cands[i].ID = domain.SetupCandidateID(i + 1)
	}

	// Same name in a shared group: only a suggestion.
	for i := range cands {
		for j := i + 1; j < len(cands); j++ {
			a, b := &cands[i], &cands[j]
			if a.Kind != "person" || b.Kind != "person" || !strings.EqualFold(a.Name, b.Name) || !shareGroup(a, b) {
				continue
			}
			a.Suggestions = append(a.Suggestions, b.ID)
			b.Suggestions = append(b.Suggestions, a.ID)
		}
	}

	for i := range cands {
		c := &cands[i]
		c.Match = match(p, c)
		if c.Match != "" {
			st.Matched++
		}
		c.Guess = Guess(p, f.Me, c, f.WindowDays, lang)
	}
	st.Kept = carryAnswers(cands, prev)
	return cands, st
}

func groupField(platform string) string {
	if pl := domain.LookupPlatform(platform); pl != nil {
		for _, f := range pl.Fields {
			if f.Group {
				return f.Name
			}
		}
	}
	return "chat_id"
}

// personKeys are the identifiers two entries must share to be the same
// person: email, phone or a platform identifier.
func personKeys(pe domain.SetupPerson) []string {
	var out []string
	if e := strings.ToLower(strings.TrimSpace(pe.Email)); e != "" {
		out = append(out, "email:"+e)
	}
	if ph, err := domain.NormalizePhone(pe.Phone); err == nil && pe.Phone != "" {
		out = append(out, "phone:"+ph)
	}
	for _, a := range pe.Accounts {
		out = append(out, a.Key())
		if a.Field == "email" {
			out = append(out, "email:"+strings.ToLower(strings.TrimSpace(a.Value)))
		}
	}
	return out
}

func candKeys(c domain.SetupCandidate) []string {
	pe := domain.SetupPerson{Email: c.Email, Phone: c.Phone, Accounts: c.Accounts}
	return personKeys(pe)
}

func mergePeople(all []domain.SetupPerson, idx []int) domain.SetupCandidate {
	// The entry with the most direct messages names the person.
	sort.SliceStable(idx, func(i, j int) bool {
		a, b := all[idx[i]], all[idx[j]]
		return a.DMIn+a.DMOut > b.DMIn+b.DMOut
	})
	c := domain.SetupCandidate{Kind: "person", Status: domain.CandidatePending, Origin: "imported", Accounts: []domain.SetupRef{}}
	seen := map[string]bool{}
	for _, i := range idx {
		pe := all[i]
		fill := func(dst *string, v string) {
			if *dst == "" {
				*dst = strings.TrimSpace(v)
			}
		}
		fill(&c.Name, pe.Name)
		fill(&c.Email, strings.ToLower(pe.Email))
		fill(&c.Phone, pe.Phone)
		fill(&c.Title, pe.Title)
		fill(&c.Department, pe.Department)
		fill(&c.Tenant, pe.Tenant)
		c.External = c.External || pe.External
		if c.Leader == nil && pe.Leader != nil {
			l := *pe.Leader
			c.Leader = &l
		}
		c.DMIn += pe.DMIn
		c.DMOut += pe.DMOut
		if pe.LastContact > c.LastContact {
			c.LastContact = pe.LastContact
		}
		for _, a := range pe.Accounts {
			a.Platform = domain.CanonicalPlatform(a.Platform)
			a.Value = strings.TrimSpace(a.Value)
			if !seen[a.Key()] {
				seen[a.Key()] = true
				c.Accounts = append(c.Accounts, a)
			}
			if a.Platform != "email" && !domain.Contains(c.Sources, a.Platform) {
				c.Sources = append(c.Sources, a.Platform)
			}
		}
		if pe.Email != "" && !domain.Contains(c.Sources, "email") && len(pe.Accounts) == 0 {
			c.Sources = append(c.Sources, "email")
		}
		for _, a := range pe.Accounts {
			if a.Platform == "email" && !domain.Contains(c.Sources, "email") {
				c.Sources = append(c.Sources, "email")
			}
		}
		for _, g := range pe.SharedGroups {
			if !domain.Contains(c.Groups, g) {
				c.Groups = append(c.Groups, g)
			}
		}
		for _, h := range pe.Hints {
			if len(c.Hints) < domain.MaxHints && !domain.Contains(c.Hints, h) {
				c.Hints = append(c.Hints, strings.TrimSpace(h))
			}
		}
	}
	sort.Strings(c.Sources)
	return c
}

// score ranks candidates by activity: direct messages, shared groups and
// how recent the last contact was (up to 10 points within 30 days).
func score(c *domain.SetupCandidate, now time.Time) float64 {
	s := float64(c.DMIn+c.DMOut) + 2*float64(len(c.Groups))
	if d, ok := daysSince(c.LastContact, now); ok && d < 30 {
		s += float64(30-d) / 3
	}
	return math.Round(s*10) / 10
}

func daysSince(date string, now time.Time) (int, bool) {
	if date == "" {
		return 0, false
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, date); err == nil {
			return int(now.Sub(t).Hours() / 24), true
		}
	}
	return 0, false
}

func shareGroup(a, b *domain.SetupCandidate) bool {
	for _, g := range a.Groups {
		if domain.Contains(b.Groups, g) {
			return true
		}
	}
	return false
}

// match finds the existing contact (or group) a candidate is: by an
// account identifier, or by email or phone.
func match(p *domain.Policy, c *domain.SetupCandidate) string {
	for _, a := range c.Accounts {
		if a.Platform == "email" {
			if id := p.IdentityOwner(domain.Identity{Kind: domain.KindEmail, Value: strings.ToLower(a.Value)}); id != "" {
				return id
			}
			continue
		}
		ref := domain.AccountRef{Platform: a.Platform, Field: a.Field, Value: a.Value}
		if c.Kind == "group" {
			if id := p.GroupAccountOwner(ref); id != "" {
				return id
			}
			continue
		}
		if id := p.AccountOwner(ref); id != "" {
			return id
		}
	}
	if c.Email != "" {
		if id := p.IdentityOwner(domain.Identity{Kind: domain.KindEmail, Value: c.Email}); id != "" {
			return id
		}
	}
	if c.Phone != "" {
		if ph, err := domain.NormalizePhone(c.Phone); err == nil {
			if id := p.IdentityOwner(domain.Identity{Kind: domain.KindPhone, Value: ph}); id != "" {
				return id
			}
		}
	}
	return ""
}

// carryAnswers copies the answers of an earlier import to the candidates
// sharing an identifier with them, and returns how many it carried.
func carryAnswers(cands, prev []domain.SetupCandidate) int {
	n := 0
	for i := range cands {
		keys := candKeys(cands[i])
		for _, old := range prev {
			if old.Answer == nil || old.Kind != cands[i].Kind {
				continue
			}
			okeys := candKeys(old)
			if !overlap(keys, okeys) {
				continue
			}
			a := *old.Answer
			cands[i].Answer = &a
			cands[i].Status = old.Status
			cands[i].ContactID, cands[i].GroupID = old.ContactID, old.GroupID
			n++
			break
		}
	}
	return n
}

func overlap(a, b []string) bool {
	for _, x := range a {
		if domain.Contains(b, x) {
			return true
		}
	}
	return false
}

var closeWords = regexp.MustCompile(`(?i)哥|姐|兄弟|老铁|闺蜜|\bbro\b|\bbuddy\b|\bmate\b|\bdude\b`)

// Guess infers a person's role, familiarity and clearance from directory
// facts and activity, each with evidence in lang; what it cannot tell is
// listed in Uncertain for the agent to ask.
func Guess(p *domain.Policy, me *domain.SetupMe, c *domain.SetupCandidate, windowDays int, lang string) domain.SetupGuess {
	g := domain.SetupGuess{Evidence: []string{}}
	ev := func(key string, args ...any) { g.Evidence = append(g.Evidence, i18n.T(lang, key, args...)) }
	if c.Kind == "group" {
		g.GroupKind = domain.GroupChat
		ev("setup.ev_group", c.MemberCount, c.Messages)
		return g
	}
	if windowDays <= 0 {
		windowDays = 90
	}
	hasRole := func(id string) bool { return p == nil || p.Role(id) != nil }
	keys := candKeys(*c)
	external := false
	switch {
	case c.External:
		external = true
		ev("setup.ev_external_flag")
	case me != nil && len(me.Tenants) > 0 && c.Tenant != "" && !containsFold(me.Tenants, c.Tenant):
		external = true
		ev("setup.ev_external_tenant", c.Tenant)
	case me != nil && len(me.EmailDomains) > 0 && emailDomain(c) != "" && !containsFold(me.EmailDomains, emailDomain(c)):
		external = true
		ev("setup.ev_external_domain", emailDomain(c))
	}
	switch {
	case me != nil && me.Leader != nil && domain.Contains(keys, me.Leader.Key()) && hasRole("manager"):
		g.Role = "manager"
		ev("setup.ev_my_leader")
	case me != nil && c.Leader != nil && meHas(me, c.Leader.Key()) && hasRole("report"):
		g.Role = "report"
		ev("setup.ev_reports_to_me")
	case external && hasRole("customer"):
		g.Role = "customer"
		g.Clearance = domain.DefaultClearance
		g.Uncertain = append(g.Uncertain, "role") // customer or partner: ask
	case me != nil && me.Department != "" && strings.EqualFold(me.Department, c.Department) && hasRole("peer"):
		g.Role = "peer"
		ev("setup.ev_same_department", c.Department)
	default:
		g.Uncertain = append(g.Uncertain, "role")
	}
	if external {
		g.Clearance = domain.DefaultClearance
		g.Uncertain = append(g.Uncertain, "clearance")
	}
	dm := c.DMIn + c.DMOut
	perWeek := float64(dm) / (float64(windowDays) / 7)
	closeHint := false
	for _, h := range c.Hints {
		if closeWords.MatchString(h) {
			closeHint = true
		}
	}
	switch {
	case dm == 0 && len(c.Groups) == 0:
		g.Familiarity = "stranger"
		ev("setup.ev_no_contact")
		g.Uncertain = append(g.Uncertain, "familiarity")
	case dm == 0:
		g.Familiarity = "acquaintance"
		ev("setup.ev_groups_only", len(c.Groups))
		g.Uncertain = append(g.Uncertain, "familiarity")
	case perWeek >= 20:
		g.Familiarity = "familiar"
		ev("setup.ev_dm_often", dm, windowDays)
		if closeHint {
			ev("setup.ev_close_hint")
			g.Uncertain = append(g.Uncertain, "familiarity") // familiar or close: ask
		}
	case perWeek >= 3:
		g.Familiarity = "acquaintance"
		ev("setup.ev_dm_some", dm, windowDays)
		g.Uncertain = append(g.Uncertain, "familiarity")
	default:
		g.Familiarity = "acquaintance"
		ev("setup.ev_dm_rare", dm, windowDays)
	}
	if c.Title != "" {
		ev("setup.ev_title", c.Title)
	}
	return g
}

func emailDomain(c *domain.SetupCandidate) string {
	e := c.Email
	if e == "" {
		for _, a := range c.Accounts {
			if a.Platform == "email" || a.Field == "email" {
				e = a.Value
				break
			}
		}
	}
	if _, d, ok := strings.Cut(strings.ToLower(e), "@"); ok {
		return d
	}
	return ""
}

func meHas(me *domain.SetupMe, key string) bool {
	for _, a := range me.Accounts {
		if a.Key() == key {
			return true
		}
	}
	return false
}

func containsFold(list []string, s string) bool {
	for _, v := range list {
		if strings.EqualFold(strings.TrimSpace(v), strings.TrimSpace(s)) {
			return true
		}
	}
	return false
}

// Plan is the order in which the agent asks.
type Plan struct {
	Individual []Question `json:"individual"` // one question per person, best first
	Batch      Batch      `json:"batch"`      // everyone else, in one question
	Groups     []Question `json:"groups"`     // one question per group
	Open       []string   `json:"open"`       // open questions to finish with
	Remaining  int        `json:"remaining"`  // candidates still pending
}

// Question is one prepared question.
type Question struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Text     string   `json:"text"`
	Options  []string `json:"options"`           // the likeliest answers first; "skip" last
	Evidence []string `json:"evidence"`          // why a2h guesses so
	Ask      []string `json:"ask,omitempty"`     // fields to ask about: role, familiarity, clearance
	Suggest  []string `json:"suggest,omitempty"` // other candidates that may be the same person
}

// Batch is the one question for the rest.
type Batch struct {
	IDs         []string `json:"ids"`
	Count       int      `json:"count"`
	Text        string   `json:"text,omitempty"`
	Role        string   `json:"role,omitempty"`        // suggested answer for all of them
	Familiarity string   `json:"familiarity,omitempty"` // suggested answer for all of them
}

// MakePlan prepares questions for pending candidates: the first n people
// one by one, the rest in one batch, groups apart, and open questions.
func MakePlan(p *domain.Policy, cands []domain.SetupCandidate, n int, lang string) Plan {
	if n <= 0 {
		n = DefaultIndividual
	}
	pl := Plan{Individual: []Question{}, Groups: []Question{}, Batch: Batch{IDs: []string{}}}
	roles := roleOrder(p)
	for _, c := range cands {
		if c.Status != domain.CandidatePending {
			continue
		}
		pl.Remaining++
		switch {
		case c.Kind == "group":
			pl.Groups = append(pl.Groups, Question{ID: c.ID, Name: c.Name, Text: i18n.T(lang, "setup.q_group", c.Name, c.MemberCount, c.Messages),
				Options: []string{"chat", "project", "team", "skip"}, Evidence: c.Guess.Evidence})
		case len(pl.Individual) < n:
			q := Question{ID: c.ID, Name: c.Name, Evidence: c.Guess.Evidence, Ask: askFields(c), Suggest: c.Suggestions}
			q.Text = i18n.T(lang, "setup.q_person", c.Name, strings.Join(c.Sources, "/"), c.DMIn+c.DMOut, evidenceSummary(c))
			q.Options = roleOptions(c.Guess.Role, roles)
			pl.Individual = append(pl.Individual, q)
		default:
			pl.Batch.IDs = append(pl.Batch.IDs, c.ID)
		}
	}
	pl.Batch.Count = len(pl.Batch.IDs)
	if pl.Batch.Count > 0 {
		pl.Batch.Role, pl.Batch.Familiarity = "peer", "acquaintance"
		pl.Batch.Text = i18n.T(lang, "setup.q_batch", pl.Batch.Count)
	}
	pl.Open = []string{i18n.T(lang, "setup.q_open_missing"), i18n.T(lang, "setup.q_open_careful"), i18n.T(lang, "setup.q_open_aliases")}
	return pl
}

func askFields(c domain.SetupCandidate) []string {
	out := []string{"role"}
	if domain.Contains(c.Guess.Uncertain, "familiarity") || c.Guess.Familiarity == "" {
		out = append(out, "familiarity")
	}
	if domain.Contains(c.Guess.Uncertain, "clearance") {
		out = append(out, "clearance")
	}
	return out
}

func evidenceSummary(c domain.SetupCandidate) string {
	if len(c.Hints) > 0 {
		return c.Hints[0]
	}
	if len(c.Guess.Evidence) > 0 {
		return c.Guess.Evidence[0]
	}
	return ""
}

// roleOrder lists the policy's roles, the common ones first.
func roleOrder(p *domain.Policy) []string {
	common := []string{"peer", "manager", "report", "cross_team", "customer", "partner", "boss", "intern", "user"}
	var out []string
	for _, r := range common {
		if p == nil || p.Role(r) != nil {
			out = append(out, r)
		}
	}
	if p != nil {
		for _, r := range p.Roles {
			if !domain.Contains(out, r.ID) {
				out = append(out, r.ID)
			}
		}
	}
	return out
}

// roleOptions gives the guess first, then the next likeliest roles, at
// most three, and skip.
func roleOptions(guess string, roles []string) []string {
	near := map[string][]string{
		"manager":  {"boss", "peer"},
		"report":   {"intern", "peer"},
		"customer": {"partner", "user"},
		"peer":     {"cross_team", "manager"},
		"":         {"peer", "cross_team", "customer"},
	}
	var out []string
	add := func(r string) {
		if r != "" && domain.Contains(roles, r) && !domain.Contains(out, r) && len(out) < 3 {
			out = append(out, r)
		}
	}
	add(guess)
	for _, r := range near[guess] {
		add(r)
	}
	for _, r := range roles {
		add(r)
	}
	return append(out, "skip")
}

// ApplyAnswer records an answer on a candidate: skip, merge, or values.
func ApplyAnswer(c *domain.SetupCandidate, a domain.SetupAnswer) {
	switch {
	case a.Skip:
		c.Status = domain.CandidateSkipped
	case a.MergeInto != "":
		c.Status, c.MergedInto = domain.CandidateMerged, a.MergeInto
	default:
		c.Status = domain.CandidateConfirmed
	}
	prev := c.Answer
	if prev != nil && !a.Skip && a.MergeInto == "" {
		// Later answers add to earlier ones: an empty field keeps the old value.
		keep := func(dst *string, old string) {
			if *dst == "" {
				*dst = old
			}
		}
		keep(&a.Name, prev.Name)
		keep(&a.Role, prev.Role)
		keep(&a.Familiarity, prev.Familiarity)
		keep(&a.Clearance, prev.Clearance)
		keep(&a.Notes, prev.Notes)
		keep(&a.GroupKind, prev.GroupKind)
		keep(&a.Purpose, prev.Purpose)
		if a.Aliases == nil {
			a.Aliases = prev.Aliases
		}
		if a.Responsibilities == nil {
			a.Responsibilities = prev.Responsibilities
		}
		if a.KeyMembers == nil {
			a.KeyMembers = prev.KeyMembers
		}
	}
	c.Answer = &a
}

// Built maps candidates to the contacts and groups Build wrote.
type Built struct {
	Contacts map[string]string // candidate id → contact id
	Groups   map[string]string // candidate id → group id
	Created  []string          // new contact and group ids
	Updated  []string          // existing ones changed
}

// Build writes confirmed candidates into p: new contacts or updates of the
// matched ones (accounts, identities, role, facts) and groups with members.
// Only answered values are written; guesses never are. Merged candidates
// add their accounts to the candidate they merge into.
func Build(p *domain.Policy, cands []domain.SetupCandidate) Built {
	b := Built{Contacts: map[string]string{}, Groups: map[string]string{}}
	byID := map[string]*domain.SetupCandidate{}
	for i := range cands {
		byID[cands[i].ID] = &cands[i]
	}
	extra := map[string][]domain.SetupRef{}
	for _, c := range cands {
		if c.Status == domain.CandidateMerged && c.MergedInto != "" {
			extra[c.MergedInto] = append(extra[c.MergedInto], c.Accounts...)
		}
	}
	for i := range cands {
		c := &cands[i]
		if c.Kind != "person" || c.Status != domain.CandidateConfirmed || c.Answer == nil {
			continue
		}
		a := c.Answer
		var con *domain.Contact
		id := c.ContactID
		if id == "" {
			id = c.Match
		}
		if id != "" {
			con = p.Contact(id)
		}
		if con == nil {
			id = newID(p, "c_", firstNonEmpty(a.Name, c.Name), c.ID)
			p.Contacts = append(p.Contacts, domain.Contact{ID: id, Name: firstNonEmpty(a.Name, c.Name)})
			con = &p.Contacts[len(p.Contacts)-1]
			b.Created = append(b.Created, id)
		} else {
			b.Updated = append(b.Updated, id)
		}
		if a.Name != "" {
			con.Name = a.Name
		}
		if con.Title == "" {
			con.Title = c.Title
		}
		if a.Role != "" && p.Role(a.Role) != nil {
			has := false
			for _, r := range con.Roles {
				has = has || r.Role == a.Role
			}
			if !has {
				con.Roles = append(con.Roles, domain.ContactRole{Role: a.Role, Primary: len(con.Roles) == 0})
			}
		}
		if a.Familiarity != "" {
			con.Familiarity = a.Familiarity
		}
		if a.Clearance != "" {
			if con.Knobs == nil {
				con.Knobs = &domain.Knobs{}
			}
			l := a.Clearance
			con.Knobs.Clearance = &l
		}
		con.Aliases = appendNew(con.Aliases, a.Aliases...)
		con.Responsibilities = appendNew(con.Responsibilities, a.Responsibilities...)
		if con.Notes == "" {
			con.Notes = a.Notes
		}
		addIdentity(p, con, domain.KindEmail, c.Email)
		addIdentity(p, con, domain.KindPhone, c.Phone)
		for _, ref := range append(append([]domain.SetupRef{}, c.Accounts...), extra[c.ID]...) {
			if ref.Platform == "email" {
				addIdentity(p, con, domain.KindEmail, ref.Value)
				continue
			}
			addAccount(p, con, ref, c.Name)
		}
		c.ContactID = id
		b.Contacts[c.ID] = id
	}
	for i := range cands {
		c := &cands[i]
		if c.Kind != "group" || c.Status != domain.CandidateConfirmed || c.Answer == nil {
			continue
		}
		a := c.Answer
		kind := a.GroupKind
		if kind == "" {
			kind = domain.GroupChat
		}
		var g *domain.Group
		id := firstNonEmpty(c.GroupID, c.Match)
		if id != "" {
			g = p.Group(id)
		}
		if g == nil {
			id = newID(p, "g_", firstNonEmpty(a.Name, c.Name), c.ID)
			p.Groups = append(p.Groups, domain.Group{ID: id, Name: firstNonEmpty(a.Name, c.Name), Kind: kind})
			g = &p.Groups[len(p.Groups)-1]
			b.Created = append(b.Created, id)
		} else {
			b.Updated = append(b.Updated, id)
		}
		if a.Name != "" {
			g.Name = a.Name
		}
		g.Kind = kind
		if a.Purpose != "" {
			g.Purpose = a.Purpose
		}
		if kind == domain.GroupChat {
			for _, ref := range c.Accounts {
				if p.GroupAccountOwner(domain.AccountRef{Platform: ref.Platform, Field: ref.Field, Value: ref.Value}) != "" {
					continue
				}
				g.Accounts = append(g.Accounts, domain.Account{Platform: ref.Platform, Label: labelFor(g.Accounts, ref.Platform), Fields: map[string]string{ref.Field: ref.Value}})
			}
		}
		for _, mid := range c.Members {
			cid, ok := b.Contacts[mid]
			if !ok {
				if m := byID[mid]; m != nil && m.ContactID != "" && p.Contact(m.ContactID) != nil {
					cid = m.ContactID
				} else {
					continue
				}
			}
			if g.Member(cid) == nil {
				g.Members = append(g.Members, domain.GroupMember{Contact: cid, Key: domain.Contains(a.KeyMembers, mid)})
			} else if domain.Contains(a.KeyMembers, mid) {
				g.Member(cid).Key = true
			}
		}
		c.GroupID = id
		b.Groups[c.ID] = id
	}
	return b
}

func labelFor(as []domain.Account, platform string) string {
	n := 0
	for _, a := range as {
		if a.Platform == platform {
			n++
		}
	}
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("setup_%d", n+1)
}

func addIdentity(p *domain.Policy, c *domain.Contact, kind, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	id, err := domain.NormalizeIdentity(kind, value)
	if err != nil {
		return
	}
	if owner := p.IdentityOwner(id); owner != "" {
		return // already on this contact, or someone else's: leave it
	}
	c.Identities = append(c.Identities, id)
}

func addAccount(p *domain.Policy, c *domain.Contact, ref domain.SetupRef, name string) {
	a, err := domain.NormalizeAccount(domain.Account{Platform: ref.Platform, Fields: map[string]string{ref.Field: ref.Value}})
	if err != nil {
		return
	}
	for _, r := range a.IDRefs() {
		if p.AccountOwner(r) != "" {
			return // already on this contact, or someone else's
		}
	}
	for i := range c.Accounts {
		ex := &c.Accounts[i]
		if ex.Platform != a.Platform || ex.Label != "" {
			continue
		}
		if _, clash := ex.Fields[ref.Field]; clash {
			break
		}
		ex.Fields[ref.Field] = a.Fields[ref.Field]
		return
	}
	a.Label = labelFor(c.Accounts, a.Platform)
	if name != "" && !domain.IsIDField(a.Platform, "name") {
		a.Fields["name"] = name
	}
	c.Accounts = append(c.Accounts, a)
}

var (
	slugRE   = regexp.MustCompile(`[^a-z0-9]+`)
	letterRE = regexp.MustCompile(`^[a-z]`)
)

// newID makes a contact or group id from a name ("Dana Chen" → c_dana_chen)
// or, for names without Latin letters, from the candidate number.
func newID(p *domain.Policy, prefix, name, candID string) string {
	slug := strings.Trim(slugRE.ReplaceAllString(strings.ToLower(name), "_"), "_")
	if len(slug) < 2 || !letterRE.MatchString(slug) {
		slug = strings.Replace(candID, "cand_", "s", 1)
	}
	if len(slug) > 40 {
		slug = slug[:40]
	}
	base := prefix + slug
	id := base
	for n := 2; p.Contact(id) != nil || p.Group(id) != nil; n++ {
		id = fmt.Sprintf("%s_%d", base, n)
	}
	return id
}

func appendNew(list []string, add ...string) []string {
	for _, v := range add {
		if v = strings.TrimSpace(v); v != "" && !domain.Contains(list, v) {
			list = append(list, v)
		}
	}
	return list
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
