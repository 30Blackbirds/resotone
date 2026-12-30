// Package jobs runs work on a whole project that takes longer than a request,
// such as an export. A job is a row in Postgres (migrations/0060): every
// Resotone process looks for one that waits, claims it for a short while and
// renews the claim as it works. A job whose process died is claimed again by
// another, and fails when that has happened too often, so none is stuck.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Kind is what a job does. migrations/0060 lists them.
type Kind string

// The kinds of job.
const (
	// KindExport writes a project to an archive (package export).
	KindExport Kind = "export"
	// KindCopy copies a project to a new one (package duplicate).
	KindCopy Kind = "copy"
)

// CopyInput is the Input of a KindCopy job.
type CopyInput struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
	// Content copies the pages and the media too.
	Content bool `json:"content"`
}

// State is where a job is.
type State string

// The states of a job.
const (
	Queued  State = "queued"
	Running State = "running"
	Done    State = "done"
	Failed  State = "failed"
)

// The error codes this package gives a job itself. A handler's own come from
// Failure.
const (
	// CodeInterrupted: the processes that worked on it stopped, each time.
	CodeInterrupted = "interrupted"
	// CodeTimeout: it was not done within MaxRun.
	CodeTimeout = "timeout"
	// CodeInternal: it failed for a reason only the log knows.
	CodeInternal = "internal"
)

// Errors a caller can tell apart.
var (
	// ErrActive refuses a job while one of its kind waits or runs in the project.
	ErrActive = errors.New("jobs: one is already running")
	// ErrNotFound: there is no such job, or no such project.
	ErrNotFound = errors.New("jobs: not found")
	// ErrLost: the claim is no longer this process's, so it may write nothing
	// more. A handler that meets it returns it.
	ErrLost = errors.New("jobs: the claim is lost")
)

// How long things take. A claim outlives many renewals, so a slow database
// loses no job, and a dead process holds one for no longer than Lease.
const (
	// Interval is how often a process looks for a job.
	Interval = 5 * time.Second
	// Lease is how long a claim holds without a renewal.
	Lease = 2 * time.Minute
	// MaxRun is the longest one attempt may take.
	MaxRun = 6 * time.Hour
	// MaxAttempts is how many processes may start on a job.
	MaxAttempts = 3
	// waitLease is how long a job that nobody has started keeps its project
	// from being deleted.
	waitLease = 10 * time.Minute
	// keepRows is how long a finished job is remembered.
	keepRows = 30 * 24 * time.Hour
)

// Job is one job.
type Job struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	Kind        Kind
	State       State
	RequestedBy uuid.UUID
	CreatedAt   time.Time
	FinishedAt  *time.Time
	Attempts    int
	// Done of Total is how far it is; Total is 0 until that is known.
	Done, Total int64
	// StorageKey is the file it makes, "" when it has none (any more).
	StorageKey string
	SizeBytes  int64
	ExpiresAt  *time.Time
	ErrorCode  string
	// TargetID is the project a copy makes; nil for the other kinds.
	TargetID *uuid.UUID
	// Input is what the person asked for, as JSON.
	Input json.RawMessage
	// Missing is how many files the storage did not have.
	Missing int64

	claim uuid.UUID
}

// Percent is how far the job is. It is 100 only when the job is done: the last
// step may take a while.
func (j Job) Percent() int {
	switch {
	case j.State == Done:
		return 100
	case j.Total > 0:
		return int(min(99, j.Done*100/j.Total))
	}
	return 0
}

// Expired reports whether the finished job's file is gone, or due to go.
func (j Job) Expired(now time.Time) bool {
	return j.State == Done && (j.StorageKey == "" || j.ExpiresAt == nil || !now.Before(*j.ExpiresAt))
}

// Handler does the jobs of one kind.
type Handler struct {
	// Key names the file an attempt writes. No two attempts may have the same,
	// since the file of one that ended is deleted later. nil when a job makes
	// no file of its own.
	Key func(Job) string
	// Run does the job and returns the size of the file at StorageKey. It
	// stops when ctx does. progress may be called as often as it likes. The
	// file of a run that returns an error is deleted for it.
	Run func(ctx context.Context, j Job, progress func(done, total int64)) (int64, error)
	// Keep is how long the finished file is kept.
	Keep time.Duration
	// Finish, when set, is the last step of a job that was done, in the
	// transaction that records it.
	Finish func(ctx context.Context, tx pgx.Tx, j Job) error
	// Undo, when set, takes away what an attempt made besides the file, in the
	// transaction that ends the attempt. last says that no other follows. It
	// also runs before the first attempt, when there is nothing yet.
	Undo func(ctx context.Context, tx pgx.Tx, j Job, last bool) error
}

func (h Handler) key(j Job) string {
	if h.Key == nil {
		return ""
	}
	return h.Key(j)
}

// Failure is an error with the code the person's screen knows it by.
type Failure struct {
	Code string
	Err  error
}

func (f *Failure) Error() string { return f.Code + ": " + f.Err.Error() }

// Unwrap gives the reason.
func (f *Failure) Unwrap() error { return f.Err }
