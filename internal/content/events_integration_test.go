//go:build integration

package content

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// txOutbox records events and proves it is called inside the change's own
// transaction: it reads the document through tx and must see the new state.
type txOutbox struct {
	log  *eventLog
	fail error
	t    *testing.T
}

func (o *txOutbox) Record(ctx context.Context, tx pgx.Tx, ev Event) error {
	var version int
	if err := tx.QueryRow(ctx, `select version from resonans_app.documents where id = $1`, ev.DocumentID).Scan(&version); err != nil {
		o.t.Errorf("the outbox cannot read the document in the transaction it was given: %v", err)
	} else if version != ev.Version {
		o.t.Errorf("the outbox sees version %d in its transaction, the event says %d", version, ev.Version)
	}
	if o.fail != nil {
		return o.fail
	}
	o.log.events = append(o.log.events, ev)
	return nil
}

func TestPostgresStoreReportsChangesToWhatIsPublished(t *testing.T) {
	app, _ := stores(t)
	log := &eventLog{}
	app.SetOutbox(&txOutbox{log: log, t: t})
	runEventCases(t, app, log)
}

// The event and the change are one transaction: when the outbox refuses, the
// change did not happen.
func TestPostgresChangeIsRolledBackWhenTheOutboxFails(t *testing.T) {
	ctx := context.Background()
	app, _ := stores(t)
	tenant := uuid.New()
	d := pgDraft(t, app, tenant, "post", "a")
	errOutbox := errors.New("outbox down")
	out := &txOutbox{log: &eventLog{}, t: t, fail: errOutbox}
	app.SetOutbox(out)

	if _, err := app.Publish(ctx, tenant, d.ID); !errors.Is(err, errOutbox) {
		t.Fatalf("publish with a failing outbox = %v; want the outbox's error", err)
	}
	got, err := app.Get(ctx, tenant, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusDraft || got.Version != d.Version {
		t.Fatalf("after the failed publish the document is %s at version %d; want draft at %d", got.Status, got.Version, d.Version)
	}
	if h, _ := app.History(ctx, tenant, d.ID, HistoryPage{}); len(h) != 1 || h[0].Action != ActionCreated {
		t.Fatalf("the failed publish left history %+v; want only the created entry", h)
	}

	// Control: the same call with a working outbox publishes.
	out.fail = nil
	if _, err := app.Publish(ctx, tenant, d.ID); err != nil {
		t.Fatal(err)
	}
	// And each later kind of change rolls back the same way.
	out.fail = errOutbox
	title := "x"
	if _, err := app.Update(ctx, tenant, d.ID, UpdateInput{Title: &title}); !errors.Is(err, errOutbox) {
		t.Fatalf("update = %v", err)
	}
	if _, err := app.SoftDelete(ctx, tenant, d.ID); !errors.Is(err, errOutbox) {
		t.Fatalf("delete = %v", err)
	}
	if _, err := app.Rollback(ctx, tenant, d.ID, 2); !errors.Is(err, errOutbox) {
		t.Fatalf("rollback = %v", err)
	}
	got, _ = app.Get(ctx, tenant, d.ID)
	if got.Status != StatusPublished || got.Title == "x" || got.IsDeleted() {
		t.Fatalf("after three failed changes the document is %+v; want it published and unchanged", got)
	}
}
