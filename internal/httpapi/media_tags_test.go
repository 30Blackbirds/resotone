package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
)

// A file given a tag the project does not have is a 422 that names the tag,
// with its own code: never the "folder not found" another 23503 would mean.
func TestMediaUnknownTagIsNamed(t *testing.T) {
	store := media.NewMemoryStore()
	store.SetTagCheck(func(_ uuid.UUID, name string) bool { return name == pressTag })
	svc := media.NewService(store, media.NewMemoryBackend(), media.NewURLBuilder("https://cdn.test"))
	h := NewRouter(Deps{
		Store: content.NewMemoryStore(), Schemas: schema.Static{R: mustRegistry(t)}, Media: svc, Video: media.NewVimeoProvider(),
		Settings: settings.NewMemoryStore(), Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	a := upload(t, h, "stage.png", pngFixture(t, 8, 8), "")
	path := "/api/v1/assets/" + a.ID.String()

	if rec := do(t, h, http.MethodPatch, path, tenantA, map[string]any{"tags": []string{pressTag}}); rec.Code != http.StatusOK {
		t.Fatalf("known tag = %d %s", rec.Code, rec.Body)
	}
	rec := do(t, h, http.MethodPatch, path, tenantA, map[string]any{"tags": []string{pressTag, "Summer 2027"}})
	body := rec.Body.String()
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, `"code":"unknown_tag"`) ||
		!strings.Contains(body, `"tags":["summer-2027"]`) {
		t.Fatalf("unknown tag = %d %s; want 422 unknown_tag naming summer-2027", rec.Code, body)
	}
}
