package content

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/testfake"
)

var (
	tenantA = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	tenantB = uuid.MustParse("22222222-2222-2222-2222-222222222222")
)

func newDraft(t *testing.T, s *MemoryStore, tenant uuid.UUID, typ, slug string) Document {
	t.Helper()
	d, err := s.Create(context.Background(), tenant, CreateInput{
		Type:  typ,
		Slug:  slug,
		Title: "Title " + slug,
		Body:  json.RawMessage(`{"blocks":[]}`),
	})
	if err != nil {
		t.Fatalf("Create(%s): %v", slug, err)
	}
	return d
}

func TestMemoryCreateAndGet(t *testing.T) {
	s := NewMemoryStore()
	d := newDraft(t, s, tenantA, "lesson", "hello")

	if d.Status != StatusDraft {
		t.Errorf("new document status = %q, want draft", d.Status)
	}
	if d.TenantID != tenantA {
		t.Errorf("TenantID = %s, want %s", d.TenantID, tenantA)
	}
	got, err := s.Get(context.Background(), tenantA, d.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Slug != "hello" {
		t.Errorf("Slug = %q", got.Slug)
	}
}

// The core tenant-isolation invariant: tenant B cannot see tenant A's document.
func TestMemoryTenantIsolation(t *testing.T) {
	s := NewMemoryStore()
	a := newDraft(t, s, tenantA, "lesson", "secret")

	// Get with the wrong tenant → not found.
	if _, err := s.Get(context.Background(), tenantB, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant Get err = %v, want ErrNotFound", err)
	}
	// List for tenant B → empty.
	list, err := s.List(context.Background(), tenantB, ListFilter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 0 {
		t.Errorf("tenant B sees %d documents, want 0", len(list))
	}
	// Same slug is allowed in a different tenant.
	if _, err := s.Create(context.Background(), tenantB, CreateInput{
		Type: "lesson", Slug: "secret", Title: "B's own",
	}); err != nil {
		t.Fatalf("cross-tenant same slug should be allowed: %v", err)
	}
}

func TestMemoryCreateValidation(t *testing.T) {
	s := NewMemoryStore()
	_, err := s.Create(context.Background(), tenantA, CreateInput{Type: "", Slug: "x", Title: "t"})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
}

func TestMemorySlugConflictWithinTenant(t *testing.T) {
	s := NewMemoryStore()
	newDraft(t, s, tenantA, "lesson", "dup")
	_, err := s.Create(context.Background(), tenantA, CreateInput{Type: "lesson", Slug: "dup", Title: "again"})
	if !errors.Is(err, ErrSlugConflict) {
		t.Fatalf("err = %v, want ErrSlugConflict", err)
	}
}

func TestMemoryPublishAndRead(t *testing.T) {
	s := NewMemoryStore()
	d := newDraft(t, s, tenantA, "page", "home")

	if _, err := s.GetPublished(context.Background(), tenantA, "page", "home"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("draft should not be published-visible, got %v", err)
	}

	pub, err := s.Publish(context.Background(), tenantA, d.ID)
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if pub.Status != StatusPublished || pub.PublishedAt == nil {
		t.Errorf("publish did not set status/published_at: %+v", pub)
	}

	got, err := s.GetPublished(context.Background(), tenantA, "page", "home")
	if err != nil {
		t.Fatalf("GetPublished: %v", err)
	}
	if got.ID != d.ID {
		t.Errorf("GetPublished returned wrong document")
	}
	// Tenant B cannot read tenant A's published document.
	if _, err := s.GetPublished(context.Background(), tenantB, "page", "home"); !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-tenant published read should be not-found, got %v", err)
	}
}

func TestMemoryUpdate(t *testing.T) {
	s := NewMemoryStore()
	d := newDraft(t, s, tenantA, "post", "edit")

	newTitle := "Updated"
	newBody := json.RawMessage(`{"blocks":[{"t":"p"}]}`)
	got, err := s.Update(context.Background(), tenantA, d.ID, UpdateInput{Title: &newTitle, Body: &newBody})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got.Title != "Updated" {
		t.Errorf("Title = %q", got.Title)
	}

	// Cross-tenant update → not found.
	if _, err := s.Update(context.Background(), tenantB, d.ID, UpdateInput{Title: &newTitle}); !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-tenant update err = %v, want ErrNotFound", err)
	}

	bad := json.RawMessage(`{not json`)
	if _, err := s.Update(context.Background(), tenantA, d.ID, UpdateInput{Body: &bad}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
}

func TestMemoryListFilters(t *testing.T) {
	s := NewMemoryStore()
	newDraft(t, s, tenantA, "lesson", "a")
	b := newDraft(t, s, tenantA, "lesson", "b")
	if _, err := s.Publish(context.Background(), tenantA, b.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	all, err := s.List(context.Background(), tenantA, ListFilter{Type: "lesson"})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(all) != 2 {
		t.Errorf("type filter: got %d, want 2", len(all))
	}

	published, err := s.List(context.Background(), tenantA, ListFilter{Status: StatusPublished})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(published) != 1 || published[0].Slug != "b" {
		t.Errorf("status filter: %+v", published)
	}
}

func TestMemoryReturnsCopies(t *testing.T) {
	s := NewMemoryStore()
	d := newDraft(t, s, tenantA, "lesson", "iso")
	d.Body[0] = 'X'

	got, _ := s.Get(context.Background(), tenantA, d.ID)
	if string(got.Body) == string(d.Body) {
		t.Error("store returned a shared Body slice — mutation leaked")
	}
}

// OrderPublished is the catalog order: newest publish date first, a document
// without one last, ties on id. A page that starts After a cursor continues that
// order exactly, so walking the pages yields every document once.
func TestMemoryListOrderPublishedPages(t *testing.T) {
	t0 := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { v := t0.Add(d); return &v }
	id := func(n int) uuid.UUID { return uuid.MustParse(fmt.Sprintf("00000000-0000-0000-0000-%012d", n)) }
	s := NewMemoryStore()
	for _, d := range []Document{
		{ID: id(9), Slug: "no-date-b", CreatedAt: t0.Add(9 * time.Hour)},
		{ID: id(8), Slug: "no-date-a", CreatedAt: t0.Add(8 * time.Hour)},
		{ID: id(2), Slug: "tie-b", PublishedAt: at(time.Hour), CreatedAt: t0},
		{ID: id(5), Slug: "old", PublishedAt: at(0), CreatedAt: t0},
		{ID: id(1), Slug: "tie-a", PublishedAt: at(time.Hour), CreatedAt: t0.Add(time.Minute)},
		{ID: id(3), Slug: "newest", PublishedAt: at(2 * time.Hour), CreatedAt: t0},
	} {
		d.TenantID, d.Type, d.Status = tenantA, "post", StatusPublished
		s.byID[d.ID] = d
	}
	f := ListFilter{Type: "post", Status: StatusPublished, Order: OrderPublished}
	want := "newest,tie-a,tie-b,old,no-date-a,no-date-b"
	all, err := s.List(context.Background(), tenantA, f)
	if err != nil || slugs(all) != want {
		t.Fatalf("List = %s, %v; want %s", slugs(all), err, want)
	}
	// Every page size, including ones whose cut falls among the undated.
	for limit := 1; limit <= len(all)+1; limit++ {
		list := func(f ListFilter) ([]Document, error) { return s.List(context.Background(), tenantA, f) }
		if got := walkPages(t, list, f, limit, len(all)); got != want {
			t.Errorf("limit %d: pages walk %s, want %s", limit, got, want)
		}
	}
}

// walkPages lists f in pages of limit, each starting after the last document
// of the one before, and returns the slugs of every page in order. It stops
// after n+2 pages, so a cursor that never advances fails instead of hanging.
func walkPages(t *testing.T, list func(ListFilter) ([]Document, error), f ListFilter, limit, n int) string {
	t.Helper()
	var walked []Document
	f.Limit = limit
	for i := 0; i < n+2; i++ {
		got, err := list(f)
		if err != nil || len(got) > limit {
			t.Fatalf("limit %d: a page of %d, %v", limit, len(got), err)
		}
		walked = append(walked, got...)
		if len(got) < limit {
			break
		}
		last := got[len(got)-1]
		f.After = &ListCursor{At: last.SortKey(f.Order), ID: last.ID}
	}
	return slugs(walked)
}

func slugs(docs []Document) string {
	out := make([]string, len(docs))
	for i, d := range docs {
		out[i] = d.Slug
	}
	return strings.Join(out, ",")
}

func TestMemoryUpdateIfVersion(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()
	tenant := uuid.New()
	d, err := s.Create(ctx, tenant, CreateInput{Type: "page", Slug: "cond", Title: "first"})
	if err != nil {
		t.Fatal(err)
	}
	stale, title := d.Version, "second"
	if _, err := s.Update(ctx, tenant, d.ID, UpdateInput{Title: &title, IfVersion: &stale}); err != nil {
		t.Fatalf("at the current version: %v", err)
	}
	if _, err := s.Update(ctx, tenant, d.ID, UpdateInput{Title: &title, IfVersion: &stale}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("at a stale version: %v, want ErrVersionConflict", err)
	}
}

// The memory store's comments ask it which documents are in the bin.
func TestMemoryBinned(t *testing.T) {
	ctx := context.Background()
	s, tenant := NewMemoryStore(), uuid.New()
	d, err := s.Create(ctx, tenant, CreateInput{Type: "page", Slug: "home", Title: testfake.Album(0).Title})
	if err != nil {
		t.Fatal(err)
	}
	if s.Binned(ctx, tenant, d.ID) || s.Binned(ctx, tenant, uuid.New()) {
		t.Error("a live or unknown document is said to be in the bin")
	}
	if _, err := s.SoftDelete(ctx, tenant, d.ID); err != nil {
		t.Fatal(err)
	}
	if !s.Binned(ctx, tenant, d.ID) {
		t.Error("a deleted document is not in the bin")
	}
	if s.Binned(ctx, uuid.New(), d.ID) {
		t.Error("another project is told about the document")
	}
}

// A list by id holds the documents asked for that pass its other conditions,
// and without bodies when those are not wanted.
func TestMemoryListByID(t *testing.T) {
	s, ctx := NewMemoryStore(), context.Background()
	live, draft := newDraft(t, s, tenantA, "album", "live"), newDraft(t, s, tenantA, "album", "draft")
	newDraft(t, s, tenantA, "album", "other")
	foreign := newDraft(t, s, tenantB, "album", "foreign")
	if _, err := s.Publish(ctx, tenantA, live.ID); err != nil {
		t.Fatal(err)
	}
	ids := []uuid.UUID{live.ID, draft.ID, foreign.ID, uuid.New()}
	if got, err := s.List(ctx, tenantA, ListFilter{IDs: ids}); err != nil || len(got) != 2 {
		t.Errorf("by id = %v, %v; want the two of the project", got, err)
	}
	got, err := s.List(ctx, tenantA, ListFilter{IDs: ids, Status: StatusPublished, NoBody: true})
	if err != nil || len(got) != 1 || got[0].ID != live.ID || got[0].Slug != "live" || string(got[0].Body) != "{}" {
		t.Errorf("published by id, no body = %+v, %v", got, err)
	}
	if d, err := s.Get(ctx, tenantA, live.ID); err != nil || string(d.Body) != `{"blocks":[]}` {
		t.Errorf("the stored body = %s, %v", d.Body, err)
	}
}
