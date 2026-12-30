package app

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/duplicate"
	"github.com/30blackbirds/resotone/internal/jobs"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/orgs"
)

// US-R318, US-R319: a project is exported, and copied with its content, only
// where a file can be kept private and read back. The runner is there in either
// case: files that were made before expire, and a project can always be copied
// without its content.
func TestJobsNeedAPrivateStorageForFiles(t *testing.T) {
	// Nothing here connects: a pool opens its first connection when it is used.
	pool, err := pgxpool.New(context.Background(), "postgres://nobody@127.0.0.1:1/none")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var log bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&log, nil))
	report := func(error) {}

	own := orgs.NewStore(pool)
	exports, runner := newJobs(pool, own, duplicate.Model{}, media.NewMemoryBackend(), report, logger)
	if exports.Files == nil || len(runner.Handlers) != 2 || own.Jobs == nil || !own.CopyContent || log.Len() != 0 {
		t.Errorf("private storage: files %v, handlers %v, content %t, log %q", exports.Files, runner.Handlers, own.CopyContent, &log)
	}
	own = orgs.NewStore(pool)
	exports, runner = newJobs(pool, own, duplicate.Model{}, media.NewBunnyBackend("https://storage.example.org", "zone", "test"), report, logger)
	_, copies := runner.Handlers[jobs.KindCopy]
	if exports.Files != nil || len(runner.Handlers) != 1 || !copies || own.Jobs == nil || own.CopyContent || !strings.Contains(log.String(), "exports_unavailable") {
		t.Errorf("public storage: files %v, handlers %v, content %t, log %q", exports.Files, runner.Handlers, own.CopyContent, &log)
	}
	if exports, runner := newJobs(nil, nil, duplicate.Model{}, media.NewMemoryBackend(), report, logger); exports != nil || runner != nil {
		t.Error("without a database there is nothing to run")
	}
}
