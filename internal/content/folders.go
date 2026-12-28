package content

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"
)

// A page's address follows its folder: a page in the folder "releases" has the
// slug "releases/midnat-havn". The slug is always the whole address. What the
// stores keep true is that the address being edited (the draft's, or the
// document's own when it has no draft) is its folder's path and one last part.
// What is live keeps the address it was published at until it is published
// again.

// Limits on folders. Three folder parts and their slashes leave a page's own
// part at least 17 of a slug's 200 characters.
const (
	MaxFolderDepth = 3
	maxFolderName  = 80
	maxFolderPart  = 60
)

// Folder is a folder of pages.
type Folder struct {
	ID uuid.UUID `json:"id"`
	// ParentID is the folder it is in, nil at the top level.
	ParentID *uuid.UUID `json:"parentId"`
	Name     string     `json:"name"`
	// Path is the folder's whole address: "releases/live-albums".
	Path string `json:"path"`
	// Pages are the documents directly in it, the bin left out; Published are
	// those of them that visitors see.
	Pages     int       `json:"pages"`
	Published int       `json:"published"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Folders is the folder side of the editor's store. Every method is
// tenant-scoped exactly like Store: another project's folder is
// ErrFolderNotFound.
type Folders interface {
	// Folders lists the project's folders by name.
	Folders(ctx context.Context, tenantID uuid.UUID) ([]Folder, error)
	// CreateFolder makes a folder, inside parent when that is not nil. Its part
	// of the address is made from the name.
	CreateFolder(ctx context.Context, tenantID uuid.UUID, name string, parent *uuid.UUID) (Folder, error)
	// RenameFolder gives a folder a new name, and every page in it and below it
	// a new address in its draft: what is live keeps its address until it is
	// published. An address another page has is a SlugTakenError, and nothing is
	// changed.
	RenameFolder(ctx context.Context, tenantID, id uuid.UUID, name string) (Folder, error)
	// DeleteFolder deletes an empty folder; one that holds a page or a folder is
	// a FolderNotEmptyError. Pages in the bin move to the top level.
	DeleteFolder(ctx context.Context, tenantID, id uuid.UUID) error
}

var (
	// ErrFolderNotFound is a folder the project does not have.
	ErrFolderNotFound = errors.New("content: folder not found")
	// ErrFolderName wraps ErrInvalid: an empty or too long name.
	ErrFolderName = fmt.Errorf("%w: a folder needs a name of at most %d characters", ErrInvalid, maxFolderName)
	// ErrFolderDepth is a folder below the third level.
	ErrFolderDepth = fmt.Errorf("content: folders go at most %d levels deep", MaxFolderDepth)
)

// FolderTakenError is a folder whose address another folder has.
type FolderTakenError struct{ Name string }

func (e *FolderTakenError) Error() string { return "content: another folder has that address" }

// FolderNotEmptyError is a delete of a folder that holds something.
type FolderNotEmptyError struct{ Pages, Folders int }

func (e *FolderNotEmptyError) Error() string { return "content: the folder is not empty" }

// NoFolderError is an address whose folder does not exist. Folders are only
// made by name, never by an address.
type NoFolderError struct{ Path string }

func (e *NoFolderError) Error() string { return "content: no folder has the address " + e.Path }

// AddressTooLongError is a rename that would make a page's address too long.
type AddressTooLongError struct{ Title string }

func (e *AddressTooLongError) Error() string { return "content: an address would be too long" }

// Placement says which folder a document goes in; a nil ID is the top level.
type Placement struct{ ID *uuid.UUID }

// cleanFolderName is a folder's name on one line and its part of the address.
func cleanFolderName(name string) (clean, part string, err error) {
	clean = strings.Join(strings.Fields(name), " ")
	if clean == "" || utf8.RuneCountInString(clean) > maxFolderName {
		return "", "", ErrFolderName
	}
	if part = TrimSlug(Slugify(clean), maxFolderPart); part == "" {
		part = "untitled"
	}
	return clean, part, nil
}

// SplitSlug is the folder path of an address, "" at the top level, and its last
// part.
func SplitSlug(slug string) (folder, last string) {
	if i := strings.LastIndexByte(slug, '/'); i >= 0 {
		return slug[:i], slug[i+1:]
	}
	return "", slug
}

// joinSlug is SplitSlug the other way round.
func joinSlug(folder, last string) string {
	if folder == "" {
		return last
	}
	return folder + "/" + last
}

// folderDepth is how many levels a path has.
func folderDepth(path string) int { return strings.Count(path, "/") + 1 }

// folderFinder is how a store looks up a folder in the transaction that writes.
type folderFinder struct {
	// byID is the folder's path, or ErrFolderNotFound.
	byID func(uuid.UUID) (string, error)
	// byPath is the folder with an address, or a NoFolderError.
	byPath func(string) (uuid.UUID, error)
}

// place is the folder and the whole address of a document. With a placement,
// slug is only the last part, for which the last part of an address serves too;
// without one it is the whole address, and its folder has to exist.
func (f folderFinder) place(to *Placement, slug string) (*uuid.UUID, string, error) {
	folder, last := SplitSlug(slug)
	switch {
	case to == nil && folder == "":
		return nil, slug, nil
	case to == nil:
		id, err := f.byPath(folder)
		return &id, slug, err
	case to.ID == nil:
		return nil, last, nil
	}
	path, err := f.byID(*to.ID)
	if err != nil {
		return nil, "", err
	}
	if slug = joinSlug(path, last); !ValidSlug(slug) {
		return nil, "", ErrInvalidSlug
	}
	return to.ID, slug, nil
}

// sameFolder reports whether two documents are in one folder.
func sameFolder(a, b *uuid.UUID) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// Slugify makes one part of a slug from a title: lower case, accents removed,
// every run of other characters one dash (US-R111). It is what the Studio's
// slugify does.
func Slugify(title string) string {
	// Danish letters first, so "å" reads "aa" before accents are dropped.
	s := strings.NewReplacer("æ", "ae", "ø", "oe", "å", "aa", "ß", "ss").Replace(strings.ToLower(title))
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	return TrimSlug(strings.Trim(nonSlug.ReplaceAllString(b.String(), "-"), "-"), maxSlug)
}
