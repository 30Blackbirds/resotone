package content

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// editorialStore is a store with both faces, as the app wires it.
type editorialStore interface {
	Store
	Editorial
}

// runEditorialContract runs the same cells against every Editorial, so the
// memory store the handler tests use cannot drift from the Postgres one.
func runEditorialContract(t *testing.T, newStore func(t *testing.T) editorialStore) {
	t.Helper()
	cells := map[string]func(t *testing.T, s editorialStore){
		"draft of a published document is not live":      contractDraftNotLive,
		"what is live does not tell of a draft":          contractLiveKeepsItsTime,
		"publish makes the draft live":                   contractPublishDraft,
		"already published does nothing":                 contractAlreadyPublished,
		"a stale version is a conflict":                  contractVersionConflict,
		"discard drops the draft and keeps history":      contractDiscard,
		"discard needs a published document":             contractDiscardNeverPublished,
		"unpublish keeps the draft":                      contractUnpublishKeepsDraft,
		"unpublish keeps a planned publish":              contractUnpublishKeepsSchedule,
		"restore makes an old version the new draft":     contractRestore,
		"slug in another document's draft is taken":      contractSlugTakenByDraft,
		"tree shows draft titles and lamps":              contractTree,
		"tree by what is not live yet":                   contractTreeByStatus,
		"history pages newest first":                     contractHistoryPages,
		"schedule replaces and cancels":                  contractSchedule,
		"due schedule publishes once":                    contractRunSchedule,
		"refused schedule is kept with the reason":       contractScheduleRefused,
		"preview reads the draft":                        contractPreviewReadsDraft,
		"saving the live content back clears changed":    contractSaveBackToLive,
		"tenants do not see each other":                  contractIsolation,
		"a binned document drops its schedule":           contractScheduleBinned,
		"a taken slug fails the schedule":                contractScheduleSlugTaken,
		"an unknown version is not found":                contractUnknownVersion,
		"a version has its title, address and body":      contractVersionContent,
		"a published document leaves the bin as a draft": contractRestoreFromBin,
		"a draft leaves the bin as it was":               contractRestoreDraftFromBin,
		"a refused restore changes nothing":              contractRestoreFromBinRefused,
		"a restore can take another slug":                contractRestoreWithSlug,
		"a restored version's old slug may be taken":     contractRestoreOldSlugTaken,
		"only a document in the bin is purged":           contractPurge,
		"a copy starts with its tags":                    contractTags,
		"an edit of live content is in history":          contractLiveEditHistory,
		"a drafts-only edit never changes live content":  contractDraftOnly,
		"a drafts-only delete never takes a page down":   contractDeleteDraftOnly,
		"a text from before 5.0 reads as Portable Text":  contractOlderText,
	}
	for name, cell := range cells {
		t.Run(name, func(t *testing.T) { cell(t, newStore(t)) })
	}
}

var (
	ctxEd   = WithChange(context.Background(), Change{Editor: "user-1"})
	tenantE = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	tenantF = uuid.MustParse("22222222-2222-2222-2222-222222222222")
)

func edCreate(t *testing.T, s editorialStore, tenant uuid.UUID, slug string) Document {
	t.Helper()
	d, err := s.Create(ctxEd, tenant, CreateInput{Type: "page", Slug: slug, Title: "T " + slug, Body: json.RawMessage(`{"h":"a"}`)})
	if err != nil {
		t.Fatalf("create %s: %v", slug, err)
	}
	return d
}

func edPublished(t *testing.T, s editorialStore, slug string) Document {
	t.Helper()
	d := edCreate(t, s, tenantE, slug)
	p, err := s.Publish(ctxEd, tenantE, d.ID)
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	return p
}

func body(s string) *json.RawMessage { b := json.RawMessage(s); return &b }

func edSave(t *testing.T, s editorialStore, id uuid.UUID, in DraftInput) EditorDocument {
	t.Helper()
	ed, err := s.SaveDraft(ctxEd, tenantE, id, in)
	if err != nil {
		t.Fatalf("save draft: %v", err)
	}
	return ed
}

func contractDraftNotLive(t *testing.T, s editorialStore) {
	d := edPublished(t, s, "home")
	ed := edSave(t, s, d.ID, DraftInput{Body: body(`{"h":"b"}`)})
	if ed.Status != StatusChanged {
		t.Fatalf("status = %q, want changed", ed.Status)
	}
	live, err := s.GetPublished(ctxEd, tenantE, "page", "home")
	if err != nil {
		t.Fatal(err)
	}
	if !jsonEqual(live.Body, json.RawMessage(`{"h":"a"}`)) {
		t.Errorf("live body = %s, the draft went live", live.Body)
	}
	if !jsonEqual(ed.Body, json.RawMessage(`{"h":"b"}`)) {
		t.Errorf("draft body = %s", ed.Body)
	}
}

// A read of what is live is the same whether a draft was saved, moved to another
// address or discarded; a read of the draft says that there is one.
func contractLiveKeepsItsTime(t *testing.T, s editorialStore) {
	d := edPublished(t, s, "home")
	live := func(when string) {
		t.Helper()
		byID, err := s.Get(ctxEd, tenantE, d.ID)
		if err != nil {
			t.Fatal(err)
		}
		bySlug, err := s.GetPublished(ctxEd, tenantE, "page", "home")
		if err != nil {
			t.Fatal(err)
		}
		for _, got := range []Document{byID, bySlug} {
			if got.EditorStatus() != StatusPublished || !got.UpdatedAt.Equal(d.UpdatedAt) {
				t.Errorf("%s: live is %s, updated %s; want published, %s", when, got.EditorStatus(), got.UpdatedAt, d.UpdatedAt)
			}
		}
	}
	saved := func(when, status string, later bool) {
		t.Helper()
		got, err := s.GetDraft(ctxEd, tenantE, d.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.EditorStatus() != status || got.UpdatedAt.After(d.UpdatedAt) != later {
			t.Errorf("%s: the draft is %s, updated %s (live %s)", when, got.EditorStatus(), got.UpdatedAt, d.UpdatedAt)
		}
	}
	saved("published", StatusPublished, false)
	edSave(t, s, d.ID, DraftInput{Body: body(`{"h":"b"}`), Slug: strp("home-2")})
	live("a draft was saved")
	saved("a draft was saved", StatusChanged, true)
	if _, err := s.Discard(ctxEd, tenantE, d.ID, nil); err != nil {
		t.Fatal(err)
	}
	live("the draft was discarded")
	saved("the draft was discarded", StatusPublished, false)
	never := edCreate(t, s, tenantE, "never")
	if got, err := s.GetDraft(ctxEd, tenantE, never.ID); err != nil || got.EditorStatus() != StatusDraft {
		t.Errorf("never published = %s, %v", got.EditorStatus(), err)
	}
}

func contractPublishDraft(t *testing.T, s editorialStore) {
	d := edPublished(t, s, "home")
	ed := edSave(t, s, d.ID, DraftInput{Body: body(`{"h":"b"}`), Slug: strp("home-2")})
	if ed.LiveSlug != "home" {
		t.Errorf("liveSlug = %q", ed.LiveSlug)
	}
	pub, err := s.PublishDraft(ctxEd, tenantE, d.ID, &ed.Version, ActionPublished)
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if pub.Status != StatusPublished || pub.LiveSlug != "" {
		t.Errorf("after publish: %+v", pub)
	}
	live, err := s.GetPublished(ctxEd, tenantE, "page", "home-2")
	if err != nil || !jsonEqual(live.Body, json.RawMessage(`{"h":"b"}`)) {
		t.Errorf("live after publish: %+v %v", live, err)
	}
	if _, err := s.GetPublished(ctxEd, tenantE, "page", "home"); !errors.Is(err, ErrNotFound) {
		t.Errorf("old slug still answers: %v", err)
	}
}

func strp(s string) *string { return &s }

func contractAlreadyPublished(t *testing.T, s editorialStore) {
	d := edPublished(t, s, "home")
	if _, err := s.PublishDraft(ctxEd, tenantE, d.ID, nil, ActionPublished); !errors.Is(err, ErrAlreadyPublished) {
		t.Fatalf("err = %v, want ErrAlreadyPublished", err)
	}
}

func contractVersionConflict(t *testing.T, s editorialStore) {
	d := edPublished(t, s, "home")
	opened := d.Version
	edSave(t, s, d.ID, DraftInput{Body: body(`{"h":"other"}`), BaseVersion: &opened})
	_, err := s.SaveDraft(ctxEd, tenantE, d.ID, DraftInput{Body: body(`{"h":"mine"}`), BaseVersion: &opened})
	var vc *VersionConflictError
	if !errors.As(err, &vc) || !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("err = %v, want VersionConflictError", err)
	}
	if vc.Editor != "user-1" {
		t.Errorf("conflict editor = %q", vc.Editor)
	}
	for name, op := range map[string]func() error{
		"publish": func() error { _, e := s.PublishDraft(ctxEd, tenantE, d.ID, &opened, ActionPublished); return e },
		"discard": func() error { _, e := s.Discard(ctxEd, tenantE, d.ID, &opened); return e },
		"restore": func() error { _, e := s.RestoreVersion(ctxEd, tenantE, d.ID, 1, &opened); return e },
		"unpub":   func() error { _, e := s.UnpublishDraft(ctxEd, tenantE, d.ID, &opened); return e },
	} {
		if err := op(); !errors.Is(err, ErrVersionConflict) {
			t.Errorf("%s with a stale version: %v", name, err)
		}
	}
}

func contractDiscard(t *testing.T, s editorialStore) {
	d := edPublished(t, s, "home")
	edSave(t, s, d.ID, DraftInput{Body: body(`{"h":"b"}`)})
	ed, err := s.Discard(ctxEd, tenantE, d.ID, nil)
	if err != nil {
		t.Fatalf("discard: %v", err)
	}
	if ed.Status != StatusPublished || !jsonEqual(ed.Body, json.RawMessage(`{"h":"a"}`)) {
		t.Errorf("after discard: %s %s", ed.Status, ed.Body)
	}
	h, err := s.History(ctxEd, tenantE, d.ID, HistoryPage{})
	if err != nil {
		t.Fatal(err)
	}
	if h[0].Action != ActionDiscarded {
		t.Fatalf("newest history = %+v", h[0])
	}
	v, err := s.VersionBody(ctxEd, tenantE, d.ID, h[0].Version)
	if err != nil || !jsonEqual(v.Body, json.RawMessage(`{"h":"b"}`)) {
		t.Errorf("discarded draft not kept: %s %v", v.Body, err)
	}
	if _, err := s.Discard(ctxEd, tenantE, d.ID, nil); !errors.Is(err, ErrNothingToDiscard) {
		t.Errorf("second discard: %v", err)
	}
}

func contractDiscardNeverPublished(t *testing.T, s editorialStore) {
	d := edCreate(t, s, tenantE, "new")
	if _, err := s.Discard(ctxEd, tenantE, d.ID, nil); !errors.Is(err, ErrNothingToDiscard) {
		t.Errorf("err = %v", err)
	}
	if _, err := s.UnpublishDraft(ctxEd, tenantE, d.ID, nil); !errors.Is(err, ErrNotPublished) {
		t.Errorf("unpublish a draft: %v", err)
	}
}

func contractUnpublishKeepsDraft(t *testing.T, s editorialStore) {
	d := edPublished(t, s, "home")
	edSave(t, s, d.ID, DraftInput{Body: body(`{"h":"b"}`)})
	ed, err := s.UnpublishDraft(ctxEd, tenantE, d.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ed.Status != StatusDraft || !jsonEqual(ed.Body, json.RawMessage(`{"h":"b"}`)) {
		t.Errorf("after unpublish: %s %s", ed.Status, ed.Body)
	}
	if _, err := s.GetPublished(ctxEd, tenantE, "page", "home"); !errors.Is(err, ErrNotFound) {
		t.Errorf("still live: %v", err)
	}
}

// US-R134 AC-6: the page is off the site until the planned time, and then live.
func contractUnpublishKeepsSchedule(t *testing.T, s editorialStore) {
	d := edPublished(t, s, "home")
	at := time.Now().Add(time.Hour).Truncate(time.Second)
	if _, err := s.SetSchedule(ctxEd, tenantE, d.ID, at); err != nil {
		t.Fatal(err)
	}
	ed, err := s.UnpublishDraft(ctxEd, tenantE, d.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ed.Schedule == nil || !ed.Schedule.PublishAt.Equal(at) {
		t.Fatalf("the plan is gone: %+v", ed.Schedule)
	}
	if _, err := s.RunDueSchedules(context.Background(), at.Add(time.Second), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetPublished(ctxEd, tenantE, "page", "home"); err != nil {
		t.Errorf("not live at the planned time: %v", err)
	}
}

func contractRestore(t *testing.T, s editorialStore) {
	d := edPublished(t, s, "home") // created v1, published v2 with {"h":"a"}
	edSave(t, s, d.ID, DraftInput{Body: body(`{"h":"b"}`), Slug: strp("home-x")})
	created := 1
	ed, err := s.RestoreVersion(ctxEd, tenantE, d.ID, created, nil)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if ed.Slug != "home-x" {
		t.Errorf("restore changed the slug to %q", ed.Slug)
	}
	if !jsonEqual(ed.Body, json.RawMessage(`{"h":"a"}`)) {
		t.Errorf("restored body = %s", ed.Body)
	}
	live, err := s.GetPublished(ctxEd, tenantE, "page", "home")
	if err != nil || live.Version >= ed.Version && !jsonEqual(live.Body, json.RawMessage(`{"h":"a"}`)) {
		t.Errorf("restore touched the live version: %v", err)
	}
	h, _ := s.History(ctxEd, tenantE, d.ID, HistoryPage{Limit: 1})
	if len(h) != 1 || h[0].Action != ActionRestored {
		t.Errorf("history = %+v", h)
	}
	if _, err := s.RestoreVersion(ctxEd, tenantE, d.ID, 999, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown version: %v", err)
	}
}

// US-R137 AC-10: the version that is restored had an address another page has
// taken since.
func contractRestoreOldSlugTaken(t *testing.T, s editorialStore) {
	d := edPublished(t, s, "home")
	edSave(t, s, d.ID, DraftInput{Body: body(`{"h":"b"}`), Slug: strp("home-x")})
	if _, err := s.PublishDraft(ctxEd, tenantE, d.ID, nil, ActionPublished); err != nil {
		t.Fatal(err)
	}
	other := edPublished(t, s, "home")
	ed, err := s.RestoreVersion(ctxEd, tenantE, d.ID, 1, nil)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if ed.Slug != "home-x" || !jsonEqual(ed.Body, json.RawMessage(`{"h":"a"}`)) {
		t.Errorf("restored = %q %s, want home-x with the old content", ed.Slug, ed.Body)
	}
	if _, err := s.PublishDraft(ctxEd, tenantE, d.ID, nil, ActionPublished); err != nil {
		t.Errorf("publish what was restored: %v", err)
	}
	if live, err := s.GetPublished(ctxEd, tenantE, "page", "home"); err != nil || live.ID != other.ID {
		t.Errorf("home is %v, %v; want the other page", live.ID, err)
	}
}

func contractSlugTakenByDraft(t *testing.T, s editorialStore) {
	a := edPublished(t, s, "a")
	b := edCreate(t, s, tenantE, "b")
	edSave(t, s, a.ID, DraftInput{Slug: strp("about")})
	_, err := s.SaveDraft(ctxEd, tenantE, b.ID, DraftInput{Slug: strp("about")})
	var st *SlugTakenError
	if !errors.As(err, &st) || st.HolderTitle() != "T a" {
		t.Fatalf("err = %v, want slug taken by T a", err)
	}
	if !errors.Is(err, ErrSlugConflict) {
		t.Error("not ErrSlugConflict")
	}
	if _, err := s.SaveDraft(ctxEd, tenantE, b.ID, DraftInput{Slug: strp("Not ok")}); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad slug: %v", err)
	}
}

func contractTree(t *testing.T, s editorialStore) {
	a := edPublished(t, s, "a")
	edCreate(t, s, tenantE, "b")
	edSave(t, s, a.ID, DraftInput{Title: strp("Renamed")})
	items, err := s.Tree(ctxEd, tenantE, TreeFilter{})
	if err != nil || len(items) != 2 {
		t.Fatalf("tree = %+v %v", items, err)
	}
	if items[0].Title != "Renamed" || items[0].Status != StatusChanged || items[1].Status != StatusDraft {
		t.Errorf("tree = %+v", items)
	}
	if got, _ := s.Tree(ctxEd, tenantE, TreeFilter{Q: "RENAM"}); len(got) != 1 {
		t.Errorf("q filter = %+v", got)
	}
	if got, _ := s.Tree(ctxEd, tenantE, TreeFilter{Q: "zz%"}); len(got) != 0 {
		t.Errorf("no match = %+v", got)
	}
	for want, types := range map[int][]string{0: {"post"}, 2: {"post", items[0].Type}} {
		if got, err := s.Tree(ctxEd, tenantE, TreeFilter{Types: types}); err != nil || len(got) != want {
			t.Errorf("types %v = %+v %v, want %d", types, got, err, want)
		}
	}
	if got, _ := s.Tree(ctxEd, tenantE, TreeFilter{IDs: []uuid.UUID{items[0].ID, uuid.New()}}); len(got) != 1 || got[0].ID != items[0].ID {
		t.Fatalf("by id = %+v", got)
	}
	if got, _ := s.Tree(ctxEd, tenantE, TreeFilter{IDs: []uuid.UUID{}}); len(got) != 0 {
		t.Fatalf("by no id = %+v", got)
	}
	if got, _ := s.Tree(ctxEd, tenantE, TreeFilter{Tags: []string{"tour"}}); len(got) != 0 {
		t.Errorf("tag filter = %+v", got)
	}
	// US-R240: the draft's value of the type's title field comes along, and
	// the search looks in it.
	edSave(t, s, a.ID, DraftInput{Body: body(`{"heading":{"da":"Midnat Havn","en":"Midnight"},"year":2027}`)})
	titled := func(q, field string) []TreeItem {
		t.Helper()
		got, err := s.Tree(ctxEd, tenantE, TreeFilter{Q: q, TitleFields: map[string]string{items[0].Type: field}})
		if err != nil {
			t.Fatalf("tree by %s: %v", field, err)
		}
		return got
	}
	if got := titled("midnat", "heading"); len(got) != 1 || !strings.Contains(string(got[0].TitleValue), "Midnat Havn") {
		t.Errorf("title value = %+v", got)
	}
	// The body comes along only when it is asked for.
	if got := titled("", "heading"); got[0].Body != nil {
		t.Errorf("a body nobody asked for = %s", got[0].Body)
	}
	if got, err := s.Tree(ctxEd, tenantE, TreeFilter{Body: true}); err != nil || !strings.Contains(string(got[0].Body), "2027") || len(got) != 2 {
		t.Errorf("with bodies = %+v %v", got, err)
	}
	if got := titled("2027", "year"); len(got) != 1 {
		t.Errorf("number title = %+v", got)
	}
	for q, field := range map[string]string{"heading": "heading", "midnat": "year", "da": "heading"} {
		if got := titled(q, field); len(got) != 0 {
			t.Errorf("q=%s in %s = %+v, want no match", q, field, got)
		}
	}
	if got := titled("", "nope"); len(got) != 2 || got[0].TitleValue != nil {
		t.Errorf("a field no document has = %+v", got)
	}
	if _, err := s.SoftDelete(ctxEd, tenantE, a.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Tree(ctxEd, tenantE, TreeFilter{}); len(got) != 1 {
		t.Errorf("binned document in tree: %+v", got)
	}
}

// US-R344: the pages with unpublished changes, and those with a publish to
// come. A schedule that failed is not to come, and a page can be both.
func contractTreeByStatus(t *testing.T, s editorialStore) {
	refuse := func(context.Context, uuid.UUID, EditorDocument) error { return errors.New("no") }
	plan := func(id uuid.UUID, at time.Time) {
		t.Helper()
		if _, err := s.SetSchedule(ctxEd, tenantE, id, at); err != nil {
			t.Fatal(err)
		}
	}
	soon := time.Now().Add(time.Hour)
	edPublished(t, s, "live")
	edCreate(t, s, tenantE, "draft")
	failed := edCreate(t, s, tenantE, "failed")
	plan(failed.ID, soon)
	if run, err := s.RunDueSchedules(context.Background(), soon.Add(time.Second), refuse); err != nil || run.Failed != 1 {
		t.Fatalf("run = %+v %v", run, err)
	}
	changed, both, binned := edPublished(t, s, "changed"), edPublished(t, s, "both"), edPublished(t, s, "binned")
	for _, d := range []Document{changed, both, binned} {
		edSave(t, s, d.ID, DraftInput{Title: strp("New " + d.Slug)})
	}
	plan(both.ID, soon)
	plan(edCreate(t, s, tenantE, "planned").ID, soon.Add(time.Hour))
	if _, err := s.SoftDelete(ctxEd, tenantE, binned.ID); err != nil {
		t.Fatal(err)
	}
	for status, want := range map[string]string{StatusChanged: "both changed", StatusScheduled: "both planned", "": "both changed draft failed live planned"} {
		items, err := s.Tree(ctxEd, tenantE, TreeFilter{Status: status})
		if err != nil {
			t.Fatal(err)
		}
		var slugs []string
		for _, it := range items {
			slugs = append(slugs, it.Slug)
			if status == StatusScheduled && it.ScheduledAt == nil {
				t.Errorf("%s has no time", it.Slug)
			}
			if it.ScheduleFailed != (it.Slug == "failed") {
				t.Errorf("%s: its schedule failed = %v", it.Slug, it.ScheduleFailed)
			}
		}
		slices.Sort(slugs)
		if got := strings.Join(slugs, " "); got != want {
			t.Errorf("status %q = %s, want %s", status, got, want)
		}
	}
	for want, types := range map[int][]string{0: {"post", "page"}, 6: {"post"}} {
		if n, err := s.Count(ctxEd, tenantE, ListFilter{NotTypes: types}); err != nil || n != want {
			t.Errorf("without %v = %d %v, want %d", types, n, err, want)
		}
	}
}

func contractHistoryPages(t *testing.T, s editorialStore) {
	d := edCreate(t, s, tenantE, "h")
	for i := range 5 {
		edSave(t, s, d.ID, DraftInput{Body: body(`{"n":` + string(rune('0'+i)) + `}`)})
	}
	first, err := s.History(ctxEd, tenantE, d.ID, HistoryPage{Limit: 4})
	if err != nil || len(first) != 4 || first[0].Action != ActionSaved {
		t.Fatalf("first page = %+v %v", first, err)
	}
	rest, _ := s.History(ctxEd, tenantE, d.ID, HistoryPage{Before: first[3].Version, Limit: 4})
	if len(rest) != 2 || rest[1].Action != ActionCreated || rest[1].Editor != "user-1" {
		t.Errorf("second page = %+v", rest)
	}
	if _, err := s.History(ctxEd, tenantE, uuid.New(), HistoryPage{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown: %v", err)
	}
}

func contractSchedule(t *testing.T, s editorialStore) {
	d := edCreate(t, s, tenantE, "s")
	if _, err := s.SetSchedule(ctxEd, tenantE, d.ID, time.Now().Add(-time.Minute)); !errors.Is(err, ErrPastTime) {
		t.Errorf("past: %v", err)
	}
	at := time.Now().Add(time.Hour).Truncate(time.Second)
	if _, err := s.SetSchedule(ctxEd, tenantE, d.ID, at); err != nil {
		t.Fatal(err)
	}
	later := at.Add(time.Hour)
	if _, err := s.SetSchedule(ctxEd, tenantE, d.ID, later); err != nil {
		t.Fatal(err)
	}
	sc, err := s.GetSchedule(ctxEd, tenantE, d.ID)
	if err != nil || !sc.PublishAt.Equal(later) {
		t.Errorf("schedule = %+v %v", sc, err)
	}
	ed, _ := s.Draft(ctxEd, tenantE, d.ID)
	if ed.Schedule == nil {
		t.Error("draft has no schedule")
	}
	if err := s.CancelSchedule(ctxEd, tenantE, d.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.CancelSchedule(ctxEd, tenantE, d.ID); !errors.Is(err, ErrNoSchedule) {
		t.Errorf("second cancel: %v", err)
	}
	if _, err := s.GetSchedule(ctxEd, tenantE, d.ID); !errors.Is(err, ErrNoSchedule) {
		t.Errorf("get after cancel: %v", err)
	}
}

func contractRunSchedule(t *testing.T, s editorialStore) {
	d := edCreate(t, s, tenantE, "s")
	at := time.Now().Add(time.Hour)
	if _, err := s.SetSchedule(ctxEd, tenantE, d.ID, at); err != nil {
		t.Fatal(err)
	}
	run, err := s.RunDueSchedules(context.Background(), time.Now(), nil)
	if err != nil || run.Published != 0 {
		t.Fatalf("not due yet: %+v %v", run, err)
	}
	run, err = s.RunDueSchedules(context.Background(), at.Add(time.Second), nil)
	if err != nil || run.Published != 1 {
		t.Fatalf("run = %+v %v", run, err)
	}
	ed, _ := s.Draft(ctxEd, tenantE, d.ID)
	if ed.Status != StatusPublished || ed.Schedule != nil {
		t.Errorf("after run: %+v", ed)
	}
	h, _ := s.History(ctxEd, tenantE, d.ID, HistoryPage{Limit: 1})
	if h[0].Action != ActionScheduledPublish || h[0].Editor != "user-1" {
		t.Errorf("history = %+v", h[0])
	}
	run, _ = s.RunDueSchedules(context.Background(), at.Add(time.Minute), nil)
	if run.Published != 0 {
		t.Errorf("ran twice: %+v", run)
	}
}

func contractScheduleRefused(t *testing.T, s editorialStore) {
	d := edCreate(t, s, tenantE, "s")
	at := time.Now().Add(time.Hour)
	if _, err := s.SetSchedule(ctxEd, tenantE, d.ID, at); err != nil {
		t.Fatal(err)
	}
	refuse := func(context.Context, uuid.UUID, EditorDocument) error { return errors.New("1 field needs a value") }
	run, err := s.RunDueSchedules(context.Background(), at.Add(time.Second), refuse)
	if err != nil || run.Failed != 1 {
		t.Fatalf("run = %+v %v", run, err)
	}
	sc, err := s.GetSchedule(ctxEd, tenantE, d.ID)
	if err != nil || sc.FailedAt == nil || sc.LastError != "1 field needs a value" {
		t.Errorf("schedule = %+v %v", sc, err)
	}
	if ed, _ := s.Draft(ctxEd, tenantE, d.ID); ed.Status != StatusDraft {
		t.Errorf("published anyway: %s", ed.Status)
	}
	run, _ = s.RunDueSchedules(context.Background(), at.Add(time.Minute), refuse)
	if run.Failed != 0 {
		t.Errorf("a failed schedule ran again: %+v", run)
	}
}

func contractPreviewReadsDraft(t *testing.T, s editorialStore) {
	d := edPublished(t, s, "home")
	edSave(t, s, d.ID, DraftInput{Body: body(`{"h":"b"}`), Slug: strp("home-2")})
	p, err := s.GetBySlug(ctxEd, tenantE, "page", "home-2")
	if err != nil || !jsonEqual(p.Body, json.RawMessage(`{"h":"b"}`)) {
		t.Errorf("preview = %s %v", p.Body, err)
	}
	if byID, err := s.GetDraft(ctxEd, tenantE, d.ID); err != nil || byID.Slug != "home-2" || !jsonEqual(byID.Body, p.Body) {
		t.Errorf("the draft by id = %s %s %v", byID.Slug, byID.Body, err)
	}
	if _, err := s.GetDraft(ctxEd, tenantF, d.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("another tenant reads the draft by id: %v", err)
	}
	if _, err := s.SoftDelete(ctxEd, tenantE, d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetDraft(ctxEd, tenantE, d.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("the draft of a document in the bin: %v", err)
	}
}

func contractSaveBackToLive(t *testing.T, s editorialStore) {
	d := edPublished(t, s, "home")
	edSave(t, s, d.ID, DraftInput{Body: body(`{"h":"b"}`)})
	ed := edSave(t, s, d.ID, DraftInput{Body: body(`{ "h" : "a" }`)})
	if ed.Status != StatusPublished {
		t.Errorf("status = %q, want published", ed.Status)
	}
}

func contractIsolation(t *testing.T, s editorialStore) {
	d := edPublished(t, s, "home")
	edSave(t, s, d.ID, DraftInput{Body: body(`{"h":"b"}`)})
	if _, err := s.Draft(ctxEd, tenantF, d.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("draft across tenants: %v", err)
	}
	if _, err := s.SaveDraft(ctxEd, tenantF, d.ID, DraftInput{Title: strp("x")}); !errors.Is(err, ErrNotFound) {
		t.Errorf("save across tenants: %v", err)
	}
	if items, _ := s.Tree(ctxEd, tenantF, TreeFilter{}); len(items) != 0 {
		t.Errorf("tree across tenants: %+v", items)
	}
	if _, err := s.SetSchedule(ctxEd, tenantF, d.ID, time.Now().Add(time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Errorf("schedule across tenants: %v", err)
	}
	if _, err := s.History(ctxEd, tenantF, d.ID, HistoryPage{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("history across tenants: %v", err)
	}
	// US-R168: the version is there for its own tenant, so the refusal is
	// about whose it is.
	if _, err := s.VersionBody(ctxEd, tenantE, d.ID, 1); err != nil {
		t.Fatalf("version 1 for its own tenant: %v", err)
	}
	if v, err := s.VersionBody(ctxEd, tenantF, d.ID, 1); !errors.Is(err, ErrNotFound) || v.Title != "" || v.Body != nil {
		t.Errorf("version across tenants: %+v, %v", v, err)
	}
}

func TestMemoryEditorialContract(t *testing.T) {
	runEditorialContract(t, func(*testing.T) editorialStore { return NewMemoryStore() })
}

func contractScheduleBinned(t *testing.T, s editorialStore) {
	d := edCreate(t, s, tenantE, "binned")
	at := time.Now().Add(time.Hour)
	if _, err := s.SetSchedule(ctxEd, tenantE, d.ID, at); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SoftDelete(ctxEd, tenantE, d.ID); err != nil {
		t.Fatal(err)
	}
	run, err := s.RunDueSchedules(context.Background(), at.Add(time.Second), nil)
	if err != nil || run.Published != 0 || run.Failed != 0 {
		t.Fatalf("run = %+v %v", run, err)
	}
	if _, err := s.GetSchedule(ctxEd, tenantE, d.ID); !errors.Is(err, ErrNoSchedule) && !errors.Is(err, ErrDeleted) {
		t.Errorf("schedule of a binned document = %v, want it gone", err)
	}
}

// A draft's slug is free when saved; another document created later with the
// same slug makes the scheduled publish fail, kept with the reason.
func contractScheduleSlugTaken(t *testing.T, s editorialStore) {
	p := edPublished(t, s, "first")
	slug := "second"
	if _, err := s.SaveDraft(ctxEd, tenantE, p.ID, DraftInput{Slug: &slug}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(ctxEd, tenantE, CreateInput{Type: "page", Slug: slug, Title: "Other", Body: json.RawMessage(`{}`)}); err != nil {
		if errors.Is(err, ErrSlugConflict) {
			return // the store already refuses the slug: nothing can collide later
		}
		t.Fatal(err)
	}
	at := time.Now().Add(time.Hour)
	if _, err := s.SetSchedule(ctxEd, tenantE, p.ID, at); err != nil {
		t.Fatal(err)
	}
	run, err := s.RunDueSchedules(context.Background(), at.Add(time.Second), nil)
	if err != nil || run.Failed != 1 || run.Published != 0 {
		t.Fatalf("run = %+v %v", run, err)
	}
	sc, err := s.GetSchedule(ctxEd, tenantE, p.ID)
	if err != nil || sc.FailedAt == nil || sc.LastError == "" {
		t.Errorf("schedule = %+v %v, want it kept with the reason", sc, err)
	}
}

// US-R168: each version is what was saved then, whatever came after it.
func contractVersionContent(t *testing.T, s editorialStore) {
	first, second := testfake.Album(0), testfake.Album(1)
	d, err := s.Create(ctxEd, tenantE, CreateInput{Type: "page", Slug: "first", Title: first.Title, Body: json.RawMessage(`{"h":"a"}`)})
	if err != nil {
		t.Fatal(err)
	}
	slug := "second"
	ed := edSave(t, s, d.ID, DraftInput{Title: &second.Title, Slug: &slug, Body: body(`{"h":"b"}`)})
	for _, want := range []Version{
		{Version: d.Version, Title: first.Title, Slug: "first", Body: json.RawMessage(`{"h":"a"}`), Action: ActionCreated},
		{Version: ed.Version, Title: second.Title, Slug: "second", Body: json.RawMessage(`{"h":"b"}`), Action: ActionSaved},
	} {
		v, err := s.VersionBody(ctxEd, tenantE, d.ID, want.Version)
		if err != nil || v.DocumentID != d.ID || v.Version != want.Version || v.Title != want.Title || v.Slug != want.Slug ||
			v.Action != want.Action || v.Editor != "user-1" || v.CreatedAt.IsZero() || !jsonEqual(v.Body, want.Body) {
			t.Errorf("version %d = %+v (%s), %v; want %+v", want.Version, v, v.Body, err, want)
		}
	}
}

func contractUnknownVersion(t *testing.T, s editorialStore) {
	d := edCreate(t, s, tenantE, "nov")
	if _, err := s.VersionBody(ctxEd, tenantE, d.ID, 99); !errors.Is(err, ErrNotFound) {
		t.Errorf("version 99 = %v, want ErrNotFound", err)
	}
	if _, err := s.VersionBody(ctxEd, tenantE, uuid.New(), 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown document = %v, want ErrNotFound", err)
	}
}

// published -> pending draft with its own title, slug and body -> planned
// publish -> bin -> restore: the person's latest work is the draft, nothing is
// live and nothing goes live by itself (US-R125).
func contractRestoreFromBin(t *testing.T, s editorialStore) {
	band, album := testfake.Band(0), testfake.Album(0)
	d := edPublished(t, s, "band")
	pending := `{"h":"` + album.Title + `"}`
	edSave(t, s, d.ID, DraftInput{Title: &band.Name, Slug: strp("band-draft"), Body: body(pending)})
	at := time.Now().Add(time.Hour)
	if _, err := s.SetSchedule(ctxEd, tenantE, d.ID, at); err != nil {
		t.Fatal(err)
	}
	binned, err := s.SoftDelete(ctxEd, tenantE, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := s.History(ctxEd, tenantE, d.ID, HistoryPage{})

	got, err := s.Restore(ctxEd, tenantE, d.ID, "")
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got.Status != StatusDraft || got.IsDeleted() || got.Title != band.Name || got.Slug != "band-draft" || !jsonEqual(got.Body, json.RawMessage(pending)) {
		t.Fatalf("restored = %s %q %q %s, want the pending draft as a draft", got.Status, got.Title, got.Slug, got.Body)
	}
	if got.Version != binned.Version+1 {
		t.Errorf("version = %d, want %d: an editor holding the published version must get a conflict", got.Version, binned.Version+1)
	}
	for _, slug := range []string{"band", "band-draft"} {
		if _, err := s.GetPublished(ctxEd, tenantE, "page", slug); !errors.Is(err, ErrNotFound) {
			t.Errorf("GetPublished(%s) after restore = %v, want ErrNotFound", slug, err)
		}
	}
	if ed, err := s.Draft(ctxEd, tenantE, d.ID); err != nil || ed.Status != StatusDraft || ed.Schedule != nil {
		t.Errorf("editor sees %+v, %v; want a draft without a schedule", ed, err)
	}
	if run, err := s.RunDueSchedules(context.Background(), at.Add(time.Second), nil); err != nil || run.Published != 0 {
		t.Errorf("run after restore = %+v, %v; want nothing published", run, err)
	}
	after, _ := s.History(ctxEd, tenantE, d.ID, HistoryPage{})
	if len(after) != len(before)+1 || after[0].Action != ActionRestored || after[0].Editor != "user-1" || after[0].Version != got.Version {
		t.Errorf("history = %+v, want the %d earlier entries and a restored one", after, len(before))
	}

	// Publishing it is still one step away.
	if _, err := s.Publish(ctxEd, tenantE, d.ID); err != nil {
		t.Fatal(err)
	}
	if live, err := s.GetPublished(ctxEd, tenantE, "page", "band-draft"); err != nil || !jsonEqual(live.Body, json.RawMessage(pending)) {
		t.Errorf("published after restore = %+v, %v", live, err)
	}
}

func contractRestoreDraftFromBin(t *testing.T, s editorialStore) {
	d := edCreate(t, s, tenantE, "sketch")
	at := time.Now().Add(time.Hour)
	if _, err := s.SetSchedule(ctxEd, tenantE, d.ID, at); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SoftDelete(ctxEd, tenantE, d.ID); err != nil {
		t.Fatal(err)
	}
	got, err := s.Restore(ctxEd, tenantE, d.ID, "")
	if err != nil || got.Status != StatusDraft || got.Version != d.Version || !jsonEqual(got.Body, d.Body) {
		t.Fatalf("restored = %+v, %v; want the draft unchanged", got, err)
	}
	if run, err := s.RunDueSchedules(context.Background(), at.Add(time.Second), nil); err != nil || run.Published != 0 {
		t.Errorf("run after restore = %+v, %v; want nothing published", run, err)
	}
	if h, _ := s.History(ctxEd, tenantE, d.ID, HistoryPage{}); len(h) != 1 {
		t.Errorf("history = %+v, want only created", h)
	}
}

// The pending draft's slug is the one the restored document takes, so that is
// the one that must be free. A refusal keeps the draft and the plan.
func contractRestoreFromBinRefused(t *testing.T, s editorialStore) {
	d := edPublished(t, s, "band")
	edSave(t, s, d.ID, DraftInput{Slug: strp("tour")})
	if _, err := s.SetSchedule(ctxEd, tenantE, d.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Restore(ctxEd, tenantE, d.ID, ""); !errors.Is(err, ErrNotDeleted) {
		t.Fatalf("restore of a live document = %v, want ErrNotDeleted", err)
	}
	if _, err := s.GetSchedule(ctxEd, tenantE, d.ID); err != nil {
		t.Errorf("a refused restore dropped the schedule: %v", err)
	}
	if _, err := s.SoftDelete(ctxEd, tenantE, d.ID); err != nil {
		t.Fatal(err)
	}
	other := edCreate(t, s, tenantE, "tour")
	if _, err := s.Restore(ctxEd, tenantE, d.ID, ""); !errors.Is(err, ErrSlugConflict) {
		t.Fatalf("restore onto a taken draft slug = %v, want ErrSlugConflict", err)
	}
	if _, err := s.SoftDelete(ctxEd, tenantE, other.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Restore(ctxEd, tenantE, d.ID, ""); err != nil || got.Slug != "tour" {
		t.Errorf("restore once the slug is free = %q, %v", got.Slug, err)
	}
}

// A taken slug is answered with who has it and one that is free, and the
// document comes back at the slug asked for.
func contractRestoreWithSlug(t *testing.T, s editorialStore) {
	d := edPublished(t, s, "band")
	if _, err := s.SoftDelete(ctxEd, tenantE, d.ID); err != nil {
		t.Fatal(err)
	}
	edCreate(t, s, tenantE, "band")
	// The next number is taken too, by a draft of a published document.
	edSave(t, s, edPublished(t, s, "tour").ID, DraftInput{Slug: strp("band-2")})

	var taken *SlugTakenError
	if _, err := s.Restore(ctxEd, tenantE, d.ID, ""); !errors.As(err, &taken) || taken.HolderTitle() != "T band" || taken.Free != "band-3" {
		t.Fatalf("restore onto a taken slug = %v (%+v), want T band and band-3", err, taken)
	}
	if _, err := s.Restore(ctxEd, tenantE, d.ID, "band-2"); !errors.As(err, &taken) || taken.Free != "band-2-2" {
		t.Errorf("restore onto a slug a draft has = %v (%+v)", err, taken)
	}
	if _, err := s.Restore(ctxEd, tenantE, d.ID, "Not ok"); !errors.Is(err, ErrInvalidSlug) {
		t.Errorf("restore with a bad slug = %v", err)
	}
	if now, _ := s.Get(ctxEd, tenantE, d.ID); !now.IsDeleted() {
		t.Fatal("a refused restore brought the document back")
	}
	got, err := s.Restore(ctxEd, tenantE, d.ID, "band-3")
	if err != nil || got.Slug != "band-3" || got.Status != StatusDraft || got.IsDeleted() {
		t.Fatalf("restore as band-3 = %+v, %v", got, err)
	}

	// A draft gets a new slug the same way, and history says so.
	draft := edCreate(t, s, tenantE, "album")
	if _, err := s.SoftDelete(ctxEd, tenantE, draft.ID); err != nil {
		t.Fatal(err)
	}
	got, err = s.Restore(ctxEd, tenantE, draft.ID, "album-2")
	if err != nil || got.Slug != "album-2" || got.Status != StatusDraft {
		t.Fatalf("restore a draft as album-2 = %+v, %v", got, err)
	}
	if h, _ := s.History(ctxEd, tenantE, draft.ID, HistoryPage{Limit: 1}); len(h) != 1 || h[0].Action != ActionRestored || h[0].Version != got.Version {
		t.Errorf("history = %+v, want the restore", h)
	}
}

func contractPurge(t *testing.T, s editorialStore) {
	d, stays := edPublished(t, s, "band"), edPublished(t, s, "tour")
	if err := s.Purge(ctxEd, tenantE, d.ID); !errors.Is(err, ErrNotDeleted) {
		t.Fatalf("purge outside the bin = %v, want ErrNotDeleted", err)
	}
	if _, err := s.GetPublished(ctxEd, tenantE, "page", "band"); err != nil {
		t.Fatalf("a refused purge took the page: %v", err)
	}
	edSave(t, s, d.ID, DraftInput{Title: strp(testfake.Album(0).Title)})
	if _, err := s.SetSchedule(ctxEd, tenantE, d.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SoftDelete(ctxEd, tenantE, d.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Purge(ctxEd, tenantF, d.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("purge from another project = %v, want ErrNotFound", err)
	}
	if now, err := s.Get(ctxEd, tenantE, d.ID); err != nil || !now.IsDeleted() {
		t.Fatalf("after the refusals = %+v, %v; want it in the bin", now, err)
	}
	if err := s.Purge(ctxEd, tenantE, d.ID); err != nil {
		t.Fatalf("purge: %v", err)
	}
	_, getErr := s.Get(ctxEd, tenantE, d.ID)
	_, historyErr := s.History(ctxEd, tenantE, d.ID, HistoryPage{})
	_, restoreErr := s.Restore(ctxEd, tenantE, d.ID, "")
	for what, err := range map[string]error{"get": getErr, "history": historyErr, "restore": restoreErr, "purge again": s.Purge(ctxEd, tenantE, d.ID)} {
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("%s after the purge = %v, want ErrNotFound", what, err)
		}
	}
	if bin, err := s.List(ctxEd, tenantE, ListFilter{Deleted: DeletedOnly}); err != nil || len(bin) != 0 {
		t.Errorf("bin = %+v, %v; want it empty", bin, err)
	}
	if h, err := s.History(ctxEd, tenantE, stays.ID, HistoryPage{}); err != nil || len(h) == 0 {
		t.Errorf("another document's history = %+v, %v", h, err)
	}
}

func contractTags(t *testing.T, s editorialStore) {
	d, err := s.Create(ctxEd, tenantE, CreateInput{Type: "page", Slug: "band", Title: "T", Body: json.RawMessage(`{}`), Tags: []string{liveTag, pressTag}})
	if err != nil || !slices.Equal(d.Tags, []string{liveTag, pressTag}) {
		t.Fatalf("create with tags = %v, %v", d.Tags, err)
	}
	edCreate(t, s, tenantE, "tour")
	if ed, err := s.Draft(ctxEd, tenantE, d.ID); err != nil || !slices.Equal(ed.Tags, d.Tags) {
		t.Errorf("the editor's document has tags %v, %v", ed.Tags, err)
	}
	for _, tc := range []struct {
		tags []string
		want int
	}{{nil, 2}, {[]string{pressTag}, 1}, {[]string{pressTag, liveTag}, 1}, {[]string{"nope"}, 0}} {
		if got, err := s.Tree(ctxEd, tenantE, TreeFilter{Tags: tc.tags}); err != nil || len(got) != tc.want {
			t.Errorf("tree with tags %v = %d documents, %v; want %d", tc.tags, len(got), err, tc.want)
		}
	}
}

func contractLiveEditHistory(t *testing.T, s editorialStore) {
	album := testfake.Album(1)
	d := edCreate(t, s, tenantE, "album")
	if _, err := s.Update(ctxEd, tenantE, d.ID, UpdateInput{Title: &album.Artist}); err != nil {
		t.Fatal(err)
	}
	if h, _ := s.History(ctxEd, tenantE, d.ID, HistoryPage{}); len(h) != 1 {
		t.Errorf("control: an edit of a draft recorded %+v", h)
	}
	if _, err := s.Publish(ctxEd, tenantE, d.ID); err != nil {
		t.Fatal(err)
	}
	edited := `{"h":"` + album.Label + `"}`
	got, err := s.Update(ctxEd, tenantE, d.ID, UpdateInput{Title: &album.Title, Body: body(edited)})
	if err != nil {
		t.Fatal(err)
	}
	h, err := s.History(ctxEd, tenantE, d.ID, HistoryPage{Limit: 1})
	if err != nil || len(h) != 1 || h[0].Action != ActionPublished || h[0].Version != got.Version || h[0].Title != album.Title || h[0].Editor != "user-1" {
		t.Fatalf("newest history entry = %+v, %v; want published at version %d", h, err, got.Version)
	}
	if v, err := s.VersionBody(ctxEd, tenantE, d.ID, got.Version); err != nil || !jsonEqual(v.Body, json.RawMessage(edited)) {
		t.Errorf("history holds %s, %v; want the edited body", v.Body, err)
	}
}

func contractDeleteDraftOnly(t *testing.T, s editorialStore) {
	live := edCreate(t, s, tenantE, "gig")
	if _, err := s.Publish(ctxEd, tenantE, live.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SoftDeleteDraft(ctxEd, tenantE, live.ID); !errors.Is(err, ErrPublished) {
		t.Errorf("a published document = %v, want ErrPublished", err)
	}
	if now, err := s.Get(ctxEd, tenantE, live.ID); err != nil || now.IsDeleted() || now.Status != StatusPublished {
		t.Errorf("a refused delete changed the document: %+v, %v", now, err)
	}
	draft := edCreate(t, s, tenantE, "draft-gig")
	if d, err := s.SoftDeleteDraft(ctxEd, tenantE, draft.ID); err != nil || !d.IsDeleted() {
		t.Errorf("a draft = %+v, %v; want it in the bin", d, err)
	}
	if _, err := s.SoftDeleteDraft(ctxEd, tenantE, draft.ID); !errors.Is(err, ErrDeleted) {
		t.Errorf("a second delete = %v, want ErrDeleted", err)
	}
	if _, err := s.SoftDeleteDraft(ctxEd, uuid.New(), live.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("another project's document = %v, want ErrNotFound", err)
	}
}

func contractDraftOnly(t *testing.T, s editorialStore) {
	d := edCreate(t, s, tenantE, "gig")
	title := testfake.Tour(0).Name
	in := UpdateInput{Title: &title, DraftOnly: true}
	if got, err := s.Update(ctxEd, tenantE, d.ID, in); err != nil || got.Title != title {
		t.Fatalf("a draft = %+v, %v; want it edited", got, err)
	}
	pub, err := s.Publish(ctxEd, tenantE, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	other := testfake.Tour(1).Name
	for name, in := range map[string]UpdateInput{
		"title": {Title: &other, DraftOnly: true},
		"body":  {Body: body(`{"h":"z"}`), DraftOnly: true},
		"tags":  {Tags: &[]string{}, DraftOnly: true},
		"stale": {Title: &other, DraftOnly: true, IfVersion: &d.Version},
	} {
		if _, err := s.Update(ctxEd, tenantE, d.ID, in); !errors.Is(err, ErrPublished) {
			t.Errorf("%s of a published document = %v, want ErrPublished", name, err)
		}
	}
	if now, _ := s.Get(ctxEd, tenantE, d.ID); now.Version != pub.Version || now.Title != title {
		t.Errorf("a refused edit changed the document: %+v", now)
	}
}

// A row from before 5.0 holds HTML. Every read gives it as Portable Text, and
// publishing or restoring it stores it so.
func contractOlderText(t *testing.T, s editorialStore) {
	reg := schema.Build([]schema.Component{{Name: "page", Kind: schema.KindContentType, Fields: []schema.Field{{Name: "h", Type: schema.TypeRichText}}}})
	ctx := schema.WithRegistry(ctxEd, reg)
	html := func(words string) json.RawMessage { return json.RawMessage(`{"h":"<p>` + words + `</p>"}`) }
	// ctxEd has no content model, so these are stored as they are.
	d, err := s.Create(ctxEd, tenantE, CreateInput{Type: "page", Slug: "older", Title: "Older", Body: html("live")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(ctxEd, tenantE, d.ID); err != nil {
		t.Fatal(err)
	}
	draft := html("draft")
	if _, err := s.SaveDraft(ctxEd, tenantE, d.ID, DraftInput{Body: &draft}); err != nil {
		t.Fatal(err)
	}
	if raw, err := s.Get(ctxEd, tenantE, d.ID); err != nil || !strings.Contains(string(raw.Body), "<p>live</p>") {
		t.Fatalf("fixture: the stored text is %s (%v)", raw.Body, err)
	}
	says := func(where, want string, body json.RawMessage, err error) {
		t.Helper()
		var v struct{ H any }
		if err != nil || json.Unmarshal(body, &v) != nil || schema.PlainText(v.H) != want {
			t.Errorf("%s = %s (%v), want the words %q as Portable Text", where, body, err, want)
		}
	}
	got, err := s.Get(ctx, tenantE, d.ID)
	says("Get", "live", got.Body, err)
	got, err = s.GetPublished(ctx, tenantE, "page", "older")
	says("GetPublished", "live", got.Body, err)
	got, err = s.GetDraft(ctx, tenantE, d.ID)
	says("GetDraft", "draft", got.Body, err)
	got, err = s.GetBySlug(ctx, tenantE, "page", "older")
	says("GetBySlug", "draft", got.Body, err)
	list, err := s.List(ctx, tenantE, ListFilter{Type: "page"})
	if err != nil || len(list) != 1 {
		t.Fatalf("List = %v, %v", list, err)
	}
	says("List", "live", list[0].Body, err)
	ed, err := s.Draft(ctx, tenantE, d.ID)
	says("Draft", "draft", ed.Body, err)
	v, err := s.VersionBody(ctx, tenantE, d.ID, 1)
	says("VersionBody", "live", v.Body, err)
	tree, err := s.Tree(ctx, tenantE, TreeFilter{Body: true, TitleFields: map[string]string{"page": "h"}})
	if err != nil || len(tree) != 1 {
		t.Fatalf("Tree = %v, %v", tree, err)
	}
	says("Tree", "draft", tree[0].Body, err)
	says("the title in Tree", "draft", json.RawMessage(`{"h":`+string(tree[0].TitleValue)+`}`), err)

	ed, err = s.PublishDraft(ctx, tenantE, d.ID, nil, ActionPublished)
	says("PublishDraft", "draft", ed.Body, err)
	got, err = s.Get(ctxEd, tenantE, d.ID)
	says("what was published", "draft", got.Body, err)
	ed, err = s.RestoreVersion(ctx, tenantE, d.ID, 1, nil)
	says("RestoreVersion", "live", ed.Body, err)
	ed, err = s.Draft(ctxEd, tenantE, d.ID)
	says("what was restored", "live", ed.Body, err)
}
