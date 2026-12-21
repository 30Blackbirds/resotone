//go:build integration

package orgs_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/orgs"
)

// A project gets its starter components once, when it is created: through the
// API, by the operator and at single-tenant boot. Adopting or ensuring a
// project that exists does not run it again, and a failure is reported.
func TestStarterRunsOnceForANewProject(t *testing.T) {
	e := newEnv(t)
	var got []uuid.UUID
	e.store.Starter = func(_ context.Context, p uuid.UUID) error {
		got = append(got, p)
		return nil
	}

	org := e.org("ada", acme.Name)
	var p orgs.Project
	e.must(http.StatusCreated, "ada", "POST", "/api/v1/organisations/"+org.String()+"/projects", "", map[string]string{"name": "Site"}).json(t, &p)
	if len(got) != 1 || got[0] != p.ID {
		t.Fatalf("after API create: starter ran for %v, want [%s]", got, p.ID)
	}

	adopted := uuid.New()
	if _, _, err := e.store.OperatorCreateProject(e.ctx, org, adopted, "Old", ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.store.OperatorCreateProject(e.ctx, org, adopted, "Old", ""); err != nil {
		t.Fatal(err)
	}
	single := uuid.New()
	for range 2 {
		if _, err := e.store.EnsureProject(e.ctx, single); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != 3 || got[1] != adopted || got[2] != single {
		t.Fatalf("starter ran for %v, want [%s %s %s]", got, p.ID, adopted, single)
	}

	boom := errors.New("boom")
	e.store.Starter = func(context.Context, uuid.UUID) error { return boom }
	if _, _, err := e.store.OperatorCreateProject(e.ctx, org, uuid.Nil, "Fails", ""); !errors.Is(err, boom) {
		t.Errorf("operator create with a failing starter = %v, want boom", err)
	}
	e.must(http.StatusInternalServerError, "ada", "POST", "/api/v1/organisations/"+org.String()+"/projects", "", map[string]string{"name": "Fails too"})
}
