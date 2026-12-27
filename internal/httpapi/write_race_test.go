package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// What a request decided about a document it had read holds for the document
// it writes (US-R125, US-R132): here another write lands in between.

// landsAfterRead makes other land after each of the next races reads, and
// before a delete that reads nothing first.
type landsAfterRead struct {
	*content.MemoryStore
	races int
	other func(id uuid.UUID)
}

func (s *landsAfterRead) land(id uuid.UUID) {
	if s.races > 0 {
		s.races--
		s.other(id)
	}
}

func (s *landsAfterRead) Get(ctx context.Context, tid, id uuid.UUID) (content.Document, error) {
	d, err := s.MemoryStore.Get(ctx, tid, id)
	s.land(id)
	return d, err
}

func (s *landsAfterRead) SoftDeleteDraft(ctx context.Context, tid, id uuid.UUID) (content.Document, error) {
	s.land(id)
	return s.MemoryStore.SoftDeleteDraft(ctx, tid, id)
}

func (s *landsAfterRead) Draft(ctx context.Context, tid, id uuid.UUID) (content.EditorDocument, error) {
	d, err := s.MemoryStore.Draft(ctx, tid, id)
	s.land(id)
	return d, err
}

func TestAnEditorsDeleteLosesToAPublishInBetween(t *testing.T) {
	fx := newPatchFixture(t)
	ctx, tid, id := context.Background(), uuid.MustParse(patchTenant), uuid.MustParse(fx.id)
	store := &landsAfterRead{MemoryStore: fx.s, races: 1, other: func(id uuid.UUID) {
		if _, err := fx.s.Publish(ctx, tid, id); err != nil {
			t.Fatal(err)
		}
	}}
	wantStatus(t, asRole(t, store, auth.RoleEditor, http.MethodDelete, fx.url, ""), http.StatusForbidden, "delete")
	if store.races != 0 {
		t.Fatal("the publish did not land")
	}
	if d, err := fx.s.Get(ctx, tid, id); err != nil || d.IsDeleted() {
		t.Errorf("the published document is in the bin: %+v, %v", d, err)
	}

	// Controls: a Publisher deletes it, and an Editor deletes a draft.
	wantStatus(t, asRole(t, fx.s, auth.RolePublisher, http.MethodDelete, fx.url, ""), http.StatusOK, "delete by a publisher")
	wantStatus(t, asRole(t, fx.s, auth.RoleEditor, http.MethodDelete, fx.url, ""), http.StatusConflict, "delete again")
	if _, err := fx.s.Restore(ctx, tid, id, ""); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, asRole(t, fx.s, auth.RoleEditor, http.MethodDelete, fx.url, ""), http.StatusOK, "delete of a draft by an editor")
}

// publishRace is a router where a save that empties a required field lands
// after each of the next races reads, and the draft it lands on.
func publishRace(t *testing.T, e compEnv, races int) (*landsAfterRead, http.Handler) {
	t.Helper()
	s := &landsAfterRead{MemoryStore: e.docs, races: races, other: func(id uuid.UUID) {
		empty := json.RawMessage(`{}`)
		if _, err := e.docs.SaveDraft(context.Background(), uuid.MustParse(tenantA), id, content.DraftInput{Body: &empty}); err != nil {
			t.Fatal(err)
		}
	}}
	return s, NewRouter(Deps{Store: s, Schemas: e.regs, Components: e.svc, Media: e.media})
}

func TestAPublishLosesToARuleBreakingSaveInBetween(t *testing.T) {
	e, url, d := ruledArticle(t)
	_, h := publishRace(t, e, 1)
	wantRuleBroken(t, do(t, h, http.MethodPost, url+"/publish", tenantA, nil), "publish", "headline", "required")
	if now, err := e.docs.Get(context.Background(), uuid.MustParse(tenantA), d.ID); err != nil || now.Status == content.StatusPublished {
		t.Errorf("the document went live: %+v, %v", now, err)
	}
}

// A save that breaks nothing does not stop a publish that named no version:
// the newer draft is what goes live. One that named a version is a conflict.
func TestAPublishAfterASaveInBetweenTakesTheNewerDraft(t *testing.T) {
	e, url, d := ruledArticle(t)
	newer := testfake.Album(1).Title
	s, h := publishRace(t, e, 0)
	s.other = func(id uuid.UUID) {
		body := json.RawMessage(`{"headline":` + quoted(newer) + `}`)
		if _, err := e.docs.SaveDraft(context.Background(), uuid.MustParse(tenantA), id, content.DraftInput{Body: &body}); err != nil {
			t.Fatal(err)
		}
	}
	publish := func(races int, base any) *httptest.ResponseRecorder {
		s.races = races
		return do(t, h, http.MethodPost, url+"/publish", tenantA, base)
	}
	wantStatus(t, publish(1, map[string]any{"baseVersion": d.Version}), http.StatusConflict, "a publish of the version it saw")
	wantStatus(t, publish(0, map[string]any{"baseVersion": d.Version + 50}), http.StatusConflict, "a publish of a version that does not exist")
	wantStatus(t, publish(updateAttempts, nil), http.StatusConflict, "a publish that lost every attempt")
	if now, err := e.docs.Get(context.Background(), uuid.MustParse(tenantA), d.ID); err != nil || now.Status == content.StatusPublished {
		t.Fatalf("a refused publish went live: %+v, %v", now, err)
	}
	wantStatus(t, publish(updateAttempts-1, nil), http.StatusOK, "a publish that lost some races")
	now, err := e.docs.Get(context.Background(), uuid.MustParse(tenantA), d.ID)
	if err != nil || now.Status != content.StatusPublished || !strings.Contains(string(now.Body), quoted(newer)) {
		t.Errorf("live = %+v, %v; want the newer draft", now, err)
	}
}

func TestAGlobalPublishLosesToARuleBreakingSaveInBetween(t *testing.T) {
	e := newCompEnv(t)
	e.createComp(t, "General", schema.KindGlobal, map[string]any{"name": "headline", "type": "string", "required": true})
	wantStatus(t, do(t, e.h, http.MethodPut, "/api/v1/globals/General/draft", tenantA, map[string]any{"body": map[string]any{"headline": testfake.Album(0).Title}}), http.StatusOK, "save")
	_, h := publishRace(t, e, 1)
	wantRuleBroken(t, do(t, h, http.MethodPost, "/api/v1/globals/General/publish", tenantA, nil), "publish", "headline", "required")
}
