//go:build integration

package orgs_test

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/retention"
)

// mediaRig is the media service the server runs, on the app role, with an
// in-memory backend the test can look into.
func (e *env) mediaRig() (*media.Service, *media.MemoryBackend) {
	backend := media.NewMemoryBackend()
	return media.NewService(media.NewPostgresStore(e.app), backend, media.NewURLBuilder("https://cdn.test")), backend
}

// upload adds one image to project p and returns it.
func (e *env) upload(svc *media.Service, p uuid.UUID, name string) media.Asset {
	e.t.Helper()
	a, err := svc.Upload(e.ctx, p, name, "", tinyPNG(e.t))
	if err != nil {
		e.t.Fatalf("upload: %v", err)
	}
	return a
}

// backdate moves the deleted_at of a row back by days, as the migrator.
func (e *env) backdate(table string, id uuid.UUID, days int) {
	e.t.Helper()
	tag, err := e.admin.Exec(e.ctx, `update resonans_app.`+table+` set deleted_at = now() - make_interval(days => $2) where id = $1`, id, days)
	if err != nil || tag.RowsAffected() != 1 {
		e.t.Fatalf("backdate %s %s: %v (%d rows)", table, id, err, tag.RowsAffected())
	}
}

// count counts rows as the migrator.
func (e *env) count(q string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.admin.QueryRow(e.ctx, `select count(*) from resonans_app.`+q, args...).Scan(&n); err != nil {
		e.t.Fatalf("count %s: %v", q, err)
	}
	return n
}

// binDocument adds a document to project p that went to the bin days ago,
// with a version, a draft, a schedule and a comment.
func (e *env) binDocument(p uuid.UUID, slug string, days int) uuid.UUID {
	e.t.Helper()
	var id uuid.UUID
	if err := e.admin.QueryRow(e.ctx, `insert into resonans_app.documents (tenant_id, type, slug, title, deleted_at)
		values ($1, 'page', $2, $2, now() - make_interval(days => $3)) returning id`, p, slug, days).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	for _, q := range []string{
		`insert into resonans_app.document_versions (tenant_id, document_id, version, title, body, status) values ($1, $2, 1, 't', '{}', 'draft')`,
		`insert into resonans_app.document_drafts (tenant_id, document_id, title, slug, body) values ($1, $2, 't', 's', '{}')`,
		`insert into resonans_app.document_schedules (tenant_id, document_id, publish_at) values ($1, $2, now() + interval '1 day')`,
		`insert into resonans_app.document_comments (tenant_id, id, document_id, body, author) values ($1, gen_random_uuid(), $2, 'b', 'a')`,
		`insert into resonans_app.document_reviews (tenant_id, document_id, state, sent_by) values ($1, $2, 'in_review', 'a')`,
	} {
		if _, err := e.admin.Exec(e.ctx, q, p, id); err != nil {
			e.t.Fatalf("%s: %v", q, err)
		}
	}
	return id
}

// documentRows counts a document's rows in documents and every table that
// holds rows by document_id.
func (e *env) documentRows(id uuid.UUID) int {
	n := e.count(`documents where id = $1`, id)
	for _, table := range []string{"document_versions", "document_drafts", "document_schedules", "document_comments", "document_reviews"} {
		n += e.count(table+` where document_id = $1`, id)
	}
	return n
}

func (e *env) deleteOrg(sub string, org uuid.UUID) {
	e.t.Helper()
	var slug string
	if err := e.admin.QueryRow(e.ctx, `select slug from resonans_app.organisations where id = $1`, org).Scan(&slug); err != nil {
		e.t.Fatal(err)
	}
	e.must(http.StatusNoContent, sub, "DELETE", "/api/v1/organisations/"+org.String()+"?confirm="+slug, "", nil)
}

// orgRows counts the rows that hold an organisation's id.
func (e *env) orgRows(org uuid.UUID) int {
	n := e.count(`organisations where id = $1`, org)
	for _, table := range []string{"organisation_slugs", "org_members", "org_invitations", "org_invitation_grants", "project_members", "project_slugs", "projects", "activity"} {
		n += e.count(table+` where org_id = $1`, org)
	}
	return n
}

func (e *env) invite(org uuid.UUID, email string) {
	e.t.Helper()
	if _, err := e.admin.Exec(e.ctx, `insert into resonans_app.org_invitations (org_id, email, expires_at) values ($1, $2, now() + interval '7 days')`, org, email); err != nil {
		e.t.Fatal(err)
	}
}

// Purging a deleted organisation removes its memberships, invitations,
// slugs and the organisation, and each of its projects as project-purge does,
// files queued. A live organisation, one with a live project and an unknown
// one are refused.
func TestPurgeOrganisationRemovesItAndItsProjects(t *testing.T) {
	e := newEnv(t)
	svc, backend := e.mediaRig()
	gone := e.org("ada", label.Name)
	kept := e.org("ada", festival.Name)
	e.join("ada", gone, "bo", "member")
	e.invite(gone, cyPerson.Email)
	if _, err := e.store.OperatorPurgeOrganisation(e.ctx, gone); !errors.Is(err, orgs.ErrConflict) {
		t.Fatalf("purging a live organisation = %v, want a conflict", err)
	}
	if _, err := e.store.OperatorPurgeOrganisation(e.ctx, uuid.New()); !errors.Is(err, orgs.ErrNotFound) {
		t.Fatalf("purging an unknown organisation = %v, want ErrNotFound", err)
	}

	// The API deletes only an organisation without projects. A project left
	// in one (an earlier release, an edit by hand) is purged with it, and a
	// live one stops the purge.
	p := e.project("ada", gone, "Site")
	file := e.upload(svc, p.ID, "stage.png")
	if _, err := e.admin.Exec(e.ctx, `update resonans_app.organisations set deleted_at = now() where id = $1`, gone); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.OperatorPurgeOrganisation(e.ctx, gone); !errors.Is(err, orgs.ErrConflict) {
		t.Fatalf("purging an organisation with a live project = %v, want a conflict", err)
	}
	e.backdate("projects", p.ID, 0)

	got, err := e.store.OperatorPurgeOrganisation(e.ctx, gone)
	if err != nil {
		t.Fatalf("purge: %v", err)
	}
	if got.OrgID != gone || len(got.Projects) != 1 || got.Projects[0].ProjectID != p.ID || got.Files() != 1 || got.Rows == 0 {
		t.Errorf("purged = %+v", got)
	}
	if n := e.orgRows(gone); n != 0 {
		t.Errorf("%d rows of the purged organisation are left", n)
	}
	for table, n := range e.rowsOf(p.ID) {
		if table != "storage_deletions" && n != 0 {
			t.Errorf("%s still holds %d rows of the purged project", table, n)
		}
	}
	if e.count(`organisations where id = $1`, kept) != 1 {
		t.Error("the other organisation went too")
	}
	if n, err := svc.SweepDeletions(e.ctx); n != 1 || err != nil {
		t.Fatalf("sweep = %d, %v", n, err)
	}
	if _, ok := backend.Get(file.StorageKey); ok {
		t.Error("the project's file is still stored")
	}

	// An organisation deleted through the API, without projects.
	e.deleteOrg("ada", kept)
	if _, err := e.store.OperatorPurgeOrganisation(e.ctx, kept); err != nil {
		t.Fatalf("purge an empty organisation: %v", err)
	}
	if n := e.orgRows(kept); n != 0 {
		t.Errorf("%d rows of the empty organisation are left", n)
	}
	if _, err := e.store.OperatorPurgeOrganisation(e.ctx, kept); !errors.Is(err, orgs.ErrNotFound) {
		t.Errorf("a second purge = %v, want ErrNotFound", err)
	}
}

// The bin retention removes what was deleted longer ago than the period and
// keeps the rest: documents with their versions, drafts, schedules and
// comments; files, queued so their bytes go; projects; organisations.
func TestRetentionEmptiesTheBin(t *testing.T) {
	e := newEnv(t)
	svc, backend := e.mediaRig()
	org := e.org("ada", studio.Name)
	live := e.project("ada", org, "Site")
	old := e.project("ada", org, "Old")
	recent := e.project("ada", org, "Recent")

	oldDoc := e.binDocument(live.ID, "old", 31)
	recentDoc := e.binDocument(live.ID, "recent", 29)
	if _, err := e.admin.Exec(e.ctx, `insert into resonans_app.documents (tenant_id, type, slug, title) values ($1, 'page', 'home', 'Home')`, live.ID); err != nil {
		t.Fatal(err)
	}
	oldFile := e.upload(svc, live.ID, "old.png")
	recentFile := e.upload(svc, live.ID, "recent.png")
	liveFile := e.upload(svc, live.ID, "live.png")
	for _, a := range []media.Asset{oldFile, recentFile} {
		if _, err := svc.Delete(e.ctx, live.ID, a.ID); err != nil {
			t.Fatal(err)
		}
	}
	e.backdate("assets", oldFile.ID, 31)
	oldProjectFile := e.upload(svc, old.ID, "rider.png")
	for _, p := range []orgs.Project{old, recent} {
		e.must(http.StatusNoContent, "ada", "DELETE", "/api/v1/projects/"+p.ID.String()+"?confirm="+p.Slug, "", nil)
	}
	e.backdate("projects", old.ID, 31)

	oldOrg := e.org("ada", label.Name)
	e.join("ada", oldOrg, "bo", "member")
	e.invite(oldOrg, cyPerson.Email)
	recentOrg := e.org("ada", festival.Name)
	e.deleteOrg("ada", oldOrg)
	e.deleteOrg("ada", recentOrg)
	e.backdate("organisations", oldOrg, 31)

	sweeper := &retention.Sweeper{
		Catalog: e.store, Documents: content.NewPostgresStore(e.app), Files: media.NewPostgresStore(e.app),
		Period: retention.Days(30),
	}
	r, err := sweeper.Sweep(e.ctx)
	if err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if want := (retention.Report{Orgs: 1, Projects: 1, Documents: 1, Files: 1}); r != want {
		t.Errorf("report = %+v, want %+v", r, want)
	}

	if n := e.documentRows(oldDoc); n != 0 {
		t.Errorf("%d rows of the expired document are left", n)
	}
	if n := e.documentRows(recentDoc); n != 6 {
		t.Errorf("the recent document has %d rows, want 6", n)
	}
	if n := e.count(`documents where tenant_id = $1 and deleted_at is null`, live.ID); n != 1 {
		t.Errorf("live documents = %d, want 1", n)
	}
	for _, c := range []struct {
		a    media.Asset
		want int
	}{{oldFile, 0}, {recentFile, 1}, {liveFile, 1}} {
		if n := e.count(`assets where id = $1`, c.a.ID); n != c.want {
			t.Errorf("%s: %d rows, want %d", c.a.Filename, n, c.want)
		}
	}
	if n := e.count(`projects where id = $1`, old.ID); n != 0 {
		t.Error("the expired project is still there")
	}
	if n := e.count(`projects where id = any($1)`, []uuid.UUID{live.ID, recent.ID}); n != 2 {
		t.Errorf("live and recently deleted projects = %d, want 2", n)
	}
	if n := e.orgRows(oldOrg); n != 0 {
		t.Errorf("%d rows of the expired organisation are left", n)
	}
	if n := e.count(`organisations where id = any($1)`, []uuid.UUID{org, recentOrg}); n != 2 {
		t.Errorf("live and recently deleted organisations = %d, want 2", n)
	}

	if n, err := svc.SweepDeletions(e.ctx); n != 2 || err != nil {
		t.Fatalf("file sweep = %d, %v; want the expired file and the expired project's", n, err)
	}
	for _, a := range []media.Asset{oldFile, oldProjectFile} {
		if _, ok := backend.Get(a.StorageKey); ok {
			t.Errorf("%s is still stored", a.Filename)
		}
	}
	for _, a := range []media.Asset{recentFile, liveFile} {
		if _, ok := backend.Get(a.StorageKey); !ok {
			t.Errorf("%s was deleted", a.Filename)
		}
	}

	if r, err := sweeper.Sweep(e.ctx); err != nil || r != (retention.Report{}) {
		t.Errorf("a second sweep = %+v, %v; want nothing", r, err)
	}
	sweeper.Period = 0
	e.backdate("projects", recent.ID, 400)
	if r, err := sweeper.Sweep(e.ctx); err != nil || r != (retention.Report{}) || e.count(`projects where id = $1`, recent.ID) != 1 {
		t.Errorf("a sweep with retention off = %+v, %v", r, err)
	}
}

// A planned publish holds its schedule, then its document, then clears the
// draft. A purge of the project takes them in that order, so it waits for the
// publish instead of deadlocking with it.
func TestPurgeProjectWaitsForAPlannedPublish(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", label.Name)
	p := e.project("ada", org, "Site")
	doc := e.binDocument(p.ID, "tour", 1)
	e.backdate("projects", p.ID, 1)
	tx, err := e.admin.Begin(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(e.ctx) }()
	for _, q := range []string{
		`select 1 from resonans_app.document_schedules where document_id = $1 for update`,
		`select 1 from resonans_app.documents where id = $1 for update`,
	} {
		if _, err := tx.Exec(e.ctx, q, doc); err != nil {
			t.Fatal(err)
		}
	}
	done := make(chan error, 1)
	go func() {
		_, err := e.store.OperatorPurgeProject(e.ctx, p.ID)
		done <- err
	}()
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		var waiting int
		if err := e.admin.QueryRow(e.ctx, `select count(*) from pg_stat_activity
			where datname = current_database() and wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the purge never waited for the publish")
		}
	}
	if _, err := tx.Exec(e.ctx, `delete from resonans_app.document_drafts where document_id = $1`, doc); err != nil {
		t.Errorf("the publish clears its draft: %v", err)
	}
	if err := tx.Commit(e.ctx); err != nil {
		t.Errorf("the publish commits: %v", err)
	}
	if err := <-done; err != nil {
		t.Errorf("purge: %v", err)
	}
	if n := e.documentRows(doc); n != 0 {
		t.Errorf("%d rows of the document are left", n)
	}
}
