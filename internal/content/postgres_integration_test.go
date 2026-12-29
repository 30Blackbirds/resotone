//go:build integration

// The Postgres store against a real Postgres. Until these cells existed, no
// test called NewPostgresStore: the store production runs was covered by
// nothing, and the memory store every handler test uses stood in for it.
//
// 🔴 The store as a role WITHOUT bypassrls, never as the migrator. PostgresStore
// puts no tenant_id in its queries; isolation is the RLS policy alone. The CI
// database user is a superuser, which bypasses RLS, so a store on that pool
// would read across tenants and every isolation cell below would be measuring
// the superuser rather than the policy. TestPostgresIsolationIsTheRoles proves
// the difference on the same rows.
package content

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/query"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/testpg"
)

// stores migrates this build's own database and returns the store as the app
// role (RLS applies) and as the migrator (RLS bypassed), over the same rows.
func stores(t *testing.T) (app, migrator *PostgresStore) {
	t.Helper()
	ctx := context.Background()
	pool, scopedDSN := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	appPool := testpg.AppPool(t, pool, scopedDSN, "content_it_app")
	return NewPostgresStore(appPool), NewPostgresStore(pool)
}

func pgDraft(t *testing.T, s *PostgresStore, tenant uuid.UUID, typ, slug string) Document {
	t.Helper()
	d, err := s.Create(context.Background(), tenant, CreateInput{
		Type: typ, Slug: slug, Title: "Title " + slug, Body: json.RawMessage(`{"blocks":[]}`),
	})
	if err != nil {
		t.Fatalf("Create(%s): %v", slug, err)
	}
	return d
}

func strPtr(s string) *string { return &s }

func TestPostgresIsolationIsTheRoles(t *testing.T) {
	ctx := context.Background()
	app, migrator := stores(t)
	tenantA, tenantB := uuid.New(), uuid.New()
	a := pgDraft(t, app, tenantA, "page", "private")

	// NEGATIVE CONTROL, on the same row: the migrator bypasses RLS, so tenant B
	// reads A's document through it. Were this refused, the refusals below would
	// be about the data or the query, not about the policy.
	if _, err := migrator.Get(ctx, tenantB, a.ID); err != nil {
		t.Fatalf("control: the migrator could not read the row as another tenant (%v) — "+
			"nothing below can show that RLS is what isolates", err)
	}

	// US-R168, with its own control: the version is there for the migrator.
	if v, err := migrator.VersionBody(ctx, tenantB, a.ID, 1); err != nil || v.Title != a.Title {
		t.Fatalf("control: the migrator could not read the version as another tenant: %+v, %v", v, err)
	}
	if _, err := app.VersionBody(ctx, tenantB, a.ID, 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("VersionBody across tenants err = %v, want ErrNotFound", err)
	}

	if _, err := app.Get(ctx, tenantB, a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get across tenants err = %v, want ErrNotFound", err)
	}
	if _, err := app.GetBySlug(ctx, tenantB, "page", "private"); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetBySlug across tenants err = %v, want ErrNotFound", err)
	}
	if list, err := app.List(ctx, tenantB, ListFilter{Deleted: DeletedInclude}); err != nil || len(list) != 0 {
		t.Errorf("List for tenant B = %d rows, %v; want 0", len(list), err)
	}
	if _, err := app.Update(ctx, tenantB, a.ID, UpdateInput{Title: strPtr("hijack")}); !errors.Is(err, ErrNotFound) {
		t.Errorf("Update across tenants err = %v, want ErrNotFound", err)
	}
	if _, err := app.Publish(ctx, tenantB, a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Publish across tenants err = %v, want ErrNotFound", err)
	}
	if _, err := app.SoftDelete(ctx, tenantB, a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("SoftDelete across tenants err = %v, want ErrNotFound", err)
	}
	if got, err := app.Get(ctx, tenantA, a.ID); err != nil || got.Title != a.Title || got.IsDeleted() {
		t.Errorf("after B's attempts, A reads title %q deleted=%v (%v); want it untouched", got.Title, got.IsDeleted(), err)
	}
	// A slug is per tenant: B may use the one A has.
	pgDraft(t, app, tenantB, "page", "private")
}

func TestPostgresLifecycle(t *testing.T) {
	ctx := context.Background()
	app, _ := stores(t)
	tenant := uuid.New()
	d := pgDraft(t, app, tenant, "page", "about")
	if d.Status != StatusDraft || d.Version != 1 || d.TenantID != tenant {
		t.Fatalf("Create = status %q version %d tenant %s", d.Status, d.Version, d.TenantID)
	}
	if _, err := app.Create(ctx, tenant, CreateInput{Type: "page", Slug: "about", Title: "x", Body: json.RawMessage(`{}`)}); !errors.Is(err, ErrSlugConflict) {
		t.Fatalf("Create on a taken slug err = %v, want ErrSlugConflict", err)
	}
	if _, err := app.Create(ctx, tenant, CreateInput{Type: "page", Slug: "Not A Slug", Title: "x", Body: json.RawMessage(`{}`)}); err == nil {
		t.Fatal("Create with an invalid slug succeeded")
	}
	if _, err := app.GetPublished(ctx, tenant, "page", "about"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetPublished(draft) err = %v, want ErrNotFound", err)
	}

	body := json.RawMessage(`{"blocks":[{"type":"text"}]}`)
	u, err := app.Update(ctx, tenant, d.ID, UpdateInput{Title: strPtr("About us"), Body: &body})
	if err != nil || u.Title != "About us" || u.Version != 2 {
		t.Fatalf("Update = title %q version %d, %v; want \"About us\" v2", u.Title, u.Version, err)
	}
	bad := json.RawMessage(`{`)
	if _, err := app.Update(ctx, tenant, d.ID, UpdateInput{Body: &bad}); err == nil {
		t.Fatal("Update with an invalid body succeeded")
	}

	p, err := app.Publish(ctx, tenant, d.ID)
	if err != nil || p.Status != StatusPublished || p.PublishedAt == nil || p.Version != 3 {
		t.Fatalf("Publish = status %q version %d publishedAt %v, %v", p.Status, p.Version, p.PublishedAt, err)
	}
	if got, err := app.GetPublished(ctx, tenant, "page", "about"); err != nil || got.ID != d.ID {
		t.Fatalf("GetPublished = %v, %v; want %s", got.ID, err, d.ID)
	}
	if got, err := app.GetBySlug(ctx, tenant, "page", "about"); err != nil || got.ID != d.ID {
		t.Fatalf("GetBySlug = %v, %v; want %s", got.ID, err, d.ID)
	}

	// An edit of the live document is a publication of its own, so with the
	// second publish there are three snapshots to choose from.
	renamed := "About " + testfake.Organisation(0).Name
	if _, err := app.Update(ctx, tenant, d.ID, UpdateInput{Title: strPtr(renamed)}); err != nil {
		t.Fatalf("second Update: %v", err)
	}
	if _, err := app.Publish(ctx, tenant, d.ID); err != nil {
		t.Fatalf("second Publish: %v", err)
	}
	var published []HistoryEntry
	h, err := app.History(ctx, tenant, d.ID, HistoryPage{})
	for _, e := range h {
		if e.Action == ActionPublished {
			published = append(published, e)
		}
	}
	if err != nil || len(published) != 3 || published[0].Version <= published[1].Version || published[1].Version <= published[2].Version {
		t.Fatalf("History = %+v (%v); want three publications, newest first", h, err)
	}
	if published[2].Title != "About us" || published[1].Title != renamed || published[0].Title != renamed {
		t.Fatalf("snapshot titles = %q, %q, %q", published[2].Title, published[1].Title, published[0].Title)
	}

	r, err := app.RestoreVersion(ctx, tenant, d.ID, published[2].Version, nil)
	if err != nil || r.Title != "About us" || r.Status != StatusChanged {
		t.Fatalf("RestoreVersion = title %q status %q, %v; want the first snapshot as a pending draft", r.Title, r.Status, err)
	}
	if live, _ := app.GetPublished(ctx, tenant, "page", "about"); live.Title != renamed {
		t.Fatalf("restore changed the live title to %q", live.Title)
	}
	if _, err := app.RestoreVersion(ctx, tenant, d.ID, 999, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("restore of an unknown version err = %v, want ErrNotFound", err)
	}
	if _, err := app.Update(ctx, tenant, uuid.New(), UpdateInput{Title: strPtr("x")}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Update of an unknown id err = %v, want ErrNotFound", err)
	}
}

func TestPostgresListFilters(t *testing.T) {
	ctx := context.Background()
	app, _ := stores(t)
	tenant := uuid.New()
	pgDraft(t, app, tenant, "page", "p1")
	post := pgDraft(t, app, tenant, "post", "b1")
	if _, err := app.Publish(ctx, tenant, post.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	newest := pgDraft(t, app, tenant, "post", "b2")

	for _, c := range []struct {
		name string
		f    ListFilter
		want int
	}{
		{"all live", ListFilter{}, 3},
		{"type", ListFilter{Type: "post"}, 2},
		{"status", ListFilter{Status: StatusPublished}, 1},
		{"type and status", ListFilter{Type: "page", Status: StatusPublished}, 0},
		{"slug", ListFilter{Slug: "b1"}, 1},
		{"slug and type", ListFilter{Slug: "b1", Type: "page"}, 0},
	} {
		got, err := app.List(ctx, tenant, c.f)
		if err != nil || len(got) != c.want {
			t.Errorf("List(%s) = %d rows, %v; want %d", c.name, len(got), err, c.want)
		}
	}
	all, _ := app.List(ctx, tenant, ListFilter{})
	if len(all) == 0 || all[0].ID != newest.ID {
		t.Errorf("List order: first is not the newest document")
	}
}

// A conditional write that arrives while another change is being committed
// waits for it and is refused: the condition is read under the row's lock.
func TestPostgresConditionalWritesWaitForAChange(t *testing.T) {
	app, migrator := stores(t)
	title := testfake.Album(0).Title
	const publish = "status = 'published', published_at = now()"
	for name, c := range map[string]struct {
		change string
		write  func(ctx context.Context, tenant uuid.UUID, d Document) error
		want   error
	}{
		"a drafts-only edit and a publish": {publish, func(ctx context.Context, tenant uuid.UUID, d Document) error {
			_, err := app.Update(ctx, tenant, d.ID, UpdateInput{Title: &title, DraftOnly: true})
			return err
		}, ErrPublished},
		"a drafts-only delete and a publish": {publish, func(ctx context.Context, tenant uuid.UUID, d Document) error {
			_, err := app.SoftDeleteDraft(ctx, tenant, d.ID)
			return err
		}, ErrPublished},
		"a publish of one version and a save": {"version = version + 1", func(ctx context.Context, tenant uuid.UUID, d Document) error {
			_, err := app.PublishDraft(ctx, tenant, d.ID, &d.Version, ActionPublished)
			return err
		}, ErrVersionConflict},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			tenant := uuid.New()
			d := pgDraft(t, app, tenant, "page", "race")
			tx, err := migrator.pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			var status string
			if err := tx.QueryRow(ctx, `update resonans_app.documents set `+c.change+` where id = $1 returning status`, d.ID).Scan(&status); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- c.write(ctx, tenant, d) }()
			select {
			case err := <-done:
				t.Fatalf("the write did not wait for the change: %v", err)
			case <-time.After(300 * time.Millisecond):
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			if err := <-done; !errors.Is(err, c.want) {
				t.Errorf("the write after the change = %v, want %v", err, c.want)
			}
			if now, err := app.Get(ctx, tenant, d.ID); err != nil || now.IsDeleted() || now.Status != status || now.Title != d.Title {
				t.Errorf("a refused write changed the document: %+v, %v", now, err)
			}
		})
	}
}

// A delete waits for a restore under way and then deletes what it restored: a
// document is never found in one state and changed in another.
func TestPostgresDeleteWaitsForARestore(t *testing.T) {
	app, migrator := stores(t)
	for name, del := range map[string]func(context.Context, uuid.UUID, uuid.UUID) (Document, error){
		"delete":             app.SoftDelete,
		"drafts-only delete": app.SoftDeleteDraft,
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			tenant := uuid.New()
			d := pgDraft(t, app, tenant, "page", "back")
			if _, err := app.SoftDelete(ctx, tenant, d.ID); err != nil {
				t.Fatal(err)
			}
			restore := gate(t, migrator, `update resonans_app.documents set deleted_at = null where id = $1`, d.ID)
			res := goUntilBlocked(t, migrator, 1, func() error {
				got, err := del(ctx, tenant, d.ID)
				if err == nil && !got.IsDeleted() {
					return errors.New("the document is not in the bin")
				}
				return err
			})
			restore()
			if err := <-res; err != nil {
				t.Errorf("%s after the restore: %v", name, err)
			}
		})
	}
}

func TestPostgresBin(t *testing.T) {
	ctx := context.Background()
	app, _ := stores(t)
	tenant := uuid.New()
	d := pgDraft(t, app, tenant, "page", "old")
	if _, err := app.Publish(ctx, tenant, d.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	if _, err := app.Restore(ctx, tenant, d.ID, ""); !errors.Is(err, ErrNotDeleted) {
		t.Fatalf("Restore(live) err = %v, want ErrNotDeleted", err)
	}
	del, err := app.SoftDelete(ctx, tenant, d.ID)
	if err != nil || !del.IsDeleted() {
		t.Fatalf("SoftDelete = deleted:%v, %v", del.IsDeleted(), err)
	}
	if del.Version != 2 {
		t.Errorf("SoftDelete changed the version to %d; deleting is not an edit", del.Version)
	}
	if _, err := app.SoftDelete(ctx, tenant, d.ID); !errors.Is(err, ErrDeleted) {
		t.Errorf("second SoftDelete err = %v, want ErrDeleted", err)
	}
	// A write to a deleted document says so, not "not found".
	if _, err := app.Update(ctx, tenant, d.ID, UpdateInput{Title: strPtr("x")}); !errors.Is(err, ErrDeleted) {
		t.Errorf("Update(deleted) err = %v, want ErrDeleted", err)
	}
	if _, err := app.Publish(ctx, tenant, d.ID); !errors.Is(err, ErrDeleted) {
		t.Errorf("Publish(deleted) err = %v, want ErrDeleted", err)
	}
	if _, err := app.GetPublished(ctx, tenant, "page", "old"); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetPublished(deleted) err = %v, want ErrNotFound", err)
	}
	if _, err := app.GetBySlug(ctx, tenant, "page", "old"); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetBySlug(deleted) err = %v, want ErrNotFound", err)
	}
	live, _ := app.List(ctx, tenant, ListFilter{})
	bin, _ := app.List(ctx, tenant, ListFilter{Deleted: DeletedOnly})
	all, _ := app.List(ctx, tenant, ListFilter{Deleted: DeletedInclude})
	if len(live) != 0 || len(bin) != 1 || len(all) != 1 {
		t.Errorf("List live/bin/all = %d/%d/%d, want 0/1/1", len(live), len(bin), len(all))
	}

	// The bin does not reserve a slug; restoring onto a retaken one fails and the
	// live document keeps it.
	fresh := pgDraft(t, app, tenant, "page", "old")
	if _, err := app.Restore(ctx, tenant, d.ID, ""); !errors.Is(err, ErrSlugConflict) {
		t.Fatalf("Restore onto a taken slug err = %v, want ErrSlugConflict", err)
	}
	if got, _ := app.Get(ctx, tenant, d.ID); !got.IsDeleted() {
		t.Fatal("a refused restore brought the document back anyway")
	}
	if _, err := app.SoftDelete(ctx, tenant, fresh.ID); err != nil {
		t.Fatalf("SoftDelete(fresh): %v", err)
	}
	r, err := app.Restore(ctx, tenant, d.ID, "")
	if err != nil || r.IsDeleted() || r.Status != StatusDraft {
		t.Fatalf("Restore once the slug is free = deleted:%v status:%s, %v; want a draft", r.IsDeleted(), r.Status, err)
	}
	if _, err := app.Restore(ctx, tenant, uuid.New(), ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("Restore(unknown id) err = %v, want ErrNotFound", err)
	}
	if _, err := app.SoftDelete(ctx, tenant, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Errorf("SoftDelete(unknown id) err = %v, want ErrNotFound", err)
	}
}

// The catalog order and its pages in SQL: the same documents, publish dates and
// ids as the memory store's cell, so both stores answer the same walk.
func TestPostgresListOrderPublishedPages(t *testing.T) {
	ctx := context.Background()
	app, migrator := stores(t)
	tenant := uuid.New()
	t0 := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		slug string
		id   string
		pub  *time.Duration
	}{
		{"no-date-b", "00000000-0000-0000-0000-000000000009", nil},
		{"no-date-a", "00000000-0000-0000-0000-000000000008", nil},
		{"tie-b", "00000000-0000-0000-0000-000000000002", durPtr(time.Hour)},
		{"old", "00000000-0000-0000-0000-000000000005", durPtr(0)},
		{"tie-a", "00000000-0000-0000-0000-000000000001", durPtr(time.Hour)},
		{"newest", "00000000-0000-0000-0000-000000000003", durPtr(2 * time.Hour)},
	} {
		d := pgDraft(t, app, tenant, "post", c.slug)
		var pub *time.Time
		if c.pub != nil {
			v := t0.Add(*c.pub)
			pub = &v
		}
		// Ids and dates the API cannot set, so the order under test is known.
		if _, err := migrator.pool.Exec(ctx,
			`update resonans_app.documents set id = $2, status = 'published', published_at = $3 where id = $1`,
			d.ID, uuid.MustParse(c.id), pub); err != nil {
			t.Fatalf("set %s: %v", c.slug, err)
		}
	}
	f := ListFilter{Type: "post", Status: StatusPublished, Order: OrderPublished}
	want := "newest,tie-a,tie-b,old,no-date-a,no-date-b"
	all, err := app.List(ctx, tenant, f)
	if err != nil || slugs(all) != want {
		t.Fatalf("List = %s, %v; want %s", slugs(all), err, want)
	}
	for limit := 1; limit <= len(all)+1; limit++ {
		list := func(f ListFilter) ([]Document, error) { return app.List(ctx, tenant, f) }
		if got := walkPages(t, list, f, limit, len(all)); got != want {
			t.Errorf("limit %d: pages walk %s, want %s", limit, got, want)
		}
	}
}

func durPtr(d time.Duration) *time.Duration { return &d }

// The filter and sort language on a real Postgres, with the cases the in-memory
// store passes: two implementations of one language agree only if one set of
// cases runs on both. It also runs the injection attempts and proves afterwards
// that the table is still there.
func TestPostgresQuery(t *testing.T) {
	app, migrator := stores(t)
	fx := seedQueryCorpus(t, app)
	t.Run("filter", func(t *testing.T) { runFilterCases(t, app, fx) })
	t.Run("sort", func(t *testing.T) { runSortCases(t, app, fx) })
	t.Run("tenant", func(t *testing.T) { runTenantCases(t, app, fx) })
	t.Run("reference subquery is tenant-scoped without RLS", func(t *testing.T) {
		// The migrator bypasses RLS, so only the subquery's own tenant condition
		// keeps b1 (tenant B, holding tenant A's category id) from matching.
		lf := ListFilter{
			Type: "article", Status: StatusPublished, Locale: query.Locale{Want: "da", Default: "da"},
			Where: boundFilter(t, fx.reg, `category.label == "News"`),
		}
		docs, err := migrator.List(context.Background(), fx.tenant, lf)
		if err != nil || !slices.Equal(slugsOf(docs), []string{"a1"}) {
			t.Fatalf("got %v, %v; want only a1", slugsOf(docs), err)
		}
	})
	t.Run("still there", func(t *testing.T) {
		n, err := app.Count(context.Background(), fx.tenant, ListFilter{Type: "article", Status: StatusPublished})
		if err != nil || n != 4 {
			t.Fatalf("after the injection cases the tenant has %d published articles, %v; want 4", n, err)
		}
	})
}

// A conditional update is one statement: it writes only at the version named,
// and says which of "gone", "in the bin" and "moved on" a miss was.
func TestPostgresUpdateIfVersion(t *testing.T) {
	ctx := context.Background()
	app, _ := stores(t)
	tenant, other := uuid.New(), uuid.New()
	d := pgDraft(t, app, tenant, "page", "cond")
	v := func(n int) *int { return &n }

	got, err := app.Update(ctx, tenant, d.ID, UpdateInput{Title: strPtr("second"), IfVersion: v(d.Version)})
	if err != nil || got.Version != d.Version+1 || got.Title != "second" {
		t.Fatalf("at the current version: %+v, %v", got, err)
	}
	if _, err := app.Update(ctx, tenant, d.ID, UpdateInput{Title: strPtr("third"), IfVersion: v(d.Version)}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("at a stale version: %v, want ErrVersionConflict", err)
	}
	if now, _ := app.Get(ctx, tenant, d.ID); now.Title != "second" || now.Version != got.Version {
		t.Fatalf("the stale update was written: %+v", now)
	}
	if _, err := app.Update(ctx, other, d.ID, UpdateInput{Title: strPtr("x"), IfVersion: v(got.Version)}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another tenant, right version: %v, want ErrNotFound", err)
	}
	if _, err := app.Update(ctx, tenant, uuid.New(), UpdateInput{Title: strPtr("x"), IfVersion: v(1)}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown id: %v, want ErrNotFound", err)
	}
	if _, err := app.SoftDelete(ctx, tenant, d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Update(ctx, tenant, d.ID, UpdateInput{Title: strPtr("x"), IfVersion: v(got.Version)}); !errors.Is(err, ErrDeleted) {
		t.Fatalf("in the bin: %v, want ErrDeleted", err)
	}
}

// The editorial contract as the app role: the draft, schedule and history
// tables are isolated by their RLS policies alone.
func TestPostgresEditorialContract(t *testing.T) {
	runEditorialContract(t, func(t *testing.T) editorialStore {
		app, migrator := stores(t)
		for _, tenant := range []uuid.UUID{tenantE, tenantF} {
			for _, tag := range []string{liveTag, pressTag} {
				if _, err := migrator.pool.Exec(context.Background(), `insert into resonans_app.tags (tenant_id, name, label) values ($1, $2, $2)`, tenant, tag); err != nil {
					t.Fatal(err)
				}
			}
		}
		return app
	})
}
