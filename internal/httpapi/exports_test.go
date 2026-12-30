package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/jobs"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/schema"
)

type failingExports struct{}

func (failingExports) Enqueue(context.Context, uuid.UUID, jobs.Kind, uuid.UUID) (jobs.Job, error) {
	return jobs.Job{}, errStoreDown
}

func (failingExports) Get(context.Context, uuid.UUID, uuid.UUID) (jobs.Job, error) {
	return jobs.Job{}, errStoreDown
}

func (failingExports) Standing(context.Context, uuid.UUID, jobs.Kind, uuid.UUID) (*jobs.Job, bool, error) {
	return nil, false, errStoreDown
}

// oneExport is a store with one job, the newest of whoever asked for it.
type oneExport struct {
	job  *jobs.Job
	busy bool
}

func (o oneExport) Enqueue(_ context.Context, tenant uuid.UUID, kind jobs.Kind, by uuid.UUID) (jobs.Job, error) {
	if o.busy {
		return jobs.Job{}, jobs.ErrActive
	}
	if o.job == nil {
		return jobs.Job{}, jobs.ErrNotFound // the project was deleted a moment ago
	}
	return jobs.Job{ID: uuid.New(), TenantID: tenant, Kind: kind, State: jobs.Queued, RequestedBy: by}, nil
}

func (o oneExport) Get(context.Context, uuid.UUID, uuid.UUID) (jobs.Job, error) {
	if o.job == nil {
		return jobs.Job{}, jobs.ErrNotFound
	}
	return *o.job, nil
}

func (o oneExport) Standing(_ context.Context, _ uuid.UUID, _ jobs.Kind, by uuid.UUID) (*jobs.Job, bool, error) {
	if o.job == nil || o.job.RequestedBy != by {
		return nil, o.busy, nil
	}
	return o.job, o.busy, nil
}

type unreadable struct{ *media.MemoryBackend }

func (unreadable) Open(string) (io.ReadSeekCloser, int64, error) { return nil, 0, syscall.EIO }

func exportCall(t *testing.T, e *Exports, person uuid.UUID, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	h := NewRouter(Deps{
		Store: content.NewMemoryStore(), Schemas: schema.Static{R: mustRegistry(t)}, Exports: e,
		Verifier: fixedVerifier{auth.Actor{Sub: "u", Tenant: tenantA, Role: auth.RoleAdmin, UserID: person}},
	})
	r := httptest.NewRequest(method, path, http.NoBody)
	r.Header.Set("Authorization", "Bearer x")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestExportStates(t *testing.T) {
	me := uuid.New()
	soon, past := time.Now().Add(time.Hour), time.Now().Add(-time.Hour)
	files := media.NewMemoryBackend()
	for name, c := range map[string]struct {
		store oneExport
		files media.PrivateStore
		want  string
	}{
		"never exported":                 {oneExport{}, files, `"available":true,"running":false,"export":null`},
		"another Admin's runs":           {oneExport{job: &jobs.Job{RequestedBy: uuid.New(), State: jobs.Running}, busy: true}, files, `"running":true,"export":null`},
		"storage that is public":         {oneExport{}, nil, `"available":false`},
		"waits":                          {oneExport{job: &jobs.Job{RequestedBy: me, State: jobs.Queued}, busy: true}, files, `"state":"queued","percent":0`},
		"runs":                           {oneExport{job: &jobs.Job{RequestedBy: me, State: jobs.Running, Done: 1, Total: 3}, busy: true}, files, `"state":"running","percent":33`},
		"all is copied, not yet closed":  {oneExport{job: &jobs.Job{RequestedBy: me, State: jobs.Running, Done: 3, Total: 3}, busy: true}, files, `"percent":99`},
		"ready":                          {oneExport{job: &jobs.Job{RequestedBy: me, State: jobs.Done, StorageKey: "k", SizeBytes: 7, FinishedAt: &past, ExpiresAt: &soon}}, files, `"sizeBytes":7,"expiresAt":`},
		"its time is up":                 {oneExport{job: &jobs.Job{RequestedBy: me, State: jobs.Done, StorageKey: "k", SizeBytes: 7, FinishedAt: &past, ExpiresAt: &past}}, files, `"state":"expired"`},
		"failed, and only its code says": {oneExport{job: &jobs.Job{RequestedBy: me, State: jobs.Failed, FinishedAt: &past, ErrorCode: "storage_full"}}, files, `"errorCode":"storage_full"`},
	} {
		w := exportCall(t, &Exports{Jobs: c.store, Files: c.files}, me, "GET", "/api/v1/exports")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), c.want) || strings.Contains(w.Body.String(), `"k"`) {
			t.Errorf("%s = %d %s; want %s", name, w.Code, w.Body, c.want)
		}
		if w.Header().Get("Cache-Control") != "private, no-store" {
			t.Errorf("%s may be cached", name)
		}
	}
}

func TestExportRefusals(t *testing.T) {
	me := uuid.New()
	at, soon := time.Now(), time.Now().Add(time.Hour)
	files := media.NewMemoryBackend()
	if err := files.Put(context.Background(), "k", "", []byte("zip")); err != nil {
		t.Fatal(err)
	}
	mine := func(change func(*jobs.Job)) oneExport {
		j := jobs.Job{Kind: jobs.KindExport, RequestedBy: me, State: jobs.Done, StorageKey: "k", FinishedAt: &at, ExpiresAt: &soon}
		change(&j)
		return oneExport{job: &j}
	}
	same := func(*jobs.Job) {}
	const start, download = "POST /api/v1/exports", "GET /api/v1/exports/00000000-0000-0000-0000-000000000001/download"
	for name, c := range map[string]struct {
		call    string
		exports *Exports
		person  uuid.UUID
		status  int
		says    string
	}{
		"not wired":              {start, nil, me, 501, "not configured"},
		"no person":              {start, &Exports{Jobs: oneExport{}, Files: files}, uuid.Nil, 403, "requires a signed-in person"},
		"a public storage":       {start, &Exports{Jobs: oneExport{}}, me, 501, "export_unavailable"},
		"one is running":         {start, &Exports{Jobs: oneExport{busy: true}, Files: files}, me, 409, `"error":"An export is already running"`},
		"a deleted project":      {start, &Exports{Jobs: oneExport{}, Files: files}, me, 404, "not found"},
		"started":                {start, &Exports{Jobs: mine(same), Files: files}, me, 202, `"state":"queued"`},
		"no such export":         {download, &Exports{Jobs: oneExport{}, Files: files}, me, 404, "not found"},
		"another Admin's":        {download, &Exports{Jobs: mine(same), Files: files}, uuid.New(), 404, "not found"},
		"another kind of job":    {download, &Exports{Jobs: mine(func(j *jobs.Job) { j.Kind = "other" }), Files: files}, me, 404, "not found"},
		"not ready":              {download, &Exports{Jobs: mine(func(j *jobs.Job) { j.State = jobs.Running }), Files: files}, me, 409, "export_not_ready"},
		"its time is up":         {download, &Exports{Jobs: mine(func(j *jobs.Job) { j.ExpiresAt = &at }), Files: files}, me, 410, "export_expired"},
		"its file is gone":       {download, &Exports{Jobs: mine(func(j *jobs.Job) { j.StorageKey = "gone" }), Files: files}, me, 410, "export_expired"},
		"a file nobody can read": {download, &Exports{Jobs: mine(same), Files: unreadable{files}}, me, 500, "internal error"},
		"not an id":              {strings.Replace(download, "00000000-0000-0000-0000-000000000001", "x", 1), &Exports{Jobs: mine(same), Files: files}, me, 0, ""},
	} {
		method, path, _ := strings.Cut(c.call, " ")
		w := exportCall(t, c.exports, c.person, method, path)
		if c.status == 0 {
			if w.Code/100 != 4 {
				t.Errorf("%s = %d", name, w.Code)
			}
			continue
		}
		if w.Code != c.status || !strings.Contains(w.Body.String(), c.says) {
			t.Errorf("%s = %d %s; want %d %s", name, w.Code, w.Body, c.status, c.says)
		}
		if !json.Valid(w.Body.Bytes()) {
			t.Errorf("%s answers no JSON: %s", name, w.Body)
		}
	}
}

func TestExportDownloadIsAnAttachment(t *testing.T) {
	me := uuid.New()
	at, soon := time.Date(2026, 5, 4, 3, 2, 1, 0, time.UTC), time.Now().Add(time.Hour)
	files := media.NewMemoryBackend()
	_ = files.Put(context.Background(), "k", "", []byte("the archive"))
	job := jobs.Job{Kind: jobs.KindExport, RequestedBy: me, State: jobs.Done, StorageKey: "k", FinishedAt: &at, ExpiresAt: &soon}
	w := exportCall(t, &Exports{Jobs: oneExport{job: &job}, Files: files}, me, "GET", "/api/v1/exports/"+uuid.NewString()+"/download")
	if w.Code != http.StatusOK || w.Body.String() != "the archive" {
		t.Fatalf("download = %d %s", w.Code, w.Body)
	}
	for k, want := range map[string]string{
		"Content-Type": "application/zip", "Content-Disposition": `attachment; filename=resotone-export-2026-05-04.zip`,
		"Cache-Control": "private, no-store", "X-Content-Type-Options": "nosniff", "Content-Length": "11",
	} {
		if got := w.Header().Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
}
