package httpapi

import (
	"context"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/jobs"
	"github.com/30blackbirds/resotone/internal/media"
)

// ExportJobs is what the export routes ask of the job store (jobs.Store).
type ExportJobs interface {
	Enqueue(ctx context.Context, tenant uuid.UUID, kind jobs.Kind, by uuid.UUID) (jobs.Job, error)
	Get(ctx context.Context, tenant, id uuid.UUID) (jobs.Job, error)
	Standing(ctx context.Context, tenant uuid.UUID, kind jobs.Kind, by uuid.UUID) (mine *jobs.Job, running bool, err error)
}

// Exports backs the export routes (US-R318).
type Exports struct {
	Jobs ExportJobs
	// Files keeps the archives; nil when the storage in use would make them
	// public, and then nothing is exported.
	Files media.PrivateStore
}

// exportRoutes are the export of a project. An archive holds everything in it,
// so they need an Admin, and a person: an API key never has the role, and the
// one who may fetch an archive is the one who asked for it.
func (h *Handlers) exportRoutes() []Route {
	return []Route{
		{"GET /api/v1/exports", auth.RoleAdmin, h.getExport},
		{"POST /api/v1/exports", auth.RoleAdmin, h.startExport},
		{"GET /api/v1/exports/{id}/download", auth.RoleAdmin, h.downloadExport},
	}
}

// exportState is where the caller's export is.
type exportState struct {
	ID uuid.UUID `json:"id"`
	// State is queued, running, done, failed or expired.
	State string `json:"state"`
	// Percent is how far a running one is.
	Percent    int        `json:"percent"`
	CreatedAt  time.Time  `json:"createdAt"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	SizeBytes  int64      `json:"sizeBytes,omitempty"`
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
	ErrorCode  string     `json:"errorCode,omitempty"`
}

const exportExpired = "expired"

func exportFrom(j jobs.Job) *exportState {
	out := &exportState{ID: j.ID, State: string(j.State), CreatedAt: j.CreatedAt, FinishedAt: j.FinishedAt, ErrorCode: j.ErrorCode}
	switch {
	case j.Expired(time.Now()):
		out.State = exportExpired
	case j.State == jobs.Done:
		out.SizeBytes, out.ExpiresAt = j.SizeBytes, j.ExpiresAt
		fallthrough
	default:
		out.Percent = j.Percent()
	}
	return out
}

// exportCaller is the project and the person of a request to the export
// routes. It answers one that has none, and a server that cannot export.
func (h *Handlers) exportCaller(w http.ResponseWriter, r *http.Request) (project, person uuid.UUID, ok bool) {
	project, ok = h.tenant(w, r)
	if !ok {
		return
	}
	actor, _ := auth.ActorFromContext(r.Context())
	switch {
	case actor.UserID == uuid.Nil:
		writeJSON(w, http.StatusForbidden, errBody("requires a signed-in person"))
	case h.exports == nil:
		writeJSON(w, http.StatusNotImplemented, errBody("exports are not configured"))
	default:
		w.Header().Set("Cache-Control", "private, no-store")
		return project, actor.UserID, true
	}
	return uuid.Nil, uuid.Nil, false
}

// getExport answers the caller's newest export, and whether one is running in
// the project, theirs or another Admin's.
func (h *Handlers) getExport(w http.ResponseWriter, r *http.Request) {
	project, person, ok := h.exportCaller(w, r)
	if !ok {
		return
	}
	var out struct {
		// Available is false where the storage cannot keep an archive private.
		Available bool         `json:"available"`
		Running   bool         `json:"running"`
		Export    *exportState `json:"export"`
	}
	out.Available = h.exports.Files != nil
	mine, running, err := h.exports.Jobs.Standing(r.Context(), project, jobs.KindExport, person)
	if err != nil {
		h.internalErr(w, "export_store_failed", err)
		return
	}
	out.Running = running
	if mine != nil {
		out.Export = exportFrom(*mine)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handlers) startExport(w http.ResponseWriter, r *http.Request) {
	project, person, ok := h.exportCaller(w, r)
	if !ok {
		return
	}
	if h.exports.Files == nil {
		writeJSON(w, http.StatusNotImplemented, codedErr("export_unavailable", "the storage of this installation cannot keep an export private"))
		return
	}
	j, err := h.exports.Jobs.Enqueue(r.Context(), project, jobs.KindExport, person)
	switch {
	case errors.Is(err, jobs.ErrActive):
		writeJSON(w, http.StatusConflict, codedErr("export_running", "An export is already running"))
	case errors.Is(err, jobs.ErrNotFound):
		writeJSON(w, http.StatusNotFound, errBody("not found"))
	case err != nil:
		h.internalErr(w, "export_store_failed", err)
	default:
		h.auditEvent(r, "project.export.requested", j.ID)
		writeJSON(w, http.StatusAccepted, exportFrom(j))
	}
}

// downloadExport answers the archive, to the Admin who asked for it. The role
// was read for this request, so one that was taken away counts from the next.
func (h *Handlers) downloadExport(w http.ResponseWriter, r *http.Request) {
	project, person, ok := h.exportCaller(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	j, err := h.exports.Jobs.Get(r.Context(), project, id)
	if err != nil && !errors.Is(err, jobs.ErrNotFound) {
		h.internalErr(w, "export_store_failed", err)
		return
	}
	if err != nil || j.Kind != jobs.KindExport || j.RequestedBy != person || h.exports.Files == nil {
		writeJSON(w, http.StatusNotFound, errBody("not found"))
		return
	}
	gone := func() {
		writeJSON(w, http.StatusGone, codedErr("export_expired", "the export has been deleted; start a new one"))
	}
	if j.Expired(time.Now()) {
		gone()
		return
	}
	if j.State != jobs.Done {
		writeJSON(w, http.StatusConflict, codedErr("export_not_ready", "the export is not ready"))
		return
	}
	f, _, err := h.exports.Files.Open(j.StorageKey)
	if errors.Is(err, fs.ErrNotExist) {
		gone()
		return
	}
	if err != nil {
		h.internalErr(w, "export_file_failed", err)
		return
	}
	defer func() { _ = f.Close() }()
	h.auditEvent(r, "project.export.downloaded", j.ID)
	name := "resotone-export-" + j.FinishedAt.UTC().Format(time.DateOnly) + ".zip"
	attachment(w, "application/zip", name)
	http.ServeContent(w, r, "", *j.FinishedAt, f)
}

// attachment sets the headers of a file that is saved, never shown.
func attachment(w http.ResponseWriter, contentType, name string) {
	hd := w.Header()
	hd.Set("Content-Type", contentType)
	hd.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	hd.Set("Cache-Control", "private, no-store")
}
