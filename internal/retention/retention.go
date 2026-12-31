// Package retention empties the bin: what was deleted longer ago than the
// retention period is removed for good.
//
// What counts as in the bin, per kind:
//
//   - a document (page or entry) with deleted_at set, in a live project;
//   - a file (asset) with deleted_at set, in a live project; its bytes and
//     cached variants go through the storage deletion queue;
//   - a deleted project: everything in it, as `resotone admin project-purge`;
//   - a deleted organisation: its projects, members, invitations and the
//     organisation, as `resotone admin org-purge`.
//
// The age of each counts from its own deleted_at. Documents and files of a
// deleted project are not swept one by one: they go with the project.
//
// The entries of Activity have a retention period of their own (Activity), and
// so have the days of usage (Usage).
package retention

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/orgs"
)

// Interval is how often the server empties the bin.
const Interval = time.Hour

// Catalog finds expired projects and organisations and purges them.
// orgs.Store implements it.
type Catalog interface {
	OperatorExpired(ctx context.Context, before time.Time) (orgs.Expired, error)
	OperatorPurgeProject(ctx context.Context, project uuid.UUID) (orgs.Purged, error)
	OperatorPurgeOrganisation(ctx context.Context, org uuid.UUID) (orgs.OrgPurged, error)
}

// Bin removes one project's expired items of one kind. The content and media
// Postgres stores implement it.
type Bin interface {
	PurgeBin(ctx context.Context, project uuid.UUID, before time.Time) (int, error)
}

// Report is what one sweep removed.
type Report struct {
	Orgs, Projects, Documents, Files int
}

// Sweeper empties the bin of every project and organisation.
type Sweeper struct {
	Catalog   Catalog
	Documents Bin
	Files     Bin
	// Period is how long an item stays in the bin. 0 or less keeps it.
	Period time.Duration
	Log    *slog.Logger
	Now    func() time.Time
}

// Days turns a retention in days into a Period.
func Days(n int) time.Duration { return time.Duration(n) * 24 * time.Hour }

// Sweep removes what was deleted more than Period ago. One failing item does
// not stop the others; every error is returned, joined.
func (s *Sweeper) Sweep(ctx context.Context) (Report, error) {
	var r Report
	if s.Period <= 0 {
		return r, nil
	}
	before := cutoff(s.Now, s.Period)
	exp, err := s.Catalog.OperatorExpired(ctx, before)
	if err != nil {
		return r, err
	}
	var errs []error
	for _, org := range exp.Orgs {
		p, err := s.Catalog.OperatorPurgeOrganisation(ctx, org)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		r.Orgs++
		logger(s.Log).InfoContext(ctx, "organisation_purged", "org", org, "projects", len(p.Projects), "filesQueued", p.Files(), "reason", "retention")
	}
	for _, project := range exp.Projects {
		p, err := s.Catalog.OperatorPurgeProject(ctx, project)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		r.Projects++
		logger(s.Log).InfoContext(ctx, "project_purged", "project", project, "rows", p.Rows, "filesQueued", p.Files, "reason", "retention")
	}
	for _, project := range exp.Live {
		docs, err := s.Documents.PurgeBin(ctx, project, before)
		errs = append(errs, err)
		files, err := s.Files.PurgeBin(ctx, project, before)
		errs = append(errs, err)
		r.Documents += docs
		r.Files += files
	}
	return r, errors.Join(errs...)
}

// Run sweeps every interval until ctx ends. A sweep that fails is logged and
// tried again at the next tick.
func (s *Sweeper) Run(ctx context.Context, interval time.Duration) {
	every(ctx, interval, func() {
		r, err := s.Sweep(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			logger(s.Log).ErrorContext(ctx, "bin_purge_failed", "report", r, "err", err)
		case r != (Report{}):
			logger(s.Log).InfoContext(ctx, "bin_purged", "orgs", r.Orgs, "projects", r.Projects, "documents", r.Documents, "files", r.Files)
		}
	})
}

// every runs sweep every interval until ctx ends.
func every(ctx context.Context, interval time.Duration, sweep func()) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			sweep()
		}
	}
}

// cutoff is period before now; now is time.Now when it is nil.
func cutoff(now func() time.Time, period time.Duration) time.Time {
	if now == nil {
		now = time.Now
	}
	return now().Add(-period)
}

func logger(l *slog.Logger) *slog.Logger {
	if l == nil {
		return slog.Default()
	}
	return l
}
