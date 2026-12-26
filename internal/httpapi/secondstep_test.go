package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
)

// roleStore gives everybody one role in every project.
type roleStore struct{ role auth.Role }

func (s roleStore) Login(context.Context, auth.Identity) (auth.UserRecord, error) {
	return auth.UserRecord{ID: uuid.New(), Role: s.role}, nil
}

// US-R015: every route of a project, reads too, is refused to a role that needs
// the second sign-in step until it was used, and to no other. It walks the
// table the router is built from, so a new route is in it.
func TestSecondStepGuardsEveryProjectRoute(t *testing.T) {
	routes := (&Handlers{}).Routes()
	if len(routes) < 100 {
		t.Fatalf("the table has only %d routes", len(routes))
	}
	for _, role := range []auth.Role{auth.RoleViewer, auth.RoleEditor, auth.RolePublisher, auth.RoleDeveloper, auth.RoleAdmin} {
		for _, state := range []auth.SecondStep{auth.SecondStepMissing, auth.SecondStepUnavailable, auth.SecondStepUsed} {
			h := NewRouter(Deps{
				Users: roleStore{role}, SecondStepRequired: true,
				Verifier: fixedVerifier{auth.Actor{Sub: "u", Issuer: "https://idp.test", SecondStep: state}},
			})
			want := role >= auth.RolePublisher && state != auth.SecondStepUsed
			for _, rt := range routes {
				method, path, _ := strings.Cut(rt.Pattern, " ")
				r := httptest.NewRequest(method, strings.NewReplacer("{", "", "}", "").Replace(path), strings.NewReader("{}"))
				r.Header.Set("Authorization", "Bearer x")
				r.Header.Set(auth.ProjectHeader, "11111111-1111-1111-1111-111111111111")
				w := httptest.NewRecorder()
				func() {
					// A handler without its store may panic: it was let through.
					defer func() { _ = recover() }()
					h.ServeHTTP(w, r)
				}()
				refused := w.Code == http.StatusForbidden && strings.Contains(w.Body.String(), `"code":"second_step_required"`)
				if refused != want {
					t.Errorf("%s as %s, step %s: %d %s, refused = %v, want %v", rt.Pattern, role, state, w.Code, w.Body, refused, want)
				}
			}
		}
	}
}
