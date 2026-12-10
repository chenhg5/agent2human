// Package registry is the one pattern for pluggable parts (checkers now;
// channels, renderers, judges and directory sources later): each
// implementation registers itself by name, and callers look it up by name.
package registry

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Registry maps names to implementations of one kind.
type Registry[T any] struct {
	kind  string
	mu    sync.RWMutex
	items map[string]T
}

// New creates a registry; kind names it in errors ("checker", "channel").
func New[T any](kind string) *Registry[T] {
	return &Registry[T]{kind: kind, items: map[string]T{}}
}

// Register adds an implementation. It panics on an empty or duplicate name:
// both are programming errors caught at start-up.
func (r *Registry[T]) Register(name string, v T) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if name == "" {
		panic(fmt.Sprintf("registry: empty %s name", r.kind))
	}
	if _, dup := r.items[name]; dup {
		panic(fmt.Sprintf("registry: %s %q registered twice", r.kind, name))
	}
	r.items[name] = v
}

// Lookup returns the implementation registered under name. The error for an
// unknown name lists the available ones.
func (r *Registry[T]) Lookup(name string) (T, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	v, ok := r.items[name]
	if !ok {
		var zero T
		return zero, &UnknownError{Kind: r.kind, Name: name, Available: r.namesLocked()}
	}
	return v, nil
}

// Names lists registered names, sorted.
func (r *Registry[T]) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.namesLocked()
}

func (r *Registry[T]) namesLocked() []string {
	names := make([]string, 0, len(r.items))
	for n := range r.items {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// UnknownError is returned by Lookup for a name nobody registered.
type UnknownError struct {
	Kind      string   `json:"kind"`
	Name      string   `json:"name"`
	Available []string `json:"available"`
}

func (e *UnknownError) Error() string {
	avail := "none registered"
	if len(e.Available) > 0 {
		avail = "available: " + strings.Join(e.Available, ", ")
	}
	return fmt.Sprintf("unknown %s %q (%s)", e.Kind, e.Name, avail)
}
