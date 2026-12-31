package app

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/tags"
)

// taxonomy builds the lists and tags services on the store the content runs
// on: Postgres when there is a pool, memory otherwise. In memory, the tags
// store keeps the memory documents' and files' tags in step, and both stores
// check tags against it, as the Postgres trigger does.
//
// log is where the memory stores write what changed; a Postgres store writes it
// in its own transaction.
//
// Lists ask the components what uses them (components.ListUsage).
func taxonomy(pool *pgxpool.Pool, docs content.Store, files media.Store, comps *components.Service, log *activity.MemoryStore, logger *slog.Logger) (*lists.Service, *tags.Service) {
	if pool != nil {
		listStore := lists.NewPostgresStore(pool)
		return &lists.Service{Store: listStore, Usage: components.ListUsage{Service: comps}, Logger: logger},
			&tags.Service{Store: tags.NewPostgresStore(pool), Logger: logger}
	}
	var tagStore *tags.MemoryStore
	if mem, ok := docs.(*content.MemoryStore); ok {
		tagStore = tags.NewMemoryStore(mem)
		mem.SetTagCheck(tagStore.Has)
	} else {
		tagStore = tags.NewMemoryStore(nil)
	}
	if mem, ok := files.(*media.MemoryStore); ok {
		tagStore.SetFiles(mem)
		mem.SetTagCheck(tagStore.Has)
	}
	tagStore.SetActivity(log)
	listStore := lists.NewMemoryStore()
	listStore.SetActivity(log)
	if mem, ok := comps.Store.(*components.MemoryStore); ok {
		mem.SetLists(listStore)
		mem.SetActivity(log)
	}
	return &lists.Service{Store: listStore, Usage: components.ListUsage{Service: comps}, Logger: logger},
		&tags.Service{Store: tagStore, Logger: logger}
}
