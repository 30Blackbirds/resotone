package delivery

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/preview"
	"github.com/30blackbirds/resotone/internal/schema"
)

// US-R154: a renamed global keeps answering by its old name, and only by that,
// until it is published again. A preview shows the draft, so it has the new
// name at once.
func TestTheSiteUsesAGlobalsOldNameUntilThePublish(t *testing.T) {
	ctx := context.Background()
	e := newModelEnv(t)
	project := uuid.New()
	nav := schema.NewNavigation("Header")
	c, err := e.svc.Create(ctx, project, nav.Name, nav.Kind, nav.Fields...)
	if err != nil {
		t.Fatal(err)
	}
	d, err := e.docs.Create(ctx, project, content.CreateInput{Type: "Header", Slug: "header", Title: "Header", Body: json.RawMessage(`{"items":[]}`)})
	if err != nil {
		t.Fatal(err)
	}
	publish := func() {
		t.Helper()
		if _, err := e.docs.PublishDraft(ctx, project, d.ID, nil, content.ActionPublished); err != nil {
			t.Fatal(err)
		}
		e.svc.Touched(project)
	}
	publish()
	if _, err := e.svc.Rename(ctx, project, c.ID, "Top", 0); err != nil {
		t.Fatal(err)
	}

	answers := func(when, name, slug, gone string) {
		t.Helper()
		for _, path := range []string{"/delivery/v1/singleton/" + name, "/delivery/v1/" + name + "/" + slug} {
			rec := get(e.h, path, "", project.String())
			var env Envelope
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &env) != nil || env.Type != name || env.Slug != slug {
				t.Errorf("%s: %s = %d %s; want type %s, slug %s", when, path, rec.Code, rec.Body, name, slug)
			}
		}
		if rec := get(e.h, "/delivery/v1/singleton/"+gone, "", project.String()); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %s = %d, want 404", when, gone, rec.Code)
		}
		m, _ := schemaOf(t, e.h, project)
		if len(m.Components) != 1 || m.Components[0].Name != name {
			t.Errorf("%s: the schema has %+v, want %s", when, m.Components, name)
		}
	}
	answers("renamed", "Header", "header", "Top")

	token := preview.Sign([]byte(modelSecret), preview.Claims{Tenant: project.String(), Type: "Top", Slug: "top", Exp: time.Now().Add(time.Minute).Unix()})
	rec := get(e.h, "/delivery/v1/preview/Top/top?token="+token, "", "")
	var env Envelope
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &env) != nil || env.Type != "Top" || env.Slug != "top" {
		t.Errorf("preview of the renamed = %d %s; want the new name", rec.Code, rec.Body)
	}

	publish()
	answers("published", "Top", "top", "Header")
}
