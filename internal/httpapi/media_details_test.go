package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
)

func TestUploadCanRefuseADuplicate(t *testing.T) {
	h, _, _ := mediaRouter(t)
	first := upload(t, h, "stage.png", pngFixture(t, 4, 4), "")
	post := func(tenant, duplicate string) (int, map[string]any) {
		rec := multipartReq(t, h, http.MethodPost, "/api/v1/assets", tenant, "again.png", pngFixture(t, 4, 4), map[string]string{"duplicate": duplicate})
		return rec.Code, decode[map[string]any](t, rec)
	}
	code, body := post(tenantA, "refuse")
	asset, _ := body["asset"].(map[string]any)
	if code != http.StatusConflict || body["code"] != "duplicate" || asset["id"] != first.ID.String() || asset["url"] != first.URL {
		t.Errorf("refused duplicate = %d %v", code, body)
	}
	if code, _ := post(tenantA, "keep"); code != http.StatusCreated {
		t.Errorf("upload anyway = %d", code)
	}
	if code, _ := post(tenantB, "refuse"); code != http.StatusCreated {
		t.Errorf("the same file in another project = %d, want 201: it says nothing about this one", code)
	}
	if code, _ := post(tenantA, "maybe"); code != http.StatusBadRequest {
		t.Errorf("an unknown answer = %d", code)
	}
}

func TestPatchAltTextsAndDecorative(t *testing.T) {
	h, _, _ := mediaRouter(t)
	path := "/api/v1/assets/" + upload(t, h, "stage.png", pngFixture(t, 4, 4), "").ID.String()
	english := testfake.Text(1)
	rec := do(t, h, http.MethodPatch, path, tenantA, map[string]any{"alt": testfake.Text(0), "altTexts": map[string]string{"en": english}, "decorative": true})
	got := decode[assetResponse](t, rec)
	if rec.Code != http.StatusOK || got.Alt != testfake.Text(0) || got.AltTexts["en"] != english || !got.Decorative {
		t.Errorf("patch = %d %+v", rec.Code, got)
	}
	// The main language ("da" unless the installation says otherwise) is alt.
	rec = do(t, h, http.MethodPatch, path, tenantA, map[string]any{"altTexts": map[string]string{"da": english}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("the main language in altTexts = %d %s", rec.Code, rec.Body)
	}
	if got := decode[assetResponse](t, do(t, h, http.MethodGet, path, tenantA, nil)); got.Alt != testfake.Text(0) || len(got.AltTexts) != 1 {
		t.Errorf("after the refusal = %+v", got)
	}
}

func TestDecorativeImageMeetsTheAltTextRule(t *testing.T) {
	e := newCompEnv(t, media.WithRules(&projectAlt{on: true}))
	ctx, tid := context.Background(), uuid.MustParse(tenantA)
	a, err := e.media.Add(ctx, tid, media.UploadInput{Filename: "line.png", Data: pngFixture(t, 4, 4)})
	if err != nil {
		t.Fatal(err)
	}
	e.createComp(t, "hero", schema.KindContentType, map[string]any{"name": "image", "type": "asset"})
	body := map[string]any{"type": "hero", "slug": "a", "title": testfake.Album(0).Title, "body": map[string]any{"image": a.ID.String()}}
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/documents", tenantA, body), http.StatusUnprocessableEntity, "no alt text")
	wantStatus(t, do(t, e.h, http.MethodPatch, "/api/v1/assets/"+a.ID.String(), tenantA, map[string]any{"decorative": true}), http.StatusOK, "mark")
	rec := do(t, e.h, http.MethodPost, "/api/v1/documents", tenantA, body)
	wantStatus(t, rec, http.StatusCreated, "decorative")
	if ps := e.problems(t, decodeInto[content.Document](t, rec).ID); hasRule(ps, "image", "alt") {
		t.Errorf("problems = %+v", ps)
	}
}

func TestAFileUsedInGlobalSettingsIsUsed(t *testing.T) {
	var docs *content.MemoryStore
	e := newCompEnv(t, media.WithUsage(media.DocumentUsage{Docs: media.DocumentLister(func(ctx context.Context, tid uuid.UUID) ([]media.DocumentRef, error) {
		list, err := docs.List(ctx, tid, content.ListFilter{Deleted: content.DeletedInclude})
		var out []media.DocumentRef
		for _, d := range list {
			out = append(out, media.DocumentRef{ID: d.ID, Type: d.Type, Title: d.Title, Bodies: []json.RawMessage{d.Body, docs.PendingBodies(tid)[d.ID]}})
		}
		return out, err
	})}))
	docs = e.docs
	a, err := e.media.Add(context.Background(), uuid.MustParse(tenantA), media.UploadInput{Filename: "logo.png", Data: pngFixture(t, 4, 4)})
	if err != nil {
		t.Fatal(err)
	}
	e.createComp(t, "General", schema.KindGlobal, map[string]any{"name": "logo", "type": "asset"})
	wantStatus(t, do(t, e.h, http.MethodPut, "/api/v1/globals/General/draft", tenantA, map[string]any{"body": map[string]any{"logo": a.ID.String()}}), http.StatusOK, "save")
	rec := do(t, e.h, http.MethodGet, "/api/v1/assets/"+a.ID.String()+"/usage", tenantA, nil)
	got := decodeInto[struct{ Uses []media.Use }](t, rec)
	if len(got.Uses) != 1 || got.Uses[0].Type != "General" || got.Uses[0].Fields[0] != "logo" {
		t.Errorf("uses = %+v", got)
	}
	wantStatus(t, do(t, e.h, http.MethodDelete, "/api/v1/assets/"+a.ID.String(), tenantA, nil), http.StatusConflict, "delete the logo")
}
