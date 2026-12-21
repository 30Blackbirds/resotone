package app

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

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
// Lists answer "what uses this list" with lists.NoUsage until components in
// the database supply a Usage.
func taxonomy(pool *pgxpool.Pool, docs content.Store, files media.Store, logger *slog.Logger) (*lists.Service, *tags.Service) {
	if pool != nil {
		return &lists.Service{Store: lists.NewPostgresStore(pool), Logger: logger},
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
	return &lists.Service{Store: lists.NewMemoryStore(), Logger: logger},
		&tags.Service{Store: tagStore, Logger: logger}
}
