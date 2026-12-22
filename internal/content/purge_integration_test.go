//go:build integration

package content

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

// PurgeBin as the app role: only documents in this project's bin that went
// there before the cut-off go, with their versions; live documents, newer bin
// entries and other projects' bins stay.
func TestPostgresPurgeBin(t *testing.T) {
	ctx := context.Background()
	app, migrator := stores(t)
	tenant, other := uuid.New(), uuid.New()

	binned := pgDraft(t, app, tenant, "page", genreName(0))
	if _, err := app.Publish(ctx, tenant, binned.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	live := pgDraft(t, app, tenant, "page", genreName(1))
	elsewhere := pgDraft(t, app, other, "page", genreName(2))
	for _, d := range []struct {
		tenant uuid.UUID
		id     uuid.UUID
	}{{tenant, binned.ID}, {other, elsewhere.ID}} {
		if _, err := app.SoftDelete(ctx, d.tenant, d.id); err != nil {
			t.Fatalf("SoftDelete: %v", err)
		}
	}

	// A cut-off before the delete: the bin entry is too young to go.
	if n, err := app.PurgeBin(ctx, tenant, time.Now().Add(-time.Hour)); err != nil || n != 0 {
		t.Fatalf("PurgeBin(an hour ago) = %d, %v; want 0, nil", n, err)
	}
	if _, err := app.Get(ctx, tenant, binned.ID); err != nil {
		t.Fatalf("a bin entry newer than the cut-off was removed: %v", err)
	}

	n, err := app.PurgeBin(ctx, tenant, time.Now().Add(time.Hour))
	if err != nil || n != 1 {
		t.Fatalf("PurgeBin(in an hour) = %d, %v; want 1, nil", n, err)
	}
	if _, err := app.Get(ctx, tenant, binned.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get(purged) err = %v, want ErrNotFound", err)
	}
	var versions int
	if err := migrator.pool.QueryRow(ctx, `select count(*) from resonans_app.document_versions where document_id = $1`, binned.ID).Scan(&versions); err != nil || versions != 0 {
		t.Errorf("the purged document kept %d versions (%v)", versions, err)
	}
	if _, err := app.Get(ctx, tenant, live.ID); err != nil {
		t.Errorf("a live document went with the bin: %v", err)
	}
	if _, err := app.Get(ctx, other, elsewhere.ID); err != nil {
		t.Errorf("another project's bin was emptied: %v", err)
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := app.PurgeBin(cancelled, tenant, time.Now()); err == nil {
		t.Error("PurgeBin on a cancelled context returned no error")
	}
}
