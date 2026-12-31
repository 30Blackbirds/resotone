//go:build integration

package duplicate

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/jobs"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/testpg"
)

// rig is a copy as the server does it: started by a person through the
// organisations' store, done by the runner, on a role without bypassrls. The
// migrator arranges rows and looks at them.
type rig struct {
	t      *testing.T
	ctx    context.Context
	admin  *pgxpool.Pool
	files  *media.MemoryBackend
	copier *Copier
	own    *orgs.Store
	runner *jobs.Runner
	log    bytes.Buffer
	org    uuid.UUID
	ada    uuid.UUID
	slug   string // the address of the next copy
}

func newRig(t *testing.T) *rig {
	t.Helper()
	admin, dsn := testpg.PoolDSN(t)
	r := &rig{t: t, ctx: context.Background(), admin: admin, files: media.NewMemoryBackend(), slug: "copy"}
	if _, err := persistence.Migrate(r.ctx, admin); err != nil {
		t.Fatal(err)
	}
	pool := testpg.AppPool(t, admin, dsn, "duplicate_it_app")
	log := slog.New(slog.NewTextHandler(&r.log, nil))
	store := jobs.NewStore(pool)
	r.copier = &Copier{Pool: pool, Jobs: store, Files: r.files, Model: Model{components.NewPostgresStore(pool), lists.NewPostgresStore(pool)}, Log: log}
	r.own = orgs.NewStore(pool)
	r.own.Jobs, r.own.CopyContent = store, true
	r.runner = &jobs.Runner{Store: store, Log: log, Handlers: map[jobs.Kind]jobs.Handler{
		jobs.KindCopy: {Run: r.copier.Run, Finish: r.own.FinishCopy, Undo: r.own.UndoCopy},
	}}
	o, p := testfake.Organisation(0), testfake.Person(0)
	r.scan(&r.org, `insert into resonans_app.organisations (name, slug) values ($1, $2) returning id`, o.Name, o.Slug)
	r.scan(&r.ada, `insert into resonans_app.people (issuer, sub, display_name, email) values ('https://idp.test', 'ada', $1, $2) returning id`, p.Name, p.Email)
	r.exec(`insert into resonans_app.org_members (org_id, person_id, role) values ($1, $2, 'owner')`, r.org, r.ada)
	return r
}

func (r *rig) scan(dst any, q string, args ...any) {
	r.t.Helper()
	if err := r.admin.QueryRow(r.ctx, q, args...).Scan(dst); err != nil {
		r.t.Fatalf("%s: %v", q, err)
	}
}

func (r *rig) exec(q string, args ...any) {
	r.t.Helper()
	if _, err := r.admin.Exec(r.ctx, q, args...); err != nil {
		r.t.Fatalf("%s: %v", q, err)
	}
}

func (r *rig) count(from string, args ...any) (n int) {
	r.t.Helper()
	r.scan(&n, `select count(*) from resonans_app.`+from, args...)
	return n
}

func (r *rig) text(q string, args ...any) (s string) {
	r.t.Helper()
	r.scan(&s, `select coalesce((`+q+`)::text, 'null')`, args...)
	return s
}

func (r *rig) project(slug string) uuid.UUID {
	r.t.Helper()
	var id uuid.UUID
	r.scan(&id, `insert into resonans_app.projects (id, org_id, name, slug) values (gen_random_uuid(), $1, $2, $3) returning id`, r.org, testfake.Band(0).Name, slug)
	return id
}

func (r *rig) asset(p uuid.UUID, name string, folder *uuid.UUID, data []byte) (id uuid.UUID, key string) {
	r.t.Helper()
	id, key = uuid.New(), p.String()+"/"+uuid.NewString()+"-"+name
	r.exec(`insert into resonans_app.assets (id, tenant_id, folder_id, kind, storage_key, filename, mime, size_bytes, alt, tags)
		values ($1, $2, $3, 'image', $4, $5, 'image/png', $6, 'alt text', (select coalesce(array_agg(name), '{}') from resonans_app.tags where tenant_id = $2))`,
		id, p, folder, key, name, len(data))
	if data != nil {
		if err := r.files.Put(r.ctx, key, "image/png", data); err != nil {
			r.t.Fatal(err)
		}
	}
	return id, key
}

func (r *rig) document(p uuid.UUID, typ, slug, body string) uuid.UUID {
	r.t.Helper()
	var id uuid.UUID
	r.scan(&id, `insert into resonans_app.documents (tenant_id, type, slug, title, body, status, version, published_at) values ($1, $2, $3, $3, $4, 'published', 3, now()) returning id`,
		p, typ, slug, body)
	return id
}

// source is a project with everything that is copied and everything that is not.
type source struct {
	id                                 uuid.UUID
	home, tour, binned, settings, menu uuid.UUID
	photo, lost                        uuid.UUID
	photoKey                           string
}

var picture = bytes.Repeat([]byte("picture "), 20_000)

func (r *rig) source() source {
	r.t.Helper()
	p := r.project("band")
	s := source{id: p}
	var top, below, photos, list, target, event uuid.UUID
	r.exec(`insert into resonans_app.tags (tenant_id, name, label) values ($1, 'press', 'Press')`, p)
	r.scan(&top, `insert into resonans_app.document_folders (tenant_id, name, path) values ($1, 'Tours', 'tours') returning id`, p)
	r.scan(&below, `insert into resonans_app.document_folders (tenant_id, parent_id, name, path) values ($1, $2, 'Old', 'tours/old') returning id`, p, top)
	r.scan(&photos, `insert into resonans_app.asset_folders (tenant_id, name) values ($1, 'Photos') returning id`, p)
	s.photo, s.photoKey = r.asset(p, "photo.png", &photos, picture)
	s.lost, _ = r.asset(p, "lost.png", nil, nil)
	binnedFile, _ := r.asset(p, "binned.png", nil, []byte("x"))
	r.exec(`update resonans_app.assets set deleted_at = now() where id = $1`, binnedFile)

	s.binned = r.document(p, "page", "binned", `{}`)
	r.exec(`update resonans_app.documents set deleted_at = now() where id = $1`, s.binned)
	s.home = r.document(p, "page", "home", `{"text":"live"}`)
	s.tour = r.document(p, "page", "tour", fmt.Sprintf(`{"next":%q,"gone":%q,"cover":{"asset":%q,"alt":"x"},"html":"<img src=\"/assets/%s\">","n":1.50}`, s.home, s.binned, s.photo, s.photoKey))
	r.exec(`update resonans_app.documents set tags = '{press}', folder_id = $2 where id = $1`, s.tour, below)
	r.exec(`insert into resonans_app.document_drafts (tenant_id, document_id, title, slug, body, editor) values ($1, $2, 'the draft', 'start', $3, 'ada')`,
		p, s.home, fmt.Sprintf(`{"text":"draft","next":%q}`, s.tour))
	// Two pages want an address: the draft gives way to the page that has it.
	r.exec(`insert into resonans_app.document_drafts (tenant_id, document_id, title, slug, body, editor) values ($1, $2, 'tour draft', 'home', (select body from resonans_app.documents where id = $2), 'ada')`, p, s.tour)
	s.settings = r.document(p, "site_settings", "site_settings", fmt.Sprintf(`{"footer":"Loud since 1977","front":%q,"logo":{"asset":%q,"alt":"x"},"cta":{"kind":"page","target":%q}}`, s.home, s.photo, s.tour))
	s.menu = r.document(p, "main_menu", "main_menu", fmt.Sprintf(`{"items":[{"_key":"a","label":"Tour","link":{"kind":"page","target":%q}}]}`, s.tour))

	r.exec(`insert into resonans_app.components (tenant_id, name, kind, fields) values
		($1, 'main_menu', 'global', '[{"name":"items","type":"navigation"}]'),
		($1, 'site_settings', 'global', '[{"name":"footer","type":"string"},{"name":"front","type":"reference","to":["page"]},{"name":"logo","type":"asset"},{"name":"cta","type":"link"}]'),
		($1, 'page', 'content_type', $2)`, p,
		fmt.Sprintf(`[{"name":"text","type":"string"},{"name":"next","type":"reference","to":["page"]},{"name":"intro","type":"richtext","default":[{"_type":"block","_key":"b","style":"normal",
			"markDefs":[{"_key":"m","_type":"link","kind":"page","target":%q}],"children":[{"_type":"span","_key":"s","text":"see","marks":["m"]}]}]}]`, s.tour))
	r.scan(&list, `insert into resonans_app.lists (tenant_id, name, label) values ($1, 'genres', 'Genres') returning id`, p)
	r.exec(`insert into resonans_app.list_entries (tenant_id, list_id, value, names, position) values ($1, $2, 'rock', '{"da": "rock"}', 0)`, p, list)
	r.exec(`insert into resonans_app.tenant_settings (tenant_id, home_document_id, locales, default_locale, time_zone, approval_required, special_slugs, max_upload_bytes, require_alt, preview_url, preview_name, more_previews)
		values ($1, $2, '["en", "da"]', 'en', 'Europe/Copenhagen', true, true, 1234567, true, 'https://canary-preview.test', 'canary-preview', '[{"name": "canary-more", "url": "https://canary-more.test"}]')`, p, s.home)

	r.exec(`insert into resonans_app.document_versions (tenant_id, document_id, version, title, slug, body, status, action, editor) values ($1, $2, 1, 'canary-version', 'canary', '{}', 'draft', 'created', 'ada')`, p, s.home)
	r.exec(`insert into resonans_app.document_schedules (tenant_id, document_id, publish_at, editor) values ($1, $2, now() + interval '1 day', 'canary-editor')`, p, s.home)
	r.exec(`insert into resonans_app.document_addresses (tenant_id, document_id, slug) values ($1, $2, 'canary-address')`, p, s.home)
	r.exec(`insert into resonans_app.document_comments (tenant_id, id, document_id, body, author) values ($1, gen_random_uuid(), $2, 'canary-comment', $3)`, p, s.home, r.ada.String())
	r.exec(`insert into resonans_app.document_reviews (tenant_id, document_id, state, sent_by, message) values ($1, $2, 'in_review', $3, 'canary-review')`, p, s.home, r.ada.String())
	r.exec(`insert into resonans_app.activity (tenant_id, person_id, actor, action, kind, target_type, target_id, title) values ($1, $2, 'person', 'tag.created', 'components', 'tag', gen_random_uuid(), 'canary-activity')`, p, r.ada)
	r.exec(`insert into resonans_app.usage_daily (tenant_id, day, requests) values ($1, '2026-12-18', 7)`, p)
	r.exec(`insert into resonans_app.getting_started (tenant_id, done, source, framework) values ($1, '{page}', 'new', 'nuxt')`, p)
	r.exec(`insert into resonans_app.getting_started_dismissed (tenant_id, person_id) values ($1, $2)`, p, r.ada)
	r.exec(`insert into resonans_app.api_keys (tenant_id, name, role, secret_hash, access, key_hint) values ($1, 'canary-key', 'none', decode(repeat('ca', 32), 'hex'), 'published', 'cnry')`, p)
	r.scan(&target, `insert into resonans_app.webhook_targets (id, tenant_id, name, url, events, secret_sealed, secret_hint)
		values (gen_random_uuid(), $1, 'canary-webhook', 'https://canary-hook.test', '{published}', 'canary-sealed', 'cnry') returning id`, p)
	r.scan(&event, `insert into resonans_app.webhook_events (id, tenant_id, event_type, content_type, document_id, slug, locales, version, editor, occurred_at, previous_slug, status)
		values (gen_random_uuid(), $1, 'published', 'page', $2, 'canary-event', '{}', 1, 'ada', now(), '', '') returning id`, p, s.home)
	r.exec(`insert into resonans_app.webhook_deliveries (tenant_id, event_id, target_id) values ($1, $2, $3)`, p, event, target)
	return s
}

// start asks for a copy.
func (r *rig) start(from uuid.UUID, content bool) uuid.UUID {
	r.t.Helper()
	p, err := r.own.DuplicateProject(r.ctx, r.ada, from, jobs.CopyInput{Name: testfake.Band(1).Name, Slug: r.slug, Content: content})
	if err != nil {
		r.t.Fatal(err)
	}
	return p.ID
}

// copy makes a copy that is ready.
func (r *rig) copy(from uuid.UUID, content bool) uuid.UUID {
	r.t.Helper()
	to := r.start(from, content)
	if !r.runner.RunNext(r.ctx) {
		r.t.Fatal("nothing was done")
	}
	if d := r.latest(from); d.State != "done" || d.Percent != 100 {
		r.t.Fatalf("the copy = %+v\n%s", d, &r.log)
	}
	return to
}

func (r *rig) latest(from uuid.UUID) *orgs.Duplicate {
	r.t.Helper()
	d, err := r.own.ProjectDuplicates(r.ctx, r.ada, from)
	if err != nil || d.Duplicate == nil {
		r.t.Fatalf("the copies = %+v, %v", d, err)
	}
	return d.Duplicate
}

// tenantTables are the tables with rows of a project.
func (r *rig) tenantTables() []string {
	r.t.Helper()
	rows, err := r.admin.Query(r.ctx, `select table_name from information_schema.columns where table_schema = 'resonans_app' and column_name = 'tenant_id' order by 1`)
	if err != nil {
		r.t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		r.t.Fatal(err)
	}
	return out
}

// dump is every row of a project, by table.
func (r *rig) dump(p uuid.UUID) map[string]string {
	r.t.Helper()
	out := map[string]string{}
	for _, table := range r.tenantTables() {
		if s := r.text(`select string_agg(to_jsonb(x)::text, E'\n') from resonans_app.`+table+` x where tenant_id = $1`, p); s != "null" {
			out[table] = s
		}
	}
	out["projects"] = r.text(`select to_jsonb(x) from resonans_app.projects x where id = $1`, p)
	return out
}

// noTrace fails when the copy holds an id of the source, or something of it
// that is never copied.
func (r *rig) noTrace(from, to uuid.UUID) map[string]string {
	r.t.Helper()
	ids := map[string]bool{}
	for table, rows := range r.dump(from) {
		if table != "project_jobs" {
			for _, id := range uuidRe.FindAllString(rows, -1) {
				ids[id] = true
			}
		}
	}
	for _, known := range []uuid.UUID{r.org, r.ada, uuid.Nil} { // of no project
		delete(ids, known.String())
	}
	if len(ids) < 15 {
		r.t.Fatalf("only %d ids are looked for", len(ids))
	}
	got := r.dump(to)
	for table, rows := range got {
		for _, id := range uuidRe.FindAllString(rows, -1) {
			if ids[id] {
				r.t.Errorf("%s holds the source's id %s:\n%s", table, id, rows)
			}
		}
		if strings.Contains(rows, "canary") {
			r.t.Errorf("%s holds what is never copied:\n%s", table, rows)
		}
	}
	return got
}

// US-R319: components, lists, tags, global settings, languages, media rules
// and what shapes content are copied; without the content nothing else is, and
// a global setting that points at a page or a file has that value emptied.
func TestWithoutTheContent(t *testing.T) {
	r := newRig(t)
	s := r.source()
	before := r.dump(s.id)
	to := r.copy(s.id, false)

	got := r.noTrace(s.id, to)
	want := []string{"components", "document_versions", "documents", "list_entries", "lists", "projects", "tags", "tenant_settings"}
	if tables := slices.Sorted(maps.Keys(got)); !slices.Equal(tables, want) {
		t.Errorf("the copy has %v, want %v", tables, want)
	}
	if n := r.count(`documents where tenant_id = $1`, to); n != 1 {
		t.Errorf("%d documents, want the global setting only", n)
	}
	if b := r.text(`select body from resonans_app.documents where tenant_id = $1 and type = 'site_settings' and status = 'draft'`, to); b != `{"cta": {"kind": "page", "target": ""}, "footer": "Loud since 1977"}` {
		t.Errorf("global setting = %s", b)
	}
	if n := r.count(`components where tenant_id = $1`, to); n != 3 {
		t.Errorf("%d components", n)
	}
	if d := r.text(`select fields->2->'default'->0 from resonans_app.components where tenant_id = $1 and name = 'page'`, to); !strings.Contains(d, `"markDefs": []`) || !strings.Contains(d, `"see"`) {
		t.Errorf("the default text = %s", d)
	}
	if got := r.text(`select row(home_document_id, locales, default_locale, time_zone, approval_required, special_slugs, max_upload_bytes, require_alt, preview_url) from resonans_app.tenant_settings where tenant_id = $1`, to); got != `(,"[""en"", ""da""]",en,Europe/Copenhagen,t,t,1234567,t,"")` {
		t.Errorf("settings = %s", got)
	}
	if n := r.count(`list_entries e join resonans_app.lists l on l.id = e.list_id where l.tenant_id = $1 and l.name = 'genres' and e.value = 'rock'`, to); n != 1 {
		t.Error("the list has no entry")
	}
	r.unchanged(s.id, before, 1)
}

// unchanged compares the source with what it was. Only its jobs differ, and its
// Activity, which has an entry for each copy that was finished.
func (r *rig) unchanged(p uuid.UUID, before map[string]string, copies int) {
	r.t.Helper()
	if n := r.count(`activity where tenant_id = $1 and action = 'project.duplicated'`, p); n != copies {
		r.t.Errorf("the source has %d entries about a copy, want %d", n, copies)
	}
	if n := r.count(`activity where tenant_id = $1 and action <> 'project.duplicated'`, p); n != 1 {
		r.t.Errorf("the source has %d other entries, want the one it had", n)
	}
	after := r.dump(p)
	for _, table := range []string{"project_jobs", "activity"} {
		delete(after, table)
		delete(before, table)
	}
	if !maps.Equal(after, before) {
		r.t.Errorf("the source was changed:\n%v\nwas\n%v", after, before)
	}
}

// With the content: what the editor shows now, as drafts, in their folders,
// with every link at the copy, and each file once more in the storage.
func TestWithTheContent(t *testing.T) {
	r := newRig(t)
	s := r.source()
	before := r.dump(s.id)
	to := r.copy(s.id, true)
	r.noTrace(s.id, to)
	r.unchanged(s.id, before, 1)

	if n := r.count(`documents where tenant_id = $1 and status = 'draft' and published_at is null and deleted_at is null and version = 1 and changed_by = $2`, to, r.ada.String()); n != 4 {
		t.Errorf("%d documents are drafts of the person who asked, want 4", n)
	}
	for table, want := range map[string]int{
		"documents": 4, "document_versions": 4, "document_folders": 2, "asset_folders": 1, "assets": 2, "document_drafts": 0, "document_addresses": 0,
		"document_schedules": 0, "document_comments": 0, "document_reviews": 0, "webhook_events": 0, "webhook_targets": 0, "api_keys": 0,
		"activity": 0, "usage_daily": 0, "getting_started": 0, "getting_started_dismissed": 0, // the copy starts its own guide and its own feed
	} {
		if n := r.count(table+` where tenant_id = $1`, to); n != want {
			t.Errorf("%d rows in %s, want %d", n, table, want)
		}
	}
	if n := r.count(`mail_outbox`); n != 0 {
		t.Errorf("%d mails were sent", n)
	}
	doc := func(slug string) (id uuid.UUID, body string) {
		r.scan(&id, `select id from resonans_app.documents where tenant_id = $1 and slug = $2`, to, slug)
		return id, r.text(`select body from resonans_app.documents where id = $1`, id)
	}
	home, body := doc("start")
	tour, tourBody := doc("tour") // its draft wants an address another page has
	if body != fmt.Sprintf(`{"next": "%s", "text": "draft"}`, tour) {
		t.Errorf("home = %s", body)
	}
	var photo uuid.UUID
	r.scan(&photo, `select id from resonans_app.assets where tenant_id = $1 and filename = 'photo.png' and alt = 'alt text' and tags = '{press}' and folder_id = (select id from resonans_app.asset_folders where tenant_id = $1)`, to)
	key := r.text(`select storage_key from resonans_app.assets where id = $1`, photo)
	if want := fmt.Sprintf(`{"n": 1.50, "html": "<img src=\"/assets/%s\">", "next": "%s", "cover": {"alt": "x", "asset": "%s"}}`, key, home, photo); tourBody != want {
		t.Errorf("tour = %s\nwant   %s", tourBody, want)
	}
	if title := r.text(`select title from resonans_app.documents where id = $1`, tour); title != "tour draft" {
		t.Errorf("tour's title = %q", title)
	}
	if n := r.count(`document_folders f join resonans_app.document_folders p on p.id = f.parent_id join resonans_app.documents d on d.folder_id = f.id
		where f.tenant_id = $1 and p.tenant_id = $1 and f.path = 'tours/old' and d.id = $2 and d.tags = '{press}'`, to, tour); n != 1 {
		t.Error("tour is not in its folder")
	}
	if _, menu := doc("main_menu"); !strings.Contains(menu, tour.String()) {
		t.Errorf("menu = %s", menu)
	}
	if got := r.text(`select home_document_id from resonans_app.tenant_settings where tenant_id = $1`, to); got != home.String() {
		t.Errorf("home page = %s", got)
	}
	if !strings.HasPrefix(key, to.String()+"/") || !strings.HasSuffix(key, "-photo.png") {
		t.Errorf("key = %s", key)
	}
	for _, k := range []string{key, s.photoKey} {
		if data, ok := r.files.Get(k); !ok || !bytes.Equal(data, picture) {
			t.Errorf("the file at %s has %d bytes", k, len(data))
		}
	}
	// The missing file is counted, and its entry is there as in the source.
	if d := r.latest(s.id); d.MissingFiles != 1 || !strings.Contains(r.log.String(), "project.copy.file_missing") {
		t.Errorf("missing = %d, log:\n%s", d.MissingFiles, &r.log)
	}
}

// failingStore fails the writing of a file, or runs a hook before it.
type failingStore struct {
	*media.MemoryBackend
	before func(key string)
	err    error
}

type failingFile struct {
	io.WriteCloser
	err error
}

func (f failingFile) Write([]byte) (int, error) { return 0, f.err }

func (s failingStore) Create(key string) (io.WriteCloser, error) {
	if s.before != nil {
		s.before(key)
	}
	w, err := s.MemoryBackend.Create(key)
	if err == nil && s.err != nil {
		w = failingFile{w, s.err}
	}
	return w, err
}

// nothingLeft fails unless the copy is gone: no row, no member, and every file
// it had is waiting to be deleted.
func (r *rig) nothingLeft(to uuid.UUID, files *media.MemoryBackend, keys []string) {
	r.t.Helper()
	for table, rows := range r.dump(to) {
		if rows != "null" && table != "storage_deletions" {
			r.t.Errorf("%s has rows of the copy: %s", table, rows)
		}
	}
	if n := r.count(`project_members where project_id = $1`, to); n != 0 {
		r.t.Errorf("%d members are left", n)
	}
	if _, err := media.NewService(media.NewPostgresStore(r.copier.Pool), files, media.NewURLBuilder("")).SweepDeletions(r.ctx); err != nil {
		r.t.Fatal(err)
	}
	for _, k := range keys {
		if _, ok := files.Get(k); ok {
			r.t.Errorf("the file %s is left", k)
		}
	}
}

// A copy that fails in the middle leaves no half project and no file, says
// why, and can be started again with the same address.
func TestAFailureLeavesNothing(t *testing.T) {
	r := newRig(t)
	s := r.source()
	before := r.dump(s.id)
	var keys []string
	r.copier.Files = failingStore{r.files, func(k string) { keys = append(keys, k) }, syscall.ENOSPC}
	to := r.start(s.id, true)
	r.runner.RunNext(r.ctx)
	d := r.latest(s.id)
	if d.State != "failed" || d.ErrorCode != jobs.CodeStorageFull || d.Slug != "copy" || !d.Content || d.ProjectID != to {
		t.Errorf("the copy = %+v", d)
	}
	if len(keys) == 0 {
		t.Fatal("no file was begun")
	}
	r.nothingLeft(to, r.files, keys)
	r.unchanged(s.id, before, 0)
	r.copier.Files = r.files
	r.noTrace(s.id, r.copy(s.id, true))

	// In the database, after some of it was written.
	r.slug = "another"
	r.exec(`alter table resonans_app.document_versions add constraint no_more check (tenant_id = '` + s.id.String() + `') not valid`)
	to = r.start(s.id, true)
	r.runner.RunNext(r.ctx)
	if d := r.latest(s.id); d.State != "failed" || d.ErrorCode != jobs.CodeInternal {
		t.Errorf("the copy = %+v", d)
	}
	r.nothingLeft(to, r.files, nil)
}

// Another process takes a copy up from the start when the first one died, with
// other files. The first one, when it wakes, writes nothing more, and the file
// it was at is deleted.
func TestAnotherProcessStartsAfresh(t *testing.T) {
	r := newRig(t)
	s := r.source()
	to := r.start(s.id, true)
	var keys []string
	other := *r.copier
	second := &jobs.Runner{Store: r.runner.Store, Log: r.runner.Log, Handlers: map[jobs.Kind]jobs.Handler{
		jobs.KindCopy: {Run: other.Run, Finish: r.own.FinishCopy, Undo: r.own.UndoCopy},
	}}
	r.copier.Files = failingStore{r.files, func(k string) {
		keys = append(keys, k)
		r.exec(`update resonans_app.project_jobs set lease_until = now() - interval '1 second' where target_id = $1`, to)
		if !second.RunNext(r.ctx) {
			t.Error("nobody took the copy up")
		}
	}, nil}
	r.runner.RunNext(r.ctx)
	if d := r.latest(s.id); d.State != "done" {
		t.Fatalf("the copy = %+v\n%s", d, &r.log)
	}
	r.noTrace(s.id, to)
	if n := r.count(`documents where tenant_id = $1`, to); n != 4 || len(keys) != 1 {
		t.Errorf("%d documents, %d files by the first", n, len(keys))
	}
	if _, err := media.NewService(media.NewPostgresStore(r.copier.Pool), r.files, media.NewURLBuilder("")).SweepDeletions(r.ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.files.Get(keys[0]); ok {
		t.Error("the first one's file is left")
	}
	if _, ok := r.files.Get(r.text(`select storage_key from resonans_app.assets where tenant_id = $1 and filename = 'photo.png'`, to)); !ok {
		t.Error("the second one's file is gone")
	}
}

// Where the storage cannot read its files back, a project is copied without
// its content; a job that asks for it, from before the storage was changed,
// says why it cannot.
func TestAStorageThatCannotReadBack(t *testing.T) {
	r := newRig(t)
	s := r.source()
	r.start(s.id, true)
	r.copier.Files = nil
	r.runner.RunNext(r.ctx)
	if d := r.latest(s.id); d.State != "failed" || d.ErrorCode != CodeNoContent {
		t.Errorf("with content = %+v", d)
	}
	r.noTrace(s.id, r.copy(s.id, false))
}

// Many rows are copied in more than one piece, and all of one moment.
func TestManyRows(t *testing.T) {
	r := newRig(t)
	p := r.project("band")
	const n = 2*batchRows + 7
	r.exec(`insert into resonans_app.documents (tenant_id, type, slug, title, body)
		select $1, 'page', 'page-' || i, 'page ' || i, jsonb_build_object('text', repeat('x', 6000)) from generate_series(1, $2::int) i`, p, n)
	r.asset(p, "a.png", nil, []byte("a"))
	r.copier.Files = failingStore{r.files, func(string) {
		if open := r.count(`people, pg_stat_activity where datname = current_database() and state like 'idle in transaction%'`); open != 0 {
			t.Errorf("%d transactions are open while files are copied", open)
		}
	}, nil}
	to := r.copy(p, true)
	if got := r.count(`documents where tenant_id = $1 and status = 'draft'`, to); got != n {
		t.Errorf("%d documents, want %d", got, n)
	}
}

// notCopied are the columns of the copied tables that the copy does not have
// from the source. A new column has to be placed here or in a table.
var notCopied = map[string][]string{
	"tenant_settings":  {"updated_at", "preview_url", "preview_name", "more_previews"},
	"tags":             {"id"},
	"document_folders": {},
	"asset_folders":    {},
	"assets":           {"deleted_at"},
	"documents":        {"published_at", "version", "deleted_at", "live_name", "revision", "changed_by", "changed_at"},
}

func TestEveryColumnIsCopiedOrLeftOutOnPurpose(t *testing.T) {
	r := newRig(t)
	checked := 0
	for _, tb := range append(slices.Clone(tables), documents) {
		rows, err := r.admin.Query(r.ctx, `select column_name from information_schema.columns where table_schema = 'resonans_app' and table_name = $1`, tb.name)
		if err != nil {
			t.Fatal(err)
		}
		columns, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		copied := strings.FieldsFunc(tb.columns, func(c rune) bool { return strings.ContainsRune(", \n\t", c) })
		for _, c := range columns {
			checked++
			if slices.Contains(copied, c) == slices.Contains(notCopied[tb.name], c) {
				t.Errorf("column %s.%s: copy it, or name it in notCopied", tb.name, c)
			}
		}
	}
	if checked < 60 {
		t.Errorf("only %d columns were checked", checked)
	}
	// And every table of a project is copied, or not on purpose.
	never := []string{
		"activity", "api_keys", "components", "document_addresses", "document_comments", "document_drafts", "document_reviews", "document_schedules", "document_versions",
		"getting_started", "getting_started_dismissed", "invitations", "list_entries", "lists", "person_legacy_users", "project_jobs", "storage_deletions", "usage_daily", "user_roles", "users",
		"webhook_deliveries", "webhook_events", "webhook_targets",
	}
	for _, name := range r.tenantTables() {
		if _, copied := notCopied[name]; copied == slices.Contains(never, name) {
			t.Errorf("table %s: copy it, or name it here", name)
		}
	}
}

// A job whose input cannot be read fails, and so does one that is stopped.
func TestACopyThatCannotGoOn(t *testing.T) {
	r := newRig(t)
	if _, err := r.copier.Run(r.ctx, jobs.Job{Input: []byte(`[]`)}, nil); err == nil {
		t.Error("a broken input was read")
	}
	s := r.source()
	to := r.start(s.id, true)
	ctx, stop := context.WithCancel(r.ctx)
	r.copier.Files = failingStore{r.files, func(string) { stop() }, nil}
	r.runner.RunNext(ctx)
	if d := r.latest(s.id); d.State != "queued" {
		t.Errorf("after a stop = %+v", d)
	}
	if n := r.count(`documents where tenant_id = $1`, to); n != 0 || r.count(`projects where id = $1`, to) != 1 {
		t.Errorf("%d documents are left for the next process", n)
	}
	r.copier.Files = r.files
	if !r.runner.RunNext(r.ctx) || r.latest(s.id).State != "done" {
		t.Error("the next process did not finish it")
	}
	r.noTrace(s.id, to)
}
