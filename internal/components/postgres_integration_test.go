//go:build integration

// The component store against a real Postgres, as a role WITHOUT bypassrls:
// isolation between projects is the RLS policy alone, so a cell run as the
// migrator would measure the superuser rather than the policy.
package components_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/testpg"
)

type pg struct {
	svc      *components.Service
	store    *components.PostgresStore
	docs     *content.PostgresStore
	migrator *components.PostgresStore
	app      *pgxpool.Pool
	pool     *pgxpool.Pool // the migrator's, which row level security does not bind
}

func pgStores(t *testing.T) pg {
	t.Helper()
	ctx := context.Background()
	pool, scopedDSN := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	app := testpg.AppPool(t, pool, scopedDSN, "components_it_app")
	st := components.NewPostgresStore(app)
	return pg{
		svc:      &components.Service{Store: st},
		store:    st,
		docs:     content.NewPostgresStore(app),
		migrator: components.NewPostgresStore(pool),
		app:      app,
		pool:     pool,
	}
}

func field(name string, typ schema.FieldType) schema.Field {
	return schema.Field{Name: name, Type: typ}
}

func mustCreate(t *testing.T, s *components.Service, project uuid.UUID, name string, kind schema.Kind) schema.Component {
	t.Helper()
	c, err := s.Create(context.Background(), project, name, kind)
	if err != nil {
		t.Fatalf("Create(%s): %v", name, err)
	}
	return c
}

func mustAdd(t *testing.T, s *components.Service, project, id uuid.UUID, f schema.Field) schema.Component {
	t.Helper()
	c, err := s.AddField(context.Background(), project, id, components.FieldInput{Field: f})
	if err != nil {
		t.Fatalf("AddField(%s): %v", f.Name, err)
	}
	return c
}

func mustDoc(t *testing.T, docs *content.PostgresStore, project uuid.UUID, typ, slug, body string) content.Document {
	t.Helper()
	d, err := docs.Create(context.Background(), project, content.CreateInput{
		Type: typ, Slug: slug, Title: slug, Body: json.RawMessage(body),
	})
	if err != nil {
		t.Fatalf("Create document %s: %v", slug, err)
	}
	return d
}

func TestPostgresComponentsStayInTheirProject(t *testing.T) {
	ctx := context.Background()
	p := pgStores(t)
	a, b := uuid.New(), uuid.New()
	ca := mustCreate(t, p.svc, a, "hero", schema.KindNestable)
	mustCreate(t, p.svc, b, "article", schema.KindContentType)

	got, err := p.svc.List(ctx, a)
	if err != nil || len(got) != 1 || got[0].Name != "hero" {
		t.Fatalf("List(a) = %+v, %v; want only hero", got, err)
	}
	// Another project's component is not there, by id either.
	if _, err := p.svc.Get(ctx, b, ca.ID); !errors.Is(err, components.ErrNotFound) {
		t.Fatalf("Get(b, a's component) = %v; want ErrNotFound", err)
	}
	if err := p.svc.Delete(ctx, b, ca.ID); !errors.Is(err, components.ErrNotFound) {
		t.Fatalf("Delete(b, a's component) = %v; want ErrNotFound", err)
	}
	// The same name may exist in two projects.
	mustCreate(t, p.svc, b, "hero", schema.KindNestable)
	// The store puts no project in its queries: isolation is the policy. The
	// migrator bypasses it and sees all three rows from project a's
	// transaction, which is what makes the app role's single row meaningful.
	all, err := p.migrator.List(ctx, a)
	if err != nil || len(all) != 3 {
		t.Fatalf("migrator List(a) = %d, %v; want 3 (RLS bypassed)", len(all), err)
	}
}

func TestPostgresNamesAreUniqueIgnoringCase(t *testing.T) {
	p := pgStores(t)
	project := uuid.New()
	mustCreate(t, p.svc, project, "Release", schema.KindContentType)
	if _, err := p.svc.Create(context.Background(), project, "release", schema.KindNestable); !errors.Is(err, components.ErrNameTaken) {
		t.Fatalf("Create(release) = %v; want ErrNameTaken", err)
	}
}

func TestPostgresRenameRewritesEveryDocumentAtOnce(t *testing.T) {
	ctx := context.Background()
	p := pgStores(t)
	project := uuid.New()
	hero := mustCreate(t, p.svc, project, "hero", schema.KindNestable)
	hero = mustAdd(t, p.svc, project, hero.ID, field("heading", schema.TypeString))
	page := mustCreate(t, p.svc, project, "page", schema.KindContentType)
	page = mustAdd(t, p.svc, project, page.ID, schema.Field{Name: "body", Type: schema.TypeBlocks, Allow: []string{"hero"}})
	d := mustDoc(t, p.docs, project, "page", "home", `{"body":[{"_type":"hero","_key":"k1","heading":"Hi"}]}`)
	if _, err := p.docs.Publish(ctx, project, d.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	// Unpublished changes, kept apart from the live body (document_drafts).
	edited := json.RawMessage(`{"body":[{"_type":"hero","_key":"k1","heading":"Hello"}]}`)
	if _, err := p.docs.SaveDraft(ctx, project, d.ID, content.DraftInput{Body: &edited}); err != nil {
		t.Fatalf("SaveDraft: %v", err)
	}

	if _, err := p.svc.Rename(ctx, project, hero.ID, "banner", hero.Version); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	got, err := p.docs.Get(ctx, project, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got.Body), `"_type": "banner"`) && !strings.Contains(string(got.Body), `"_type":"banner"`) {
		t.Fatalf("draft body after rename = %s; want _type banner", got.Body)
	}
	// The published snapshot is rewritten in the same transaction.
	history, err := p.docs.History(ctx, project, d.ID, content.HistoryPage{Limit: content.MaxHistoryLimit})
	if err != nil || len(history) == 0 {
		t.Fatalf("history = %d, %v", len(history), err)
	}
	for _, e := range history {
		v, err := p.docs.VersionBody(ctx, project, d.ID, e.Version)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(v.Body), "hero") {
			t.Fatalf("version %d still names hero: %s", v.Version, v.Body)
		}
	}
	// And the draft, so publishing it does not bring "hero" back.
	dr, err := p.docs.Draft(ctx, project, d.ID)
	if err != nil || strings.Contains(string(dr.Body), "hero") {
		t.Fatalf("draft after rename = %s, %v", dr.Body, err)
	}
	// And the field that allowed it names the new name.
	page, err = p.svc.Get(ctx, project, page.ID)
	if err != nil || len(page.Fields) != 1 || page.Fields[0].Allow[0] != "banner" {
		t.Fatalf("page after rename = %+v, %v", page, err)
	}

	// Renaming a content type renames its documents' type, and the project's
	// settings that name it.
	if _, err := p.pool.Exec(ctx, `insert into resonans_app.tenant_settings (tenant_id, default_type) values ($1, 'page')`, project); err != nil {
		t.Fatal(err)
	}
	if _, err := p.svc.Rename(ctx, project, page.ID, "landing", page.Version); err != nil {
		t.Fatalf("Rename page: %v", err)
	}
	if got, err := p.docs.Get(ctx, project, d.ID); err != nil || got.Type != "landing" {
		t.Fatalf("document type = %q, %v; want landing", got.Type, err)
	}
	var typ string
	if err := p.pool.QueryRow(ctx, `select default_type from resonans_app.tenant_settings where tenant_id = $1`, project).Scan(&typ); err != nil || typ != "landing" {
		t.Fatalf("the project's default type = %q, %v; want landing", typ, err)
	}
}

// US-R154: a renamed navigation is a renamed global component, and its one
// document moves to the fixed slug of the new name, draft included, so the
// site finds it by the new name.
func TestPostgresRenamingAGlobalMovesItsDocument(t *testing.T) {
	ctx := context.Background()
	p := pgStores(t)
	project := uuid.New()
	nav := schema.NewNavigation("Header")
	header, err := p.svc.Create(ctx, project, nav.Name, nav.Kind, nav.Fields...)
	if err != nil {
		t.Fatal(err)
	}
	d := mustDoc(t, p.docs, project, "Header", "header", `{"items":[]}`)
	if _, err := p.docs.Publish(ctx, project, d.ID); err != nil {
		t.Fatal(err)
	}
	edited := json.RawMessage(`{"items":[]}`)
	if _, err := p.docs.SaveDraft(ctx, project, d.ID, content.DraftInput{Body: &edited}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.svc.Rename(ctx, project, header.ID, "Top", 0); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	liveName := func(want string) {
		t.Helper()
		if c, err := p.svc.Get(ctx, project, header.ID); err != nil || c.LiveName != want {
			t.Fatalf("live name = %q, %v; want %q", c.LiveName, err, want)
		}
	}
	liveName("Header")
	live, err := p.docs.GetPublished(ctx, project, "Top", "top")
	if err != nil || live.ID != d.ID {
		t.Fatalf("published under the new name = %+v, %v", live, err)
	}
	dr, err := p.docs.Draft(ctx, project, d.ID)
	if err != nil || dr.Slug != "top" || dr.Type != "Top" {
		t.Fatalf("draft after rename = %+v, %v", dr, err)
	}
	if _, err := p.docs.GetPublished(ctx, project, "Header", "header"); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("old name still answers: %v", err)
	}

	// The site is told the old name until the next publish. A second rename
	// keeps the name the site knows, and going back to it clears it.
	rename := func(to string) {
		t.Helper()
		if _, err := p.svc.Rename(ctx, project, header.ID, to, 0); err != nil {
			t.Fatalf("Rename to %s: %v", to, err)
		}
	}
	rename("Main-menu")
	liveName("Header")
	rename("Header")
	liveName("")
	rename("Top")
	if _, err := p.docs.PublishDraft(ctx, project, d.ID, nil, content.ActionPublished); err != nil {
		t.Fatal(err)
	}
	liveName("")
	// Also when the name is all there is to publish.
	rename("Bottom")
	liveName("Top")
	if _, err := p.docs.PublishDraft(ctx, project, d.ID, nil, content.ActionPublished); err != nil {
		t.Fatalf("publish of a name = %v", err)
	}
	liveName("")
}

func TestPostgresFieldRenameMovesValues(t *testing.T) {
	ctx := context.Background()
	p := pgStores(t)
	project := uuid.New()
	post := mustCreate(t, p.svc, project, "post", schema.KindContentType)
	post = mustAdd(t, p.svc, project, post.ID, field("subtitle", schema.TypeString))
	d := mustDoc(t, p.docs, project, "post", "a", `{"subtitle":"kept"}`)
	if _, err := p.docs.PublishDraft(ctx, project, d.ID, nil, content.ActionPublished); err != nil {
		t.Fatal(err)
	}
	waiting := json.RawMessage(`{"subtitle":"waiting"}`)
	if _, err := p.docs.SaveDraft(ctx, project, d.ID, content.DraftInput{Body: &waiting}); err != nil {
		t.Fatal(err)
	}

	in := components.SaveInput{Version: post.Version, Fields: []components.FieldInput{
		{Field: field("lead", schema.TypeString), RenamedFrom: "subtitle"},
	}}
	if _, err := p.svc.Save(ctx, project, post.ID, in); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, _ := p.docs.Get(ctx, project, d.ID)
	var body map[string]any
	_ = json.Unmarshal(got.Body, &body)
	if body["lead"] != "kept" || body["subtitle"] != nil {
		t.Fatalf("body after field rename = %s", got.Body)
	}
	// So do the draft and every version in the history: one that is restored
	// has its value under the name the field has now.
	draft, err := p.docs.GetDraft(ctx, project, d.ID)
	if err != nil || !strings.Contains(string(draft.Body), `"lead"`) || strings.Contains(string(draft.Body), "subtitle") {
		t.Errorf("draft after field rename = %s, %v", draft.Body, err)
	}
	versions, err := p.docs.History(ctx, project, d.ID, content.HistoryPage{})
	if err != nil || len(versions) < 3 {
		t.Fatalf("history = %d versions, %v; want created, published and changed", len(versions), err)
	}
	for _, v := range versions {
		old, err := p.docs.VersionBody(ctx, project, d.ID, v.Version)
		if err != nil || !strings.Contains(string(old.Body), `"lead"`) || strings.Contains(string(old.Body), "subtitle") {
			t.Errorf("version %d after field rename = %s, %v", v.Version, old.Body, err)
		}
	}
	// A stale version is refused.
	if _, err := p.svc.Save(ctx, project, post.ID, in); !errors.Is(err, components.ErrStale) {
		t.Fatalf("stale Save = %v; want ErrStale", err)
	}
}

func TestPostgresDeleteIsRefusedWhileUsed(t *testing.T) {
	ctx := context.Background()
	p := pgStores(t)
	project := uuid.New()
	post := mustCreate(t, p.svc, project, "post", schema.KindContentType)
	d := mustDoc(t, p.docs, project, "post", "a", `{}`)
	err := p.svc.Delete(ctx, project, post.ID)
	var inUse *components.InUseError
	if !errors.As(err, &inUse) || inUse.Usage.Documents != 1 {
		t.Fatalf("Delete in use = %v; want InUseError with 1 document", err)
	}
	// A document in the bin still counts: restoring it must find its type.
	if _, err := p.docs.SoftDelete(ctx, project, d.ID); err != nil {
		t.Fatal(err)
	}
	if err := p.svc.Delete(ctx, project, post.ID); !errors.As(err, &inUse) {
		t.Fatalf("Delete with a binned document = %v; want InUseError", err)
	}
	unused := mustCreate(t, p.svc, project, "unused", schema.KindNestable)
	if err := p.svc.Delete(ctx, project, unused.ID); err != nil {
		t.Fatalf("Delete unused: %v", err)
	}
}

func TestPostgresRemovedFieldKeepsValuesAndRestores(t *testing.T) {
	ctx := context.Background()
	p := pgStores(t)
	project := uuid.New()
	post := mustCreate(t, p.svc, project, "post", schema.KindContentType)
	post = mustAdd(t, p.svc, project, post.ID, field("genre", schema.TypeString))
	d := mustDoc(t, p.docs, project, "post", "a", `{"genre":"jazz"}`)

	_, held, err := p.svc.RemoveField(ctx, project, post.ID, "genre", 0)
	if err != nil || held != 1 {
		t.Fatalf("RemoveField = %d, %v; want 1 document holding a value", held, err)
	}
	if got, _ := p.docs.Get(ctx, project, d.ID); !strings.Contains(string(got.Body), "jazz") {
		t.Fatalf("value gone after remove: %s", got.Body)
	}
	c, err := p.svc.RestoreField(ctx, project, post.ID, "genre", 0)
	if err != nil || len(c.ActiveFields()) != 1 {
		t.Fatalf("RestoreField = %+v, %v", c, err)
	}
}

func TestPostgresRegistriesServeTheStoredModel(t *testing.T) {
	ctx := context.Background()
	p := pgStores(t)
	project := uuid.New()
	post := mustCreate(t, p.svc, project, "post", schema.KindContentType)
	mustAdd(t, p.svc, project, post.ID, field("title2", schema.TypeString))
	regs := &components.Registries{Store: p.store}
	r, err := regs.Registry(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if dt, ok := r.DocType("post"); !ok || len(dt.Fields) != 1 {
		t.Fatalf("DocType(post) = %+v, %v", dt, ok)
	}
	other, err := regs.Registry(ctx, uuid.New())
	if err != nil || len(other.DocTypes()) != 0 {
		t.Fatalf("an empty project's registry = %d types, %v", len(other.DocTypes()), err)
	}
}

// US-R207: usage is counted within the project. The same component names and
// a document using one of them in another project change nothing here.
func TestPostgresUsageStaysInItsProject(t *testing.T) {
	ctx := context.Background()
	p := pgStores(t)
	a, b := uuid.New(), uuid.New()
	for _, project := range []uuid.UUID{a, b} {
		mustCreate(t, p.svc, project, "quote", schema.KindNestable)
		mustCreate(t, p.svc, project, "page", schema.KindContentType)
	}
	mustDoc(t, p.docs, b, "page", "home", `{"body":[{"_type":"quote"}]}`)
	for project, unused := range map[uuid.UUID]bool{a: true, b: false} {
		got, err := p.svc.ListWithUsage(ctx, project)
		if err != nil || len(got) != 2 {
			t.Fatalf("ListWithUsage = %+v, %v", got, err)
		}
		for _, c := range got {
			if c.Usage.Unused != unused {
				t.Errorf("%s unused = %v, want %v", c.Name, c.Usage.Unused, unused)
			}
		}
	}
}

// US-R242: a duplicated field is a new field. No document gets a value in it.
func TestPostgresDuplicatedFieldIsEmpty(t *testing.T) {
	ctx := context.Background()
	p := pgStores(t)
	project := uuid.New()
	c := mustCreate(t, p.svc, project, "release", schema.KindContentType)
	front := field("coverFront", schema.TypeString)
	front.Group, front.Width = "SEO", schema.WidthHalf
	c = mustAdd(t, p.svc, project, c.ID, front)
	d := mustDoc(t, p.docs, project, "release", "a", `{"coverFront":"kept"}`)

	back := front
	back.Name = "coverBack"
	if _, err := p.svc.Save(ctx, project, c.ID, components.SaveInput{Version: c.Version, Fields: []components.FieldInput{{Field: front}, {Field: back}}}); err != nil {
		t.Fatal(err)
	}
	saved, err := p.svc.Get(ctx, project, c.ID)
	if err != nil || len(saved.Fields) != 2 || saved.Fields[1].Name != "coverBack" || saved.Fields[1].Group != "SEO" || saved.Fields[1].Width != schema.WidthHalf {
		t.Fatalf("saved = %+v, %v", saved.Fields, err)
	}
	got, _ := p.docs.Get(ctx, project, d.ID)
	var body map[string]any
	_ = json.Unmarshal(got.Body, &body)
	if len(body) != 1 || body["coverFront"] != "kept" {
		t.Fatalf("body after duplicating a field = %s", got.Body)
	}
}

// US-R207: the database counts what the rules say: the bin and unpublished
// drafts count, the history does not, a document counts once however often it
// holds a component, and a "_type" on the document itself is not a component
// inside it.
func TestPostgresUsageCounts(t *testing.T) {
	ctx := context.Background()
	p := pgStores(t)
	project := uuid.New()
	for name, kind := range map[string]schema.Kind{
		"quote": schema.KindNestable, "card": schema.KindNestable, "gone": schema.KindNestable, "odd": schema.KindNestable,
		"band": schema.KindUniversal, "page": schema.KindContentType,
	} {
		mustCreate(t, p.svc, project, name, kind)
	}
	home := mustDoc(t, p.docs, project, "page", "home", `{"body":[{"_type":"gone"}]}`)
	bodies := func(raw string) content.UpdateInput {
		b := json.RawMessage(raw)
		return content.UpdateInput{Body: &b}
	}
	if _, err := p.docs.Update(ctx, project, home.ID, bodies(`{"_type":"odd","body":[{"_type":"quote","in":{"_type":"card"}},{"_type":"quote"},{"_type":7}]}`)); err != nil {
		t.Fatal(err)
	}
	mustDoc(t, p.docs, project, "band", "a", `{"with":{"_type":"band"}}`)
	bin := mustDoc(t, p.docs, project, "page", "bin", `{"lead":{"_type":"band"}}`)
	if _, err := p.docs.SoftDelete(ctx, project, bin.ID); err != nil {
		t.Fatal(err)
	}
	// A published page whose draft alone holds a card.
	live := mustDoc(t, p.docs, project, "page", "live", `{}`)
	if _, err := p.docs.Publish(ctx, project, live.ID); err != nil {
		t.Fatal(err)
	}
	draft := json.RawMessage(`{"body":[{"_type":"card"}]}`)
	if _, err := p.docs.SaveDraft(ctx, project, live.ID, content.DraftInput{Body: &draft}); err != nil {
		t.Fatal(err)
	}

	got, err := p.svc.ListWithUsage(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"quote": 1, "card": 2, "gone": 0, "odd": 0, "band": 2, "page": 3}
	for _, c := range got {
		if c.Usage.Documents != want[c.Name] {
			t.Errorf("%s is in %d documents, want %d", c.Name, c.Usage.Documents, want[c.Name])
		}
	}
	if len(got) != len(want) {
		t.Errorf("listed %d components, want %d", len(got), len(want))
	}
}

// The list a default is taken from is read from the same database, and a stored
// default, which jsonb writes with other spaces, is not a changed one.
func TestPostgresADefaultMustBeInItsList(t *testing.T) {
	ctx := context.Background()
	p := pgStores(t)
	project := uuid.New()
	store := lists.NewPostgresStore(p.app)
	in, out := testfake.Tag(4), testfake.Tag(6)
	if _, err := store.Create(ctx, project, lists.NewList{Name: "genres", Label: "Genres"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddEntries(ctx, project, "genres", []lists.Entry{{Value: in, Names: map[string]string{}}, {Value: out, Names: map[string]string{}}}); err != nil {
		t.Fatal(err)
	}
	genres := func(values ...string) schema.Field {
		raw, err := json.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		return schema.Field{Name: "genres", Type: schema.TypeEnum, List: "genres", Multiple: true, Default: raw}
	}
	c := mustCreate(t, p.svc, project, "album", schema.KindContentType)
	c = mustAdd(t, p.svc, project, c.ID, genres(in, out))
	if err := store.DeleteEntry(ctx, project, "genres", out); err != nil {
		t.Fatal(err)
	}
	c = mustAdd(t, p.svc, project, c.ID, field("note", schema.TypeString))

	_, err := p.svc.Save(ctx, project, c.ID, components.SaveInput{Version: c.Version, Fields: []components.FieldInput{
		{Field: genres(out)}, {Field: field("note", schema.TypeString)},
	}})
	var se *schema.SettingsError
	if !errors.As(err, &se) || se.Problems[0].Field != "genres" || se.Problems[0].Setting != "default" {
		t.Fatalf("a changed default that is not in the list = %v", err)
	}
}

// removals is an outbox that keeps what a removed navigation reported, or
// fails.
type removals struct {
	events []content.Event
	fail   error
}

func (o *removals) Record(_ context.Context, _ pgx.Tx, ev content.Event) error {
	o.events = append(o.events, ev)
	return o.fail
}

// US-R153: a removed navigation takes its document, draft, history and planned
// publish with it, in one transaction, and only its own project's.
func TestPostgresRemoveNavigation(t *testing.T) {
	ctx := context.Background()
	p := pgStores(t)
	out := &removals{}
	p.store.SetOutbox(out)
	project, other := uuid.New(), uuid.New()
	add := func(project uuid.UUID, name string, published bool) (schema.Component, content.Document) {
		t.Helper()
		nav := schema.NewNavigation(name)
		c, err := p.svc.Create(ctx, project, nav.Name, nav.Kind, nav.Fields...)
		if err != nil {
			t.Fatal(err)
		}
		d := mustDoc(t, p.docs, project, name, schema.SingletonSlug(name), `{"items":[]}`)
		if published {
			if _, err := p.docs.Publish(ctx, project, d.ID); err != nil {
				t.Fatal(err)
			}
			edited := json.RawMessage(`{"items":[{"_key":"a","label":"` + testfake.Venue(0).Name + `","link":{"kind":"url","target":"https://example.test/"}}]}`)
			if _, err := p.docs.SaveDraft(ctx, project, d.ID, content.DraftInput{Body: &edited}); err != nil {
				t.Fatal(err)
			}
			if _, err := p.docs.SetSchedule(ctx, project, d.ID, time.Now().Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
		}
		return c, d
	}
	left := func(id uuid.UUID) int {
		t.Helper()
		var n int
		if err := p.pool.QueryRow(ctx, `select (select count(*) from resonans_app.documents where id = $1)
			+ (select count(*) from resonans_app.document_drafts where document_id = $1)
			+ (select count(*) from resonans_app.document_versions where document_id = $1)
			+ (select count(*) from resonans_app.document_schedules where document_id = $1)`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	header, doc := add(project, "Header", true)
	_, theirs := add(other, "Header", true)
	before := left(doc.ID)
	if before < 5 {
		t.Fatalf("control: the menu has %d rows, want a document, a draft, versions and a planned publish", before)
	}

	// Another project cannot, and a failure takes nothing.
	if err := p.svc.RemoveNavigation(ctx, other, header.ID); !errors.Is(err, components.ErrNotFound) {
		t.Fatalf("remove by another project = %v", err)
	}
	out.fail = errors.New("outbox down")
	if err := p.svc.RemoveNavigation(ctx, project, header.ID); !errors.Is(err, out.fail) {
		t.Fatalf("remove with a failing outbox = %v", err)
	}
	if _, err := p.svc.Get(ctx, project, header.ID); err != nil || left(doc.ID) != before {
		t.Fatalf("a failed removal took something: %v, %d of %d rows left", err, left(doc.ID), before)
	}

	out.fail, out.events = nil, nil
	if err := p.svc.RemoveNavigation(ctx, project, header.ID); err != nil {
		t.Fatal(err)
	}
	if n := left(doc.ID); n != 0 {
		t.Errorf("%d rows of the menu are left", n)
	}
	if len(out.events) != 1 || out.events[0].Type != content.EventDeleted || out.events[0].DocumentID != doc.ID || out.events[0].TenantID != project {
		t.Errorf("reported %+v, want one deleted", out.events)
	}
	if left(theirs.ID) != before {
		t.Error("the other project's menu was touched")
	}

	// In the bin, or never published: gone, and nothing to tell.
	out.events = nil
	footer, binned := add(project, "Footer", true)
	if _, err := p.docs.SoftDelete(ctx, project, binned.ID); err != nil {
		t.Fatal(err)
	}
	sidebar, draft := add(project, "Sidebar", false)
	for _, c := range []schema.Component{footer, sidebar} {
		if err := p.svc.RemoveNavigation(ctx, project, c.ID); err != nil {
			t.Fatalf("remove %s: %v", c.Name, err)
		}
	}
	if left(binned.ID)+left(draft.ID) != 0 || len(out.events) != 0 {
		t.Errorf("left %d and %d rows, reported %+v", left(binned.ID), left(draft.ID), out.events)
	}
}
