package httpapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/csvfile"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/settings"
)

// listRoutes are the routes of the project's lists (US-R250 to US-R258,
// US-R264): everyone in the project reads them, only an admin changes them.
func (h *Handlers) listRoutes(viewer, admin authRole) []Route {
	return []Route{
		{"GET /api/v1/lists", viewer, h.listLists},
		{"POST /api/v1/lists", admin, h.createList},
		{"GET /api/v1/lists/{list}", viewer, h.getList},
		{"PATCH /api/v1/lists/{list}", admin, h.updateList},
		{"DELETE /api/v1/lists/{list}", admin, h.deleteList},
		{"GET /api/v1/lists/{list}/usage", viewer, h.listUsage},
		{"GET /api/v1/lists/{list}/entries", viewer, h.listEntries},
		{"POST /api/v1/lists/{list}/entries", admin, h.addListEntries},
		{"PATCH /api/v1/lists/{list}/entries/{value}", admin, h.updateListEntry},
		{"GET /api/v1/lists/{list}/entries/{value}/usage", viewer, h.listEntryUse},
		{"POST /api/v1/lists/{list}/entries/{value}/move", admin, h.moveListEntry},
		{"DELETE /api/v1/lists/{list}/entries/{value}", admin, h.deleteListEntry},
		{"POST /api/v1/lists/{list}/import", admin, h.importList},
		{"GET /api/v1/lists/{list}/export", viewer, h.exportList},
	}
}

// withLists opens a lists handler: the service is configured and the caller
// has a tenant.
func (h *Handlers) withLists(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	tid, ok := h.tenant(w, r)
	if ok && h.lists == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("lists are not configured"))
		return uuid.Nil, false
	}
	return tid, ok
}

// listErr answers an error from the lists service with its status.
func (h *Handlers) listErr(w http.ResponseWriter, err error) {
	var inUse *lists.InUseError
	var bad *lists.CSVError
	var changed *lists.CheckChangedError
	switch {
	case errors.As(err, &inUse) && inUse.Use != nil:
		writeJSON(w, http.StatusConflict, map[string]any{"code": "value_in_use", "error": inUse.Error(), "use": inUse.Use})
	case errors.As(err, &inUse):
		writeJSON(w, http.StatusConflict, map[string]any{"code": "list_in_use", "error": inUse.Error(), "fields": inUse.Fields})
	case errors.As(err, &changed):
		writeJSON(w, http.StatusConflict, map[string]any{"code": "list_changed", "error": changed.Error(), "check": changed.Check})
	case errors.As(err, &bad):
		body := map[string]any{"error": bad.Error(), "line": bad.Line}
		if len(bad.Rows) > 0 {
			body["rows"] = bad.Rows
		}
		writeJSON(w, http.StatusUnprocessableEntity, body)
	case errors.Is(err, lists.ErrNotFound):
		writeJSON(w, http.StatusNotFound, errBody("not found"))
	case errors.Is(err, lists.ErrConflict):
		writeJSON(w, http.StatusConflict, errBody("the name or value is already taken"))
	case errors.Is(err, lists.ErrTooLarge):
		writeJSON(w, http.StatusRequestEntityTooLarge, errBody(fmt.Sprintf(
			"a list file is at most %d KiB and %d rows", lists.MaxCSVBytes>>10, lists.MaxEntries)))
	case errors.Is(err, lists.ErrInvalid):
		writeJSON(w, http.StatusUnprocessableEntity, errBody(err.Error()))
	default:
		h.internalErr(w, "lists_error", err)
	}
}

// internalErr logs an unexpected error and answers 500.
func (h *Handlers) internalErr(w http.ResponseWriter, event string, err error) {
	if h.log != nil {
		h.log.Error(event, "err", err)
	}
	writeJSON(w, http.StatusInternalServerError, errBody("internal error"))
}

func (h *Handlers) listLists(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withLists(w, r)
	if !ok {
		return
	}
	out, err := h.lists.Lists(r.Context(), tid)
	if err != nil {
		h.listErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"lists": out})
}

func (h *Handlers) createList(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withLists(w, r)
	if !ok {
		return
	}
	var in lists.NewList
	if !decodeJSON(w, r, &in) {
		return
	}
	l, err := h.lists.Create(r.Context(), tid, in)
	if err != nil {
		h.listErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, l)
}

func (h *Handlers) getList(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withLists(w, r)
	if !ok {
		return
	}
	l, err := h.lists.Get(r.Context(), tid, r.PathValue("list"))
	if err != nil {
		h.listErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (h *Handlers) updateList(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withLists(w, r)
	if !ok {
		return
	}
	var p lists.Patch
	if !decodeJSON(w, r, &p) {
		return
	}
	l, err := h.lists.Update(r.Context(), tid, r.PathValue("list"), p)
	if err != nil {
		h.listErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (h *Handlers) deleteList(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withLists(w, r)
	if !ok {
		return
	}
	if err := h.lists.Delete(r.Context(), tid, r.PathValue("list")); err != nil {
		h.listErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) listUsage(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withLists(w, r)
	if !ok {
		return
	}
	fields, err := h.lists.Used(r.Context(), tid, r.PathValue("list"))
	if err != nil {
		h.listErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"fields": fields})
}

func (h *Handlers) listEntries(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withLists(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	limit, err1 := atoiOr(q.Get("limit"), 0)
	offset, err2 := atoiOr(q.Get("offset"), 0)
	if err1 != nil || err2 != nil {
		writeJSON(w, http.StatusBadRequest, errBody("limit and offset are whole numbers"))
		return
	}
	page, err := h.lists.Entries(r.Context(), tid, r.PathValue("list"),
		lists.Query{Search: q.Get("search"), Limit: limit, Offset: offset})
	if err != nil {
		h.listErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

// atoiOr is s as a number, or def when s is empty.
func atoiOr(s string, def int) (int, error) {
	if s == "" {
		return def, nil
	}
	return strconv.Atoi(s)
}

func (h *Handlers) addListEntries(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withLists(w, r)
	if !ok {
		return
	}
	var in struct {
		Entries []lists.Entry `json:"entries"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := h.lists.AddEntries(r.Context(), tid, r.PathValue("list"), in.Entries)
	if err != nil {
		h.listErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"entries": out})
}

func (h *Handlers) updateListEntry(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withLists(w, r)
	if !ok {
		return
	}
	var p lists.EntryPatch
	if !decodeJSON(w, r, &p) {
		return
	}
	e, err := h.lists.UpdateEntry(r.Context(), tid, r.PathValue("list"), r.PathValue("value"), p)
	if err != nil {
		h.listErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

// listEntryUse says who holds a value, which is what deleting it asks about.
func (h *Handlers) listEntryUse(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withLists(w, r)
	if !ok {
		return
	}
	u, err := h.lists.EntryUse(r.Context(), tid, r.PathValue("list"), r.PathValue("value"))
	if err != nil {
		h.listErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (h *Handlers) moveListEntry(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withLists(w, r)
	if !ok {
		return
	}
	var in struct {
		Position *int `json:"position"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Position == nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody("position is required"))
		return
	}
	if err := h.lists.MoveEntry(r.Context(), tid, r.PathValue("list"), r.PathValue("value"), *in.Position); err != nil {
		h.listErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// deleteListEntry removes a value. One that is in use takes ?confirm, from the
// use the caller was shown.
func (h *Handlers) deleteListEntry(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withLists(w, r)
	if !ok {
		return
	}
	if err := h.lists.DeleteEntry(r.Context(), tid, r.PathValue("list"), r.PathValue("value"), r.URL.Query().Get("confirm")); err != nil {
		h.listErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// importList reads a CSV file, as the multipart field "file" or as the whole
// body with a text/csv content type. With ?check=1 it says what the file would
// do and stores nothing; ?confirm names such a check.
func (h *Handlers) importList(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withLists(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	checking := q.Get("check") != ""
	if checking && q.Get("check") != "1" {
		writeJSON(w, http.StatusBadRequest, errBody("check must be 1"))
		return
	}
	languages, err := h.projectLanguages(r.Context(), tid)
	if err != nil {
		h.internalErr(w, "lists_error", err)
		return
	}
	file, ok := h.listFile(w, r, languages.All)
	if !ok {
		return
	}
	if checking {
		c, err := h.lists.CheckImport(r.Context(), tid, r.PathValue("list"), file)
		if err != nil {
			h.listErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, c)
		return
	}
	res, err := h.lists.Import(r.Context(), tid, r.PathValue("list"), file, q.Get("confirm"))
	if err != nil {
		h.listErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// listFile reads the CSV file of an import; it has answered when it returns
// false.
func (h *Handlers) listFile(w http.ResponseWriter, r *http.Request, languages []string) (lists.File, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, lists.MaxCSVBytes+uploadFormSlack)
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	var body io.Reader = r.Body
	switch mt {
	case "multipart/form-data":
		file, _, err := r.FormFile("file")
		if isTooLarge(err) {
			h.listErr(w, lists.ErrTooLarge)
			return lists.File{}, false
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, errBody(`send the CSV file as the multipart field "file"`))
			return lists.File{}, false
		}
		defer func() { _ = file.Close() }()
		body = file
	case "text/csv":
	default:
		writeJSON(w, http.StatusUnsupportedMediaType, errBody("send a CSV file (text/csv or multipart/form-data)"))
		return lists.File{}, false
	}
	f, err := lists.ParseCSV(body, languages)
	if isTooLarge(err) {
		err = lists.ErrTooLarge
	}
	if err != nil {
		h.listErr(w, err)
		return lists.File{}, false
	}
	return f, true
}

// projectLanguages are the project's languages.
func (h *Handlers) projectLanguages(ctx context.Context, tenant uuid.UUID) (settings.Languages, error) {
	if h.settings == nil {
		return settings.Only(h.defaultLocale), nil
	}
	return settings.ProjectLanguages(ctx, h.settings, tenant, h.defaultLocale)
}

func isTooLarge(err error) bool {
	var mbe *http.MaxBytesError
	return errors.As(err, &mbe)
}

// exportList downloads a list as <list>.csv: a value column and a name column
// for each language of the project and each one ?languages names. Names in a
// language the project no longer has are left out, and kept in the list.
func (h *Handlers) exportList(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withLists(w, r)
	if !ok {
		return
	}
	name := r.PathValue("list")
	languages, err := h.projectLanguages(r.Context(), tid)
	if err != nil {
		h.internalErr(w, "lists_error", err)
		return
	}
	locales := languages.All
	for _, loc := range strings.Split(r.URL.Query().Get("languages"), ",") {
		loc = strings.TrimSpace(loc)
		if loc == "" {
			continue
		}
		if !lists.ValidLocale(loc) {
			writeJSON(w, http.StatusBadRequest, errBody(fmt.Sprintf("%q is not a language code", loc)))
			return
		}
		if !slices.Contains(locales, loc) {
			locales = append(locales, loc)
		}
	}
	entries, err := h.lists.Export(r.Context(), tid, name)
	if err != nil {
		h.listErr(w, err)
		return
	}
	w.Header().Set("Content-Type", csvfile.ContentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name + ".csv"}))
	w.WriteHeader(http.StatusOK)
	if err := lists.WriteCSV(w, entries, locales); err != nil && h.log != nil {
		h.log.Error("list_export_write", "err", err)
	}
}
