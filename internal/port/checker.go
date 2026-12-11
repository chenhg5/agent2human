package port

import "github.com/chenhg5/agent2human/internal/domain"

// Checker is a programmatic draft check (max_chars, forbid_terms, ...).
// Checkers register themselves by name in check.Checkers; a rule's check
// spec selects one by its type. Checkers are pure: no I/O.
type Checker interface {
	// Name is the check type used in rules, e.g. "max_chars".
	Name() string
	// Check runs the check. Params were validated when the policy was
	// applied (domain.ValidateCheckSpec).
	Check(in CheckInput) CheckResult
}

// CheckInput is what a checker looks at.
type CheckInput struct {
	Text   string         // the text the recipient will read (domain.Draft.Render)
	Title  string         // the draft's title, when it has one (title_max_chars)
	Facts  []string       // not sent; only checks for secrets look at them
	Params map[string]any // the rule's check params, without "type"
	Locale string         // the brief's locale (e.g. zh-CN), for locale-keyed params
}

// CheckResult is one checker's verdict. Text for people is returned as
// messages (catalog keys and arguments) and rendered in the brief's
// language by the caller; checkers never hard-code a language.
type CheckResult struct {
	Pass       bool
	Evidence   []Evidence
	Suggestion domain.Message // concrete next step when Pass is false
}

// Evidence points at the part of the text that failed (or, for a missing
// term, explains what is missing).
type Evidence struct {
	Snippet string         `json:"snippet"`      // the matched text; secrets are masked
	Start   int            `json:"start"`        // rune offset in Text (or in the fact, see In)
	End     int            `json:"end"`          // rune offset, exclusive
	In      string         `json:"in,omitempty"` // "facts[i]" when the match is in a fact
	Note    domain.Message `json:"-"`            // what was measured, e.g. "6 lines, limit 3"; rendered by the caller
}
