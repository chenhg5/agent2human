// Package port declares the interfaces between a2h's core and the outside
// world. Implementations live in internal/adapter/<kind>/<name>; the core
// (internal/app, internal/cli) only sees these interfaces. port imports
// nothing from a2h except domain.
package port

import (
	"context"

	"github.com/chenhg5/agent2human/internal/domain"
)

// Migration identifies one schema migration of a store.
type Migration struct {
	Version int    `json:"version"`
	Name    string `json:"name"`
}

// StoreFactory opens stores and describes their schema. cmd/a2h picks the
// implementation; everything else uses this interface.
type StoreFactory interface {
	// Open opens (creating if needed) the store at path.
	Open(path string) (Store, error)
	// Migrations lists the schema migrations a fully migrated store has, in order.
	Migrations() []Migration
}

// Store persists a2h's policy and metadata.
type Store interface {
	Close() error

	// Migrate applies pending migrations and returns the ones applied.
	Migrate(ctx context.Context) ([]Migration, error)
	// SchemaVersion is the highest applied migration (0 for a new store).
	SchemaVersion(ctx context.Context) (int, error)

	SetMeta(ctx context.Context, key, value string) error
	Meta(ctx context.Context, key string) (value string, ok bool, err error)

	// LoadPolicy returns the whole stored policy, lists sorted by id.
	LoadPolicy(ctx context.Context) (*domain.Policy, error)
	// SavePolicy replaces the stored policy with p atomically. When changes
	// is non-nil it also records a policy version with the given snapshot
	// hash and returns it.
	SavePolicy(ctx context.Context, p *domain.Policy, hash, source string, changes any) (*domain.PolicyVersion, error)
	// LatestPolicyVersion returns the newest policy version, or nil.
	LatestPolicyVersion(ctx context.Context) (*domain.PolicyVersion, error)
}
