package httpapi

import (
	"context"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/tags"
)

// failingLists and failingTags are stores that are down, for the cell that
// walks every route with every store failing.
type failingLists struct{}

var _ lists.Store = failingLists{}

func (failingLists) Lists(context.Context, uuid.UUID) ([]lists.List, error) {
	return nil, errStoreDown
}

func (failingLists) Get(context.Context, uuid.UUID, string) (lists.List, error) {
	return lists.List{}, errStoreDown
}

func (failingLists) Create(context.Context, uuid.UUID, lists.NewList) (lists.List, error) {
	return lists.List{}, errStoreDown
}

func (failingLists) Update(context.Context, uuid.UUID, string, lists.Patch) (lists.List, error) {
	return lists.List{}, errStoreDown
}
func (failingLists) Delete(context.Context, uuid.UUID, string) error { return errStoreDown }
func (failingLists) Entries(context.Context, uuid.UUID, string, lists.Query) (lists.Page, error) {
	return lists.Page{}, errStoreDown
}

func (failingLists) AllEntries(context.Context, uuid.UUID, string) ([]lists.Entry, error) {
	return nil, errStoreDown
}

func (failingLists) AddEntries(context.Context, uuid.UUID, string, []lists.Entry) ([]lists.Entry, error) {
	return nil, errStoreDown
}

func (failingLists) UpdateEntry(context.Context, uuid.UUID, string, string, lists.EntryPatch) (lists.Entry, error) {
	return lists.Entry{}, errStoreDown
}

func (failingLists) MoveEntry(context.Context, uuid.UUID, string, string, int) error {
	return errStoreDown
}

func (failingLists) DeleteEntry(context.Context, uuid.UUID, string, string) error {
	return errStoreDown
}

func (failingLists) Put(context.Context, uuid.UUID, string, func([]lists.Entry) ([]lists.Entry, error)) error {
	return errStoreDown
}

func (failingLists) Entry(context.Context, uuid.UUID, string, string) (lists.Entry, error) {
	return lists.Entry{}, errStoreDown
}

type failingTags struct{}

var _ tags.Store = failingTags{}

func (failingTags) List(context.Context, uuid.UUID) ([]tags.Tag, error) { return nil, errStoreDown }
func (failingTags) Create(context.Context, uuid.UUID, tags.NewTag) (tags.Tag, error) {
	return tags.Tag{}, errStoreDown
}

func (failingTags) Update(context.Context, uuid.UUID, string, tags.Patch) (tags.Tag, error) {
	return tags.Tag{}, errStoreDown
}

func (failingTags) Delete(context.Context, uuid.UUID, string) (int, error) { return 0, errStoreDown }

func (failingTags) Missing(context.Context, uuid.UUID, []string) ([]string, error) {
	return nil, errStoreDown
}
