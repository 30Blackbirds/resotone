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
	Event         LogEvent   `json:"event"`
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
}

// Queue is the outbox: pending deliveries, and the log they become.
type Queue interface {
	// DueTenants lists tenants with at least one delivery due now.
	DueTenants(ctx context.Context, limit int) ([]uuid.UUID, error)
	// Claim takes up to limit due deliveries of the tenant and leases them:
	// nobody else gets them before the lease runs out. Each claim counts as an
	// attempt.
	Claim(ctx context.Context, tenant uuid.UUID, limit int, lease time.Duration) ([]Job, error)
	// Finish records the outcome of a claimed delivery.
	Finish(ctx context.Context, tenant, delivery uuid.UUID, r Result) error
	// Log lists a target's deliveries, newest first.
	Log(ctx context.Context, tenant, target uuid.UUID, limit int) ([]Delivery, error)
	// Purge removes events that occurred before the cutoff and have no pending
	// delivery, with their log rows. It returns how many events went.
	Purge(ctx context.Context, before time.Time) (int, error)
}

// eventFrom converts a store's event. The time is the queue's to set.
func eventFrom(ev content.Event) Event {
	return Event{
		ID: ev.ID, TenantID: ev.TenantID, Type: ev.Type, DocType: ev.DocType, DocumentID: ev.DocumentID,
		Slug: ev.Slug, PreviousSlug: ev.PreviousSlug, Locales: ev.Locales, Version: ev.Version, Editor: ev.Editor,
	}
}
