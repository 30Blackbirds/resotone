package webhooks

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
)

// EventTest is an event an administrator sends to one target by hand. A target
// cannot subscribe to it.
const EventTest = "test"

// EventRun is a build a person starts by hand. A target cannot subscribe to it.
const EventRun = "run"

// byHand reports whether a person asked for this call. It is sent to the one
// target they asked for, at once.
func byHand(event string) bool { return event == EventTest || event == EventRun }

// Delivery states.
const (
	StatePending   = "pending"
	StateSucceeded = "succeeded"
	StateFailed    = "failed"
)

// Event is a change as the queue stores it and a target receives it.
type Event struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	Type       string
	DocType    string
	DocumentID uuid.UUID // uuid.Nil for a test event
	Slug       string
	// PreviousSlug is the address visitors had until the change, "" when it is
	// the same one.
	PreviousSlug string
	Status       string // of the document after the change, "" for none
	Locales      []string
	Version      int
	Editor       string
	OccurredAt   time.Time
}

// Delivery is one event for one target: a row of the delivery log.
type Delivery struct {
	ID       uuid.UUID `json:"id"`
	TargetID uuid.UUID `json:"webhookId"`
	State    string    `json:"state"`
	Attempts int       `json:"attempts"`
	// NextAttemptAt is when a pending delivery is tried next.
	NextAttemptAt *time.Time `json:"nextAttemptAt,omitempty"`
	LastStatus    *int       `json:"lastStatus,omitempty"`
	LastError     string     `json:"lastError"`
	LastDuration  *int       `json:"lastDurationMs,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	CompletedAt   *time.Time `json:"completedAt,omitempty"`
	// Changes is how many changes the call tells of: a build hook gets one call
	// for all that happened within a minute, and Event is the last of them.
	Changes int      `json:"changes"`
	Event   LogEvent `json:"event"`
}

// LogEvent is the event of a log row.
type LogEvent struct {
	ID          uuid.UUID  `json:"id"`
	Type        string     `json:"type"`
	ContentType string     `json:"contentType"`
	DocumentID  *uuid.UUID `json:"documentId,omitempty"`
	Slug        string     `json:"slug"`
	// PreviousSlug is there only when the change gave the document another
	// address.
	PreviousSlug string    `json:"previousSlug,omitempty"`
	Version      int       `json:"version"`
	OccurredAt   time.Time `json:"occurredAt"`
}

// LastCall is how the last call to a target went.
type LastCall struct {
	At time.Time `json:"at"`
	// State is StatePending when the call failed and is tried again.
	State    string `json:"state"`
	Status   *int   `json:"status"` // HTTP status, nil when no response arrived
	Error    string `json:"error"`
	Attempts int    `json:"attempts"`
}

// Job is a claimed delivery with what sending it needs.
type Job struct {
	DeliveryID uuid.UUID
	Attempt    int // 1 for the first try
	Event      Event
	Target     Target
}

// Result is the outcome of one attempt.
type Result struct {
	State       string // StateSucceeded, StateFailed, or StatePending to retry
	Status      *int   // HTTP status, nil when no response arrived
	Error       string // "" on success
	Duration    time.Duration
	NextAttempt time.Time // when State is StatePending
	// NotSent says that no call was made, so it is not the target's last one.
	NotSent bool
}

// Queue is the outbox: pending deliveries, and the log they become.
type Queue interface {
	// DueTenants lists tenants with at least one delivery due now.
	DueTenants(ctx context.Context, limit int) ([]uuid.UUID, error)
	// Claim takes up to limit due deliveries of the tenant and leases them:
	// nobody else gets them before the lease runs out. Each claim counts as an
	// attempt. The changes that wait for a build hook are one delivery, and the
	// hook gets the next no sooner than bundleWindow later.
	Claim(ctx context.Context, tenant uuid.UUID, limit int, lease time.Duration) ([]Job, error)
	// Finish records the outcome of a claimed delivery, and makes it its
	// target's last call.
	Finish(ctx context.Context, tenant, delivery uuid.UUID, r Result) error
	// Log lists a target's deliveries, newest first.
	Log(ctx context.Context, tenant, target uuid.UUID, limit int) ([]Delivery, error)
	// Purge removes events that occurred before the cutoff and have no pending
	// delivery, with their log rows. It returns how many events went.
	Purge(ctx context.Context, before time.Time) (int, error)
	// EnqueueTest stores a test event for one target, whatever it subscribes to
	// and whether or not it is enabled.
	EnqueueTest(ctx context.Context, ev Event, target uuid.UUID) error
	// EnqueueRun stores a build started by hand and answers with its delivery.
	// Asked again within ManualEvery it stores nothing and answers with the one
	// that was started, or ErrTooSoon when the last call by hand was no build.
	EnqueueRun(ctx context.Context, ev Event, target uuid.UUID) (uuid.UUID, error)
	// Requeue makes the target's last delivery due again when it failed for
	// good, and answers with it. ErrNothingFailed when it did not, ErrTooSoon
	// within ManualEvery of the last call by hand.
	Requeue(ctx context.Context, tenant, target uuid.UUID) (uuid.UUID, error)
}

// eventFrom converts a store's event. The time is the queue's to set.
func eventFrom(ev content.Event) Event {
	return Event{
		ID: ev.ID, TenantID: ev.TenantID, Type: ev.Type, DocType: ev.DocType, DocumentID: ev.DocumentID,
		Slug: ev.Slug, PreviousSlug: ev.PreviousSlug, Status: ev.Status, Locales: ev.Locales, Version: ev.Version, Editor: ev.Editor,
	}
}
