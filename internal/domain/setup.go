package domain

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Setup session states.
const (
	SetupCollecting   = "collecting"   // candidates imported, nothing answered yet
	SetupInterviewing = "interviewing" // answers being recorded
	SetupApplied      = "applied"      // confirmed candidates written to the policy
	SetupConfirmed    = "confirmed"    // the user confirmed the result in the UI
)

// Setup candidate states.
const (
	CandidatePending   = "pending"
	CandidateConfirmed = "confirmed"
	CandidateSkipped   = "skipped"
	CandidateMerged    = "merged" // folded into another candidate (MergedInto)
)

// MaxHintRunes bounds a hint: a conclusion, never a quoted message.
const MaxHintRunes = 80

// MaxHints bounds the hints of one candidate.
const MaxHints = 5

// SetupFile is candidates.json: what an agent collected from the user's
// IM and mail connections. It holds names, account ids, counts and dates;
// never message text (unknown fields are rejected, hints are short).
type SetupFile struct {
	Version    int           `json:"version"`
	Sources    []string      `json:"sources"`               // platforms read, e.g. lark, slack, email
	WindowDays int           `json:"window_days,omitempty"` // how far back; default 90
	Me         *SetupMe      `json:"me,omitempty"`
	People     []SetupPerson `json:"people"`
	Groups     []SetupGroup  `json:"groups,omitempty"`
	Exclude    *SetupExclude `json:"exclude,omitempty"`
}

// SetupMe describes the user, for telling colleagues from outsiders.
type SetupMe struct {
	Name         string     `json:"name,omitempty"`
	EmailDomains []string   `json:"email_domains,omitempty"` // the user's company domains, e.g. example.com
	Tenants      []string   `json:"tenants,omitempty"`       // the user's IM tenants or workspaces
	Department   string     `json:"department,omitempty"`
	Leader       *SetupRef  `json:"leader,omitempty"` // the user's manager, from the directory
	Accounts     []SetupRef `json:"accounts,omitempty"`
}

// SetupRef points at a person by a platform identifier or an email.
type SetupRef struct {
	Platform string `json:"platform,omitempty"` // lark, slack, ...; "email" with Field address
	Field    string `json:"field,omitempty"`
	Value    string `json:"value"`
}

// Key renders the reference for comparison: platform.field=value, or
// email:address for an email.
func (r SetupRef) Key() string {
	if r.Platform == "email" || r.Platform == "" && strings.Contains(r.Value, "@") {
		return "email:" + strings.ToLower(strings.TrimSpace(r.Value))
	}
	return CanonicalPlatform(r.Platform) + "." + strings.ToLower(r.Field) + "=" + strings.TrimSpace(r.Value)
}

// SetupPerson is one person seen in the user's conversations.
type SetupPerson struct {
	Name         string     `json:"name"`
	Accounts     []SetupRef `json:"accounts,omitempty"`
	Email        string     `json:"email,omitempty"`
	Phone        string     `json:"phone,omitempty"`
	Title        string     `json:"title,omitempty"`
	Department   string     `json:"department,omitempty"`
	Tenant       string     `json:"tenant,omitempty"`   // IM tenant or workspace the account belongs to
	External     bool       `json:"external,omitempty"` // the platform marks them as external
	Leader       *SetupRef  `json:"leader,omitempty"`   // their manager, from the directory
	DMIn         int        `json:"dm_count_in,omitempty"`
	DMOut        int        `json:"dm_count_out,omitempty"`
	LastContact  string     `json:"last_contact,omitempty"` // YYYY-MM-DD or RFC 3339
	SharedGroups []string   `json:"shared_groups,omitempty"`
	Hints        []string   `json:"hints,omitempty"` // conclusions, at most 80 characters each; never quotes
}

// SetupGroup is one group chat the user takes part in.
type SetupGroup struct {
	Name         string     `json:"name"`
	Platform     string     `json:"platform"`
	ChatID       string     `json:"chat_id"`
	MemberCount  int        `json:"member_count,omitempty"`
	MessageCount int        `json:"message_count,omitempty"`
	LastActive   string     `json:"last_active,omitempty"`
	Members      []SetupRef `json:"members,omitempty"`
}

// SetupExclude lists people and groups the user does not want imported.
type SetupExclude struct {
	People []string `json:"people,omitempty"` // names or account keys (platform.field=value, email:...)
	Groups []string `json:"groups,omitempty"` // names or chat ids
}

// SetupSession is one run of setup.
type SetupSession struct {
	ID             string   `json:"id"`
	Status         string   `json:"status"`
	Sources        []string `json:"sources"`
	Exclude        []string `json:"exclude"` // kept across sessions
	CreatedAt      string   `json:"created_at"`
	UpdatedAt      string   `json:"updated_at"`
	AppliedVersion string   `json:"applied_version,omitempty"`
}

// SetupCandidate is a person or group setup proposes, with what a2h
// guessed (and why), what the user answered, and what was written.
type SetupCandidate struct {
	ID          string       `json:"id"`   // cand_0001
	Kind        string       `json:"kind"` // person | group
	Name        string       `json:"name"`
	Status      string       `json:"status"`
	Sources     []string     `json:"sources"`  // platforms it was seen on
	Accounts    []SetupRef   `json:"accounts"` // identifiers, masked in output unless revealed
	Email       string       `json:"email,omitempty"`
	Phone       string       `json:"phone,omitempty"`
	Title       string       `json:"title,omitempty"`
	Department  string       `json:"department,omitempty"`
	Tenant      string       `json:"tenant,omitempty"`
	External    bool         `json:"external,omitempty"`
	Leader      *SetupRef    `json:"leader,omitempty"`
	DMIn        int          `json:"dm_count_in"`
	DMOut       int          `json:"dm_count_out"`
	Messages    int          `json:"message_count,omitempty"` // groups
	MemberCount int          `json:"member_count,omitempty"`  // groups
	LastContact string       `json:"last_contact,omitempty"`
	Groups      []string     `json:"shared_groups,omitempty"`
	Members     []string     `json:"members,omitempty"` // groups: candidate ids of members seen
	Hints       []string     `json:"hints,omitempty"`
	Score       float64      `json:"score"`
	Guess       SetupGuess   `json:"guess"`
	Answer      *SetupAnswer `json:"answer,omitempty"`
	Suggestions []string     `json:"suggestions,omitempty"` // e.g. may be the same person as cand_0007
	MergedInto  string       `json:"merged_into,omitempty"`
	Match       string       `json:"match,omitempty"`      // existing contact or group id: an update, not a new one
	ContactID   string       `json:"contact_id,omitempty"` // written by apply
	GroupID     string       `json:"group_id,omitempty"`
	Origin      string       `json:"origin"` // imported | user (added while answering)
}

// SetupGuess is what a2h infers, with evidence; Uncertain names the
// fields the agent should ask about.
type SetupGuess struct {
	Role        string   `json:"role,omitempty"`
	Familiarity string   `json:"familiarity,omitempty"`
	Clearance   string   `json:"clearance,omitempty"`
	GroupKind   string   `json:"group_kind,omitempty"`
	Evidence    []string `json:"evidence"`
	Uncertain   []string `json:"uncertain,omitempty"`
}

// SetupAnswer is what the user said about a candidate.
type SetupAnswer struct {
	Skip             bool     `json:"skip,omitempty"`
	Name             string   `json:"name,omitempty"`
	Role             string   `json:"role,omitempty"`
	Familiarity      string   `json:"familiarity,omitempty"`
	Clearance        string   `json:"clearance,omitempty"`
	Aliases          []string `json:"aliases,omitempty"`
	Responsibilities []string `json:"responsibilities,omitempty"`
	Notes            string   `json:"notes,omitempty"`
	GroupKind        string   `json:"group_kind,omitempty"` // groups: chat | team | project
	Purpose          string   `json:"purpose,omitempty"`
	KeyMembers       []string `json:"key_members,omitempty"` // candidate ids
	MergeInto        string   `json:"merge_into,omitempty"`  // the same person as this candidate
}

// SetupCandidateID formats a candidate number as cand_0001.
func SetupCandidateID(n int) string { return fmt.Sprintf("cand_%04d", n) }

// ValidateSetupFile checks candidates.json. Problems never repeat a hint.
func ValidateSetupFile(f *SetupFile) []Problem {
	var ps []Problem
	add := func(path, format string, args ...any) { ps = append(ps, Problem{path, fmt.Sprintf(format, args...)}) }
	if f.Version != 1 {
		add("version", "must be 1, got %d", f.Version)
	}
	if f.WindowDays < 0 || f.WindowDays > 366 {
		add("window_days", "must be 0 to 366")
	}
	ref := func(path string, r SetupRef) {
		if strings.TrimSpace(r.Value) == "" {
			add(path+".value", "is required")
		}
		if r.Platform != "email" && r.Platform != "" && r.Field == "" {
			add(path+".field", "is required for %s, e.g. open_id or user_id", r.Platform)
		}
	}
	for i, p := range f.People {
		path := fmt.Sprintf("people[%d]", i)
		if strings.TrimSpace(p.Name) == "" {
			add(path+".name", "is required")
		}
		if len(p.Accounts) == 0 && p.Email == "" && p.Phone == "" {
			add(path, "needs at least one account, email or phone")
		}
		for j, a := range p.Accounts {
			ref(fmt.Sprintf("%s.accounts[%d]", path, j), a)
		}
		if p.DMIn < 0 || p.DMOut < 0 {
			add(path, "message counts must be >= 0")
		}
		if len(p.Hints) > MaxHints {
			add(path+".hints", "at most %d hints", MaxHints)
		}
		for j, h := range p.Hints {
			if utf8.RuneCountInString(h) > MaxHintRunes {
				add(fmt.Sprintf("%s.hints[%d]", path, j), "longer than %d characters: write a conclusion (e.g. the user calls them by a title), never quote a message", MaxHintRunes)
			}
		}
	}
	for i, g := range f.Groups {
		path := fmt.Sprintf("groups[%d]", i)
		if strings.TrimSpace(g.Name) == "" {
			add(path+".name", "is required")
		}
		if g.Platform == "" || g.ChatID == "" {
			add(path, "needs platform and chat_id")
		}
		for j, m := range g.Members {
			ref(fmt.Sprintf("%s.members[%d]", path, j), m)
		}
	}
	return ps
}
