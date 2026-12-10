package port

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
	Facts  []string       // not sent; only checks for secrets look at them
	Params map[string]any // the rule's check params, without "type"
}

// CheckResult is one checker's verdict.
type CheckResult struct {
	Pass       bool
	Evidence   []Evidence
	Suggestion string // concrete next step when Pass is false
}

// Evidence points at the part of the text that failed (or, for a missing
// term, explains what is missing).
type Evidence struct {
	Snippet string `json:"snippet"`        // the matched text; secrets are masked
	Start   int    `json:"start"`          // rune offset in Text (or in the fact, see In)
	End     int    `json:"end"`            // rune offset, exclusive
	In      string `json:"in,omitempty"`   // "facts[i]" when the match is in a fact
	Note    string `json:"note,omitempty"` // what was measured, e.g. "6 lines"
}
