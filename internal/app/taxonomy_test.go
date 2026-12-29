package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// The components read the lists the list routes write: a default that is not in
// its list is refused.
func TestTaxonomyGivesTheComponentsTheLists(t *testing.T) {
	ctx, project := context.Background(), uuid.New()
	docs := content.NewMemoryStore()
	comps := &components.Service{Store: components.NewMemoryStore(docs)}
	listSvc, _ := taxonomy(nil, docs, media.NewMemoryStore(), comps, slog.New(slog.DiscardHandler))
	if _, err := listSvc.Create(ctx, project, lists.NewList{Name: "genres", Label: "Genres"}); err != nil {
		t.Fatal(err)
	}
	genre := testfake.Tag(4)
	field := schema.Field{Name: "genre", Type: schema.TypeEnum, List: "genres", Default: json.RawMessage(`"` + genre + `"`)}
	_, err := comps.Create(ctx, project, "album", schema.KindContentType, field)
	var se *schema.SettingsError
	if !errors.As(err, &se) {
		t.Fatalf("a default that is not in the list = %v, want a settings error", err)
	}
	if _, err := listSvc.AddEntries(ctx, project, "genres", []lists.Entry{{Value: genre}}); err != nil {
		t.Fatal(err)
	}
	if _, err := comps.Create(ctx, project, "album", schema.KindContentType, field); err != nil {
		t.Fatal(err)
	}
}
