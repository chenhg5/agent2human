package cli

import "fmt"

// Error is the structured error written to stderr as JSON.
type Error struct {
	Code       string         `json:"error"`
	Message    string         `json:"message"`
	Suggestion string         `json:"suggestion"`
	Retryable  bool           `json:"retryable"`
	Input      map[string]any `json:"input"`
	Details    any            `json:"details,omitempty"` // optional structured detail, e.g. validation problems
	Exit       int            `json:"-"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func usageError(code, suggestion, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...), Suggestion: suggestion, Exit: ExitUsage}
}

// NotFound builds an exit-3 error.
func NotFound(code, suggestion, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...), Suggestion: suggestion, Exit: ExitNotFound}
}

// Conflict builds an exit-5 error.
func Conflict(code, suggestion, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...), Suggestion: suggestion, Exit: ExitConflict}
}

// Internal wraps an unexpected error as an exit-1 error.
func Internal(err error, suggestion string) *Error {
	return &Error{Code: "internal", Message: err.Error(), Suggestion: suggestion, Exit: ExitError}
}
