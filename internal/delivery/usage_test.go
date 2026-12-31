package delivery

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/schema"
)

type used struct{ calls, sent int64 }

// US-R347: what counts as a request, and how many bytes: the ones that were
// sent. Each case is one call.
func TestDeliveryCallsThatCount(t *testing.T) {
	k := newKeyed(t)
	got := map[uuid.UUID]used{}
	h := NewRouter(Deps{
		Store: k.docs, Schemas: schema.Static{R: reg(t)}, Keys: k.keys, PreviewSecret: keyedPreviewSecret,
		Used: func(project uuid.UUID, sent int64) {
			u := got[project]
			got[project] = used{u.calls + 1, u.sent + sent}
		},
	})
	call := func(method, path, key string, header ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		if key != "" {
			r.Header.Set("Authorization", "Bearer "+key)
		}
		for i := 0; i < len(header); i += 2 {
			r.Header.Set(header[i], header[i+1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	const tour = "/delivery/v1/post/tour"
	published, preview := k.published[tenantA], k.preview[tenantA]
	first := call(http.MethodGet, tour, published)
	etag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || etag == "" {
		t.Fatalf("control = %d, ETag %q", first.Code, etag)
	}
	for _, c := range []struct {
		name, method, path, key string
		header                  []string
		want                    int
		counts, bytes           bool
	}{
		{"a page", http.MethodGet, tour, published, nil, 200, true, true},
		{"a list", http.MethodGet, "/delivery/v1/post", published, nil, 200, true, true},
		{"the types", http.MethodGet, "/delivery/v1/schema", published, nil, 200, true, true},
		{"nothing new", http.MethodGet, tour, published, []string{"If-None-Match", etag}, 304, true, false},
		{"the headers alone", http.MethodHead, tour, published, nil, 200, true, false},
		{"no such page", http.MethodGet, "/delivery/v1/post/none", published, nil, 404, false, false},
		{"no key", http.MethodGet, tour, "", nil, 401, false, false},
		{"another project's header", http.MethodGet, tour, published, []string{"X-Scope-OrgID", tenantB.String()}, 403, false, false},
		{"a draft with a published key, which gets the published page", http.MethodGet, tour + "?draft=true", published, nil, 200, true, true},
		{"a preview key", http.MethodGet, tour, preview, nil, 200, false, false},
		{"a preview link", http.MethodGet, "/delivery/v1/preview/post/wip?token=" + previewToken(tenantA, "wip"), preview, nil, 200, false, false},
		{"a preview link with a published key", http.MethodGet, "/delivery/v1/preview/post/wip?token=" + previewToken(tenantA, "wip"), published, nil, 403, false, false},
	} {
		clear(got)
		w := call(c.method, c.path, c.key, c.header...)
		if w.Code != c.want {
			t.Errorf("%s = %d %s, want %d", c.name, w.Code, w.Body, c.want)
		}
		want := map[uuid.UUID]used{}
		if c.counts {
			want[tenantA] = used{calls: 1}
		}
		if c.bytes {
			want[tenantA] = used{1, int64(w.Body.Len())}
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s counted %v, want %v", c.name, got, want)
		}
	}
	clear(got)
	call(http.MethodGet, tour, k.published[tenantB])
	if len(got) != 1 || got[tenantB].calls != 1 {
		t.Errorf("another project's call counted %v", got)
	}
}
