//go:build integration

package orgs_test

import (
	"archive/zip"
	"bytes"
	"log/slog"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/export"
	"github.com/30blackbirds/resotone/internal/httpapi"
	"github.com/30blackbirds/resotone/internal/jobs"
	"github.com/30blackbirds/resotone/internal/media"
)

// exportRig is the export as the server wires it, on a storage in memory.
func exportRig(t *testing.T) (*env, *jobs.Runner, *media.MemoryBackend) {
	files := media.NewMemoryBackend()
	e := newEnv(t, func(e *env) { e.exports = &httpapi.Exports{Jobs: jobs.NewStore(e.app), Files: files} })
	runner := &jobs.Runner{
		Store: jobs.NewStore(e.app), Log: slog.New(slog.DiscardHandler),
		Handlers: map[jobs.Kind]jobs.Handler{jobs.KindExport: (&export.Exporter{Pool: e.app, Files: files}).Handler()},
	}
	return e, runner, files
}

type exportAnswer struct {
	Running bool `json:"running"`
	Export  *struct {
		ID    uuid.UUID `json:"id"`
		State string    `json:"state"`
	} `json:"export"`
}

// US-R318: who may start an export, see it and fetch it.
func TestExportIsForTheAdminWhoAskedForIt(t *testing.T) {
	e, runner, _ := exportRig(t)
	org := e.org("ada", "Site")
	p := e.project("ada", org, "Site")
	pid := p.ID.String()
	bo := e.join("ada", org, "bo", "member")
	for _, role := range []string{"viewer", "reviewer", "editor", "publisher", "developer"} {
		e.grant("ada", p.ID, bo, role)
		e.must(http.StatusForbidden, "bo", "POST", "/api/v1/exports", pid, nil)
		e.must(http.StatusForbidden, "bo", "GET", "/api/v1/exports", pid, nil)
	}
	var key struct {
		Key string `json:"key"`
	}
	e.must(http.StatusCreated, "ada", "POST", "/api/v1/api-keys", pid, map[string]string{"name": "ci", "role": "publisher"}).json(t, &key)
	e.must(http.StatusForbidden, key.Key, "POST", "/api/v1/exports", "", nil)

	e.must(http.StatusAccepted, "ada", "POST", "/api/v1/exports", pid, nil)
	e.grant("ada", p.ID, bo, "admin")
	if r := e.must(http.StatusConflict, "bo", "POST", "/api/v1/exports", pid, nil); r.errMsg() != "An export is already running" {
		t.Errorf("a second one: %s", r.body)
	}
	var got exportAnswer
	e.must(http.StatusOK, "bo", "GET", "/api/v1/exports", pid, nil).json(t, &got)
	if !got.Running || got.Export != nil {
		t.Errorf("another Admin sees %+v", got)
	}
	if !runner.RunNext(e.ctx) {
		t.Fatal("no export was made")
	}
	e.must(http.StatusOK, "ada", "GET", "/api/v1/exports", pid, nil).json(t, &got)
	if got.Running || got.Export == nil || got.Export.State != "done" {
		t.Fatalf("after = %+v", got)
	}
	download := "/api/v1/exports/" + got.Export.ID.String() + "/download"
	file := e.must(http.StatusOK, "ada", "GET", download, pid, nil)
	if _, err := zip.NewReader(bytes.NewReader(file.body), int64(len(file.body))); err != nil {
		t.Errorf("the download is no archive: %v", err)
	}
	e.must(http.StatusNotFound, "bo", "GET", download, pid, nil)
	e.must(http.StatusForbidden, key.Key, "GET", download, "", nil)
	e.must(http.StatusNotFound, "ada", "GET", download, e.project("ada", org, "Other").ID.String(), nil)

	// The one who asked is an Admin no more: the next request is refused.
	e.must(http.StatusAccepted, "bo", "POST", "/api/v1/exports", pid, nil)
	runner.RunNext(e.ctx)
	var bos exportAnswer
	e.must(http.StatusOK, "bo", "GET", "/api/v1/exports", pid, nil).json(t, &bos)
	download = "/api/v1/exports/" + bos.Export.ID.String() + "/download"
	e.must(http.StatusOK, "bo", "GET", download, pid, nil)
	e.grant("ada", p.ID, bo, "developer")
	e.must(http.StatusForbidden, "bo", "GET", download, pid, nil)
	e.must(http.StatusNoContent, "ada", "DELETE", "/api/v1/projects/"+pid+"/members/"+bo.String(), "", nil)
	if r := e.call("bo", "GET", download, pid, nil); r.code != http.StatusForbidden && r.code != http.StatusNotFound {
		t.Errorf("without a membership = %d", r.code)
	}
}

// A project is not deleted while it is exported, and not kept for ever by an
// export whose server died. A purge takes the archive with it.
func TestDeletingAProjectThatIsExported(t *testing.T) {
	e, runner, files := exportRig(t)
	p := e.project("ada", e.org("ada", "Site"), "Site")
	pid := p.ID.String()
	remove := func(want int) resp {
		return e.must(want, "ada", "DELETE", "/api/v1/projects/"+pid+"?confirm="+p.Slug, "", nil)
	}
	e.must(http.StatusAccepted, "ada", "POST", "/api/v1/exports", pid, nil)
	runner.RunNext(e.ctx)
	var archive string
	if err := e.admin.QueryRow(e.ctx, `select storage_key from resonans_app.project_jobs where tenant_id = $1`, p.ID).Scan(&archive); err != nil {
		t.Fatal(err)
	}
	// Bo's export does not replace Ada's archive.
	bo := e.join("ada", p.OrgID, "bo", "member")
	e.grant("ada", p.ID, bo, "admin")
	e.must(http.StatusAccepted, "bo", "POST", "/api/v1/exports", pid, nil)
	if r := remove(http.StatusConflict); r.errMsg() != "the project is being exported; delete it when the export is done" || !bytes.Contains(r.body, []byte("project_exporting")) {
		t.Errorf("while it waits: %s", r.body)
	}
	if _, err := e.admin.Exec(e.ctx, `update resonans_app.project_jobs set state = 'running', claim = gen_random_uuid(), storage_key = 'exports/dead',
		lease_until = now() - interval '1 second' where tenant_id = $1 and state = 'queued'`, p.ID); err != nil {
		t.Fatal(err)
	}
	remove(http.StatusNoContent)
	if n := e.count(`project_jobs where tenant_id = $1 and state = 'failed' and error_code = 'interrupted' and storage_key is null`, p.ID); n != 1 {
		t.Errorf("%d jobs were ended", n)
	}
	if n := e.count(`storage_deletions where storage_key = 'exports/dead'`); n != 1 {
		t.Error("what the dead server wrote is not deleted")
	}

	if _, err := e.store.OperatorPurgeProject(e.ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	svc := media.NewService(media.NewPostgresStore(e.app), files, media.NewURLBuilder(""))
	if _, err := svc.SweepDeletions(e.ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := files.Get(archive); ok || e.count(`project_jobs where tenant_id = $1`, p.ID) != 0 {
		t.Error("the archive outlived its project")
	}
}
