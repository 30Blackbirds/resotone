package components

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
)

// versionsOf is every History entry of a document with its content: the
// published snapshots a component change rewrites too.
func versionsOf(ctx context.Context, t *testing.T, s content.Editorial, project, id uuid.UUID) []content.Version {
	t.Helper()
	h, err := s.History(ctx, project, id, content.HistoryPage{Limit: content.MaxHistoryLimit})
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	out := make([]content.Version, 0, len(h))
	for _, e := range h {
		v, err := s.VersionBody(ctx, project, id, e.Version)
		if err != nil {
			t.Fatalf("version %d: %v", e.Version, err)
		}
		out = append(out, v)
	}
	return out
}
