package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/30blackbirds/resotone/internal/settings"
)

const previewsPath = "/api/v1/settings/preview-addresses"

type previewList struct {
	Addresses []struct{ Name, URL, Origin string }
	// TokensReady is false on a server without a key to sign preview tokens.
	TokensReady bool
}

func (l previewList) names() string {
	var out []string
	for _, a := range l.Addresses {
		out = append(out, a.Name+"="+a.Origin)
	}
	return strings.Join(out, " ")
}

func previewBody(pairs ...string) map[string]any {
	all := []map[string]string{}
	for i := 0; i < len(pairs); i += 2 {
		all = append(all, map[string]string{"name": pairs[i], "url": pairs[i+1]})
	}
	return map[string]any{"addresses": all}
}

const (
	previewProduction = "https://site.example/api/preview?path={path}&token={token}"
	previewLocal      = "http://localhost:3000/preview/{type}/{slug}?token={token}"
)

// US-R311: a project's named addresses, each with the one origin Studio may talk
// to, kept apart from another project's.
func TestPreviewAddresses(t *testing.T) {
	e := newGlobalsEnv(t)
	read := func(when, tenant, want string) {
		t.Helper()
		rec := do(t, e.h, http.MethodGet, previewsPath, tenant, nil)
		wantStatus(t, rec, http.StatusOK, when)
		if strings.Contains(rec.Body.String(), "null") {
			t.Errorf("%s: %s, want a list also when it is empty", when, rec.Body)
		}
		if got := decodeInto[previewList](t, rec).names(); got != want {
			t.Errorf("%s: %q, want %q", when, got, want)
		}
	}
	read("a new project", tenantA, "")
	rec := do(t, e.h, http.MethodPut, previewsPath, tenantA, previewBody(" Production ", previewProduction, "Local", previewLocal))
	wantStatus(t, rec, http.StatusOK, "save two")
	const both = "Production=https://site.example Local=http://localhost:3000"
	if got := decodeInto[previewList](t, rec); got.names() != both || got.Addresses[1].URL != previewLocal {
		t.Errorf("answer = %+v", got)
	}
	read("saved", tenantA, both)
	read("another project", tenantB, "")

	for _, c := range []struct {
		code  string
		index float64
		body  map[string]any
	}{
		{settings.PreviewNameRequired, 0, previewBody("", previewLocal)},
		{settings.PreviewNameTaken, 1, previewBody("Local", previewLocal, "LOCAL", previewProduction)},
		{settings.PreviewURLInvalid, 1, previewBody("Production", previewProduction, "Local", "http://site.example/?token={token}")},
	} {
		rec := do(t, e.h, http.MethodPut, previewsPath, tenantA, c.body)
		wantStatus(t, rec, http.StatusBadRequest, c.code)
		if m := decodeMap(t, rec); m["code"] != c.code || m["index"] != c.index || m["error"] == "" {
			t.Errorf("%s: answer = %v", c.code, m)
		}
	}
	many := make([]string, 0, 2*(settings.MaxPreviewAddresses+1))
	for range settings.MaxPreviewAddresses + 1 {
		many = append(many, "Local", previewLocal)
	}
	rec = do(t, e.h, http.MethodPut, previewsPath, tenantA, previewBody(many...))
	wantStatus(t, rec, http.StatusBadRequest, "too many")
	if m := decodeMap(t, rec); m["code"] != "too_many_addresses" {
		t.Errorf("too many: %v", m)
	}
	wantStatus(t, do(t, e.h, http.MethodPut, previewsPath, tenantA, "no object"), http.StatusBadRequest, "not a list")
	read("after what was refused", tenantA, both)

	wantStatus(t, do(t, e.h, http.MethodPut, previewsPath, tenantA, previewBody()), http.StatusOK, "clear")
	read("cleared", tenantA, "")
}

// A client from before a project could have several goes on: it reads and changes
// the first address, and leaves the names and the others alone.
func TestTheOnePreviewAddressOfAnOlderClient(t *testing.T) {
	const old, other = "/api/v1/settings/preview", "https://other.example/{slug}?token={token}"
	e := newGlobalsEnv(t)
	put := func(url, want string) {
		t.Helper()
		rec := do(t, e.h, http.MethodPut, old, tenantA, map[string]any{"previewUrl": url})
		wantStatus(t, rec, http.StatusOK, "put "+url)
		if got := decodeInto[previewList](t, do(t, e.h, http.MethodGet, previewsPath, tenantA, nil)).names(); got != want {
			t.Errorf("after %q: %q, want %q", url, got, want)
		}
	}
	put(previewProduction, "Production=https://site.example")
	wantStatus(t, do(t, e.h, http.MethodPut, previewsPath, tenantA, previewBody("Site", previewProduction, "Local", previewLocal)), http.StatusOK, "name them")
	if m := decodeMap(t, do(t, e.h, http.MethodGet, old, tenantA, nil)); m["previewUrl"] != previewProduction || m["previewOrigin"] != "https://site.example" {
		t.Errorf("the older client reads %v, want the first address", m)
	}
	put(other, "Site=https://other.example Local=http://localhost:3000")
	put("", "Local=http://localhost:3000")
	put("", "")
}
