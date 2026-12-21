package tags

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
)

// setup is a tag service over a memory tag store kept in step with a memory
// document store, wired as app.taxonomy wires them.
func setup(t *testing.T) (*Service, *content.MemoryStore, *bytes.Buffer, uuid.UUID) {
	t.Helper()
	docs := content.NewMemoryStore()
	store := NewMemoryStore(docs)
	docs.SetTagCheck(store.Has)
	var log bytes.Buffer
	return &Service{Store: store, Logger: slog.New(slog.NewTextHandler(&log, nil))}, docs, &log, uuid.New()
}

func doc(t *testing.T, docs *content.MemoryStore, tenant uuid.UUID, slug string, tags ...string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	d, err := docs.Create(ctx, tenant, content.CreateInput{Type: "page", Slug: slug, Title: slug, Body: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) > 0 {
		if _, err := docs.Update(ctx, tenant, d.ID, content.UpdateInput{Tags: &tags}); err != nil {
			t.Fatalf("tag %s: %v", slug, err)
		}
	}
	return d.ID
}

func tagsOf(t *testing.T, docs *content.MemoryStore, tenant, id uuid.UUID) string {
	t.Helper()
	d, err := docs.Get(context.Background(), tenant, id)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(d.Tags, ",")
}

func TestCreateAndList(t *testing.T) {
	ctx := context.Background()
	s, docs, log, tenant := setup(t)
	if got, err := s.List(ctx, tenant); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty project = %#v, %v", got, err)
	}
	tag, err := s.Create(ctx, tenant, NewTag{Name: " " + pressTag + " ", Label: pressLabel})
	if err != nil || tag.Name != pressTag || tag.Label != pressLabel || tag.Documents != 0 {
		t.Fatalf("create = %+v, %v", tag, err)
	}
	if tag, err := s.Create(ctx, tenant, NewTag{Name: "2027"}); err != nil || tag.Label != "2027" {
		t.Fatalf("create with default label = %+v, %v", tag, err)
	}
	doc(t, docs, tenant, "a", pressTag)
	doc(t, docs, tenant, "b", pressTag, "2027")
	got, _ := s.List(ctx, tenant)
	if len(got) != 2 || got[0].Name != "2027" || got[0].Documents != 1 || got[1].Documents != 2 {
		t.Fatalf("list = %+v", got)
	}
	for _, tc := range []struct {
		in   NewTag
		want error
	}{
		{NewTag{Name: pressTag}, ErrConflict},
		{NewTag{Name: pressLabel}, ErrInvalid},
		{NewTag{Name: "-x"}, ErrInvalid},
		{NewTag{Name: ""}, ErrInvalid},
		{NewTag{Name: "ok", Label: strings.Repeat("l", 101)}, ErrInvalid},
	} {
		if _, err := s.Create(ctx, tenant, tc.in); !errors.Is(err, tc.want) {
			t.Errorf("Create(%+v) = %v; want %v", tc.in, err, tc.want)
		}
	}
	if !strings.Contains(log.String(), "tag.created") {
		t.Error("no tag.created event")
	}
	if other, _ := s.List(ctx, uuid.New()); len(other) != 0 {
		t.Fatalf("another tenant sees %v", other)
	}
}

func TestDocumentsCannotHoldUnknownTags(t *testing.T) {
	ctx := context.Background()
	s, docs, _, tenant := setup(t)
	id := doc(t, docs, tenant, "a")
	unknown := []string{pressTag}
	if _, err := docs.Update(ctx, tenant, id, content.UpdateInput{Tags: &unknown}); !errors.Is(err, content.ErrUnknownTag) {
		t.Fatalf("unknown tag = %v", err)
	}
	if _, err := s.Create(ctx, tenant, NewTag{Name: pressTag}); err != nil {
		t.Fatal(err)
	}
	// The same tag in another project does not count.
	if _, err := docs.Update(ctx, uuid.New(), id, content.UpdateInput{Tags: &unknown}); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("cross-tenant = %v", err)
	}
	if missing, err := s.Missing(ctx, tenant, []string{pressTag, "zzz"}); err != nil || strings.Join(missing, ",") != "zzz" {
		t.Fatalf("Missing = %v, %v", missing, err)
	}
	if missing, err := s.Missing(ctx, tenant, nil); err != nil || missing != nil {
		t.Fatalf("Missing(nil) = %v, %v", missing, err)
	}
}

func TestRenameMovesTheTagOnDocuments(t *testing.T) {
	ctx := context.Background()
	s, docs, log, tenant := setup(t)
	for _, n := range []string{pressTag, liveTag, newsTag} {
		if _, err := s.Create(ctx, tenant, NewTag{Name: n}); err != nil {
			t.Fatal(err)
		}
	}
	a := doc(t, docs, tenant, "a", pressTag, liveTag)
	b := doc(t, docs, tenant, "b", newsTag, pressTag)
	label := pressLabel + " releases"
	if tag, err := s.Update(ctx, tenant, pressTag, Patch{Label: &label}); err != nil || tag.Label != label || tag.Documents != 2 {
		t.Fatalf("relabel = %+v, %v", tag, err)
	}
	name := mediaTag
	tag, err := s.Update(ctx, tenant, pressTag, Patch{Name: &name})
	if err != nil || tag.Name != mediaTag || tag.Documents != 2 {
		t.Fatalf("rename = %+v, %v", tag, err)
	}
	if got := tagsOf(t, docs, tenant, a); got != liveTag+","+mediaTag {
		t.Errorf("a = %s", got)
	}
	if got := tagsOf(t, docs, tenant, b); got != mediaTag+","+newsTag {
		t.Errorf("b = %s", got)
	}
	// A rename onto a taken name, a bad name and an unknown tag are refused.
	taken := newsTag
	if _, err := s.Update(ctx, tenant, mediaTag, Patch{Name: &taken}); !errors.Is(err, ErrConflict) {
		t.Fatalf("onto taken = %v", err)
	}
	bad := "Bad Name"
	if _, err := s.Update(ctx, tenant, mediaTag, Patch{Name: &bad}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad name = %v", err)
	}
	empty := ""
	if _, err := s.Update(ctx, tenant, mediaTag, Patch{Label: &empty}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty label = %v", err)
	}
	if _, err := s.Update(ctx, tenant, pressTag, Patch{Label: &label}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("old name = %v", err)
	}
	if !strings.Contains(log.String(), "tag.renamed") {
		t.Error("no tag.renamed event")
	}
}

func TestDeleteTakesTheTagOffDocuments(t *testing.T) {
	ctx := context.Background()
	s, docs, log, tenant := setup(t)
	for _, n := range []string{pressTag, liveTag} {
		if _, err := s.Create(ctx, tenant, NewTag{Name: n}); err != nil {
			t.Fatal(err)
		}
	}
	ids := []uuid.UUID{doc(t, docs, tenant, "a", pressTag), doc(t, docs, tenant, "b", pressTag, liveTag), doc(t, docs, tenant, "c", pressTag)}
	doc(t, docs, tenant, "d", liveTag)
	n, err := s.Delete(ctx, tenant, pressTag)
	if err != nil || n != 3 {
		t.Fatalf("delete = %d, %v; want 3 documents", n, err)
	}
	for _, id := range ids {
		if got := tagsOf(t, docs, tenant, id); strings.Contains(got, pressTag) {
			t.Errorf("document still has %s", got)
		}
	}
	if _, err := s.Delete(ctx, tenant, pressTag); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete twice = %v", err)
	}
	if !strings.Contains(log.String(), "taken_off=3") {
		t.Errorf("log = %s", log.String())
	}
	// The documents survive: only the tag went.
	if got, _ := docs.List(ctx, tenant, content.ListFilter{}); len(got) != 4 {
		t.Fatalf("documents = %d", len(got))
	}
}

func TestStoreWithoutDocuments(t *testing.T) {
	ctx := context.Background()
	s := &Service{Store: NewMemoryStore(nil)}
	tenant := uuid.New()
	if _, err := s.Create(ctx, tenant, NewTag{Name: pressTag}); err != nil {
		t.Fatal(err)
	}
	name := mediaTag
	if tag, err := s.Update(ctx, tenant, pressTag, Patch{Name: &name}); err != nil || tag.Name != mediaTag {
		t.Fatalf("rename = %+v, %v", tag, err)
	}
	if got, _ := s.List(ctx, tenant); len(got) != 1 || got[0].Documents != 0 {
		t.Fatalf("list = %+v", got)
	}
	if n, err := s.Delete(ctx, tenant, mediaTag); err != nil || n != 0 {
		t.Fatalf("delete = %d, %v", n, err)
	}
}
