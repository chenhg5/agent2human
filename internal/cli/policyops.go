package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/policy"
	"github.com/chenhg5/agent2human/internal/store"
)

// openStore opens the initialized database and applies pending migrations.
func (a *App) openStore() (*store.Store, error) {
	home, err := a.Home()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(home, DBFile)
	if !exists(path) {
		return nil, NotFound("not_initialized", "run a2h init first (or set A2H_HOME to an initialized directory)",
			"no a2h database at %s", path)
	}
	s, err := store.Open(path)
	if err != nil {
		return nil, Internal(err, "check that "+path+" is readable")
	}
	if _, err := s.Migrate(context.Background()); err != nil {
		s.Close()
		return nil, Internal(err, "the database could not be upgraded; back it up and report this")
	}
	return s, nil
}

// readInput reads --file; "-" means stdin, which is only read when asked for.
func readInput(path string) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(os.Stdin)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, NotFound("file_not_found", "check the path passed to --file", "%s does not exist", path)
		}
		return nil, Internal(err, "check that "+path+" is readable")
	}
	return data, nil
}

// parsePack parses a pack and turns validation problems into an exit-2 error.
func parsePack(data []byte, file string) (*policy.Pack, error) {
	pack, err := policy.Parse(data)
	if err != nil {
		return nil, invalidPack(err, file)
	}
	return pack, nil
}

func invalidPack(err error, file string) error {
	inv, ok := err.(*policy.InvalidError)
	if !ok {
		return Internal(err, "")
	}
	e := usageError("invalid_policy", "fix the listed problems (see docs/policy.md for the format) and run a2h policy validate --file "+file+" again",
		"%s: %s", file, inv.Error())
	e.Details = map[string]any{"problems": inv.Problems}
	return e
}

// plan merges a pack into the current policy and checks the result:
// broken references are exit 2, identities claimed by two contacts exit 5.
func plan(cur *domain.Policy, pack *policy.Pack, prune bool, file string) (*domain.Policy, []policy.Change, error) {
	merged := policy.Merge(cur, pack.Policy, prune)
	if ps := merged.ValidateRefs(); len(ps) > 0 {
		return nil, nil, invalidPack(&policy.InvalidError{Problems: pack.Locate(ps)}, file)
	}
	if conflicts := merged.IdentityConflicts(); len(conflicts) > 0 {
		c := conflicts[0]
		e := Conflict("identity_conflict",
			"an identity can belong to one contact only; remove it from one of them (contact merge comes with the contact commands)",
			"identity %s is claimed by contacts %v", c.Identity, c.Contacts)
		e.Details = map[string]any{"conflicts": conflicts}
		return nil, nil, e
	}
	return merged, policy.Diff(cur, merged), nil
}

func toChanges(cs []policy.Change) []Change {
	out := make([]Change, 0, len(cs))
	for _, c := range cs {
		out = append(out, Change{Op: c.Op, Kind: c.Kind, Target: c.Target, Fields: c.Fields})
	}
	return out
}

// Counts summarizes a policy's size.
type Counts struct {
	Roles     int `json:"roles"`
	Scenarios int `json:"scenarios"`
	Channels  int `json:"channels"`
	Contacts  int `json:"contacts"`
	Rules     int `json:"rules"`
}

func countsOf(p *domain.Policy) Counts {
	return Counts{len(p.Roles), len(p.Scenarios), len(p.Channels), len(p.Contacts), len(p.Rules)}
}

func (c Counts) String() string {
	return fmt.Sprintf("%d roles, %d scenarios, %d channels, %d contacts, %d rules", c.Roles, c.Scenarios, c.Channels, c.Contacts, c.Rules)
}
