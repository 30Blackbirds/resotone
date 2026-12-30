//go:build integration

package orgs_test

// The harness: the whole editor API (httpapi.NewRouter, with the real auth
// middleware) over a real Postgres, as a role WITHOUT bypassrls, so every cell
// measures the policies and not the superuser. Tokens are fake: a fixed
// verifier turns "sub" into an identity, so a cell names people by their sub.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/30blackbirds/resotone/internal/schema/fixture"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/httpapi"
	"github.com/30blackbirds/resotone/internal/jobs"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/testpg"
	"github.com/30blackbirds/resotone/internal/users"
)

const issuer = "https://idp.test"

// identity is what a fake token stands for.
type identity struct {
	tenant   string // the token's tenant claim
	role     string // the token's role claim
	email    string
	verified bool
	step     auth.SecondStep
}

type verifier struct {
	mu  sync.Mutex
	ids map[string]identity
}

func (v *verifier) set(sub string, id identity) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.ids[sub] = id
}

func (v *verifier) Verify(_ context.Context, token string) (auth.Actor, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	id, ok := v.ids[token]
	if !ok {
		id = identity{}
	}
	role, _ := auth.ParseRole(id.role)
	return auth.Actor{
		Sub: token, Issuer: issuer, Tenant: id.tenant, Role: role, DisplayName: handles[token].Name,
		Email: id.email, EmailVerified: id.verified, SecondStep: id.step,
	}, nil
}

type env struct {
	t      *testing.T
	ctx    context.Context
	admin  *pgxpool.Pool // the migrator: superuser, for arranging rows only
	app    *pgxpool.Pool // the app role: nobypassrls
	store  *orgs.Store
	api    *orgs.API
	ver    *verifier
	h      http.Handler
	claims bool
	// fixedProject is single-tenant mode.
	fixedProject bool
	// secondStep requires a second sign-in step (US-R015).
	secondStep bool
	creation   string
	userInfo   auth.EmailLookup
	links      orgs.InvitationLinks
	exports    *httpapi.Exports
}

func newEnv(t *testing.T, opts ...func(*env)) *env {
	t.Helper()
	ctx := context.Background()
	pool, dsn := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	app := testpg.AppPool(t, pool, dsn, "orgs_it_app")
	testpg.GuardLegacyTables(t, pool)
	e := &env{t: t, ctx: ctx, admin: pool, app: app, ver: &verifier{ids: map[string]identity{}}, creation: orgs.CreationOpen}
	for _, o := range opts {
		o(e)
	}
	e.rebuild()
	return e
}

func (e *env) rebuild() {
	e.store = orgs.NewStore(e.app)
	e.store.Jobs, e.store.CopyContent = jobs.NewStore(e.app), true
	e.api = &orgs.API{Store: e.store, Creation: e.creation, UserInfo: e.userInfo, Links: e.links, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	reg, err := fixture.Registry()
	if err != nil {
		e.t.Fatalf("registry: %v", err)
	}
	legacy := e.store.Legacy()
	e.h = httpapi.NewRouter(httpapi.Deps{
		Store:              content.NewPostgresStore(e.app),
		Schemas:            schema.Static{R: reg},
		Verifier:           e.ver,
		Users:              e.store,
		UserAdmin:          legacy,
		Invitations:        legacy,
		Keys:               orgs.LiveKeys{KeyAdmin: users.NewPostgresStore(e.app), Projects: e.store},
		Orgs:               e.api,
		ClaimGrants:        e.claims,
		FixedProject:       e.fixedProject,
		SecondStepRequired: e.secondStep,
		UserInfo:           e.userInfo,
		Exports:            e.exports,
		Settings:           settings.NewPostgresStore(e.app),
	})
}

// resp is one answer.
type resp struct {
	code int
	body []byte
	hdr  http.Header
}

func (r resp) json(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.body, v); err != nil {
		t.Fatalf("decode %s: %v", r.body, err)
	}
}

func (r resp) errMsg() string {
	var b struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(r.body, &b)
	return b.Error
}

// call sends one request as sub (no token when sub is ""), with an optional
// project header and body.
func (e *env) call(sub, method, path, project string, body any, hdr ...string) resp {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			e.t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rd)
	if sub != "" {
		req.Header.Set("Authorization", "Bearer "+sub)
	}
	if project != "" {
		req.Header.Set(auth.ProjectHeader, project)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return resp{code: rec.Code, body: rec.Body.Bytes(), hdr: rec.Header()}
}

// must sends a request and fails unless the status is want.
func (e *env) must(want int, sub, method, path, project string, body any, hdr ...string) resp {
	e.t.Helper()
	r := e.call(sub, method, path, project, body, hdr...)
	if r.code != want {
		e.t.Fatalf("%s %s as %q (project %q) = %d %s, want %d", method, path, sub, project, r.code, r.body, want)
	}
	return r
}

// person signs sub in once (so they exist) and returns their person id.
func (e *env) person(sub string) uuid.UUID {
	e.t.Helper()
	if _, ok := e.ver.ids[sub]; !ok {
		e.ver.set(sub, identity{email: handles[sub].Email, verified: true})
	}
	var me struct {
		Person struct {
			ID uuid.UUID `json:"id"`
		} `json:"person"`
	}
	e.must(http.StatusOK, sub, "GET", "/api/v1/me", "", nil).json(e.t, &me)
	return me.Person.ID
}

// org creates an organisation owned by sub.
func (e *env) org(sub, name string) uuid.UUID {
	e.t.Helper()
	e.person(sub)
	var o orgs.Organisation
	e.must(http.StatusCreated, sub, "POST", "/api/v1/organisations", "", map[string]string{"name": name}).json(e.t, &o)
	return o.ID
}

// project creates a project in org as sub.
func (e *env) project(sub string, org uuid.UUID, name string) orgs.Project {
	e.t.Helper()
	var p orgs.Project
	e.must(http.StatusCreated, sub, "POST", "/api/v1/organisations/"+org.String()+"/projects", "", map[string]string{"name": name}).json(e.t, &p)
	return p
}

// join makes sub a member of org with orgRole (as owner), and optionally gives
// a project role.
func (e *env) join(owner string, org uuid.UUID, sub, orgRole string) uuid.UUID {
	e.t.Helper()
	pid := e.person(sub)
	if _, err := e.admin.Exec(e.ctx, `insert into resonans_app.org_members (org_id, person_id, role, source) values ($1, $2, $3, 'manual')
		on conflict (org_id, person_id) do update set role = excluded.role`, org, pid, orgRole); err != nil {
		e.t.Fatalf("join: %v", err)
	}
	return pid
}

func (e *env) grant(owner string, project uuid.UUID, person uuid.UUID, role string) {
	e.t.Helper()
	e.must(http.StatusOK, owner, "PUT", "/api/v1/projects/"+project.String()+"/members/"+person.String(), "", map[string]string{"role": role})
}
