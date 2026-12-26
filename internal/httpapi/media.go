package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/media"
)

// The media library's editor API (redesign PR 9). Every route takes the project
// from the verified actor, like every other /api/v1 route; nothing here reads a
// project from the path or the body.

// Paging of the library: a page is enough tiles to fill a large screen twice.
const (
	defaultAssetPage = 60
	maxAssetPage     = 200
)

type assetResponse struct {
	media.Asset
	URL string `json:"url"`
	// PreviewURL is a small rendition for a tile, empty when the file has no
	// picture to show.
	PreviewURL string        `json:"previewUrl"`
	SrcSet     *media.SrcSet `json:"srcset,omitempty"`
}

func (h *Handlers) assetWithURL(a media.Asset) assetResponse {
	out := assetResponse{Asset: a, URL: h.media.URL(a, media.Transform{}), PreviewURL: h.media.PreviewURL(a)}
	if set, ok := h.media.SrcSet(a); ok {
		out.SrcSet = &set
	}
	return out
}

// auditEvent marks an action on the request's span and writes the audit line
// Activity will read from (PR 11). Ids, kinds, names of components and counts
// only: never a file name, alt text, tag or a value someone typed.
func (h *Handlers) auditEvent(r *http.Request, event string, target uuid.UUID, kv ...any) {
	attrs := make([]attribute.KeyValue, 0, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		k, _ := kv[i].(string)
		switch v := kv[i+1].(type) {
		case int:
			attrs = append(attrs, attribute.Int(k, v))
		case int64:
			attrs = append(attrs, attribute.Int64(k, v))
		default:
			attrs = append(attrs, attribute.String(k, toString(v)))
		}
	}
	trace.SpanFromContext(r.Context()).AddEvent(event, trace.WithAttributes(attrs...))
	if h.log == nil {
		return
	}
	actor, _ := auth.ActorFromContext(r.Context())
	h.log.Info(event, append([]any{"tenant", actor.Tenant, "by", actor.UserID.String(), "target", target.String()}, kv...)...)
}

func toString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case []string:
		return strings.Join(t, ",")
	default:
		b, _ := json.Marshal(t)
		return string(b)
	}
}

// pathID parses the {id} path value, answering 400 itself when it is not one.
func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid id"))
		return uuid.Nil, false
	}
	return id, true
}

// readUpload reads the multipart field "file", up to the installation's cap.
// It answers 400 or 413 itself and returns false then.
func readUpload(w http.ResponseWriter, r *http.Request) (string, []byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+uploadFormSlack)
	file, header, err := r.FormFile("file")
	if tooLarge := new(http.MaxBytesError); errors.As(err, &tooLarge) {
		writeTooLarge(w, maxUploadBytes)
		return "", nil, false
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("expected multipart form field 'file'"))
		return "", nil, false
	}
	defer func() { _ = file.Close() }()
	// One byte past the cap is enough to know the file is too large.
	data, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("could not read upload"))
		return "", nil, false
	}
	if len(data) > maxUploadBytes {
		writeTooLarge(w, maxUploadBytes)
		return "", nil, false
	}
	return header.Filename, data, true
}

func writeTooLarge(w http.ResponseWriter, max int64) {
	writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{
		"error": "the file is larger than " + humanBytes(max), "code": "too_large", "maxBytes": max,
	})
}

// humanBytes says a size the way the 413 message has always said the cap.
func humanBytes(n int64) string {
	if n >= 1<<20 && n%(1<<20) == 0 {
		return strconv.FormatInt(n>>20, 10) + " MiB"
	}
	return strconv.FormatInt(n, 10) + " bytes"
}

// uploadAsset stores one file. Studio sends one request per file, so a refused
// or failed file never stops the others of a drop.
func (h *Handlers) uploadAsset(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	name, data, ok := readUpload(w, r)
	if !ok {
		return
	}
	in := media.UploadInput{Filename: name, Data: data}
	if f := r.FormValue("folder"); f != "" {
		id, err := uuid.Parse(f)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, errBody("invalid folder"))
			return
		}
		in.Folder = &id
	}
	switch r.FormValue("duplicate") {
	case "", "keep":
	case "refuse":
		in.RefuseDuplicate = true
	default:
		writeJSON(w, http.StatusBadRequest, errBody("duplicate must be keep or refuse"))
		return
	}
	// The client's Content-Type is not passed on: the media service decides
	// the type from the bytes (KH-1011).
	a, err := h.media.Add(r.Context(), tid, in)
	if err != nil {
		h.writeUploadErr(w, r, err)
		return
	}
	h.auditEvent(r, "media.uploaded", a.ID, "kind", string(media.KindOf(a.Mime)), "bytes", a.SizeBytes)
	writeJSON(w, http.StatusCreated, h.assetWithURL(a))
}

// listAssets answers one page of the library, the total that match (for the
// header count) and the project's rules (for the check before an upload).
func (h *Handlers) listAssets(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	f, err := assetFilter(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody(err.Error()))
		return
	}
	page, err := h.media.List(r.Context(), tid, f)
	if err != nil {
		// Through writeMediaErr like every other media route: it answers the
		// same 500, and it is the one that LOGS the cause. Writing the 500
		// here directly left a failing asset library with no trace.
		h.writeMediaErr(w, r, err)
		return
	}
	rules, err := h.media.Rules(r.Context(), tid)
	if err != nil {
		h.writeMediaErr(w, r, err)
		return
	}
	out := make([]assetResponse, 0, len(page.Assets))
	for _, a := range page.Assets {
		out = append(out, h.assetWithURL(a))
	}
	body := map[string]any{"assets": out, "total": page.Total, "rules": rules, "nextCursor": nil}
	if page.Next != nil {
		body["nextCursor"] = encodeCursor(*page.Next)
	}
	writeJSON(w, http.StatusOK, body)
}

// assetFilter reads the listing's query. A filter is never ignored: a value
// it cannot read is a 400 that names it.
func assetFilter(r *http.Request) (media.ListFilter, error) {
	q := r.URL.Query()
	f := media.ListFilter{Query: q.Get("q"), Limit: defaultAssetPage}
	// Same rule as documents: anything other than the two known values — a
	// typo included — lists live assets only. The failure direction that
	// matters is never showing deleted content by accident.
	switch q.Get("deleted") {
	case "only":
		f.Deleted = media.DeletedOnly
	case "include":
		f.Deleted = media.DeletedInclude
	}
	if v := q.Get("folder"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return f, errors.New("invalid folder")
		}
		f.Folder = &id
	}
	kinds, err := media.ParseKindFilter(q.Get("kind"))
	if err != nil {
		return f, errors.New("kind must be image, document, video or audio")
	}
	f.Kinds = kinds
	switch q.Get("unused") {
	case "", "false":
	case "true":
		f.Unused = true
	default:
		return f, errors.New("unused must be true or false")
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxAssetPage {
			return f, errors.New("limit must be 1 to " + strconv.Itoa(maxAssetPage))
		}
		f.Limit = n
	}
	if v := q.Get("cursor"); v != "" {
		c, err := decodeCursor(v)
		if err != nil {
			return f, errors.New("invalid cursor")
		}
		f.After = &c
	}
	return f, nil
}

// A cursor is opaque to the client: base64 of "<unix nanoseconds>.<id>".
func encodeCursor(c media.Cursor) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(c.CreatedAt.UnixNano(), 10) + "." + c.ID.String()))
}

func decodeCursor(s string) (media.Cursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return media.Cursor{}, err
	}
	ts, idStr, ok := strings.Cut(string(b), ".")
	if !ok {
		return media.Cursor{}, errors.New("cursor")
	}
	ns, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return media.Cursor{}, err
	}
	id, err := uuid.Parse(idStr)
	if err != nil {
		return media.Cursor{}, err
	}
	return media.Cursor{CreatedAt: time.Unix(0, ns).UTC(), ID: id}, nil
}

func (h *Handlers) getAsset(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, err := h.media.Get(r.Context(), tid, id)
	if err != nil {
		h.writeMediaErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, h.assetWithURL(a))
}

// assetPatch is the body of PATCH /api/v1/assets/{id}. folderId and focus are
// raw so that a key sent as null (move to the top level, clear the point) is
// told apart from a key not sent.
type assetPatch struct {
	Filename   *string           `json:"filename"`
	Alt        *string           `json:"alt"`
	AltTexts   map[string]string `json:"altTexts"`
	Decorative *bool             `json:"decorative"`
	Copyright  *string           `json:"copyright"`
	Tags       *[]string         `json:"tags"`
	FolderID   json.RawMessage   `json:"folderId"`
	Focus      json.RawMessage   `json:"focus"`
}

func (b assetPatch) toPatch() (media.Patch, error) {
	p := media.Patch{
		Filename: b.Filename, Alt: b.Alt, AltTexts: b.AltTexts, Decorative: b.Decorative,
		Copyright: b.Copyright, Tags: b.Tags,
	}
	if b.FolderID != nil {
		p.FolderSet = true
		if err := json.Unmarshal(b.FolderID, &p.Folder); err != nil {
			return p, errors.New("folderId must be a folder id or null")
		}
	}
	if b.Focus != nil {
		p.FocusSet = true
		if err := json.Unmarshal(b.Focus, &p.Focus); err != nil {
			return p, errors.New("focus must be {x, y} or null")
		}
	}
	return p, nil
}

// changed names the properties a patch sets, for telemetry.
func (b assetPatch) changed() []string {
	var out []string
	for name, set := range map[string]bool{
		"filename": b.Filename != nil, "alt": b.Alt != nil, "altTexts": b.AltTexts != nil,
		"decorative": b.Decorative != nil, "copyright": b.Copyright != nil,
		"tags": b.Tags != nil, "folder": b.FolderID != nil, "focus": b.Focus != nil,
	} {
		if set {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// patchAsset changes a file's details. Studio saves one field at a time, as the
// person leaves it; the last save of a field wins.
func (h *Handlers) patchAsset(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body assetPatch
	if !decodeJSON(w, r, &body) {
		return
	}
	p, err := body.toPatch()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody(err.Error()))
		return
	}
	// The main language has one place, so its text can never be two texts.
	if _, ok := p.AltTexts[h.defaultLocale]; ok {
		h.writeMediaErr(w, r, fmt.Errorf("%w: the alt text in %s is alt, not altTexts", media.ErrInvalid, h.defaultLocale))
		return
	}
	a, err := h.media.Update(r.Context(), tid, id, p)
	if err != nil {
		h.writeMediaErr(w, r, err)
		return
	}
	event, changed := "media.updated", body.changed()
	if slices.Equal(changed, []string{"folder"}) {
		event = "media.moved"
	}
	h.auditEvent(r, event, a.ID, "properties", changed)
	writeJSON(w, http.StatusOK, h.assetWithURL(a))
}

// replaceAsset gives a file new bytes and keeps everything else.
func (h *Handlers) replaceAsset(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	name, data, ok := readUpload(w, r)
	if !ok {
		return
	}
	a, err := h.media.Replace(r.Context(), tid, id, name, data)
	if err != nil {
		h.writeUploadErr(w, r, err)
		return
	}
	h.auditEvent(r, "media.replaced", a.ID, "kind", string(media.KindOf(a.Mime)), "bytes", a.SizeBytes)
	writeJSON(w, http.StatusOK, h.assetWithURL(a))
}

// assetUsage lists the documents that use a file.
func (h *Handlers) assetUsage(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	uses, err := h.media.Uses(r.Context(), tid, id)
	if err != nil {
		h.writeMediaErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"uses": uses})
}

// downloadAsset answers the original bytes under the file's name, as an
// attachment. Where the backend cannot read bytes back (a CDN storage zone),
// the person is sent to the file's URL.
func (h *Handlers) downloadAsset(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, f, err := h.media.Open(r.Context(), tid, id)
	if errors.Is(err, media.ErrNotServable) {
		http.Redirect(w, r, h.media.URL(a, media.Transform{}), http.StatusFound)
		return
	}
	if err != nil {
		h.writeMediaErr(w, r, err)
		return
	}
	defer func() { _ = f.Close() }()
	hd := w.Header()
	hd.Set("Content-Type", a.Mime)
	hd.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": a.Filename}))
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	hd.Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, "", a.UpdatedAt, f)
}

// previewAsset answers an image's small picture, in the bin or not. Where the
// backend cannot read bytes back, the person is sent to the picture's URL.
func (h *Handlers) previewAsset(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, err := h.media.ServePreview(w, r, tid, id)
	switch {
	case errors.Is(err, media.ErrNotServable):
		http.Redirect(w, r, h.media.PreviewURL(a), http.StatusFound)
	case err != nil:
		h.writeMediaErr(w, r, err)
	}
}

// deleteAsset moves an unused file to the bin; a used one is refused with the
// documents that use it. The bytes stay in storage, which is what makes the
// undo real — see media.Service.Delete for the non-goals.
func (h *Handlers) deleteAsset(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, err := h.media.Delete(r.Context(), tid, id)
	if err != nil {
		var inUse *media.InUseError
		if errors.As(err, &inUse) {
			h.auditEvent(r, "media.delete_refused", id, "uses", len(inUse.Uses))
		}
		h.writeMediaErr(w, r, err)
		return
	}
	h.auditEvent(r, "media.deleted", a.ID)
	writeJSON(w, http.StatusOK, h.assetWithURL(a))
}

// purgeAsset removes a file in the bin for good: its record, then its bytes.
// A file that is not in the bin is a conflict.
func (h *Handlers) purgeAsset(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, err := h.media.Purge(r.Context(), tid, id)
	if err != nil {
		h.writeMediaErr(w, r, err)
		return
	}
	h.auditEvent(r, "media.purged", a.ID)
	w.WriteHeader(http.StatusNoContent)
}

// restoreAsset brings one back out of the bin.
func (h *Handlers) restoreAsset(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, err := h.media.Restore(r.Context(), tid, id)
	if err != nil {
		h.writeMediaErr(w, r, err)
		return
	}
	h.auditEvent(r, "media.restored", a.ID)
	writeJSON(w, http.StatusOK, h.assetWithURL(a))
}

func (h *Handlers) listAssetFolders(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	fs, err := h.media.Folders(r.Context(), tid)
	if err != nil {
		h.writeMediaErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"folders": fs})
}

type folderBody struct {
	Name string `json:"name"`
}

func (h *Handlers) createAssetFolder(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	var body folderBody
	if !decodeJSON(w, r, &body) {
		return
	}
	f, err := h.media.CreateFolder(r.Context(), tid, body.Name)
	if err != nil {
		h.writeMediaErr(w, r, err)
		return
	}
	h.auditEvent(r, "media.folder_created", f.ID)
	writeJSON(w, http.StatusCreated, f)
}

func (h *Handlers) renameAssetFolder(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body folderBody
	if !decodeJSON(w, r, &body) {
		return
	}
	f, err := h.media.RenameFolder(r.Context(), tid, id, body.Name)
	if err != nil {
		h.writeMediaErr(w, r, err)
		return
	}
	h.auditEvent(r, "media.folder_renamed", f.ID)
	writeJSON(w, http.StatusOK, f)
}

func (h *Handlers) deleteAssetFolder(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.media.DeleteFolder(r.Context(), tid, id); err != nil {
		h.writeMediaErr(w, r, err)
		return
	}
	h.auditEvent(r, "media.folder_deleted", id)
	w.WriteHeader(http.StatusNoContent)
}

// writeUploadErr is writeMediaErr for an upload or a replace: an unexpected
// failure (storage, the database) is "upload failed", logged as
// asset_upload_error, so an editor knows which file to try again.
func (h *Handlers) writeUploadErr(w http.ResponseWriter, r *http.Request, err error) {
	if h.writeKnownMediaErr(w, r, err) {
		return
	}
	if h.log != nil {
		h.log.Error("asset_upload_error", "err", err)
	}
	writeJSON(w, http.StatusInternalServerError, errBody("upload failed"))
}

// writeMediaErr maps media errors to status codes, each with a stable code
// beside the message. Deleted is 409, not 404: an editor who deleted a file
// and then cannot find it needs to know it is one click from coming back, and
// "never existed" is a different answer.
func (h *Handlers) writeMediaErr(w http.ResponseWriter, r *http.Request, err error) {
	if h.writeKnownMediaErr(w, r, err) {
		return
	}
	if h.log != nil {
		h.log.Error("media_store_error", "err", err)
	}
	writeJSON(w, http.StatusInternalServerError, errBody("internal error"))
}

// writeKnownMediaErr answers an error the media service names, and reports
// whether it did.
func (h *Handlers) writeKnownMediaErr(w http.ResponseWriter, r *http.Request, err error) bool {
	var (
		tooLarge   *media.TooLargeError
		inUse      *media.InUseError
		notEmpty   *media.FolderNotEmptyError
		unknownTag *media.UnknownTagError
		duplicate  *media.DuplicateError
	)
	coded := func(status int, code, msg string, extra ...any) {
		body := map[string]any{"error": msg, "code": code}
		for i := 0; i+1 < len(extra); i += 2 {
			body[extra[i].(string)] = extra[i+1]
		}
		writeJSON(w, status, body)
	}
	switch {
	case errors.Is(err, media.ErrNotFound):
		coded(http.StatusNotFound, "not_found", "not found")
	case errors.Is(err, media.ErrFolderNotFound):
		coded(http.StatusNotFound, "folder_not_found", "folder not found")
	case errors.Is(err, media.ErrDeleted):
		coded(http.StatusConflict, "asset_deleted", "asset is deleted; restore it first")
	case errors.Is(err, media.ErrNotDeleted):
		coded(http.StatusConflict, "asset_not_deleted", "asset is not deleted")
	case errors.As(err, &inUse):
		coded(http.StatusConflict, "asset_in_use", "the file is used and cannot be deleted", "uses", inUse.Uses)
	case errors.Is(err, media.ErrFolderNameTaken):
		coded(http.StatusConflict, "folder_name_taken", "a folder with that name exists")
	case errors.As(err, &notEmpty):
		coded(http.StatusConflict, "folder_not_empty",
			"the folder holds "+strconv.Itoa(notEmpty.Count)+" files; move or delete them first", "count", notEmpty.Count)
	case errors.As(err, &duplicate):
		h.auditEvent(r, "media.upload_refused", duplicate.Asset.ID, "reason", "duplicate")
		coded(http.StatusConflict, "duplicate", "the library has this file already", "asset", h.assetWithURL(duplicate.Asset))
	case errors.As(err, &tooLarge):
		h.auditEvent(r, "media.upload_refused", uuid.Nil, "reason", "too_large")
		writeTooLarge(w, tooLarge.Max)
	case errors.Is(err, media.ErrUnsupportedType):
		h.auditEvent(r, "media.upload_refused", uuid.Nil, "reason", "type_not_allowed")
		coded(http.StatusUnsupportedMediaType, "type_not_allowed",
			"this type of file is not allowed (judged from the file content, not its name)", "allowed", h.allowedTypes(r))
	case errors.Is(err, media.ErrKindMismatch):
		coded(http.StatusUnprocessableEntity, "kind_mismatch", "a file can only be replaced by a file of the same kind")
	case errors.As(err, &unknownTag):
		coded(http.StatusUnprocessableEntity, "unknown_tag", "unknown tag: "+unknownTag.Tag, "tags", []string{unknownTag.Tag})
	case errors.Is(err, media.ErrInvalid):
		coded(http.StatusUnprocessableEntity, "invalid", strings.TrimPrefix(err.Error(), "media: invalid: "))
	default:
		return false
	}
	return true
}

// allowedTypes is the project's allowed list for a 415, or the server's when
// the rules cannot be read.
func (h *Handlers) allowedTypes(r *http.Request) []string {
	if tid, err := tenantOf(r); err == nil {
		if rules, err := h.media.Rules(r.Context(), tid); err == nil {
			return rules.AllowedTypes
		}
	}
	return media.AllowedTypes()
}

func tenantOf(r *http.Request) (uuid.UUID, error) {
	actor, _ := auth.ActorFromContext(r.Context())
	return uuid.Parse(actor.Tenant)
}
