// Package check runs programmatic checks on structured drafts for
// `a2h draft check`. It is a pure core package: data in, data out, no I/O.
//
// Each checker lives in its own file (with its own test) and registers
// itself in Checkers from an init function; a rule's check spec selects a
// checker by its type. The checkers arrive in T5.
package check

import (
	"github.com/chenhg5/agent2human/internal/port"
	"github.com/chenhg5/agent2human/internal/registry"
)

// Checkers holds every registered checker by name.
var Checkers = registry.New[port.Checker]("checker")

// Lookup returns the checker for a check type, or an error that lists the
// available types.
func Lookup(name string) (port.Checker, error) { return Checkers.Lookup(name) }
