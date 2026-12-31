//go:build integration

// The Postgres tags store and the documents' tag trigger against a real
// Postgres, as the app role WITHOUT bypassrls (testpg.AppPool).
package tags

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/testpg"
	"github.com/30blackbirds/resotone/migrations"
)

func pgSetup(t *testing.T) (*Service, *content.PostgresStore, *pgxpool.Pool) {
	t.Helper()
	s, docs, app, _ := pgSetupAdmin(t)
	return s, docs, app
}

// pgSetupAdmin is pgSetup with the migrator's pool, which sees every row.
func pgSetupAdmin(t *testing.T) (*Service, *content.PostgresStore, *pgxpool.Pool, *pgxpool.Pool) {
	t.Helper()
	pool, dsn := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(context.Background(), pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	app := testpg.AppPool(t, pool, dsn, "tags_it_app")
	return &Service{Store: NewPostgresStore(app)}, content.NewPostgresStore(app), app, pool
}

func pgDoc(t *testing.T, docs *content.PostgresStore, tenant uuid.UUID, slug string, tags ...string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	d, err := docs.Create(ctx, tenant, content.CreateInput{Type: "page", Slug: slug, Title: slug, Body: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Tags) != 0 || d.Tags == nil {
		t.Fatalf("a new document's tags = %#v; want an empty list", d.Tags)
	}
	if len(tags) > 0 {
		if _, err := docs.Update(ctx, tenant, d.ID, content.UpdateInput{Tags: &tags}); err != nil {
			t.Fatalf("tag %s: %v", slug, err)
		}
	}
	return d.ID
}

func pgTags(t *testing.T, docs *content.PostgresStore, tenant, id uuid.UUID) string {
	t.Helper()
	d, err := docs.Get(context.Background(), tenant, id)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(d.Tags, ",")
}

func TestPostgresTagsLifecycle(t *testing.T) {
	ctx := context.Background()
	s, docs, _ := pgSetup(t)
	tenant := uuid.New()
	for _, n := range []string{pressTag, liveTag, newsTag} {
		if _, err := s.Create(ctx, tenant, NewTag{Name: n}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Create(ctx, tenant, NewTag{Name: pressTag}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate = %v", err)
	}
	a := pgDoc(t, docs, tenant, "a", pressTag, liveTag, pressTag)
	b := pgDoc(t, docs, tenant, "b", pressTag)
	c := pgDoc(t, docs, tenant, "c", liveTag)
	if got := pgTags(t, docs, tenant, a); got != liveTag+","+pressTag {
		t.Fatalf("stored = %s; want sorted and unique", got)
	}
	// The editor list filters by every tag given.
	for want, f := range map[int][]string{2: {pressTag}, 1: {pressTag, liveTag}, 0: {"zzz"}} {
		if got, _ := docs.List(ctx, tenant, content.ListFilter{Tags: f}); len(got) != want {
			t.Errorf("filter %v = %d; want %d", f, len(got), want)
		}
	}
	// A document in the bin is not counted.
	if _, err := docs.SoftDelete(ctx, tenant, c); err != nil {
		t.Fatal(err)
	}
	list, _ := s.List(ctx, tenant)
	counts := map[string]int{}
	for _, tg := range list {
		counts[tg.Name] = tg.Documents
	}
	if counts[pressTag] != 2 || counts[liveTag] != 1 || counts[newsTag] != 0 {
		t.Fatalf("counts = %v", counts)
	}

	// Rename: every document follows, the bin included.
	name := mediaTag
	tg, err := s.Update(ctx, tenant, pressTag, Patch{Name: &name})
	if err != nil || tg.Documents != 2 {
		t.Fatalf("rename = %+v, %v", tg, err)
	}
	if got := pgTags(t, docs, tenant, a); got != liveTag+","+mediaTag {
		t.Fatalf("a after rename = %s", got)
	}
	taken := newsTag
	if _, err := s.Update(ctx, tenant, mediaTag, Patch{Name: &taken}); !errors.Is(err, ErrConflict) {
		t.Fatalf("rename onto taken = %v", err)
	}
	if _, err := s.Update(ctx, tenant, pressTag, Patch{Name: &taken}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("rename unknown = %v", err)
	}
	// Renaming "live" to a name a document already has with it merges them.
	if _, err := s.Update(ctx, tenant, liveTag, Patch{Name: ptr("archive")}); err != nil {
		t.Fatal(err)
	}
	if got := pgTags(t, docs, tenant, c); got != "archive" {
		t.Fatalf("binned c after rename = %s", got)
	}

	// Delete: off every document, no document deleted.
	n, err := s.Delete(ctx, tenant, mediaTag)
	if err != nil || n != 2 {
		t.Fatalf("delete = %d, %v", n, err)
	}
	if got := pgTags(t, docs, tenant, b); got != "" {
		t.Fatalf("b after delete = %q", got)
	}
	if _, err := s.Delete(ctx, tenant, mediaTag); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete twice = %v", err)
	}
	if got, _ := docs.List(ctx, tenant, content.ListFilter{Deleted: content.DeletedInclude}); len(got) != 3 {
		t.Fatalf("documents after delete = %d", len(got))
	}
}

func ptr(s string) *string { return &s }

// The trigger: no code path can give a document a tag its project lacks,
// another project's tag of the same name included.
func TestPostgresDocumentTagsAreChecked(t *testing.T) {
	ctx := context.Background()
	s, docs, pool := pgSetup(t)
	a, b := uuid.New(), uuid.New()
	if _, err := s.Create(ctx, b, NewTag{Name: pressTag}); err != nil {
		t.Fatal(err)
	}
	id := pgDoc(t, docs, a, "x")
	press := []string{pressTag}
	_, err := docs.Update(ctx, a, id, content.UpdateInput{Tags: &press})
	if !errors.Is(err, content.ErrUnknownTag) || !strings.Contains(err.Error(), pressTag) {
		t.Fatalf("a tag only b has = %v; want ErrUnknownTag naming it", err)
	}
	if missing, _ := s.Missing(ctx, a, press); strings.Join(missing, ",") != pressTag {
		t.Fatalf("Missing for a = %v", missing)
	}
	if missing, _ := s.Missing(ctx, b, []string{pressTag, "zzz"}); strings.Join(missing, ",") != "zzz" {
		t.Fatalf("Missing for b = %v", missing)
	}
	// Straight SQL as the app role meets the same trigger.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", a.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `update resonans_app.documents set tags = '{`+pressTag+`}' where id = $1`, id); err == nil ||
		!strings.Contains(err.Error(), "unknown tag "+pressTag) {
		t.Fatalf("raw update = %v; want the trigger's refusal", err)
	}
	// b's tags and counts do not see a's documents.
	if list, _ := s.List(ctx, b); len(list) != 1 || list[0].Documents != 0 {
		t.Fatalf("b = %+v", list)
	}
	if list, _ := s.List(ctx, a); len(list) != 0 {
		t.Fatalf("a sees b's tags: %+v", list)
	}
}

// A document save that races a tag's deletion either lands first and has the
// tag removed, or waits and is refused: never a document holding a tag that is
// gone.
func TestPostgresTagDeleteRacesASave(t *testing.T) {
	ctx := context.Background()
	s, docs, pool := pgSetup(t)
	tenant := uuid.New()
	if _, err := s.Create(ctx, tenant, NewTag{Name: pressTag}); err != nil {
		t.Fatal(err)
	}
	id := pgDoc(t, docs, tenant, "x")
	// Hold the tag row locked as Delete does, then save the document.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", tenant.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `delete from resonans_app.tags where name = '`+pressTag+`'`); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		press := []string{pressTag}
		_, err := docs.Update(ctx, tenant, id, content.UpdateInput{Tags: &press})
		done <- err
	}()
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, content.ErrUnknownTag) {
		t.Fatalf("save after the delete committed = %v; want ErrUnknownTag", err)
	}
	if got := pgTags(t, docs, tenant, id); got != "" {
		t.Fatalf("document holds %q", got)
	}
}

// Files carry the project's tags in Postgres too (0042): the trigger refuses a
// tag the project does not have, renaming and deleting a tag reach files, and
// files are counted.
func TestPostgresFilesCarryProjectTags(t *testing.T) {
	ctx := context.Background()
	s, _, app := pgSetup(t)
	files := media.NewPostgresStore(app)
	tenant := uuid.New()
	for _, n := range []string{pressTag, liveTag} {
		if _, err := s.Create(ctx, tenant, NewTag{Name: n}); err != nil {
			t.Fatal(err)
		}
	}
	a, err := files.Create(ctx, tenant, media.Asset{Kind: media.KindFile, StorageKey: uuid.NewString(), Mime: "application/pdf", Filename: "x"})
	if err != nil {
		t.Fatal(err)
	}
	set := func(tags ...string) error {
		_, err := files.Update(ctx, tenant, a.ID, media.Patch{Tags: &tags})
		return err
	}
	var ute *media.UnknownTagError
	if err := set("nope"); !errors.As(err, &ute) || ute.Tag != "nope" || !errors.Is(err, media.ErrInvalid) {
		t.Fatalf("unknown tag = %v", err)
	}
	if err := set(pressTag, liveTag); err != nil {
		t.Fatal(err)
	}
	if err := set(pressTag, liveTag); err != nil {
		t.Fatalf("saving the same tags again: %v", err)
	}
	name := newsTag
	got, err := s.Update(ctx, tenant, pressTag, Patch{Name: &name})
	if err != nil || got.Files != 1 {
		t.Fatalf("rename = %+v, %v", got, err)
	}
	b, _ := files.Get(ctx, tenant, a.ID)
	if strings.Join(b.Tags, ",") != newsTag+","+liveTag {
		t.Fatalf("file tags after rename = %v; want "+newsTag+","+liveTag+" (order kept)", b.Tags)
	}
	if n, err := s.Delete(ctx, tenant, liveTag); err != nil || n != 1 {
		t.Fatalf("delete = %d, %v", n, err)
	}
	b, _ = files.Get(ctx, tenant, a.ID)
	if strings.Join(b.Tags, ",") != newsTag {
		t.Fatalf("file tags after delete = %v", b.Tags)
	}
}

// 0042 turns every tag a file already carries into a project tag, skips one
// outside the name shape without failing, and can run again. A file keeping a
// tag that could not become a project tag can still be saved.
func TestPostgresFileTagsBecomeProjectTags(t *testing.T) {
	ctx := context.Background()
	pool, dsn := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	tenant := uuid.New()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// A file from before 0042: its tags were never checked.
	exec(`alter table resonans_app.assets disable trigger assets_tags_known`)
	exec(`insert into resonans_app.assets (tenant_id, kind, storage_key, mime, size_bytes, filename, tags)
		values ($1, 'file', $2, 'application/pdf', 1, 'x', array['summer-2027', 'Bad Tag'])`, tenant, uuid.NewString())
	exec(`alter table resonans_app.assets enable trigger assets_tags_known`)
	sql, err := migrations.FS.ReadFile("0042-asset-tags-known.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(string(sql))
	exec(string(sql))

	app := testpg.AppPool(t, pool, dsn, "tags_it_app")
	s := &Service{Store: NewPostgresStore(app)}
	got, err := s.List(ctx, tenant)
	if err != nil || len(got) != 1 || got[0].Name != "summer-2027" || got[0].Label != "summer-2027" || got[0].Files != 1 {
		t.Fatalf("project tags after 0042 = %+v, %v", got, err)
	}
	files := media.NewPostgresStore(app)
	list, err := files.List(ctx, tenant, media.ListFilter{})
	if err != nil || len(list.Assets) != 1 {
		t.Fatalf("files = %+v, %v", list, err)
	}
	alt := "kept"
	if _, err := files.Update(ctx, tenant, list.Assets[0].ID, media.Patch{Alt: &alt}); err != nil {
		t.Fatalf("saving a file that keeps an old tag: %v", err)
	}
	keep := []string{"summer-2027"}
	if _, err := files.Update(ctx, tenant, list.Assets[0].ID, media.Patch{Tags: &keep}); err != nil {
		t.Fatalf("removing the old tag: %v", err)
	}
}

func TestPostgresTagsWriteActivity(t *testing.T) {
	s, docs, _, admin := pgSetupAdmin(t)
	activityContract(t, s, docs, func(project uuid.UUID) []activity.Row { return activitytest.Rows(t, admin, project) })
}

// The change and its entry are one transaction, both ways: a change that is
// rolled back leaves no entry, and a change whose entry cannot be written does
// not happen.
func TestPostgresTagAndEntryAreOneTransaction(t *testing.T) {
	ctx := context.Background()
	s, _, _, admin := pgSetupAdmin(t)
	project := uuid.New()
	exec := func(sql string) {
		t.Helper()
		if _, err := admin.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Create(ctx, project, NewTag{Name: pressTag, Label: pressLabel}); err != nil {
		t.Fatal(err)
	}
	name := liveTag
	changes := map[string]func() error{
		"create": func() error { _, err := s.Create(ctx, project, NewTag{Name: newsTag}); return err },
		"rename": func() error { _, err := s.Update(ctx, project, pressTag, Patch{Name: &name}); return err },
		"delete": func() error { _, err := s.Delete(ctx, project, pressTag); return err },
	}
	// A deferred trigger fails at the commit, after everything was written.
	exec(`create function resonans_app.fail_now() returns trigger language plpgsql as $$ begin raise exception 'stopped by the test'; end $$`)
	for on, timing := range map[string]string{"tags": "insert or update or delete", "activity": "insert"} {
		exec(`create constraint trigger stop after ` + timing + ` on resonans_app.` + on + ` deferrable initially deferred for each row execute function resonans_app.fail_now()`)
		for what, change := range changes {
			if err := change(); err == nil || !strings.Contains(err.Error(), "stopped by the test") {
				t.Errorf("%s with %s failing = %v", what, on, err)
			}
			if got := activitytest.Rows(t, admin, project); len(got) != 1 {
				t.Errorf("%s with %s failing left entries: %+v", what, on, got)
			}
			if list, err := s.List(ctx, project); err != nil || len(list) != 1 || list[0].Name != pressTag {
				t.Errorf("%s with %s failing left the tags %+v, %v", what, on, list, err)
			}
		}
		exec(`drop trigger stop on resonans_app.` + on)
	}
	// And at once, before the change is complete.
	exec(`create trigger stop before insert on resonans_app.activity for each row execute function resonans_app.fail_now()`)
	for what, change := range changes {
		if err := change(); err == nil {
			t.Errorf("%s happened without its entry", what)
		}
	}
	if list, err := s.List(ctx, project); err != nil || len(list) != 1 || list[0].Name != pressTag {
		t.Errorf("tags = %+v, %v", list, err)
	}
}
