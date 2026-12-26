package orgs_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/httpapi"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// stepVerifier signs in whoever the token names; "+step" after the name is a
// sign-in that used the second step.
type stepVerifier struct{}

func (stepVerifier) Verify(_ context.Context, token string) (auth.Actor, error) {
	sub, used := strings.CutSuffix(token, "+step")
	a := auth.Actor{Sub: sub, Issuer: "https://idp.test"}
	if used {
		a.SecondStep = auth.SecondStepUsed
	}
	return a, nil
}

// US-R015: the organisation roles that need the second step, one cell each:
// refused without it, let through with it, and never asked of a member.
func TestSecondStepPerOrganisationRole(t *testing.T) {
	f := orgs.NewFake()
	h := httpapi.NewRouter(httpapi.Deps{
		Store: content.NewMemoryStore(), Verifier: stepVerifier{}, Users: f, SecondStepRequired: true,
		Orgs: &orgs.API{Store: f, Creation: orgs.CreationOpen},
	})
	send := func(token, method, path, body string) (int, map[string]any) {
		t.Helper()
		r := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var got map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &got)
		return w.Code, got
	}
	name := `{"name":"` + testfake.Organisation(0).Name + `"}`
	// The maker of an organisation becomes its owner, so that needs it too.
	if code, got := send("owner", "POST", "/organisations", name); code != http.StatusForbidden || got["code"] != auth.SecondStepCode {
		t.Fatalf("create without the step = %d %v", code, got)
	}
	code, org := send("owner+step", "POST", "/organisations", name)
	if code != http.StatusCreated {
		t.Fatalf("create = %d %v", code, org)
	}
	id, _ := org["id"].(string)
	code, project := send("owner+step", "POST", "/organisations/"+id+"/projects", `{"name":"`+testfake.Band(0).Name+`"}`)
	if code != http.StatusCreated {
		t.Fatalf("create a project = %d %v", code, project)
	}
	pid, _ := project["id"].(string)
	for _, role := range []string{"owner", "admin", "member"} {
		if role != "owner" {
			_, me := send(role, "GET", "/me", "")
			person, _ := me["person"].(map[string]any)["id"].(string)
			f.Join(id, person, role)
		}
		for path, member := range map[string]int{"/organisations/" + id: http.StatusOK, "/projects/" + pid: http.StatusNotFound} {
			want, wantCode := http.StatusForbidden, any(auth.SecondStepCode)
			if role == "member" {
				want, wantCode = member, nil
			}
			if code, got := send(role, "GET", path, ""); code != want || got["code"] != wantCode {
				t.Errorf("%s GET %s without the step = %d %v, want %d %v", role, path, code, got, want, wantCode)
			}
			if role == "member" {
				continue
			}
			if code, got := send(role+"+step", "GET", path, ""); code != http.StatusOK {
				t.Errorf("%s GET %s with the step = %d %v", role, path, code, got)
			}
		}
	}
	// The deleted organisations are an owner's list; nobody else has one.
	if code, got := send("owner+step", "DELETE", "/projects/"+pid+"?confirm="+project["slug"].(string), ""); code != http.StatusNoContent {
		t.Fatalf("delete the project = %d %v", code, got)
	}
	for token, want := range map[string]int{"owner": http.StatusOK, "member": http.StatusOK} {
		if code, got := send(token, "GET", "/organisations?deleted=only", ""); code != want {
			t.Errorf("%s lists no deleted organisations = %d %v", token, code, got)
		}
	}
}
