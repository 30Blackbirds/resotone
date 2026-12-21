package tags

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/media"
)

// Files carry the project's tags too (US-R285): wired as app.taxonomy wires a
// memory media store, a tag is renamed and removed on files, files are
// counted, and a file cannot be given a tag the project does not have.
func TestFilesCarryProjectTags(t *testing.T) {
	ctx := context.Background()
	s, docs, _, tenant := setup(t)
	files := media.NewMemoryStore()
	s.Store.(*MemoryStore).SetFiles(files)
	files.SetTagCheck(s.Store.(*MemoryStore).Has)

	for _, n := range []string{pressTag, liveTag} {
		if _, err := s.Create(ctx, tenant, NewTag{Name: n}); err != nil {
			t.Fatal(err)
		}
	}
	file := func(tags ...string) uuid.UUID {
		a, err := files.Create(ctx, tenant, media.Asset{Kind: media.KindFile, StorageKey: uuid.NewString()})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := files.Update(ctx, tenant, a.ID, media.Patch{Tags: &tags}); err != nil {
			t.Fatalf("tag file: %v", err)
		}
		return a.ID
	}
	tagsOfFile := func(id uuid.UUID) string {
		a, err := files.Get(ctx, tenant, id)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(a.Tags, ",")
	}

	// The order a file's tags were given in is kept.
	f1, f2 := file(pressTag, liveTag), file(liveTag)
	doc(t, docs, tenant, "a", pressTag)

	unknown := []string{liveTag, "nope"}
	_, err := files.Update(ctx, tenant, f2, media.Patch{Tags: &unknown})
	var ute *media.UnknownTagError
	if !errors.As(err, &ute) || ute.Tag != "nope" || !errors.Is(err, media.ErrInvalid) {
		t.Fatalf("unknown tag on a file = %v; want an UnknownTagError for nope that is an ErrInvalid", err)
	}

	got, err := s.List(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string][2]int{}
	for _, tg := range got {
		counts[tg.Name] = [2]int{tg.Documents, tg.Files}
	}
	if counts[pressTag] != [2]int{1, 1} || counts[liveTag] != [2]int{0, 2} {
		t.Fatalf("counts (documents, files) = %v", counts)
	}

	name := newsTag
	renamed, err := s.Update(ctx, tenant, pressTag, Patch{Name: &name})
	if err != nil || renamed.Documents != 1 || renamed.Files != 1 {
		t.Fatalf("rename = %+v, %v", renamed, err)
	}
	if got := tagsOfFile(f1); got != newsTag+","+liveTag {
		t.Fatalf("file tags after rename = %s; want "+newsTag+","+liveTag+" (order kept)", got)
	}

	n, err := s.Delete(ctx, tenant, liveTag)
	if err != nil || n != 2 {
		t.Fatalf("delete = %d, %v; want 2 files", n, err)
	}
	if tagsOfFile(f1) != newsTag || tagsOfFile(f2) != "" {
		t.Fatalf("after delete: %q, %q", tagsOfFile(f1), tagsOfFile(f2))
	}

	// A tag the file already has is not checked again (the trigger's rule).
	keep := []string{newsTag}
	if _, err := files.Update(ctx, tenant, f1, media.Patch{Tags: &keep}); err != nil {
		t.Fatalf("keeping a known tag: %v", err)
	}
}

// Renaming a tag to one a file already has leaves the file with it once.
func TestRenameOntoATagAFileHas(t *testing.T) {
	ctx := context.Background()
	tenant := uuid.New()
	files := media.NewMemoryStore()
	a, _ := files.Create(ctx, tenant, media.Asset{Kind: media.KindFile, StorageKey: "k"})
	tags := []string{"a", "b"}
	if _, err := files.Update(ctx, tenant, a.ID, media.Patch{Tags: &tags}); err != nil {
		t.Fatal(err)
	}
	if n := files.RetagAll(tenant, "a", "b"); n != 1 {
		t.Fatalf("retag = %d", n)
	}
	got, _ := files.Get(ctx, tenant, a.ID)
	if strings.Join(got.Tags, ",") != "b" {
		t.Fatalf("tags = %v", got.Tags)
	}
	if n := files.RetagAll(uuid.New(), "b", ""); n != 0 {
		t.Fatalf("another project's retag touched %d files", n)
	}
}
