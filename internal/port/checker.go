package port

// Checker is a programmatic draft check (max_chars, forbid_terms, ...).
// Checkers register themselves by name in check.Checkers; a rule's check
// spec selects one by its type. The check method itself arrives with the
// draft checker (T5).
type Checker interface {
	// Name is the check type used in rules, e.g. "max_chars".
	Name() string
}
