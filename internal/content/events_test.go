package content

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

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
	// US-R155: a document made by the first save of a draft is a saved draft.
	first, err := s.Create(ctx, tenant, CreateInput{Type: "General", Slug: "general", Title: "General", Body: body, SavedDraft: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(log.events) != 1 || log.events[0].DocumentID != first.ID || log.events[0].Version != 1 || log.events[0].Editor != "user-1" {
		t.Fatalf("a first save reported %+v", log.events)
	}
	expect("first save", EventDraftSaved)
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
	runScheduleEventCase(ctx, t, s, edited, log)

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

// runScheduleEventCase plans a publish and changes the draft after: at the time
// the newest draft goes live, once, reported like any other publish and by who
// planned it (US-R133 AC-4).
func runScheduleEventCase(ctx context.Context, t *testing.T, s Store, live Document, log *eventLog) {
	t.Helper()
	ed := s.(Editorial)
	save := func(body string) EditorDocument {
		t.Helper()
		raw := json.RawMessage(body)
		d, err := ed.SaveDraft(ctx, live.TenantID, live.ID, DraftInput{Body: &raw})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	save(`{"n":3}`)
	at := time.Now().Add(time.Hour)
	if _, err := ed.SetSchedule(ctx, live.TenantID, live.ID, at); err != nil {
		t.Fatal(err)
	}
	save(`{"n":4}`)
	log.take()
	for range 2 { // the second run finds nothing left to do
		if _, err := ed.RunDueSchedules(context.Background(), at.Add(time.Second), nil); err != nil {
			t.Fatal(err)
		}
	}
	d, err := s.Get(ctx, live.TenantID, live.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.ReplaceAll(string(d.Body), " ", ""); got != `{"n":4}` {
		t.Errorf("live = %s, want the draft as it was at the time", got)
	}
	if len(log.events) != 1 || log.events[0].Type != EventPublished || log.events[0].DocumentID != d.ID ||
		log.events[0].Version != d.Version || log.events[0].Editor != "user-1" {
		t.Errorf("the planned publish reported %+v, want one at version %d", log.events, d.Version)
	}
	log.take()
}

// runPurgeType removes a type with its documents on any store (US-R153 AC-7):
// a live published one is reported as deleted, a draft and one already in the
// bin are not, and other types and other projects stay.
func runPurgeType(t *testing.T, s Store, log *eventLog, purge func(ctx context.Context, tenant uuid.UUID, docType string) error) {
	t.Helper()
	ctx, tenant, other := context.Background(), uuid.New(), uuid.New()
	create := func(tenant uuid.UUID, docType, slug string, published bool) uuid.UUID {
		t.Helper()
		d, err := s.Create(ctx, tenant, CreateInput{Type: docType, Slug: slug, Title: slug})
		if err == nil && published {
			_, err = s.Publish(ctx, tenant, d.ID)
		}
		if err != nil {
			t.Fatal(err)
		}
		return d.ID
	}
	live, draft, binned := create(tenant, "Menu", "a", true), create(tenant, "Menu", "b", false), create(tenant, "Menu", "c", true)
	if _, err := s.SoftDelete(ctx, tenant, binned); err != nil {
		t.Fatal(err)
	}
	page, elsewhere := create(tenant, "page", "d", true), create(other, "Menu", "a", true)
	log.events = nil

	if err := purge(ctx, tenant, "Menu"); err != nil {
		t.Fatalf("purge: %v", err)
	}
	if len(log.events) != 1 || log.events[0].Type != EventDeleted || log.events[0].DocumentID != live {
		t.Fatalf("reported %+v, want the published one as deleted and no other", log.events)
	}
	for _, id := range []uuid.UUID{live, draft, binned} {
		if _, err := s.Get(ctx, tenant, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("Get(removed) = %v, want ErrNotFound", err)
		}
	}
	if _, err := s.Get(ctx, tenant, page); err != nil {
		t.Errorf("a page went too: %v", err)
	}
	if _, err := s.Get(ctx, other, elsewhere); err != nil {
		t.Errorf("another project's menu went too: %v", err)
	}
	log.events = nil
	if err := purge(ctx, tenant, "Menu"); err != nil || len(log.events) != 0 {
		t.Errorf("with nothing left = %v, reported %+v", err, log.events)
	}
}

func TestMemoryStorePurgeType(t *testing.T) {
	s := NewMemoryStore()
	log := &eventLog{}
	s.SetOutbox(func(_ context.Context, ev Event) { log.events = append(log.events, ev) })
	runPurgeType(t, s, log, func(ctx context.Context, tenant uuid.UUID, docType string) error {
		s.PurgeType(ctx, tenant, docType)
		return nil
	})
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
