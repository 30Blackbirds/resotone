package auth

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/testfake"
)

// US-R015: what a provider's token must say before the second step counts.
func TestSecondStepFromTheToken(t *testing.T) {
	priv, set := testKeys(t)
	timed := SecondStepClaims{Time: "second_step_at", Method: "second_step_method", Methods: []string{"app", "recovery"}}
	amr := SecondStepClaims{Method: "amr", Methods: []string{"mfa", "otp"}}
	now := time.Now().Unix()
	for name, tc := range map[string]struct {
		claims SecondStepClaims
		token  map[string]any
		want   SecondStep
	}{
		"an app":                       {timed, map[string]any{"second_step_at": now, "second_step_method": "app"}, SecondStepUsed},
		"a recovery code":              {timed, map[string]any{"second_step_at": now, "second_step_method": "recovery"}, SecondStepUsed},
		"mail does not count":          {timed, map[string]any{"second_step_at": now, "second_step_method": "mail"}, SecondStepMissing},
		"neither claim":                {timed, nil, SecondStepMissing},
		"a method without a time":      {timed, map[string]any{"second_step_method": "app"}, SecondStepMissing},
		"a time without a method":      {timed, map[string]any{"second_step_at": now}, SecondStepMissing},
		"a time of zero":               {timed, map[string]any{"second_step_at": 0, "second_step_method": "app"}, SecondStepMissing},
		"a time that is not a number":  {timed, map[string]any{"second_step_at": "yes", "second_step_method": "app"}, SecondStepMissing},
		"a time alone, when so set":    {SecondStepClaims{Time: "mfa_at"}, map[string]any{"mfa_at": now}, SecondStepUsed},
		"amr as an array":              {amr, map[string]any{"amr": []string{"pwd", "otp"}}, SecondStepUsed},
		"amr without a second factor":  {amr, map[string]any{"amr": []string{"pwd"}}, SecondStepMissing},
		"amr as a string":              {amr, map[string]any{"amr": "mfa"}, SecondStepUsed},
		"amr of something else":        {amr, map[string]any{"amr": 7}, SecondStepMissing},
		"no claim is named by default": {SecondStepClaims{}, map[string]any{"second_step_at": now, "amr": []string{"mfa"}}, SecondStepMissing},
	} {
		t.Run(name, func(t *testing.T) {
			v := verifierWith(t, set, VerifierConfig{SecondStep: tc.claims})
			a, err := v.Verify(context.Background(), mint(t, priv, tc.token))
			if err != nil {
				t.Fatal(err)
			}
			if a.SecondStep != tc.want {
				t.Errorf("state = %v, want %v", a.SecondStep, tc.want)
			}
		})
	}
}

// staticVerifier returns one actor for any bearer token.
type staticVerifier struct{ actor Actor }

func (v staticVerifier) Verify(context.Context, string) (Actor, error) { return v.actor, nil }

// asked sends one request through the middleware to a route any viewer may
// use, whose path holds a secret.
func asked(verifier Verifier, opts Options, header, value string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/things/{token}", RequireRole(RoleViewer, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	r := httptest.NewRequest(http.MethodGet, "/api/v1/things/the-secret-link", nil)
	r.Header.Set(header, value)
	w := httptest.NewRecorder()
	NewMiddleware(verifier, opts)(mux).ServeHTTP(w, r)
	return w
}

// US-R015: one cell per project role, without the step, with it, and with the
// requirement off.
func TestSecondStepPerProjectRole(t *testing.T) {
	for role, needs := range map[Role]bool{
		RoleViewer: false, RoleEditor: false, RolePublisher: true, RoleDeveloper: true, RoleAdmin: true,
	} {
		for _, tc := range []struct {
			name     string
			required bool
			state    SecondStep
			refused  bool
		}{
			{"missing", true, SecondStepMissing, needs},
			{"unavailable", true, SecondStepUnavailable, needs},
			{"used", true, SecondStepUsed, false},
			{"not required", false, SecondStepMissing, false},
		} {
			t.Run(role.String()+" "+tc.name, func(t *testing.T) {
				w := asked(staticVerifier{Actor{Sub: "u", Issuer: testIssuer, Tenant: tenantUUID, SecondStep: tc.state}},
					Options{Users: &fakeUsers{rec: UserRecord{ID: uuid.New(), Role: role}}, SecondStepRequired: tc.required}, "Authorization", "Bearer x")
				if !tc.refused {
					if w.Code != http.StatusNoContent {
						t.Fatalf("status = %d %s", w.Code, w.Body)
					}
					return
				}
				if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), `"code":"second_step_required"`) {
					t.Fatalf("answer = %d %s, want 403 with the code", w.Code, w.Body)
				}
				if own := strings.Contains(w.Body.String(), "own accounts"); own != (tc.state == SecondStepUnavailable) {
					t.Errorf("text = %s", w.Body)
				}
			})
		}
	}
}

// US-R015: a role the provider's claim or an invitation gives counts like one
// given in Resotone.
func TestSecondStepCoversEveryWayToARole(t *testing.T) {
	who := testfake.Person(0)
	actor := Actor{Sub: "u", Issuer: testIssuer, Tenant: tenantUUID, Role: RoleAdmin, Email: who.Email, EmailVerified: true}
	none := &fakeUsers{rec: UserRecord{ID: uuid.New()}}
	for name, opts := range map[string]Options{
		"the claim":     {Users: none, ClaimGrants: true},
		"an invitation": {Users: none, Invitations: &fakeInvitations{role: RolePublisher}},
	} {
		opts.SecondStepRequired = true
		if w := asked(staticVerifier{actor}, opts, "Authorization", "Bearer x"); !strings.Contains(w.Body.String(), SecondStepCode) {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
}

// US-R015: keys and the development header are not a person's sign-in.
func TestSecondStepIsForPeople(t *testing.T) {
	key := APIKeyPrefix + "k"
	keys := &fakeKeys{actors: map[string]Actor{key: {Tenant: tenantUUID, Role: RolePublisher}}}
	if w := asked(neverVerifier{t}, Options{Keys: keys, SecondStepRequired: true}, "Authorization", "Bearer "+key); w.Code != http.StatusNoContent {
		t.Errorf("an API key: %d %s", w.Code, w.Body)
	}
	if w := asked(nil, Options{DevHeader: true, SecondStepRequired: true}, devTenantHeader, tenantUUID); w.Code != http.StatusNoContent {
		t.Errorf("the dev header: %d %s", w.Code, w.Body)
	}
}

// US-R015: a refusal is logged with ids and the route, and nothing personal.
func TestSecondStepRefusalIsLogged(t *testing.T) {
	who := testfake.Person(1)
	var logs bytes.Buffer
	id := uuid.New()
	asked(staticVerifier{Actor{Sub: "the-subject", Issuer: testIssuer, Tenant: tenantUUID, DisplayName: who.Name, Email: who.Email}},
		Options{Users: &fakeUsers{rec: UserRecord{ID: id, Role: RoleAdmin}}, SecondStepRequired: true, Logger: slog.New(slog.NewTextHandler(&logs, nil))},
		"Authorization", "Bearer the-token")
	got := logs.String()
	for _, want := range []string{"second_step_refused", id.String(), "/api/v1/things/{token}", "state=missing"} {
		if !strings.Contains(got, want) {
			t.Errorf("log lacks %q: %s", want, got)
		}
	}
	for _, never := range []string{who.Name, who.Email, "the-token", "the-subject", "the-secret-link"} {
		if strings.Contains(got, never) {
			t.Errorf("log has %q: %s", never, got)
		}
	}
}
