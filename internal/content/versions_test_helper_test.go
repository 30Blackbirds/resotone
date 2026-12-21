package content

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// versionsOf is every History entry of a document with its content, newest
// first: what ListVersions answered before History replaced it.
func versionsOf(ctx context.Context, t *testing.T, s Editorial, tenant, id uuid.UUID) []Version {
	t.Helper()
	h, err := s.History(ctx, tenant, id, HistoryPage{Limit: MaxHistoryLimit})
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	out := make([]Version, 0, len(h))
	for _, e := range h {
		v, err := s.VersionBody(ctx, tenant, id, e.Version)
		if err != nil {
			t.Fatalf("version %d: %v", e.Version, err)
		}
		out = append(out, v)
	}
	return out
}
