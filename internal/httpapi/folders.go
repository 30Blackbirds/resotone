package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
)

// Folders of pages (US-R110, US-R123). An Editor makes, renames and deletes
// them and moves pages, published ones too: visitors only see another address
// when a Publisher publishes the page.

// folderChoice is "folderId" in a draft: a folder's id, null for the top level,
// or left out.
type folderChoice struct{ to *content.Placement }

func (c *folderChoice) UnmarshalJSON(b []byte) error {
	c.to = &content.Placement{}
	return json.Unmarshal(b, &c.to.ID)
}

// writeNotInFolder refuses a folder or another address for the one document of
// a singleton type.
func writeNotInFolder(w http.ResponseWriter) {
	writeJSON(w, http.StatusBadRequest, map[string]any{"code": "fixed_address", "error": "a singleton type has a fixed slug and is never in a folder"})
}

// writeFolderErr answers an error about folders, and reports whether it did.
func writeFolderErr(w http.ResponseWriter, err error) bool {
	var (
		taken    *content.FolderTakenError
		notEmpty *content.FolderNotEmptyError
		none     *content.NoFolderError
		tooLong  *content.AddressTooLongError
	)
	switch {
	case errors.Is(err, content.ErrFolderNotFound):
		writeJSON(w, http.StatusNotFound, map[string]any{"code": "folder_not_found", "error": "folder not found"})
	case errors.Is(err, content.ErrFolderName):
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "invalid_folder_name", "error": "A folder needs a name of at most 80 characters"})
	case errors.Is(err, content.ErrFolderDepth):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"code": "folder_depth", "error": "Folders go at most 3 levels deep"})
	case errors.As(err, &taken):
		writeJSON(w, http.StatusConflict, map[string]any{"code": "folder_taken", "error": "That address is used by the folder " + taken.Name, "name": taken.Name})
	case errors.As(err, &notEmpty):
		writeJSON(w, http.StatusConflict, map[string]any{
			"code": "folder_not_empty", "error": "the folder is not empty", "pages": notEmpty.Pages, "folders": notEmpty.Folders,
		})
	case errors.As(err, &none):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"code": "no_folder", "error": "There is no folder with the address " + none.Path + ". Make the folder first", "path": none.Path,
		})
	case errors.As(err, &tooLong):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"code": "address_too_long", "error": "The address of " + tooLong.Title + " would be longer than 200 characters", "title": tooLong.Title,
		})
	default:
		return false
	}
	return true
}

// folderTenant is the tenant of a folder route, and whether the editor's store
// is wired.
func (h *Handlers) folderTenant(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	if h.editorial == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("the editor is not available with this store"))
		return uuid.Nil, false
	}
	return h.tenant(w, r)
}

// folderPath is a folder's address.
func (h *Handlers) folderPath(ctx context.Context, tid, id uuid.UUID) (string, error) {
	if h.editorial == nil {
		return "", content.ErrFolderNotFound
	}
	fs, err := h.editorial.Folders(ctx, tid)
	if err != nil {
		return "", err
	}
	for _, f := range fs {
		if f.ID == id {
			return f.Path, nil
		}
	}
	return "", content.ErrFolderNotFound
}

func (h *Handlers) listFolders(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.folderTenant(w, r)
	if !ok {
		return
	}
	fs, err := h.editorial.Folders(r.Context(), tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"folders": fs})
}

func (h *Handlers) createFolder(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.folderTenant(w, r)
	if !ok {
		return
	}
	var in struct {
		Name     string     `json:"name"`
		ParentID *uuid.UUID `json:"parentId"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	f, err := h.editorial.CreateFolder(r.Context(), tid, in.Name, in.ParentID)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	h.auditEvent(r, "document.folder_created", f.ID)
	writeJSON(w, http.StatusCreated, f)
}

func (h *Handlers) renameFolder(w http.ResponseWriter, r *http.Request) {
	tid, id, ok := h.editorTarget(w, r)
	if !ok {
		return
	}
	var in folderBody
	if !decodeJSON(w, r, &in) {
		return
	}
	f, err := h.editorial.RenameFolder(r.Context(), tid, id, in.Name)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	h.auditEvent(r, "document.folder_renamed", f.ID)
	writeJSON(w, http.StatusOK, f)
}

func (h *Handlers) deleteFolder(w http.ResponseWriter, r *http.Request) {
	tid, id, ok := h.editorTarget(w, r)
	if !ok {
		return
	}
	if err := h.editorial.DeleteFolder(r.Context(), tid, id); err != nil {
		h.writeEditorErr(w, err)
		return
	}
	h.auditEvent(r, "document.folder_deleted", id)
	w.WriteHeader(http.StatusNoContent)
}
