package delivery

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/30blackbirds/resotone/internal/schema"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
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
