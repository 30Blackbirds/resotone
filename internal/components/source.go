package components

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/schema"
)

// DefaultTTL bounds how long another server process may serve a project's
// registry after a change it did not see. The process that made the change
// drops its copy at once (Invalidate).
const DefaultTTL = 2 * time.Second

// Registries is the schema.Source of a running Resotone: each project's
// registry, built from its components and kept for a short time.
type Registries struct {
	Store Store
	// Lists reads the values of the lists that default values are taken from;
	// nil: a default is filled in whether its list has it or not.
	Lists listReader
	TTL   time.Duration // 0 = DefaultTTL; negative = no caching
	Now   func() time.Time

	mu    sync.Mutex
	cache map[uuid.UUID]cached
}

type cached struct {
	reg *schema.Registry
	at  time.Time
}

var _ schema.Source = (*Registries)(nil)

func (r *Registries) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *Registries) ttl() time.Duration {
	if r.TTL == 0 {
		return DefaultTTL
	}
	return r.TTL
}

// Registry returns the project's registry.
func (r *Registries) Registry(ctx context.Context, project uuid.UUID) (*schema.Registry, error) {
	now := r.now()
	r.mu.Lock()
	if c, ok := r.cache[project]; ok && now.Sub(c.at) < r.ttl() {
		r.mu.Unlock()
		return c.reg, nil
	}
	r.mu.Unlock()
	cs, err := r.Store.List(ctx, project)
	if err != nil {
		return nil, err
	}
	if r.Lists != nil {
		if cs, err = usable(ctx, r.Lists, project, cs); err != nil {
			return nil, err
		}
	}
	reg := schema.Build(cs)
	if r.ttl() > 0 {
		r.mu.Lock()
		if r.cache == nil {
			r.cache = map[uuid.UUID]cached{}
		}
		r.cache[project] = cached{reg: reg, at: now}
		r.mu.Unlock()
	}
	return reg, nil
}

// Invalidate drops the project's cached registry; Service.Changed calls it.
func (r *Registries) Invalidate(project uuid.UUID) {
	r.mu.Lock()
	delete(r.cache, project)
	r.mu.Unlock()
}
