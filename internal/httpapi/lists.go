package httpapi

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/lists"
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
	switch {
	case errors.As(err, &inUse):
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": inUse.Error(), "fields": inUse.Fields, "documents": inUse.Documents,
		})
	case errors.As(err, &bad):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": bad.Error(), "line": bad.Line})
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

func (h *Handlers) deleteListEntry(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withLists(w, r)
	if !ok {
		return
	}
	if err := h.lists.DeleteEntry(r.Context(), tid, r.PathValue("list"), r.PathValue("value")); err != nil {
		h.listErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// importList reads a CSV file, as the multipart field "file" or as the whole
// body with a text/csv content type.
func (h *Handlers) importList(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withLists(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, lists.MaxCSVBytes+uploadFormSlack)
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	var (
		entries []lists.Entry
		locales []string
		err     error
	)
	switch mt {
	case "multipart/form-data":
		file, _, ferr := r.FormFile("file")
		if ferr != nil {
			if isTooLarge(ferr) {
				h.listErr(w, lists.ErrTooLarge)
				return
			}
			writeJSON(w, http.StatusBadRequest, errBody(`send the CSV file as the multipart field "file"`))
			return
		}
		defer func() { _ = file.Close() }()
		entries, locales, err = lists.ParseCSV(file)
	case "text/csv":
		entries, locales, err = lists.ParseCSV(r.Body)
	default:
		writeJSON(w, http.StatusUnsupportedMediaType, errBody("send a CSV file (text/csv or multipart/form-data)"))
		return
	}
	if isTooLarge(err) {
		err = lists.ErrTooLarge
	}
	if err != nil {
		h.listErr(w, err)
		return
	}
	res, err := h.lists.Import(r.Context(), tid, r.PathValue("list"), entries, locales)
	if err != nil {
		h.listErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func isTooLarge(err error) bool {
	var mbe *http.MaxBytesError
	return errors.As(err, &mbe)
}

// exportList downloads a list as <list>.csv: a value column and a name column
// for each language its entries use and each one ?languages names, so a
// project's languages are columns even before any entry has a name in them.
func (h *Handlers) exportList(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withLists(w, r)
	if !ok {
		return
	}
	name := r.PathValue("list")
	l, err := h.lists.Get(r.Context(), tid, name)
	if err != nil {
		h.listErr(w, err)
		return
	}
	locales := l.Languages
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
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name + ".csv"}))
	w.WriteHeader(http.StatusOK)
	if err := lists.WriteCSV(w, entries, locales); err != nil && h.log != nil {
		h.log.Error("list_export_write", "err", err)
	}
}
