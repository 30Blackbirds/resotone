package components

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/schema"
)

// countingStore counts List calls and can fail them.
type countingStore struct {
	Store
	lists int
	err   error
}

func (c *countingStore) List(ctx context.Context, project uuid.UUID) ([]schema.Component, error) {
	c.lists++
	if c.err != nil {
		return nil, c.err
	}
	return c.Store.List(ctx, project)
}

func TestRegistries_CachesForTTL(t *testing.T) {
	f := newFixture(t)
	f.put("post", schema.KindContentType, str("title"))
	st := &countingStore{Store: f.store}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	r := &Registries{Store: st, TTL: time.Minute, Now: func() time.Time { return now }}

	reg, err := r.Registry(f.ctx, f.project)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.DocType("post"); !ok {
		t.Fatalf("registry has no post: %+v", reg.Components())
	}
	again, _ := r.Registry(f.ctx, f.project)
	if again != reg || st.lists != 1 {
		t.Errorf("second read within TTL: same=%v lists=%d, want cached", again == reg, st.lists)
	}

	// Another project is cached on its own.
	other, _ := r.Registry(f.ctx, uuid.New())
	if len(other.Components()) != 0 || st.lists != 2 {
		t.Errorf("other project: %d components, %d lists", len(other.Components()), st.lists)
	}

	// A change not seen by this process shows once the TTL has passed.
	f.put("page", schema.KindContentType)
	now = now.Add(time.Minute)
	fresh, _ := r.Registry(f.ctx, f.project)
	if _, ok := fresh.DocType("page"); !ok || st.lists != 3 {
		t.Errorf("after TTL: page found=%v lists=%d", ok, st.lists)
	}
}

func TestRegistries_Invalidate(t *testing.T) {
	f := newFixture(t)
	st := &countingStore{Store: f.store}
	r := &Registries{Store: st, TTL: time.Hour}
	f.svc.Changed = r.Invalidate
	r.Invalidate(f.project) // nothing cached yet: no panic

	if _, err := r.Registry(f.ctx, f.project); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Create(f.ctx, f.project, "post", schema.KindContentType); err != nil {
		t.Fatal(err)
	}
	reg, _ := r.Registry(f.ctx, f.project)
	if _, ok := reg.DocType("post"); !ok || st.lists != 2 {
		t.Errorf("after a change: post found=%v lists=%d, want a fresh read", ok, st.lists)
	}
}

func TestRegistries_DefaultAndNoCaching(t *testing.T) {
	f := newFixture(t)
	st := &countingStore{Store: f.store}

	r := &Registries{Store: st}
	if r.ttl() != DefaultTTL {
		t.Errorf("ttl = %v, want DefaultTTL", r.ttl())
	}
	if d := time.Since(r.now()); d < 0 || d > time.Minute {
		t.Errorf("now without Now is off by %v", d)
	}
	_, _ = r.Registry(f.ctx, f.project)
	_, _ = r.Registry(f.ctx, f.project)
	if st.lists != 1 {
		t.Errorf("default TTL: lists = %d, want 1", st.lists)
	}

	st.lists = 0
	r = &Registries{Store: st, TTL: -1}
	_, _ = r.Registry(f.ctx, f.project)
	_, _ = r.Registry(f.ctx, f.project)
	if st.lists != 2 || r.cache != nil {
		t.Errorf("negative TTL: lists = %d, cache = %v, want no caching", st.lists, r.cache)
	}
}

func TestRegistries_StoreError(t *testing.T) {
	boom := errors.New("boom")
	st := &countingStore{Store: NewMemoryStore(nil), err: boom}
	r := &Registries{Store: st}
	reg, err := r.Registry(context.Background(), uuid.New())
	if !errors.Is(err, boom) || reg != nil {
		t.Fatalf("Registry = %v, %v, want nil, boom", reg, err)
	}
	if r.cache != nil {
		t.Error("an error was cached")
	}
}
