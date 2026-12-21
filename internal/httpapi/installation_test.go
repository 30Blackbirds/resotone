package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/installation"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/testfake"
)

func installationRouter(t *testing.T) http.Handler {
	return NewRouter(Deps{
		Store:    content.NewMemoryStore(),
		Schemas:  schema.Static{R: mustRegistry(t)},
		Settings: settings.NewMemoryStore(),
		Installation: &installation.API{Version: "3.10.0", Settings: installation.Settings{
			Name: "Acme CMS", SupportAddress: helpPerson.Email, Theme: installation.DefaultTheme,
		}},
	})
}

// US-R160, US-R163: the version and the Help links are for signed-in callers.
func TestInstallationNeedsASignedInCaller(t *testing.T) {
	rec := do(t, installationRouter(t), http.MethodGet, "/api/v1/installation", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed out: %d, want 401", rec.Code)
	}
}

// Any signed-in caller reads the same answer, whatever their role.
func TestInstallationForASignedInCaller(t *testing.T) {
	rec := do(t, installationRouter(t), http.MethodGet, "/api/v1/installation", tenantA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body)
	}
	var got installation.Info
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Version != "3.10.0" || got.SupportAddress != helpPerson.Email || got.Name != "Acme CMS" {
		t.Fatalf("info = %+v", got)
	}
}

// US-R384: the sign-in screens get the theme before anyone signs in, and
// nothing else beyond the name.
func TestInstallationThemeIsPublic(t *testing.T) {
	rec := do(t, installationRouter(t), http.MethodGet, "/api/v1/installation/theme", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["version"]; ok || len(got) != 2 {
		t.Fatalf("public answer = %s, want only name and theme", rec.Body)
	}
}

// A router built without the setting still answers, with the defaults.
func TestInstallationDefaultsWhenNotWired(t *testing.T) {
	rec := do(t, testRouter(t), http.MethodGet, "/api/v1/installation/theme", "", nil)
	var got installation.PublicInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Theme != installation.DefaultTheme {
		t.Fatalf("theme = %+v, %v", got, err)
	}
}

// The support mailbox is a fake person from rockfaker (seed 42).
var helpPerson = testfake.Person(1)
