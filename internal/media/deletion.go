package media

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

// Deleting stored bytes. The record that points at a file and the queue row
// that says "delete this file" change in one transaction, so the database
// never points at a file that is gone. The bytes are deleted after that, at
// once; when the backend fails, the queue row stays and SweepDeletions tries
// again later, so no file is forgotten either. See migrations/0043.

// Deletion is one stored file waiting to be deleted.
type Deletion struct {
	Key      string
	TenantID uuid.UUID
	Attempts int
}

// DeletionQueue holds the files waiting to be deleted. Both shipped stores
// implement it; the rows are added by the store's own Purge and SetContent.
type DeletionQueue interface {
	// DueDeletions returns up to limit files whose next attempt is due.
	DueDeletions(ctx context.Context, limit int) ([]Deletion, error)
	// DeletionDone removes a file from the queue: its bytes are gone.
	DeletionDone(ctx context.Context, d Deletion) error
	// DeletionFailed records a failed attempt and when to try again.
	DeletionFailed(ctx context.Context, d Deletion, next time.Time, reason string) error
}

// sweepBatch is how many files one sweep deletes at most.
const sweepBatch = 100

// retryAfter is the wait before the next attempt after attempts failures:
// one minute, doubling, at most six hours.
func retryAfter(attempts int) time.Duration {
	const most = 6 * time.Hour
	d := time.Minute
	for i := 1; i < attempts && d < most; i++ {
		d *= 2
	}
	return min(d, most)
}

// Purge removes a file in the bin for good: the record goes, then the bytes.
// A live file is refused with ErrNotDeleted, so nothing a page shows can be
// removed in one step. When the backend fails, the file is still removed; its
// bytes are deleted by a later sweep.
func (s *Service) Purge(ctx context.Context, tenantID, id uuid.UUID) (Asset, error) {
	a, err := s.store.Purge(ctx, tenantID, id)
	if err != nil {
		return Asset{}, err
	}
	// A failure is logged and stays queued; the file is removed either way.
	_ = s.deleteBytes(ctx, Deletion{Key: a.StorageKey, TenantID: tenantID})
	return a, nil
}

// SweepDeletions deletes the queued files that are due and reports how many
// went. A file the backend fails to delete stays queued for a later sweep.
func (s *Service) SweepDeletions(ctx context.Context) (int, error) {
	if s.deletions == nil {
		return 0, nil
	}
	due, err := s.deletions.DueDeletions(ctx, sweepBatch)
	if err != nil {
		return 0, err
	}
	done := 0
	var errs []error
	for _, d := range due {
		if err := s.deleteBytes(ctx, d); err != nil {
			errs = append(errs, err)
			continue
		}
		done++
	}
	return done, errors.Join(errs...)
}

// deleteBytes deletes one queued file, then its cached variants, and settles
// its queue row. The error is
// the backend's or the queue's; it is logged here too, since a caller that
// already removed the record has no one to return it to.
func (s *Service) deleteBytes(ctx context.Context, d Deletion) error {
	if s.deletions == nil {
		return nil
	}
	err := s.backend.Delete(ctx, d.Key)
	if err == nil && s.deleted != nil {
		err = s.deleted(d.Key)
	}
	if err != nil {
		d.Attempts++
		next := s.now().Add(retryAfter(d.Attempts))
		s.log.WarnContext(ctx, "media_file_delete_failed", "tenant", d.TenantID.String(), "attempts", d.Attempts,
			"retry_at", next, "err", err)
		if qerr := s.deletions.DeletionFailed(ctx, d, next, err.Error()); qerr != nil {
			return errors.Join(err, qerr)
		}
		return err
	}
	if err := s.deletions.DeletionDone(ctx, d); err != nil {
		s.log.WarnContext(ctx, "media_file_delete_unrecorded", "tenant", d.TenantID.String(), "err", err)
		return err
	}
	return nil
}

// WithLogger sets where the service reports files it could not delete.
func WithLogger(l *slog.Logger) ServiceOption { return func(s *Service) { s.log = l } }

// DeletionInterval is how often the server deletes queued files.
const DeletionInterval = time.Minute

// RunDeletions sweeps the deletion queue every interval until ctx ends. A
// sweep that fails is logged and tried again at the next tick.
func (s *Service) RunDeletions(ctx context.Context, interval time.Duration) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		n, err := s.SweepDeletions(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			s.log.ErrorContext(ctx, "media_file_sweep_failed", "deleted", n, "err", err)
		case n > 0:
			s.log.InfoContext(ctx, "media_files_deleted", "deleted", n)
		}
	}
}
