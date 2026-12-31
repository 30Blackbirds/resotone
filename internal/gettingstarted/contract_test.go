package gettingstarted

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func ptr(s string) *string { return &s }

// runContract is what every Store must do; the memory and Postgres stores run it.
func runContract(t *testing.T, s Store) {
	ctx := context.Background()
	get := func(t *testing.T, tenant, person uuid.UUID) State {
		t.Helper()
		st, err := s.Get(ctx, tenant, person)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	update := func(t *testing.T, tenant uuid.UUID, c Change) {
		t.Helper()
		if err := s.Update(ctx, tenant, c); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("a project that has not begun", func(t *testing.T) {
		st := get(t, uuid.New(), uuid.New())
		if st.Done == nil || len(st.Done) != 0 || st.Source != "" || st.Framework != "" || st.Dismissed {
			t.Fatalf("state = %+v", st)
		}
	})

	t.Run("marks and choices are the project's", func(t *testing.T) {
		tenant, one, two := uuid.New(), uuid.New(), uuid.New()
		update(t, tenant, Change{Done: map[string]bool{"page": true, "components": true}})
		update(t, tenant, Change{Source: ptr("existing")})
		update(t, tenant, Change{Framework: ptr("astro")})
		update(t, tenant, Change{Done: map[string]bool{"team": true, "components": false, "page": true, "app": false}})
		for _, person := range []uuid.UUID{one, two} {
			st := get(t, tenant, person)
			if !slices.Equal(st.Done, []string{"page", "team"}) || st.Source != "existing" || st.Framework != "astro" {
				t.Fatalf("state = %+v", st)
			}
		}
		if st := get(t, uuid.New(), one); len(st.Done) != 0 || st.Framework != "" {
			t.Fatalf("another project has %+v", st)
		}
	})

	t.Run("a choice before any mark", func(t *testing.T) {
		tenant := uuid.New()
		update(t, tenant, Change{Framework: ptr("next")})
		if st := get(t, tenant, uuid.New()); st.Framework != "next" || len(st.Done) != 0 || st.Source != "" {
			t.Fatalf("state = %+v", st)
		}
	})

	t.Run("dismissed is the person's, in one project", func(t *testing.T) {
		tenant, other, me, you := uuid.New(), uuid.New(), uuid.New(), uuid.New()
		set := func(dismissed bool) {
			for range 2 { // again changes nothing
				if err := s.SetDismissed(ctx, tenant, me, dismissed); err != nil {
					t.Fatal(err)
				}
			}
		}
		set(true)
		if !get(t, tenant, me).Dismissed || get(t, tenant, you).Dismissed || get(t, other, me).Dismissed {
			t.Fatal("dismissed for the wrong one")
		}
		set(false)
		if get(t, tenant, me).Dismissed {
			t.Fatal("not brought back")
		}
	})

	t.Run("two people mark at the same time", func(t *testing.T) {
		tenant := uuid.New()
		var wg sync.WaitGroup
		for _, step := range steps {
			wg.Go(func() {
				if err := s.Update(ctx, tenant, Change{Done: map[string]bool{step: true}}); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		if st := get(t, tenant, uuid.New()); len(st.Done) != len(steps) {
			t.Fatalf("done = %v", st.Done)
		}
	})

	t.Run("refuses what does not exist", func(t *testing.T) {
		tenant := uuid.New()
		for name, c := range map[string]Change{
			"step":      {Done: map[string]bool{"project": true}},
			"source":    {Source: ptr("elsewhere")},
			"framework": {Framework: ptr("")},
			"nothing":   {},
		} {
			if err := s.Update(ctx, tenant, c); !errors.Is(err, ErrInvalid) {
				t.Errorf("%s: %v", name, err)
			}
		}
	})
}

func TestMemoryContract(t *testing.T) { runContract(t, NewMemoryStore()) }
