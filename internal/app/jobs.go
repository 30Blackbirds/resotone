package app

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/duplicate"
	"github.com/30blackbirds/resotone/internal/export"
	"github.com/30blackbirds/resotone/internal/httpapi"
	"github.com/30blackbirds/resotone/internal/jobs"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/orgs"
)

// newJobs wires what is done with a whole project: the export of one (US-R318)
// and the copy to a new one (US-R319), which own starts. It needs Postgres
// (without it there is nothing here) and a storage that keeps a file private
// and reads it back. With one that does not, Studio is told that nothing can be
// exported, and that a project is copied without its content only. The runner
// is there in either case, since files that were made before still expire.
func newJobs(pool *pgxpool.Pool, own *orgs.Store, model duplicate.Model, backend media.StorageBackend, report func(error), logger *slog.Logger) (*httpapi.Exports, *jobs.Runner) {
	if pool == nil {
		return nil, nil
	}
	store := jobs.NewStore(pool)
	exports := &httpapi.Exports{Jobs: store}
	runner := &jobs.Runner{Store: store, Handlers: map[jobs.Kind]jobs.Handler{}, Log: logger, Report: report}
	copier := &duplicate.Copier{Pool: pool, Jobs: store, Model: model, Log: logger}
	if private, ok := backend.(media.PrivateStore); ok {
		exports.Files, copier.Files = private, private
		runner.Handlers[jobs.KindExport] = (&export.Exporter{Pool: pool, Files: private}).Handler()
	} else {
		logger.Warn("exports_unavailable", "backend", backend.Name(),
			"detail", "every file in this storage is public and none can be read back, so projects cannot be exported, and are duplicated without their content only")
	}
	own.Jobs, own.CopyContent = store, copier.Files != nil
	runner.Handlers[jobs.KindCopy] = jobs.Handler{Run: copier.Run, Finish: own.FinishCopy, Undo: own.UndoCopy}
	return exports, runner
}
