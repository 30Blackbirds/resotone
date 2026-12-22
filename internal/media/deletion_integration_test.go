//go:build integration

package media

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5"
)

// queued reads the deletion queue as the migrator, past row level security.
func queued(t *testing.T, migrator *PostgresStore) map[string]int {
	t.Helper()
	rows, err := migrator.pool.Query(context.Background(), `select storage_key, attempts from resonans_app.storage_deletions`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			t.Fatal(err)
		}
		out[k] = n
	}
	return out
}

// Purge deletes the row and queues the key in one transaction, as the app
// role; a live asset and another project's asset are refused.
func TestPostgresPurgeQueuesTheBytes(t *testing.T) {
	ctx := context.Background()
	app, migrator := assetStores(t)
	a := pgAsset(t, app, tenantA, "stage.png")
	if _, err := app.Purge(ctx, tenantA, a.ID); !errors.Is(err, ErrNotDeleted) {
		t.Fatalf("purging a live asset = %v, want ErrNotDeleted", err)
	}
	if _, err := app.SoftDelete(ctx, tenantA, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Purge(ctx, tenantB, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("purging another project's asset = %v, want ErrNotFound", err)
	}
	got, err := app.Purge(ctx, tenantA, a.ID)
	if err != nil || got.StorageKey != a.StorageKey {
		t.Fatalf("purge = %+v, %v", got, err)
	}
	if _, err := app.Purge(ctx, tenantA, a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a second purge = %v, want ErrNotFound", err)
	}
	if q := queued(t, migrator); len(q) != 1 || q[a.StorageKey] != 0 {
		t.Errorf("queue = %v", q)
	}
}

// Pointing an asset at new bytes queues the old ones in the same step.
func TestPostgresSetContentQueuesTheOldBytes(t *testing.T) {
	ctx := context.Background()
	app, migrator := assetStores(t)
	a := pgAsset(t, app, tenantA, "poster.png")
	c := Content{Kind: KindImage, StorageKey: tenantA.String() + "/poster-v2.png", Mime: "image/png", SizeBytes: 1}
	if _, err := app.SetContent(ctx, tenantA, a.ID, c); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SetContent(ctx, tenantA, a.ID, c); err != nil {
		t.Fatal(err)
	}
	if q := queued(t, migrator); len(q) != 1 || q[a.StorageKey] != 0 {
		t.Errorf("queue = %v, want only the first key", q)
	}
}

// The sweep reads every project's queue under its own scope, records a
// failure with a later retry, and settles a success.
func TestPostgresSweep(t *testing.T) {
	ctx := context.Background()
	app, migrator := assetStores(t)
	backend := &flakyBackend{MemoryBackend: NewMemoryBackend(), down: true}
	svc := NewService(app, backend, NewURLBuilder("https://cdn.test"), WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
	var keys []string
	for _, a := range []Asset{pgAsset(t, app, tenantA, "a.png"), pgAsset(t, app, tenantB, "b.png")} {
		if err := backend.Put(ctx, a.StorageKey, a.Mime, []byte("x")); err != nil {
			t.Fatal(err)
		}
		if _, err := app.SoftDelete(ctx, a.TenantID, a.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Purge(ctx, a.TenantID, a.ID); err != nil {
			t.Fatalf("purge while storage is down: %v", err)
		}
		keys = append(keys, a.StorageKey)
	}
	q := queued(t, migrator)
	if len(q) != 2 || q[keys[0]] != 1 || q[keys[1]] != 1 {
		t.Fatalf("queue after failed deletes = %v", q)
	}
	if due, err := app.DueDeletions(ctx, 10); err != nil || len(due) != 0 {
		t.Fatalf("due before the retry = %v, %v", due, err)
	}
	if _, err := migrator.pool.Exec(ctx, `update resonans_app.storage_deletions set next_attempt_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	backend.setDown(false)
	if n, err := svc.SweepDeletions(ctx); n != 2 || err != nil {
		t.Fatalf("sweep = %d, %v", n, err)
	}
	if q := queued(t, migrator); len(q) != 0 {
		t.Errorf("queue after the sweep = %v", q)
	}
	for _, k := range keys {
		if _, ok := backend.Get(k); ok {
			t.Errorf("%s is still stored", k)
		}
	}
}

// The queue is invisible without a scope that reaches it, and one project
// cannot read another's rows.
func TestPostgresDeletionQueueIsScoped(t *testing.T) {
	ctx := context.Background()
	app, _ := assetStores(t)
	a := pgAsset(t, app, tenantA, "a.png")
	if _, err := app.SoftDelete(ctx, tenantA, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Purge(ctx, tenantA, a.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	err := app.inTx(ctx, tenantB, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select count(*) from resonans_app.storage_deletions`).Scan(&n)
	})
	if err != nil || n != 0 {
		t.Errorf("another project sees %d queued files (%v)", n, err)
	}
	conn, err := app.pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if err := conn.QueryRow(ctx, `select count(*) from resonans_app.storage_deletions`).Scan(&n); err == nil {
		t.Errorf("an unscoped read answered %d instead of raising", n)
	}
}
