package webhooks

import (
	"bytes"
	"slices"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
)

// What the stores write in Activity (US-R341). An entry has the webhook's name,
// never its address, a secret or a header.

func (t *Target) entry(a activity.Named[activity.None]) activity.Entry {
	return a.In(t.TenantID, t.ID, t.Name, activity.None{})
}

// changedFrom is the entries of a change that made was into t: one for a new
// secret in the place of the one before, and one for the rest.
func (t *Target) changedFrom(was *Target) []activity.Entry {
	var out []activity.Entry
	had, has := len(was.SecretSealed) > 0, len(t.SecretSealed) > 0
	if t.Name != was.Name || t.URL != was.URL || t.Enabled != was.Enabled || t.BodyMode != was.BodyMode || had != has ||
		!slices.Equal(t.Events, was.Events) || !slices.Equal(t.ContentTypes, was.ContentTypes) ||
		t.HeaderName != was.HeaderName || !bytes.Equal(t.HeaderSealed, was.HeaderSealed) {
		out = append(out, t.entry(activity.WebhookUpdated))
	}
	if had && has && !bytes.Equal(t.SecretSealed, was.SecretSealed) {
		out = append(out, t.entry(activity.WebhookSecretRenewed))
	}
	return out
}

// tellsOfFailure reports whether the outcome r of a call about an event is one
// to tell the project of: the last try of a call that was sent. A test is seen
// by the person who sends it.
func (r *Result) tellsOfFailure(event string) bool {
	return r.State == StateFailed && !r.NotSent && event != EventTest
}

// failed is the entry of a call that is given up, which told of the publish of
// pages. It holds the status and not the error, which can name the address.
func (t *Target) failed(status *int, pages []uuid.UUID) activity.Entry {
	d := activity.CallFailed{Status: orZero(status), Pages: pages, Count: len(pages)}
	return activity.WebhookFailed.In(t.TenantID, t.ID, t.Name, d)
}

func orZero(status *int) int {
	if status == nil {
		return 0
	}
	return *status
}

// published is the page whose publish ev is, for the entry of a call that
// fails: "after publishing Home". Of another change there is none.
func (ev *Event) published() []uuid.UUID {
	if ev.Type != EventPublished || ev.DocumentID == uuid.Nil {
		return nil
	}
	return []uuid.UUID{ev.DocumentID}
}

// SetActivity makes the in-memory store, and the queue on it, write their
// entries to log. Call it before the store is used; nil writes none.
func (m *MemoryStore) SetActivity(log *activity.MemoryStore) { m.log = log }
