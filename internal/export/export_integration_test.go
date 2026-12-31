//go:build integration

package export

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"path"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/jobs"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/rls"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/testpg"
)

type rig struct {
	t     *testing.T
	ctx   context.Context
	admin *pgxpool.Pool
	files *media.MemoryBackend
	exp   *Exporter
	org   uuid.UUID
}

func newRig(t *testing.T) *rig {
	t.Helper()
	admin, dsn := testpg.PoolDSN(t)
	r := &rig{t: t, ctx: context.Background(), admin: admin, files: media.NewMemoryBackend()}
	if _, err := persistence.Migrate(r.ctx, admin); err != nil {
		t.Fatal(err)
	}
	r.exp = &Exporter{Pool: testpg.AppPool(t, admin, dsn, "export_it_app"), Files: r.files}
	r.scan(&r.org, `insert into resonans_app.organisations (name, slug) values ('canary-organisation', 'canary-organisation') returning id`)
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

func (r *rig) project(name, slug string) uuid.UUID {
	r.t.Helper()
	var id uuid.UUID
	r.scan(&id, `insert into resonans_app.projects (id, org_id, name, slug) values (gen_random_uuid(), $1, $2, $3) returning id`, r.org, name, slug)
	return id
}

// asset adds a media file, with its bytes unless data is nil.
func (r *rig) asset(p uuid.UUID, name string, data []byte) uuid.UUID {
	r.t.Helper()
	id := uuid.New()
	key := p.String() + "/" + id.String() + "-" + name
	r.exec(`insert into resonans_app.assets (id, tenant_id, kind, storage_key, filename, mime, size_bytes, alt, copyright, alt_texts)
		values ($1, $2, 'image', $3, $4, 'image/png', $5, 'alt text', 'the band', '{"da": "tekst"}')`, id, p, key, name, len(data))
	if data != nil {
		if err := r.files.Put(r.ctx, key, "image/png", data); err != nil {
			r.t.Fatal(err)
		}
	}
	return id
}

// export makes an archive and unpacks it.
func (r *rig) export(p uuid.UUID) (files map[string][]byte, progress [][2]int64) {
	r.t.Helper()
	key := "exports/" + uuid.NewString()
	size, err := r.exp.run(r.ctx, jobs.Job{TenantID: p, StorageKey: key}, func(done, total int64) { progress = append(progress, [2]int64{done, total}) })
	if err != nil {
		r.t.Fatal(err)
	}
	data, _ := r.files.Get(key)
	if int64(len(data)) != size {
		r.t.Errorf("size = %d, the file has %d", size, len(data))
	}
	z, err := zip.NewReader(bytes.NewReader(data), size)
	if err != nil {
		r.t.Fatal(err)
	}
	files = map[string][]byte{}
	for _, f := range z.File {
		rc, err := f.Open()
		if err != nil {
			r.t.Fatal(err)
		}
		files[f.Name], err = io.ReadAll(rc)
		if err != nil {
			r.t.Fatal(err)
		}
	}
	return files, progress
}

func decode[T any](t *testing.T, files map[string][]byte, name string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(files[name], &v); err != nil {
		t.Fatalf("%s: %v\n%s", name, err, files[name])
	}
	return v
}

type row = map[string]any

func TestAnEmptyProjectIsAWholeArchive(t *testing.T) {
	r := newRig(t)
	b := testfake.Band(0)
	files, _ := r.export(r.project(b.Name, "empty"))
	want := []string{"manifest.json"}
	for _, s := range sections {
		want = append(want, s.path)
		if rows := decode[[]row](t, files, s.path); s.path == "project.json" && (len(rows) != 1 || rows[0]["name"] != b.Name) || s.path != "project.json" && len(rows) != 0 {
			t.Errorf("%s = %v", s.path, rows)
		}
	}
	slices.Sort(want)
	if got := slices.Sorted(maps.Keys(files)); !slices.Equal(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
}

// fill gives the project a row of everything that is exported, and gives it
// and the installation every secret and every person there can be. Each of
// those says canary, or is one of the people returned.
func (r *rig) fill(p uuid.UUID) (doc uuid.UUID, never []string) {
	r.t.Helper()
	ada, eve := testfake.Person(0), testfake.Person(1)
	var person, other, folder, list, target, event uuid.UUID
	for _, x := range []struct {
		id *uuid.UUID
		p  testfake.PersonData
	}{{&person, ada}, {&other, eve}} {
		r.scan(x.id, `insert into resonans_app.people (issuer, sub, display_name, email) values ('https://canary-issuer.test', 'canary-sub-'||$1, $1, $2) returning id`, x.p.Name, x.p.Email)
		r.exec(`insert into resonans_app.org_members (org_id, person_id, role) values ($1, $2, 'owner')`, r.org, *x.id)
		r.exec(`insert into resonans_app.project_members (project_id, org_id, person_id, role) values ($1, $2, $3, 'admin')`, p, r.org, *x.id)
		r.exec(`insert into resonans_app.accounts (person_id, email, password_hash) values ($1, $2, 'canary-password-hash')`, *x.id, strings.ToLower(x.p.Email))
		never = append(never, x.id.String(), x.p.Name, x.p.Email)
	}
	r.exec(`update resonans_app.projects set created_by = $2, updated_by = $3 where id = $1`, p, person, other)

	r.exec(`insert into resonans_app.tags (tenant_id, name, label) values ($1, 'press', 'Press')`, p)
	r.scan(&folder, `insert into resonans_app.document_folders (tenant_id, name, path) values ($1, 'Tours', 'tours') returning id`, p)
	r.scan(&doc, `insert into resonans_app.documents (tenant_id, type, slug, title, body, status, version, tags, folder_id, changed_by, dataset)
		values ($1, 'page', 'hello', $2, '{"text": "body"}', 'published', 2, '{press}', $3, $4, 'canary-dataset') returning id`, p, testfake.Album(0).Title, folder, person.String())
	r.exec(`insert into resonans_app.document_versions (tenant_id, document_id, version, title, slug, body, status, action, editor) values
		($1, $2, 1, 'first', 'hi', '{"text": "one"}', 'draft', 'created', $3), ($1, $2, 2, 'second', 'hello', '{"text": "two"}', 'published', 'published', $3)`, p, doc, person.String())
	r.exec(`insert into resonans_app.document_drafts (tenant_id, document_id, title, slug, body, editor) values ($1, $2, 'draft title', 'hello', '{"text": "draft"}', $3)`, p, doc, person.String())
	r.exec(`insert into resonans_app.document_schedules (tenant_id, document_id, publish_at, editor, last_error) values ($1, $2, '2030-01-02T03:04:05Z', $3, 'canary-schedule-error')`, p, doc, person.String())
	r.exec(`insert into resonans_app.document_addresses (tenant_id, document_id, slug) values ($1, $2, 'hi')`, p, doc)
	r.exec(`insert into resonans_app.components (tenant_id, name, kind, fields) values ($1, 'main_menu', 'global', '[{"name": "items", "type": "navigation"}]')`, p)
	r.scan(&list, `insert into resonans_app.lists (tenant_id, name, label) values ($1, 'genres', 'Genres') returning id`, p)
	r.exec(`insert into resonans_app.list_entries (tenant_id, list_id, value, names, position) values ($1, $2, 'rock', '{"da": "rock"}', 0)`, p, list)
	r.exec(`insert into resonans_app.asset_folders (tenant_id, name) values ($1, 'Photos')`, p)
	r.exec(`insert into resonans_app.tenant_settings (tenant_id, locales, default_locale, time_zone, preview_url, preview_name, more_previews)
		values ($1, '["en", "da"]', 'en', 'Europe/Copenhagen', 'https://canary-preview.test/?secret=canary', 'canary-preview-name', '[{"name": "canary-more", "url": "https://canary-more.test"}]')`, p)

	r.exec(`insert into resonans_app.document_comments (tenant_id, id, document_id, body, author, mentions) values ($1, gen_random_uuid(), $2, 'canary-comment', $3, array[$4::uuid])`, p, doc, person.String(), other)
	r.exec(`insert into resonans_app.document_reviews (tenant_id, document_id, state, sent_by, asked, message) values ($1, $2, 'in_review', $3, $4, 'canary-review')`, p, doc, person.String(), other)
	r.exec(`insert into resonans_app.activity (tenant_id, person_id, actor, action, kind, target_type, target_id, title) values ($1, $2, 'person', 'tag.created', 'components', 'tag', gen_random_uuid(), 'canary-activity')`, p, person)
	r.exec(`insert into resonans_app.getting_started (tenant_id, done, source, framework) values ($1, '{canary-step}', 'canary-source', 'canary-framework')`, p)
	r.exec(`insert into resonans_app.getting_started_dismissed (tenant_id, person_id) values ($1, $2)`, p, person)
	r.exec(`insert into resonans_app.api_keys (tenant_id, name, role, secret_hash, access, key_hint, created_by) values ($1, 'canary-key', 'none', decode(repeat('ca', 32), 'hex'), 'published', 'cnry', $2)`, p, person)
	r.scan(&target, `insert into resonans_app.webhook_targets (id, tenant_id, name, url, events, secret_sealed, secret_hint, header_name, header_sealed, header_hint)
		values (gen_random_uuid(), $1, 'canary-webhook', 'https://canary-hook.test/canary-token', '{published}', 'canary-sealed', 'canary-hint', 'canary-header', 'canary-header-sealed', 'canary-header-hint') returning id`, p)
	r.scan(&event, `insert into resonans_app.webhook_events (id, tenant_id, event_type, content_type, document_id, slug, locales, version, editor, occurred_at, previous_slug, status)
		values (gen_random_uuid(), $1, 'published', 'page', $2, 'canary-event', '{}', 1, $3, now(), '', '') returning id`, p, doc, person.String())
	r.exec(`insert into resonans_app.webhook_deliveries (tenant_id, event_id, target_id, last_error) values ($1, $2, $3, 'canary-delivery')`, p, event, target)
	r.exec(`insert into resonans_app.invitations (tenant_id, email, role, expires_at, created_by) values ($1, 'canary-old-invitation@example.test', 'viewer', now(), $2)`, p, person)
	var invitation uuid.UUID
	r.scan(&invitation, `insert into resonans_app.org_invitations (org_id, email, expires_at, link_hash) values ($1, 'canary-invitation@example.test', now(), 'canary-link') returning id`, r.org)
	r.exec(`insert into resonans_app.org_invitation_grants (invitation_id, org_id, project_id, role) values ($1, $2, $3, 'editor')`, invitation, r.org, p)
	r.exec(`insert into resonans_app.users (tenant_id, issuer, sub, display_name, email) values ($1, 'https://canary-issuer.test', 'canary-user', 'canary-user', 'canary-user@example.test')`, p)
	r.exec(`insert into resonans_app.project_jobs (tenant_id, kind, requested_by, lease_until, storage_key) values ($1, 'export', $2, now(), 'exports/canary')`, p, person)
	return doc, append(never, "canary", "cacacacaca", strings.Repeat("ca", 8))
}

func TestTheArchiveHoldsTheProjectAndNoSecretOrPerson(t *testing.T) {
	r := newRig(t)
	name := testfake.Band(0).Name
	p := r.project(name, "band")
	doc, never := r.fill(p)
	picture := bytes.Repeat([]byte("picture "), 20_000)
	photo := r.asset(p, "photo.png", picture)
	lost := r.asset(p, "lost.png", nil)
	neighbor := r.project("canary-neighbor", "neighbor")
	r.asset(neighbor, "canary-photo.png", []byte("canary-bytes"))
	r.exec(`insert into resonans_app.documents (tenant_id, type, slug, title) values ($1, 'page', 'canary-page', 'canary-page')`, neighbor)

	files, progress := r.export(p)

	for file, data := range files {
		for _, secret := range never {
			if bytes.Contains(bytes.ToLower(data), bytes.ToLower([]byte(secret))) || strings.Contains(strings.ToLower(file), strings.ToLower(secret)) {
				t.Errorf("%s holds %q:\n%s", file, secret, data)
			}
		}
	}

	d := decode[[]row](t, files, "documents.json")[0]
	if d["id"] != doc.String() || d["title"] != testfake.Album(0).Title || d["publishAt"] != "2030-01-02T03:04:05+00:00" || d["body"].(row)["text"] != "body" ||
		d["draft"].(row)["title"] != "draft title" || d["earlierSlugs"].([]any)[0].(row)["slug"] != "hi" {
		t.Errorf("document = %v", d)
	}
	if v := decode[[]row](t, files, "document-versions.json"); len(v) != 2 || v[0]["title"] != "first" || v[1]["action"] != "published" || v[1]["body"].(row)["text"] != "two" {
		t.Errorf("versions = %v", v)
	}
	if c := decode[[]row](t, files, "components.json"); c[0]["name"] != "main_menu" || c[0]["fields"].([]any)[0].(row)["type"] != "navigation" {
		t.Errorf("components = %v", c)
	}
	if l := decode[[]row](t, files, "lists.json"); l[0]["name"] != "genres" || l[0]["entries"].([]any)[0].(row)["value"] != "rock" {
		t.Errorf("lists = %v", l)
	}
	for file, want := range map[string]string{"tags.json": "press", "folders.json": "Tours", "media-folders.json": "Photos", "project.json": name} {
		if rows := decode[[]row](t, files, file); len(rows) != 1 || rows[0]["name"] != want {
			t.Errorf("%s = %v", file, rows)
		}
	}
	if s := decode[[]row](t, files, "project.json")[0]; fmt.Sprint(s["languages"]) != "[en da]" || s["defaultLanguage"] != "en" || s["timeZone"] != "Europe/Copenhagen" {
		t.Errorf("project = %v", s)
	}
	for _, m := range decode[[]row](t, files, "media.json") {
		file := m["file"].(string)
		data, there := files[file]
		if m["alt"] != "alt text" || m["copyright"] != "the band" || there != (m["id"] == photo.String()) || there && !bytes.Equal(data, picture) {
			t.Errorf("media %v, %d bytes in the archive", m, len(data))
		}
	}

	m := decode[manifest](t, files, "manifest.json")
	if m.Format != Format || m.FormatVersion != FormatVersion || m.ProjectID != p || m.CreatedAt.IsZero() || m.Media.Count != 1 {
		t.Errorf("manifest = %+v", m)
	}
	if len(m.Media.Missing) != 1 || m.Media.Missing[0].ID != lost || !strings.HasSuffix(m.Media.Missing[0].Path, "lost.png") {
		t.Errorf("missing = %+v", m.Media.Missing)
	}
	for _, f := range m.Files {
		if rows := decode[[]row](t, files, f.Path); int64(len(rows)) != f.Count {
			t.Errorf("%s has %d rows, the manifest says %d", f.Path, len(rows), f.Count)
		}
	}

	last := progress[len(progress)-1]
	if last[0] != last[1] || !slices.IsSortedFunc(progress, func(a, b [2]int64) int { return int(a[0] - b[0]) }) {
		t.Errorf("progress ends at %v", last)
	}
}

// leftOut are the columns of the exported tables that are not in the archive.
// A new column has to be placed here or in a section.
var leftOut = map[string][]string{
	"projects":           {"org_id", "version", "created_by", "updated_at", "updated_by", "deleted_at", "copying_from"},
	"tenant_settings":    {"tenant_id", "updated_at", "preview_url", "preview_name", "more_previews"},
	"components":         {"tenant_id"},
	"lists":              {"tenant_id"},
	"list_entries":       {"tenant_id", "list_id", "position", "created_at", "updated_at"},
	"tags":               {"tenant_id"},
	"document_folders":   {"tenant_id"},
	"documents":          {"tenant_id", "dataset", "live_name", "revision", "changed_by", "changed_at"},
	"document_drafts":    {"tenant_id", "document_id", "editor"},
	"document_schedules": {"tenant_id", "document_id", "editor", "created_at", "last_error", "failed_at"},
	"document_addresses": {"tenant_id", "document_id"},
	"document_versions":  {"id", "tenant_id", "editor"},
	"asset_folders":      {"tenant_id"},
	"assets":             {"tenant_id", "storage_key", "search_text", "content_hash", "variants_failed"},
}

// notExported are the tables that hold a project's rows and are not in the
// archive at all.
var notExported = []string{
	"activity", "api_keys", "document_comments", "document_reviews", "getting_started", "getting_started_dismissed", "invitations", "person_legacy_users", "project_jobs", "storage_deletions",
	"usage_daily", "user_roles", "users", "webhook_deliveries", "webhook_events", "webhook_targets",
}

func TestEveryColumnIsExportedOrLeftOutOnPurpose(t *testing.T) {
	r := newRig(t)
	rows, err := r.admin.Query(r.ctx, `select c.table_name, c.column_name from information_schema.columns c
		where c.table_schema = 'resonans_app' and (c.table_name = 'projects' or exists (
			select 1 from information_schema.columns t where t.table_schema = c.table_schema and t.table_name = c.table_name and t.column_name = 'tenant_id'))`)
	if err != nil {
		t.Fatal(err)
	}
	var table, column string
	aliases := map[string]string{}
	var all string
	for _, s := range sections {
		all += " " + s.from + " " + s.fields
	}
	words := strings.Fields(all)
	for i, w := range words[:len(words)-1] {
		if name, ok := strings.CutPrefix(w, "resonans_app."); ok {
			aliases[name] = words[i+1]
		}
	}
	checked := 0
	for rows.Next() {
		if err := rows.Scan(&table, &column); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(notExported, table) {
			continue
		}
		alias, exported := aliases[table]
		if !exported {
			t.Errorf("table %s: export it, or name it in notExported", table)
			continue
		}
		checked++
		read := false
		for _, s := range sections {
			if strings.Contains(s.from+s.fields, "resonans_app."+table+" "+alias) {
				for _, w := range strings.FieldsFunc(s.fields, func(c rune) bool { return strings.ContainsRune(" ,()\n\t", c) }) {
					read = read || w == alias+"."+column
				}
			}
		}
		// The filters in a subquery name a row by these; they are not read.
		if out := slices.Contains(leftOut[table], column); out == read && (!out || !slices.Contains([]string{"tenant_id", "document_id", "list_id", "position", "storage_key"}, column)) {
			t.Errorf("column %s.%s: exported %v, left out %v", table, column, read, out)
		}
	}
	if checked < 100 {
		t.Errorf("only %d columns were checked", checked)
	}
}

// What changes while the files are copied is not in the archive: its JSON is
// of one moment, and no transaction is open by then.
func TestTheContentIsOfOneMoment(t *testing.T) {
	r := newRig(t)
	p := r.project(testfake.Band(0).Name, "band")
	r.asset(p, "a.png", []byte("a"))
	r.asset(p, "b.png", []byte("b"))
	r.exec(`insert into resonans_app.documents (tenant_id, type, slug, title) values ($1, 'page', 'a', 'before')`, p)
	hook := &hookStore{MemoryBackend: r.files}
	r.exp.Files = hook
	hook.onOpen = func() {
		var open int
		r.scan(&open, `select count(*) from pg_stat_activity where datname = current_database() and state like 'idle in transaction%'`)
		if open != 0 {
			t.Errorf("%d transactions are open while files are copied", open)
		}
		r.exec(`update resonans_app.documents set title = 'after' where tenant_id = $1`, p)
		r.exec(`delete from resonans_app.assets where tenant_id = $1`, p)
	}
	files, _ := r.export(p)
	if d := decode[[]row](t, files, "documents.json"); d[0]["title"] != "before" {
		t.Errorf("document = %v", d)
	}
	if m := decode[manifest](t, files, "manifest.json"); m.Media.Count != 2 {
		t.Errorf("media = %+v", m.Media)
	}
}

// hookStore runs onOpen before each file is read, and can fail the reading.
type hookStore struct {
	*media.MemoryBackend
	onOpen func()
	err    error
}

func (h *hookStore) Open(key string) (io.ReadSeekCloser, int64, error) {
	if h.onOpen != nil {
		h.onOpen()
	}
	if h.err != nil {
		return nil, 0, h.err
	}
	return h.MemoryBackend.Open(key)
}

func TestAnExportThatCannotGoOnStops(t *testing.T) {
	r := newRig(t)
	p := r.project(testfake.Band(0).Name, "band")
	r.asset(p, "a.png", []byte("a"))
	run := func(ctx context.Context) error {
		_, err := r.exp.run(ctx, jobs.Job{TenantID: p, StorageKey: "exports/" + uuid.NewString()}, func(int64, int64) {})
		return err
	}
	r.exp.Files = &hookStore{MemoryBackend: r.files, err: syscall.EIO}
	if err := run(r.ctx); !errors.Is(err, syscall.EIO) {
		t.Errorf("a file that cannot be read: %v", err)
	}
	ctx, cancel := context.WithCancel(r.ctx)
	r.exp.Files = &hookStore{MemoryBackend: r.files, onOpen: cancel}
	if err := run(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("a stop: %v", err)
	}
	r.exp.Files = brokenStore{PrivateStore: r.files, write: syscall.ENOSPC}
	var f *jobs.Failure
	if err := run(r.ctx); !errors.As(err, &f) || f.Code != jobs.CodeStorageFull {
		t.Errorf("a disk that fills up: %v", err)
	}
	r.exp.Files = r.files
	r.exec(`alter table resonans_app.tags rename column label to label_away`)
	if err := run(r.ctx); err == nil || !strings.Contains(err.Error(), "tags.json") {
		t.Errorf("a section that cannot be read: %v", err)
	}
	r.exec(`alter table resonans_app.tags rename to tags_away`)
	if err := run(r.ctx); err == nil || !strings.Contains(err.Error(), "count tags.json") {
		t.Errorf("a section that cannot be counted: %v", err)
	}
	t.Setenv("TMPDIR", path.Join(t.TempDir(), "gone"))
	if err := run(r.ctx); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no room for the list of files: %v", err)
	}
}

// The last step tells who asked for the export; it fails for a project that is
// gone, so that the job is not done either.
func TestTheLastStepIsInActivity(t *testing.T) {
	r := newRig(t)
	name, person := testfake.Band(0).Name, uuid.New()
	p := r.project(name, "band")
	last := func(project uuid.UUID) error {
		return pgx.BeginFunc(r.ctx, r.exp.Pool, func(tx pgx.Tx) error {
			if err := rls.Set(r.ctx, tx, "app.tenant_id", project.String()); err != nil {
				return err
			}
			return finish(r.ctx, tx, jobs.Job{TenantID: project, RequestedBy: person})
		})
	}
	if err := last(uuid.New()); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("a project that is gone: %v", err)
	}
	if err := last(p); err != nil {
		t.Fatal(err)
	}
	rows := activitytest.AllRows(t, r.admin)
	if len(rows) != 1 || activitytest.Line(rows[0]) != "project.exported "+name || rows[0].Person != person || rows[0].Project != p {
		t.Errorf("entries = %+v", rows)
	}
}

// Through the runner and a disk, as the server does it: the archive is made,
// has no public address, and is deleted with its queue row.
func TestAnArchiveOnDisk(t *testing.T) {
	r := newRig(t)
	disk, err := media.NewDiskBackend(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = disk.Close() })
	r.exp.Files = disk
	p := r.project(testfake.Band(0).Name, "band")
	store := jobs.NewStore(r.exp.Pool)
	runner := &jobs.Runner{Store: store, Handlers: map[jobs.Kind]jobs.Handler{jobs.KindExport: r.exp.Handler()}, Log: slog.New(slog.DiscardHandler)}
	j, err := store.Enqueue(r.ctx, p, jobs.KindExport, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	runner.RunNext(r.ctx)
	if j, err = store.Get(r.ctx, p, j.ID); err != nil || j.State != jobs.Done || j.ExpiresAt.Sub(*j.FinishedAt) != 7*24*time.Hour {
		t.Fatalf("job = %+v, %v", j, err)
	}
	f, size, err := disk.Open(j.StorageKey)
	if err != nil || size != j.SizeBytes {
		t.Fatalf("file: %d bytes, %v; the job says %d", size, err, j.SizeBytes)
	}
	_ = f.Close()

	assets := media.NewPostgresStore(r.exp.Pool)
	if live, err := assets.LiveKey(r.ctx, j.StorageKey); live || err != nil {
		t.Errorf("the public asset route serves %s: %v %v", path.Base(j.StorageKey), live, err)
	}
	r.exec(`insert into resonans_app.storage_deletions (storage_key, tenant_id) values ($1, $2)`, j.StorageKey, p)
	if n, err := media.NewService(assets, disk, media.NewURLBuilder("")).SweepDeletions(r.ctx); n != 1 || err != nil {
		t.Errorf("swept %d, %v", n, err)
	}
	if _, _, err := disk.Open(j.StorageKey); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("after the sweep: %v", err)
	}
}
