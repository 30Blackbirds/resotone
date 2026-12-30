//go:build integration

package content

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := app.PurgeBin(canceled, tenant, time.Now()); err == nil {
		t.Error("PurgeBin on a canceled context returned no error")
	}
}

// Deleting for good removes what the timed purge removes: nothing in any table
// names the document afterwards.
func TestPostgresPurgeLeavesNothing(t *testing.T) {
	ctx := context.Background()
	app, migrator := stores(t)
	tenant := uuid.New()
	id, _ := expiredWithSchedule(t, app, migrator, tenant)
	count := func(table, column string) (n int) {
		t.Helper()
		if err := migrator.pool.QueryRow(ctx, `select count(*) from resonans_app.`+table+` where `+column+` = $1`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, table := range []string{"document_comments", "document_schedules", "document_versions"} {
		if count(table, "document_id") == 0 {
			t.Fatalf("control: the document has nothing in %s", table)
		}
	}
	if err := app.Purge(ctx, tenant, id); err != nil {
		t.Fatalf("Purge: %v", err)
	}
	for _, table := range documentTables {
		if n := count(table, "document_id"); n != 0 {
			t.Errorf("%s kept %d rows", table, n)
		}
	}
	if n := count("documents", "id"); n != 0 {
		t.Error("the document is still there")
	}
}

// A restore that is first wins: deleting for good waits for it, and refuses.
func TestPostgresPurgeSparesADocumentBeingRestored(t *testing.T) {
	ctx := context.Background()
	app, migrator := stores(t)
	tenant := uuid.New()
	id, _ := expiredWithSchedule(t, app, migrator, tenant)
	open := gate(t, migrator, `select 1 from resonans_app.documents where id = $1 for update`, id)
	restore := goUntilBlocked(t, migrator, 1, func() error {
		_, err := app.Restore(ctx, tenant, id, "")
		return err
	})
	purge := goUntilBlocked(t, migrator, 2, func() error { return app.Purge(ctx, tenant, id) })
	open()
	if err := <-restore; err != nil {
		t.Errorf("restore: %v", err)
	}
	if err := <-purge; !errors.Is(err, ErrNotDeleted) {
		t.Errorf("purge = %v, want ErrNotDeleted", err)
	}
	if d, err := app.Get(ctx, tenant, id); err != nil || d.IsDeleted() {
		t.Errorf("after both = %+v, %v; want the restored draft", d, err)
	}
}

// A type goes with its documents in one transaction: when the outbox refuses
// or the connection is gone, nothing is removed.
func TestPostgresPurgeType(t *testing.T) {
	app, _ := stores(t)
	log := &eventLog{}
	out := &txOutbox{log: log, t: t}
	app.SetOutbox(out)
	purge := func(ctx context.Context, tenant uuid.UUID, docType string) error {
		return app.inTx(ctx, tenant, func(tx pgx.Tx) error { return PurgeType(ctx, tx, out, docType) })
	}
	runPurgeType(t, app, log, purge)

	ctx, tenant := context.Background(), uuid.New()
	d := pgDraft(t, app, tenant, "Menu", genreName(0))
	if _, err := app.Publish(ctx, tenant, d.ID); err != nil {
		t.Fatal(err)
	}
	out.fail = errors.New("outbox down")
	if err := purge(ctx, tenant, "Menu"); !errors.Is(err, out.fail) {
		t.Fatalf("purge with a failing outbox = %v", err)
	}
	err := app.inTx(ctx, tenant, func(tx pgx.Tx) error {
		gone, cancel := context.WithCancel(ctx)
		cancel()
		if err := PurgeType(gone, tx, out, "Menu"); err == nil {
			t.Error("PurgeType on a canceled context returned no error")
		}
		return errors.New("roll back")
	})
	if err == nil {
		t.Fatal("the transaction was not rolled back")
	}
	if got, err := app.Get(ctx, tenant, d.ID); err != nil || got.Status != StatusPublished {
		t.Fatalf("after two failed removals the document is %+v, %v; want it published", got, err)
	}
}
