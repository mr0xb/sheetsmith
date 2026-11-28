// Package registry provides the small generic plugin registry used by the
// formats, adjust, layout and export packages.
//
// Plugins register themselves from an init() function in their own file,
// the same pattern as image.RegisterFormat or database/sql drivers:
//
//	func init() { adjust.Register(myAdjustment{}) }
//
// so adding a feature never means editing a central switch statement.
package registry

import (
	"fmt"
	"sort"
	"sync"
)

// Registry is a concurrency-safe, ordered map of plugins by ID.
type Registry[T any] struct {
	kind  string
	mu    sync.RWMutex
	items map[string]entry[T]
	seq   int
}

type entry[T any] struct {
	item  T
	order int // explicit sort key; ties broken by registration order
	seq   int
}

// New creates a registry; kind is used in error messages ("adjustment", ...).
func New[T any](kind string) *Registry[T] {
	return &Registry[T]{kind: kind, items: map[string]entry[T]{}}
}

// Register adds a plugin. order controls listing order in the UI (lower first).
// Registering the same ID twice panics: that is always a programming error.
func (r *Registry[T]) Register(id string, order int, item T) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.items[id]; dup {
		panic(fmt.Sprintf("%s %q registered twice", r.kind, id))
	}
	r.seq++
	r.items[id] = entry[T]{item: item, order: order, seq: r.seq}
}

// Get returns the plugin with the given ID.
func (r *Registry[T]) Get(id string) (T, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e, ok := r.items[id]
	return e.item, ok
}

// MustGet returns the plugin or an error naming the missing ID.
func (r *Registry[T]) MustGet(id string) (T, error) {
	if it, ok := r.Get(id); ok {
		return it, nil
	}
	var zero T
	return zero, fmt.Errorf("unknown %s %q", r.kind, id)
}

// All returns every plugin, sorted by order then registration sequence.
func (r *Registry[T]) All() []T {
	r.mu.RLock()
	es := make([]entry[T], 0, len(r.items))
	for _, e := range r.items {
		es = append(es, e)
	}
	r.mu.RUnlock()
	sort.Slice(es, func(i, j int) bool {
		if es[i].order != es[j].order {
			return es[i].order < es[j].order
		}
		return es[i].seq < es[j].seq
	})
	out := make([]T, len(es))
	for i, e := range es {
		out[i] = e.item
	}
	return out
}
