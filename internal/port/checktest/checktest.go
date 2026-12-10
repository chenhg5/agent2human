// Package checktest is the contract test for port.Checker. Each checker's
// test calls checktest.Run(t, checker); T5 extends the contract with the
// check behaviour itself.
package checktest

import (
	"testing"

	"github.com/chenhg5/agent2human/internal/port"
)

// Lookup finds a checker by name (normally check.Lookup).
type Lookup func(name string) (port.Checker, error)

// Run checks that c has a name and is registered under it.
func Run(t *testing.T, c port.Checker, lookup Lookup) {
	t.Helper()
	if c.Name() == "" {
		t.Fatal("checker has an empty name")
	}
	got, err := lookup(c.Name())
	if err != nil {
		t.Fatalf("checker %q is not registered: %v", c.Name(), err)
	}
	if got.Name() != c.Name() {
		t.Fatalf("registered under %q but reports name %q", c.Name(), got.Name())
	}
}
