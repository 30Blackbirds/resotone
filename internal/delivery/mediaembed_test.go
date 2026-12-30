package delivery

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/30blackbirds/resotone/internal/settings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
)

// A mediaEmbed is delivered as the stored {provider,id,url,options}, as a block
// field too, and nothing else is added to it.
func TestBuildEnvelopeMediaEmbedBlock(t *testing.T) {
	stored := map[string]any{
		"provider": "bandcamp", "id": "123", "url": "https://bandcamp.com/EmbeddedPlayer/album=123/",
		"options": map[string]any{"type": "album"},
	}
	body, _ := json.Marshal(map[string]any{"body": []any{map[string]any{"_type": "media_embed", "embed": stored}}})
	doc := content.Document{ID: uuid.New(), Type: "post", Slug: "p", Title: "P", Version: 1, Body: body}
	env := BuildEnvelope(context.Background(), uuid.New(), doc, reg(t), In("da", settings.Only("da")), Resolver{Assets: fakeAssets{}})
	if len(env.Components) != 1 || env.Components[0]["_type"] != "media_embed" {
		t.Fatalf("components = %+v", env.Components)
	}
	if got := env.Components[0]["embed"]; !reflect.DeepEqual(got, stored) {
		t.Fatalf("embed delivered as %v, want %v", got, stored)
	}
}
