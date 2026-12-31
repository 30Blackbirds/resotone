package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/comments"
	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/tags"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/users"
	"github.com/30blackbirds/resotone/internal/webhooks"
)

// What Activity shows over the whole story is tested in internal/app, on both
// stores. Here is what one request answers.

type activityEnv struct {
	*testing.T
	deps Deps
	docs *countedDocs
	log  *activity.MemoryStore
	conf *settings.MemoryStore
	tid  uuid.UUID
}

// countedDocs counts how often the tree is read.
type countedDocs struct {
	*content.MemoryStore
	trees int
}

func (c *countedDocs) Tree(ctx context.Context, tid uuid.UUID, f content.TreeFilter) ([]content.TreeItem, error) {
	c.trees++
	return c.MemoryStore.Tree(ctx, tid, f)
}

func newActivityEnv(t *testing.T) *activityEnv {
	docs := content.NewMemoryStore()
	comps := components.NewMemoryStore(docs)
	registries := &components.Registries{Store: comps}
	e := &activityEnv{
		T: t, docs: &countedDocs{MemoryStore: docs}, log: activity.NewMemoryStore(), conf: settings.NewMemoryStore(), tid: uuid.MustParse(tenantA),
	}
	e.deps = Deps{
		Store: e.docs, Schemas: registries, Components: &components.Service{Store: comps, Changed: registries.Invalidate},
		Media:    media.NewService(media.NewMemoryStore(), media.NewMemoryBackend(), media.NewURLBuilder("https://cdn.example.com")),
		Lists:    &lists.Service{Store: lists.NewMemoryStore()},
		Tags:     &tags.Service{Store: tags.NewMemoryStore(nil)},
		Keys:     users.NewMemoryStore(),
		Webhooks: webhooks.NewService(webhooks.NewMemoryStore(), nil),
		Settings: e.conf, Activity: e.log, ActivityDays: 90, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		UserAdmin: someUsers{list: []users.User{{ID: admin, DisplayName: adminPerson.Name, Status: "active", Role: "admin"}}},
	}
	return e
}

func (e *activityEnv) get(actor auth.Actor, path string) *httptest.ResponseRecorder {
	d := e.deps
	d.Verifier = fixedVerifier{actor}
	r := httptest.NewRequest(http.MethodGet, "/api/v1/activity"+path, nil)
	r.Header.Set("Authorization", "Bearer x")
	w := httptest.NewRecorder()
	NewRouter(d).ServeHTTP(w, r)
	return w
}

var anAdmin = auth.Actor{Sub: "s", Tenant: tenantA, Role: auth.RoleAdmin, UserID: admin}

func (e *activityEnv) feed(query string) activity.Answer {
	e.Helper()
	w := e.get(anAdmin, "?"+query)
	wantStatus(e.T, w, http.StatusOK, query)
	return decodeAs[activity.Answer](e.T, w)
}

func (e *activityEnv) page(typ, slug string) content.Document {
	e.Helper()
	d, err := e.docs.Create(context.Background(), e.tid, content.CreateInput{Type: typ, Slug: slug, Title: testfake.Album(0).Title, Body: json.RawMessage(`{}`)})
	if err != nil {
		e.Fatal(err)
	}
	return d
}

// Every type of target is looked up, once, however many rows there are.
func TestActivityKnowsWhatStillExists(t *testing.T) {
	e, ctx := newActivityEnv(t), auth.WithActor(context.Background(), anAdmin)
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	component, err := e.deps.Components.Create(ctx, e.tid, "page", schema.KindContentType)
	ok(err)
	folder, err := e.docs.CreateFolder(ctx, e.tid, "Tours", nil)
	ok(err)
	files := media.NewMemoryStore()
	e.deps.Media = media.NewService(files, media.NewMemoryBackend(), media.NewURLBuilder("https://cdn.example.com"))
	asset, err := files.Create(ctx, e.tid, media.Asset{Kind: media.KindImage, Filename: "a.png", Mime: "image/png"})
	ok(err)
	mediaFolder, err := files.CreateFolder(ctx, e.tid, "Covers")
	ok(err)
	list, err := e.deps.Lists.Store.Create(ctx, e.tid, lists.NewList{Name: "genres"})
	ok(err)
	tag, err := e.deps.Tags.Create(ctx, e.tid, tags.NewTag{Name: pressTag})
	ok(err)
	key, _, err := e.deps.Keys.CreateKey(ctx, e.tid, users.NewAPIKey{Name: "site", Role: auth.RoleViewer})
	ok(err)
	revoked, _, err := e.deps.Keys.CreateKey(ctx, e.tid, users.NewAPIKey{Name: "old", Role: auth.RoleViewer})
	ok(err)
	_, err = e.deps.Keys.RevokeKey(ctx, e.tid, revoked.ID)
	ok(err)
	page := e.page("page", "home")
	hooks := webhooks.NewMemoryStore()
	e.deps.Webhooks = webhooks.NewService(hooks, nil)
	hook, err := hooks.Insert(ctx, webhooks.Target{ID: uuid.New(), TenantID: e.tid, Name: "site", URL: "https://hooks.example.com/build", BodyMode: webhooks.BodyEmpty})
	ok(err)

	subtypes := map[uuid.UUID]string{page.ID: "page", hook.ID: webhooks.BodyEmpty}
	names := map[uuid.UUID]string{component.ID: "page", list.ID: "genres", tag.ID: pressTag}
	none := activity.None{}
	at := func(id uuid.UUID) []activity.Entry {
		return []activity.Entry{
			activity.DocumentPublished.In(e.tid, id, "then", none), activity.FolderCreated.In(e.tid, id, "then", none),
			activity.MediaUploaded.In(e.tid, id, activity.File{Type: "image"}), activity.MediaFolderCreated.In(e.tid, id, "then", none),
			activity.ComponentCreated.In(e.tid, id, "then", none), activity.GlobalPublished.In(e.tid, id, "then", none),
			activity.ListCreated.In(e.tid, id, "then", none), activity.TagCreated.In(e.tid, id, "then", none),
			activity.APIKeyCreated.In(e.tid, id, "then", none), activity.WebhookCreated.In(e.tid, id, "then", none),
			activity.MemberInvited.In(e.tid, id, activity.Role{Role: "editor"}), activity.MemberAdded.In(e.tid, id, activity.Role{Role: "editor"}),
		}
	}
	for id, types := range map[uuid.UUID]string{
		page.ID: "document", folder.ID: "folder", asset.ID: "asset", mediaFolder.ID: "media_folder", component.ID: "component global",
		list.ID: "list", tag.ID: "tag", key.ID: "api_key", revoked.ID: "", hook.ID: "webhook", admin: "person", uuid.New(): "",
	} {
		e.log.Record(ctx, at(id)...)
		for _, row := range e.feed("").Entries[:12] {
			want := strings.Contains(" "+types+" ", " "+row.Target.Type+" ")
			if row.Target.ID != id || row.Target.Exists != want || (want && (row.Target.Name != names[id] || row.Target.Subtype != subtypes[id])) {
				t.Errorf("%s: %+v, want it to exist: %t", row.Action, row.Target, want)
			}
		}
	}
	e.log.Record(ctx, activity.ProjectUpdated.In(e.tid, e.tid, "then", activity.Changed{}))
	if row := e.feed("").Entries[0]; !row.Target.Exists {
		t.Errorf("the project = %+v", row.Target)
	}

	for range 40 {
		e.log.Record(ctx, activity.DocumentPublished.In(e.tid, e.page("page", uuid.NewString()).ID, "then", none))
	}
	e.docs.trees = 0
	if n := len(e.feed("kind=pages").Entries); n < 40 || e.docs.trees != 1 {
		t.Errorf("%d rows took %d reads of the pages, want 1", n, e.docs.trees)
	}
}

func TestActivityDaysAreTheProjects(t *testing.T) {
	e := newActivityEnv(t)
	if err := e.conf.SetTimeZone(context.Background(), e.tid, "Pacific/Kiritimati"); err != nil {
		t.Fatal(err)
	}
	zone, err := time.LoadLocation("Pacific/Kiritimati")
	if err != nil {
		t.Fatal(err)
	}
	type summary struct {
		TimeZone  string
		Publishes publishes
	}
	read := func() summary {
		t.Helper()
		w := e.get(anAdmin, "/summary")
		wantStatus(t, w, http.StatusOK, "summary")
		return decodeAs[summary](t, w)
	}
	s := read()
	today := time.Now().In(zone)
	if n := len(s.Publishes.Days); s.TimeZone != zone.String() || n != 28 || s.Publishes.Days[27].Date != today.Format(time.DateOnly) || s.Publishes.Days[0].Date != today.AddDate(0, 0, -27).Format(time.DateOnly) {
		t.Errorf("summary = %+v", s)
	}
	if a := e.feed(""); a.TimeZone != zone.String() || a.DaysKept != 90 {
		t.Errorf("feed = %+v", a)
	}
	// Eight weeks are compared, so an installation that keeps fewer compares
	// nothing.
	for days, compares := range map[int]bool{0: true, 55: false, 56: true} {
		e.deps.ActivityDays = days
		if s := read(); (s.Publishes.Before != nil) != compares {
			t.Errorf("%d days kept: before = %v", days, s.Publishes.Before)
		}
		if a := e.feed(""); a.DaysKept != days {
			t.Errorf("days kept = %d, want %d", a.DaysKept, days)
		}
	}
}

// Global settings are in neither the page tree nor what counts its pages.
func TestActivityCountsPagesAsTheTreeDoes(t *testing.T) {
	e, ctx := newActivityEnv(t), context.Background()
	for name, kind := range map[string]schema.Kind{"page": schema.KindContentType, "General": schema.KindGlobal} {
		if _, err := e.deps.Components.Create(ctx, e.tid, name, kind); err != nil {
			t.Fatal(err)
		}
	}
	title := testfake.Album(1).Title
	for _, d := range []content.Document{e.page("page", "home"), e.page("General", "general")} {
		if _, err := e.docs.Publish(ctx, e.tid, d.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := e.docs.SaveDraft(ctx, e.tid, d.ID, content.DraftInput{Title: &title}); err != nil {
			t.Fatal(err)
		}
	}
	w := e.get(anAdmin, "/summary")
	wantStatus(t, w, http.StatusOK, "summary")
	if got := decodeAs[struct{ Counts projectCounts }](t, w).Counts; got != (projectCounts{Documents: 1, Components: 2, Members: 1}) {
		t.Errorf("counts = %+v", got)
	}
	e.deps.Comments = comments.NewMemoryStore(e.docs.Binned)
	w = e.get(anAdmin, "/waiting")
	wantStatus(t, w, http.StatusOK, "waiting")
	changed := decodeAs[waitingAnswer](t, w)
	if changed.Changed.Count != 1 || changed.Changed.Document.Title != title {
		t.Errorf("changed = %+v", changed.Changed)
	}
}

// A store that fails is a 500, never a feed with a part missing.
func TestActivityWhenAStoreFails(t *testing.T) {
	id := uuid.New()
	entries := map[string]activity.Entry{
		"media": activity.MediaUploaded.In(uuid.MustParse(tenantA), id, activity.File{}), "lists": activity.ListCreated.In(uuid.MustParse(tenantA), id, "", activity.None{}),
		"components": activity.ComponentCreated.In(uuid.MustParse(tenantA), id, "", activity.None{}), "keys": activity.APIKeyCreated.In(uuid.MustParse(tenantA), id, "", activity.None{}),
		"webhooks": activity.WebhookCreated.In(uuid.MustParse(tenantA), id, "", activity.None{}),
	}
	for name, c := range map[string]struct {
		paths string
		fail  func(*Deps)
	}{
		"media": {" /summary", func(d *Deps) {
			d.Media = media.NewService(failingMedia{}, nil, media.NewURLBuilder("https://cdn.test"))
		}},
		"lists":      {" /summary", func(d *Deps) { d.Lists = &lists.Service{Store: failingLists{}} }},
		"components": {" /summary", func(d *Deps) { d.Components = &components.Service{Store: failingComponents{}} }},
		"keys":       {"", func(d *Deps) { d.Keys = failingKeys{} }},
		"webhooks":   {"", func(d *Deps) { d.Webhooks = webhooks.NewService(failingWebhooks{}, nil) }},
		"activity":   {" /summary", func(d *Deps) { d.Activity = failingActivity{} }},
		"settings":   {" /summary", func(d *Deps) { d.Settings = failingSettings{} }},
		"people":     {" /summary", func(d *Deps) { d.UserAdmin = failingUsers{} }},
	} {
		e := newActivityEnv(t)
		if entry, ok := entries[name]; ok {
			e.log.Record(context.Background(), entry)
		}
		c.fail(&e.deps)
		for _, path := range strings.Split(c.paths, " ") {
			if w := e.get(anAdmin, path); w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), errStoreDown.Error()) {
				t.Errorf("%s fails: %q = %d %s", name, path, w.Code, w.Body)
			}
		}
	}
	e := newActivityEnv(t)
	e.deps.Activity = nil
	for _, path := range []string{"", "/summary"} {
		if w := e.get(anAdmin, path); w.Code != http.StatusNotImplemented {
			t.Errorf("without a store, %q = %d", path, w.Code)
		}
	}
}

type failingActivity struct{ activity.Store }

func (failingActivity) ReadProject(context.Context, activity.Query) (activity.Page, error) {
	return activity.Page{}, errStoreDown
}

func (failingActivity) Publishes(context.Context, uuid.UUID, []time.Time) ([]int, error) {
	return nil, errStoreDown
}
