package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// header sends one request with a token for tenantUUID and an optional project
// header through the middleware.
func header(t *testing.T, store UserStore, opts Options, claimRole, project string) (int, Actor, bool) {
	t.Helper()
	priv, set := testKeys(t)
	v := verifierWith(t, set, VerifierConfig{})
	claims := map[string]any{DefaultTenantClaim: tenantUUID}
	if claimRole != "" {
		claims[DefaultRoleClaim] = claimRole
	}
	var seen Actor
	var ok bool
	opts.Users = store
	h := NewMiddleware(v, opts)(capture(&seen, &ok))
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Authorization", "Bearer "+mint(t, priv, claims))
	if project != "" {
		req.Header.Set(ProjectHeader, project)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, seen, ok
}

func TestProjectHeaderPicksTheProjectAndIgnoresTheClaim(t *testing.T) {
	other := uuid.New()
	store := &fakeUsers{rec: UserRecord{ID: uuid.New(), Role: RoleEditor}}
	code, a, ok := header(t, store, Options{ClaimGrants: true}, "admin", other.String())
	if code != http.StatusNoContent || !ok {
		t.Fatalf("status %d", code)
	}
	if store.calls[0].Tenant != other {
		t.Errorf("store asked about %s, want the header's project", store.calls[0].Tenant)
	}
	if a.Tenant != other.String() || a.Role != RoleEditor || a.ProjectUnknown {
		t.Errorf("actor = %+v: the claim must not raise a role in a header project", a)
	}
}

func TestProjectHeaderWithoutARoleIsAnUnknownProject(t *testing.T) {
	store := &fakeUsers{rec: UserRecord{ID: uuid.New()}}
	_, a, ok := header(t, store, Options{}, "", uuid.NewString())
	if !ok || !a.ProjectUnknown {
		t.Fatalf("actor = %+v", a)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/x", nil).WithContext(WithActor(context.Background(), a))
	RequireRole(RoleViewer, func(http.ResponseWriter, *http.Request) { t.Error("handler ran") })(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("RequireRole = %d, want 404", rec.Code)
	}
}

func TestProjectHeaderMustBeAUUID(t *testing.T) {
	store := &fakeUsers{rec: UserRecord{ID: uuid.New(), Role: RoleAdmin}}
	code, _, ok := header(t, store, Options{}, "", "not-a-uuid")
	if code != http.StatusBadRequest || ok || len(store.calls) != 0 {
		t.Errorf("status %d, reached %v, calls %d", code, ok, len(store.calls))
	}
}

func TestFixedProjectIgnoresTheHeader(t *testing.T) {
	store := &fakeUsers{rec: UserRecord{ID: uuid.New(), Role: RoleViewer}}
	_, a, ok := header(t, store, Options{FixedProject: true}, "", uuid.NewString())
	if !ok || a.Tenant != tenantUUID || store.calls[0].Tenant.String() != tenantUUID {
		t.Errorf("fixed project followed the header: %+v", a)
	}
}

func TestAClaimGrantsNothingInAProjectThatDoesNotExist(t *testing.T) {
	store := &fakeUsers{rec: UserRecord{ID: uuid.New(), NoProject: true}}
	_, a, ok := header(t, store, Options{ClaimGrants: true}, "admin", "")
	if !ok || a.Role != RoleNone {
		t.Errorf("role %v for a project that does not exist", a.Role)
	}
}

// US-R319: a project that is being copied is closed to everyone, and a role
// claim does not open it.
func TestAProjectThatIsBeingCopiedIsClosed(t *testing.T) {
	store := &fakeUsers{rec: UserRecord{ID: uuid.New(), Copying: true}}
	_, a, ok := header(t, store, Options{ClaimGrants: true}, "admin", "")
	if !ok || !a.ProjectCopying || a.Role != RoleNone {
		t.Fatalf("actor = %+v", a)
	}
	rec := httptest.NewRecorder()
	RequireRole(RoleNone, func(http.ResponseWriter, *http.Request) { t.Error("the route was reached") })(rec,
		httptest.NewRequest(http.MethodGet, "/x", nil).WithContext(WithActor(context.Background(), a)))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"project_copying"`) {
		t.Errorf("RequireRole = %d %s, want 409 project_copying", rec.Code, rec.Body)
	}
}

func TestRequirePerson(t *testing.T) {
	for name, c := range map[string]struct {
		ctx  context.Context
		want int
	}{
		"no actor": {context.Background(), http.StatusForbidden},
		"a key":    {WithActor(context.Background(), Actor{Role: RolePublisher}), http.StatusForbidden},
		"a person": {WithActor(context.Background(), Actor{UserID: uuid.New()}), http.StatusNoContent},
	} {
		rec := httptest.NewRecorder()
		RequirePerson(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })(rec,
			httptest.NewRequest(http.MethodGet, "/x", nil).WithContext(c.ctx))
		if rec.Code != c.want {
			t.Errorf("%s: %d, want %d", name, rec.Code, c.want)
		}
	}
}

func TestRequireSignedIn(t *testing.T) {
	for name, c := range map[string]struct {
		ctx  context.Context
		want int
	}{
		"no actor":       {context.Background(), http.StatusUnauthorized},
		"a key":          {WithActor(context.Background(), Actor{Role: RoleViewer}), http.StatusNoContent},
		"no role at all": {WithActor(context.Background(), Actor{}), http.StatusNoContent},
		"a person":       {WithActor(context.Background(), Actor{UserID: uuid.New()}), http.StatusNoContent},
	} {
		rec := httptest.NewRecorder()
		RequireSignedIn(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })(rec,
			httptest.NewRequest(http.MethodGet, "/x", nil).WithContext(c.ctx))
		if rec.Code != c.want {
			t.Errorf("%s: %d, want %d", name, rec.Code, c.want)
		}
		if c.want == http.StatusUnauthorized && rec.Header().Get("WWW-Authenticate") != "Bearer" {
			t.Errorf("%s: a 401 must say how to authenticate", name)
		}
	}
}

func TestParseRoleKnowsDeveloper(t *testing.T) {
	if r, ok := ParseRole("developer"); !ok || r != RoleDeveloper || r.String() != "developer" {
		t.Errorf("ParseRole(developer) = %v %v", r, ok)
	}
	if !RoleAdmin.AtLeast(RoleDeveloper) || RolePublisher.AtLeast(RoleDeveloper) {
		t.Error("developer is not between publisher and admin")
	}
}

// US-R048, US-R165: a Reviewer ranks between Viewer and Editor. Approving is no
// part of that order, so the roles that may are written out for every role.
func TestReviewerRole(t *testing.T) {
	order := []Role{RoleNone, RoleViewer, RoleReviewer, RoleEditor, RolePublisher, RoleDeveloper, RoleAdmin}
	may := map[Role]bool{RoleReviewer: true, RolePublisher: true, RoleDeveloper: true, RoleAdmin: true}
	for i, r := range order {
		if got, ok := ParseRole(r.String()); got != r || ok != (r != RoleNone) {
			t.Errorf("ParseRole(%s) = %v %v", r, got, ok)
		}
		for j, other := range order {
			if j > 0 && r.AtLeast(other) != (i >= j) {
				t.Errorf("%s at least %s = %v", r, other, r.AtLeast(other))
			}
		}
		if r.MayReview() != may[r] {
			t.Errorf("%s may review = %v", r, r.MayReview())
		}
	}
	if RoleReviewer.NeedsSecondStep() {
		t.Error("a Reviewer needs no second step")
	}
	if m, err := ParseRoleMap("proof=reviewer"); err != nil || m["proof"] != RoleReviewer {
		t.Errorf("role map = %v %v", m, err)
	}
}
