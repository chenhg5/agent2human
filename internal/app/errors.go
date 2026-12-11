package app

import "fmt"

// Kind classifies a use-case error; the CLI maps kinds to exit codes.
type Kind int

const (
	KindInternal Kind = iota // unexpected failure
	KindInvalid              // the input is wrong (CLI exit 2)
	KindNotFound             // something does not exist (exit 3)
	KindConflict             // conflicts with stored state (exit 5)
)

// Error is a use-case error with a stable code and a suggestion for the caller.
type Error struct {
	Kind       Kind
	Code       string
	Message    string
	Suggestion string
	Details    any
	Retryable  bool // the same call may work later (a network failure)
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func newErr(kind Kind, code, suggestion, format string, args ...any) *Error {
	return &Error{Kind: kind, Code: code, Message: fmt.Sprintf(format, args...), Suggestion: suggestion}
}

// Invalid builds a KindInvalid error.
func Invalid(code, suggestion, format string, args ...any) *Error {
	return newErr(KindInvalid, code, suggestion, format, args...)
}

// NotFound builds a KindNotFound error.
func NotFound(code, suggestion, format string, args ...any) *Error {
	return newErr(KindNotFound, code, suggestion, format, args...)
}

// Conflict builds a KindConflict error.
func Conflict(code, suggestion, format string, args ...any) *Error {
	return newErr(KindConflict, code, suggestion, format, args...)
}

// Internal wraps an unexpected error.
func Internal(err error, suggestion string) *Error {
	return &Error{Kind: KindInternal, Code: "internal", Message: err.Error(), Suggestion: suggestion}
}

// Unavailable is a failure that may go away on its own (the network, a
// download): retryable, and nothing was changed.
func Unavailable(code, suggestion, format string, args ...any) *Error {
	e := newErr(KindInternal, code, suggestion, format, args...)
	e.Retryable = true
	return e
}
