package delivery

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/preview"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
)

type fakeGate struct {
	deleted map[uuid.UUID]bool
	err     error
}

func (f fakeGate) Deleted(_ context.Context, id uuid.UUID) (bool, error) {
	return f.deleted[id], f.err
}

// I-14: a deleted project's content is not delivered; a live one's is, and a
// failed lookup refuses rather than serving.
func TestDeliveryRefusesADeletedProject(t *testing.T) {
	s := content.NewMemoryStore()
	ctx := context.Background()
	for _, tenant := range []uuid.UUID{tenantA, tenantB} {
		d, err := s.Create(ctx, tenant, content.CreateInput{Type: "course", Slug: "intro", Title: "intro"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Publish(ctx, tenant, d.ID); err != nil {
			t.Fatal(err)
		}
	}
	router := func(g ProjectGate) http.Handler {
		return NewRouter(Deps{Store: s, Schemas: schema.Static{R: reg(t)}, TrustHeaderWithoutToken: true, Projects: g})
	}
	h := router(fakeGate{deleted: map[uuid.UUID]bool{tenantB: true}})
	if rec := get(h, "/delivery/v1/course", "", tenantA.String()); rec.Code != http.StatusOK {
		t.Errorf("live project = %d", rec.Code)
	}
	if rec := get(h, "/delivery/v1/course", "", tenantB.String()); rec.Code != http.StatusNotFound {
		t.Errorf("deleted project = %d %s, want 404", rec.Code, rec.Body)
	}
	if rec := get(router(fakeGate{err: errors.New("down")}), "/delivery/v1/course", "", tenantA.String()); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("lookup failure = %d, want 503", rec.Code)
	}
}

// US-R068 AC-4: a preview link answers for the project it was signed for,
// whatever project the request itself names.
func TestPreviewFollowsTheProjectInTheToken(t *testing.T) {
	const secret = "preview-secret"
	s := content.NewMemoryStore()
	album := testfake.Album(0)
	slug := testfake.Organisation(0).Slug
	for _, tenant := range []uuid.UUID{tenantA, tenantB} {
		if _, err := s.Create(context.Background(), tenant, content.CreateInput{Type: "course", Slug: slug, Title: album.Title}); err != nil {
			t.Fatal(err)
		}
	}
	token := func(tenant uuid.UUID) string {
		return preview.Sign([]byte(secret), preview.Claims{Tenant: tenant.String(), Type: "course", Slug: slug, Exp: time.Now().Add(time.Hour).Unix()})
	}
	open := func(g ProjectGate, project uuid.UUID, header string) *httptest.ResponseRecorder {
		h := NewRouter(Deps{Store: s, Schemas: schema.Static{R: reg(t)}, TrustHeaderWithoutToken: true, PreviewSecret: secret, Projects: g})
		return get(h, "/delivery/v1/preview/course/"+slug+"?token="+token(project), "", header)
	}
	bDeleted := fakeGate{deleted: map[uuid.UUID]bool{tenantB: true}}
	missing := get(NewRouter(Deps{Store: s, Schemas: schema.Static{R: reg(t)}, TrustHeaderWithoutToken: true, Projects: bDeleted}), "/delivery/v1/course/none", "", tenantA.String())

	for name, header := range map[string]string{"no project header": "", "a live project's header": tenantA.String()} {
		if rec := open(bDeleted, tenantA, header); rec.Code != http.StatusOK {
			t.Errorf("control, live project with %s = %d %s", name, rec.Code, rec.Body)
		}
		if rec := open(bDeleted, tenantB, header); rec.Code != http.StatusNotFound || rec.Body.String() != missing.Body.String() {
			t.Errorf("deleted project with %s = %d %s, want the 404 of a missing document", name, rec.Code, rec.Body)
		}
	}
	if rec := open(fakeGate{err: errors.New("down")}, tenantA, ""); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("lookup failure = %d, want 503", rec.Code)
	}
}
