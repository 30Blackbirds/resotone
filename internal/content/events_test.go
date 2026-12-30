package content

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// eventLog is what a store reported, as "type@version" per document.
type eventLog struct{ events []Event }

func (l *eventLog) take() []string {
	out := make([]string, 0, len(l.events))
	for _, e := range l.events {
		out = append(out, e.Type)
	}
	l.events = nil
	return out
}

// runEventCases walks one document through its life on any store and checks
// what the store reports at each step. The rule under test: an event is a
// change to what delivery serves, or a draft that was saved (US-R130 AC-4).
func runEventCases(t *testing.T, s Store, log *eventLog) {
	t.Helper()
	tenant := uuid.New()
	ctx := WithChange(context.Background(), Change{
		Editor:  "user-1",
		Locales: func(d Document) []string { return []string{"da", "en"} },
	})
	body := json.RawMessage(`{"n":1}`)
	title := "Changed"
	expect := func(step string, want ...string) {
		t.Helper()
		got := log.take()
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("%s reported %v, want %v", step, got, want)
		}
	}

	d, err := s.Create(ctx, tenant, CreateInput{Type: "post", Slug: "a", Title: "A", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	expect("create")
	if _, err := s.Update(ctx, tenant, d.ID, UpdateInput{Title: &title}); err != nil {
		t.Fatal(err)
	}
	expect("update of a draft", EventDraftSaved)
	if _, err := s.Update(ctx, tenant, d.ID, UpdateInput{Tags: &[]string{}}); err != nil {
		t.Fatal(err)
	}
	expect("new tags on a draft")
	if _, err := s.SoftDelete(ctx, tenant, d.ID); err != nil {
		t.Fatal(err)
	}
	expect("delete of a draft")
	if _, err := s.Restore(ctx, tenant, d.ID, ""); err != nil {
		t.Fatal(err)
	}
	expect("restore of a draft")

	published, err := s.Publish(ctx, tenant, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(log.events) != 1 {
		t.Fatalf("publish reported %d events, want 1", len(log.events))
	}
	ev := log.events[0]
	if ev.Type != EventPublished || ev.TenantID != tenant || ev.DocumentID != d.ID || ev.DocType != "post" ||
		ev.Slug != "a" || ev.Version != published.Version || ev.Editor != "user-1" ||
		strings.Join(ev.Locales, ",") != "da,en" || ev.ID == uuid.Nil {
		t.Fatalf("publish event = %+v (document version %d)", ev, published.Version)
	}
	log.take()

	edited, err := s.Update(ctx, tenant, d.ID, UpdateInput{Body: &body})
	if err != nil {
		t.Fatal(err)
	}
	if len(log.events) != 1 || log.events[0].Version != edited.Version {
		t.Fatalf("edit of a published document reported %+v, want one event at version %d", log.events, edited.Version)
	}
	expect("edit of a published document", EventPublished)

	runDraftEventCases(ctx, t, s, edited, log)

	// A refused write reports nothing.
	stale := 1
	if _, err := s.Update(ctx, tenant, d.ID, UpdateInput{Title: &title, IfVersion: &stale}); err == nil {
		t.Fatal("control: the stale update was accepted")
	}
	expect("refused update")

	if _, err := s.SoftDelete(ctx, tenant, d.ID); err != nil {
		t.Fatal(err)
	}
	expect("delete of a published document", EventDeleted)
	if _, err := s.SoftDelete(ctx, tenant, d.ID); err == nil {
		t.Fatal("control: the second delete was accepted")
	}
	expect("second delete")
	if _, err := s.Restore(ctx, tenant, d.ID, ""); err != nil {
		t.Fatal(err)
	}
	expect("restore of a published document")

	// Unpublish: what delivery served stops being served, content unchanged.
	if _, err := s.Publish(ctx, tenant, d.ID); err != nil {
		t.Fatal(err)
	}
	expect("publish before unpublish", EventPublished)
	before, err := s.Get(ctx, tenant, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	down, err := s.Unpublish(ctx, tenant, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if down.Status != StatusDraft || down.Version != before.Version+1 || string(down.Body) != string(before.Body) || down.Title != before.Title {
		t.Fatalf("unpublish returned %s v%d body %s; want a draft at v%d with the same content", down.Status, down.Version, down.Body, before.Version+1)
	}
	expect("unpublish of a published document", EventUnpublished)
	if _, err := s.Unpublish(ctx, tenant, d.ID); err != nil {
		t.Fatal(err)
	}
	expect("unpublish of a draft")
	if _, err := s.Unpublish(ctx, uuid.New(), d.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another tenant's unpublish = %v, want ErrNotFound", err)
	}
	expect("another tenant's unpublish")
	if _, err := s.Unpublish(ctx, tenant, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unpublish of an unknown document = %v, want ErrNotFound", err)
	}
	binned, err := s.Create(ctx, tenant, CreateInput{Type: "post", Slug: "binned", Title: "b"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SoftDelete(ctx, tenant, binned.ID); err != nil {
		t.Fatal(err)
	}
	log.take()
	if _, err := s.Unpublish(ctx, tenant, binned.ID); !errors.Is(err, ErrDeleted) {
		t.Fatalf("unpublish of a binned document = %v, want ErrDeleted", err)
	}
	expect("unpublish of a binned document")

	// Another tenant's attempt changes nothing and reports nothing.
	if _, err := s.Publish(ctx, uuid.New(), d.ID); err == nil {
		t.Fatal("control: another tenant published the document")
	}
	expect("another tenant's publish")

	// Without a Change on the context the event still exists, with no editor.
	if _, err := s.Publish(context.Background(), tenant, d.ID); err != nil {
		t.Fatal(err)
	}
	if len(log.events) != 1 || log.events[0].Editor != "" || log.events[0].Locales == nil || len(log.events[0].Locales) != 0 {
		t.Fatalf("publish without a Change reported %+v", log.events)
	}
}

// runDraftEventCases saves, restores and discards the draft of a published
// document. Only what saves a draft is reported, with the draft's address.
func runDraftEventCases(ctx context.Context, t *testing.T, s Store, live Document, log *eventLog) {
	t.Helper()
	ed := s.(Editorial)
	body, slug, base := json.RawMessage(`{"n":2}`), "a-new-address", live.Version
	saved, err := ed.SaveDraft(ctx, live.TenantID, live.ID, DraftInput{Slug: &slug, Body: &body, BaseVersion: &base})
	if err != nil {
		t.Fatal(err)
	}
	if len(log.events) != 1 {
		t.Fatalf("a saved draft reported %d events, want 1", len(log.events))
	}
	if ev := log.events[0]; ev.Type != EventDraftSaved || ev.DocumentID != live.ID || ev.Slug != slug || ev.PreviousSlug != "" ||
		ev.Version != saved.Version || ev.Editor != "user-1" || strings.Join(ev.Locales, ",") != "da,en" {
		t.Fatalf("event of a saved draft = %+v", ev)
	}
	log.take()
	if _, err := ed.SaveDraft(ctx, live.TenantID, live.ID, DraftInput{Body: &body, BaseVersion: &base}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("control: a save over a newer version = %v", err)
	}
	if got := log.take(); len(got) != 0 {
		t.Fatalf("a refused save reported %v", got)
	}
	// US-R135 AC-6: nothing public changed, and no draft was saved.
	if _, err := ed.Discard(ctx, live.TenantID, live.ID, nil); err != nil {
		t.Fatal(err)
	}
	if got := log.take(); len(got) != 0 {
		t.Fatalf("discarded changes reported %v", got)
	}
	if _, err := ed.RestoreVersion(ctx, live.TenantID, live.ID, saved.Version, nil); err != nil {
		t.Fatal(err)
	}
	if got := log.take(); len(got) != 1 || got[0] != EventDraftSaved {
		t.Fatalf("a restored version reported %v", got)
	}
	if _, err := ed.Discard(ctx, live.TenantID, live.ID, nil); err != nil {
		t.Fatal(err)
	}
}

func TestMemoryStoreReportsChangesToWhatIsPublished(t *testing.T) {
	s := NewMemoryStore()
	log := &eventLog{}
	s.SetOutbox(func(_ context.Context, ev Event) { log.events = append(log.events, ev) })
	runEventCases(t, s, log)
}

// A store nobody listens to behaves as before.
func TestMemoryStoreWithoutAnOutbox(t *testing.T) {
	s := NewMemoryStore()
	tenant := uuid.New()
	d, err := s.Create(context.Background(), tenant, CreateInput{Type: "post", Slug: "a", Title: "A"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(context.Background(), tenant, d.ID); err != nil {
		t.Fatal(err)
	}
}
