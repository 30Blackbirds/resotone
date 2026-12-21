package media

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Folder groups files in the library. Folders are one level deep; a file is in
// one folder or at the top level.
type Folder struct {
	ID       uuid.UUID `json:"id"`
	TenantID uuid.UUID `json:"tenantId"`
	Name     string    `json:"name"`
	// Count is the number of live files in the folder.
	Count     int       `json:"count"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Folder errors. A name is unique within a project, ignoring case.
var (
	ErrFolderNotFound  = errors.New("media: folder not found")
	ErrFolderNameTaken = errors.New("media: a folder with that name exists")
)

// FolderNotEmptyError refuses deleting a folder that still holds live files.
// Deleting a folder never deletes a file.
type FolderNotEmptyError struct{ Count int }

func (e *FolderNotEmptyError) Error() string {
	return fmt.Sprintf("media: the folder holds %d files", e.Count)
}

// FolderStore keeps the project's folders.
type FolderStore interface {
	// ListFolders returns every folder by name, each with its live file count.
	ListFolders(ctx context.Context, tenantID uuid.UUID) ([]Folder, error)
	CreateFolder(ctx context.Context, tenantID uuid.UUID, name string) (Folder, error)
	RenameFolder(ctx context.Context, tenantID, id uuid.UUID, name string) (Folder, error)
	// DeleteFolder refuses with *FolderNotEmptyError while a live file is in
	// it. Files in the bin move to the top level, so a restore never points at
	// a folder that is gone.
	DeleteFolder(ctx context.Context, tenantID, id uuid.UUID) error
}
