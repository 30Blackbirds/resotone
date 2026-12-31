package content

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// activityWorld is a store with tags in its project, and who works in it.
type activityWorld struct {
	*testing.T
	*activitytest.Watch
	s   editorialStore
	ctx context.Context
}

// asPerson is a request of who, as the API's middleware makes it.
func asPerson(who uuid.UUID) context.Context {
	return auth.WithActor(as(who), auth.Actor{Sub: "s", UserID: who})
}

func (w activityWorld) must(_ any, err error) {
	w.Helper()
	if err != nil {
		w.Fatal(err)
	}
}

func (w activityWorld) want(what string, lines ...string) {
	w.Helper()
	w.Expect(w.T, what, tenantE, lines...)
}

func (w activityWorld) page(slug, title string) Document {
	w.Helper()
	d, err := w.s.Create(w.ctx, tenantE, CreateInput{Type: "page", Slug: slug, Title: title, Body: json.RawMessage(`{"h":"a"}`)})
	w.must(d, err)
	return d
}

// runActivityContract is what both stores write in Activity (US-R341).
func runActivityContract(t *testing.T, newWorld func(t *testing.T) activityWorld) {
	t.Helper()
	for name, cell := range map[string]func(w activityWorld){
		"a page's life":                      activityOfAPage,
		"a save writes what it changed":      activityOfASave,
		"an update writes what it changed":   activityOfAnUpdate,
		"the bin":                            activityOfTheBin,
		"folders":                            activityOfFolders,
		"reviews":                            activityOfReviews,
		"a planned publish is its planner's": activityOfASchedule,
		"a global component":                 activityOfAGlobal,
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.T, w.ctx, w.By = t, asPerson(writer), activity.Actor{Kind: activity.ByPerson, Person: writer}
			cell(w)
		})
	}
}

func activityOfAPage(w activityWorld) {
	title := testfake.Album(0).Title
	d := w.page("a", title)
	w.want("create", "document.created "+title)
	_, err := w.s.Create(w.ctx, tenantE, CreateInput{Type: "page", Slug: "a", Title: title})
	if !errors.Is(err, ErrSlugConflict) {
		w.Fatalf("a taken address = %v", err)
	}
	w.want("a taken address")

	w.must(w.s.Create(w.ctx, tenantE, CreateInput{Type: "page", Slug: "a-copy", Title: title + " copy", Copy: true}))
	w.want("copy", "document.duplicated "+title+" copy")

	w.must(w.s.PublishDraft(w.ctx, tenantE, d.ID, nil, ActionPublished))
	w.want("publish", "document.published "+title)
	if _, err := w.s.PublishDraft(w.ctx, tenantE, d.ID, nil, ActionPublished); !errors.Is(err, ErrAlreadyPublished) {
		w.Fatalf("publish again = %v", err)
	}
	w.want("publish what is live")
	w.must(w.s.Publish(w.ctx, tenantE, d.ID))
	w.want("the API publishes again", "document.published "+title)

	w.must(w.s.SaveDraft(w.ctx, tenantE, d.ID, DraftInput{Body: body(`{"h":"b"}`)}))
	w.want("save", "document.draft_saved "+title)
	w.must(w.s.Discard(w.ctx, tenantE, d.ID, nil))
	w.want("discard", "document.changes_discarded "+title)
	if _, err := w.s.Discard(w.ctx, tenantE, d.ID, nil); !errors.Is(err, ErrNothingToDiscard) {
		w.Fatalf("discard again = %v", err)
	}
	w.want("nothing to discard")

	w.must(w.s.RestoreVersion(w.ctx, tenantE, d.ID, 1, nil))
	w.want("restore what it is already")
	w.must(w.s.SaveDraft(w.ctx, tenantE, d.ID, DraftInput{Body: body(`{"h":"c"}`)}))
	w.must(w.s.RestoreVersion(w.ctx, tenantE, d.ID, 1, nil))
	w.want("restore a version", "document.draft_saved "+title, "document.version_restored "+title)

	w.must(w.s.UnpublishDraft(w.ctx, tenantE, d.ID, nil))
	w.want("unpublish", "document.unpublished "+title)
	w.must(w.s.Unpublish(w.ctx, tenantE, d.ID))
	w.want("unpublish a draft")
	w.Expect(w.T, "another project", tenantF)
}

func activityOfASave(w activityWorld) {
	title, other := testfake.Album(1).Title, testfake.Album(2).Title
	d := w.page("a", title)
	folder, err := w.s.CreateFolder(w.ctx, tenantE, testfake.Band(0).Name, nil)
	w.must(folder, err)
	w.New(tenantE)

	w.must(w.s.SaveDraft(w.ctx, tenantE, d.ID, DraftInput{Title: &title, Body: body(`{ "h": "a" }`)}))
	w.want("the same content")
	w.must(w.s.SaveDraft(w.ctx, tenantE, d.ID, DraftInput{Title: &other, Rename: true}))
	w.want("rename", "document.renamed "+other)
	w.must(w.s.SaveDraft(w.ctx, tenantE, d.ID, DraftInput{Folder: &Placement{ID: &folder.ID}}))
	w.want("move", "document.moved "+other)
	slug := "b"
	w.must(w.s.SaveDraft(w.ctx, tenantE, d.ID, DraftInput{Title: &title, Slug: &slug, Folder: &Placement{}}))
	w.want("all at once", "document.draft_saved "+title, "document.slug_changed "+title, "document.moved "+title)
	stale := 1
	if _, err := w.s.SaveDraft(w.ctx, tenantE, d.ID, DraftInput{Title: &other, BaseVersion: &stale}); !errors.Is(err, ErrVersionConflict) {
		w.Fatalf("a stale save = %v", err)
	}
	w.want("a stale save")
}

func activityOfAnUpdate(w activityWorld) {
	title := testfake.Album(3).Title
	d := w.page("a", title)
	w.New(tenantE)
	tagged := []string{pressTag, liveTag}
	w.must(w.s.Update(w.ctx, tenantE, d.ID, UpdateInput{Body: body(`{"h":"b"}`), Tags: &tagged}))
	w.want("a draft", "document.draft_saved "+title, "document.tags_changed "+title)
	w.must(w.s.Publish(w.ctx, tenantE, d.ID))
	w.New(tenantE)
	w.must(w.s.Update(w.ctx, tenantE, d.ID, UpdateInput{Body: body(`{"h":"c"}`)}))
	w.want("a live page", "document.published "+title)
	fewer := []string{pressTag}
	w.must(w.s.Update(w.ctx, tenantE, d.ID, UpdateInput{Tags: &fewer}))
	w.want("the tags of a live page", "document.tags_changed "+title)
	w.must(w.s.Update(w.ctx, tenantE, d.ID, UpdateInput{Tags: &fewer, Body: body(`{"h": "c"}`)}))
	w.want("the same again")
	if _, err := w.s.Update(w.ctx, tenantE, d.ID, UpdateInput{Body: body(`{}`), DraftOnly: true}); !errors.Is(err, ErrPublished) {
		w.Fatalf("a drafts-only edit = %v", err)
	}
	w.want("a refused edit")
}

func activityOfTheBin(w activityWorld) {
	title, draft := testfake.Album(4).Title, testfake.Album(5).Title
	d := w.page("a", title)
	w.must(w.s.Publish(w.ctx, tenantE, d.ID))
	w.must(w.s.SaveDraft(w.ctx, tenantE, d.ID, DraftInput{Title: &draft}))
	w.New(tenantE)
	w.must(w.s.SoftDelete(w.ctx, tenantE, d.ID))
	w.want("delete", "document.deleted "+draft)
	if _, err := w.s.SoftDelete(w.ctx, tenantE, d.ID); !errors.Is(err, ErrDeleted) {
		w.Fatalf("delete again = %v", err)
	}
	w.want("delete again")
	w.must(w.s.Restore(w.ctx, tenantE, d.ID, "b"))
	w.want("restore a live page at another address", "document.restored "+draft)
	w.must(w.s.SoftDelete(w.ctx, tenantE, d.ID))
	w.must(w.s.Restore(w.ctx, tenantE, d.ID, ""))
	w.want("delete and restore a draft", "document.deleted "+draft, "document.restored "+draft)
	if err := w.s.Purge(w.ctx, tenantE, d.ID); !errors.Is(err, ErrNotDeleted) {
		w.Fatalf("purge outside the bin = %v", err)
	}
	w.want("purge outside the bin")
	w.must(w.s.SoftDelete(w.ctx, tenantE, d.ID))
	w.must(nil, w.s.Purge(w.ctx, tenantE, d.ID))
	w.want("purge", "document.deleted "+draft, "document.purged "+draft)
}

func activityOfFolders(w activityWorld) {
	name, other := testfake.Band(1).Name, testfake.Band(2).Name
	f, err := w.s.CreateFolder(w.ctx, tenantE, name, nil)
	w.must(f, err)
	w.want("create", "folder.created "+name)
	for _, slug := range []string{"a", "b"} {
		w.page(f.Path+"/"+slug, slug)
	}
	w.New(tenantE)
	w.must(w.s.RenameFolder(w.ctx, tenantE, f.ID, other))
	w.want("rename one with two pages", "folder.renamed "+other)
	w.must(w.s.RenameFolder(w.ctx, tenantE, f.ID, other))
	w.want("the same name")
	var full *FolderNotEmptyError
	if err := w.s.DeleteFolder(w.ctx, tenantE, f.ID); !errors.As(err, &full) {
		w.Fatalf("delete a folder with pages = %v", err)
	}
	w.want("a folder with pages")
	empty, err := w.s.CreateFolder(w.ctx, tenantE, name, nil)
	w.must(empty, err)
	w.must(nil, w.s.DeleteFolder(w.ctx, tenantE, empty.ID))
	w.want("delete", "folder.created "+name, "folder.deleted "+name)
}

func activityOfReviews(w activityWorld) {
	title := testfake.Album(4).Title
	d := w.page("a", title)
	w.New(tenantE)
	send := func() int {
		w.Helper()
		ed, err := w.s.SendForReview(w.ctx, tenantE, d.ID, ReviewRequest{By: writer.String()})
		w.must(ed, err)
		return ed.Revision
	}
	rev := send()
	w.want("send", "review.sent "+title)
	comment := func(context.Context, pgx.Tx) (uuid.UUID, error) { return uuid.New(), nil }
	w.must(w.s.AnswerReview(w.ctx, tenantE, d.ID, ReviewAnswer{By: reviewer, Revision: rev, Comment: comment}))
	w.want("send back", "review.sent_back "+title)
	if _, err := w.s.AnswerReview(w.ctx, tenantE, d.ID, ReviewAnswer{By: reviewer, Revision: rev, Approve: true}); !errors.Is(err, ErrNotInReview) {
		w.Fatalf("a second answer = %v", err)
	}
	w.want("a second answer")
	rev = send()
	w.must(w.s.AnswerReview(w.ctx, tenantE, d.ID, ReviewAnswer{By: reviewer, Revision: rev, Approve: true}))
	w.want("approve", "review.sent "+title, "review.approved "+title)
}

func activityOfASchedule(w activityWorld) {
	title := testfake.Album(5).Title
	d := w.page("a", title)
	w.New(tenantE)
	due := time.Now().Add(time.Hour)
	w.must(w.s.SetSchedule(w.ctx, tenantE, d.ID, due))
	w.want("plan", "document.scheduled "+title)
	w.must(nil, w.s.CancelSchedule(w.ctx, tenantE, d.ID))
	w.want("cancel", activity.DocumentScheduleCancelled.Name()+" "+title)
	if err := w.s.CancelSchedule(w.ctx, tenantE, d.ID); !errors.Is(err, ErrNoSchedule) {
		w.Fatalf("cancel again = %v", err)
	}
	w.want("cancel again")

	run := func(check ScheduleCheck) {
		w.Helper()
		w.must(w.s.RunDueSchedules(context.Background(), due.Add(time.Second), check))
	}
	w.must(w.s.SetSchedule(w.ctx, tenantE, d.ID, due))
	run(func(context.Context, uuid.UUID, EditorDocument) error { return errors.New("a rule") })
	w.want("a refused publish", "document.scheduled "+title)
	w.must(w.s.SetSchedule(w.ctx, tenantE, d.ID, due))
	w.New(tenantE)
	run(nil)
	w.By.Kind = activity.BySchedule
	w.want("the planned publish", "document.published "+title)
	run(nil)
	w.want("the next pass")
}

func activityOfAGlobal(w activityWorld) {
	component, name := uuid.New(), "header"
	w.ctx = WithChange(w.ctx, Change{Editor: writer.String(), Subject: func(Document) Subject { return Subject{Title: name, Global: component} }})
	d, err := w.s.Create(w.ctx, tenantE, CreateInput{Type: name, Slug: name, Title: name, SavedDraft: true})
	w.must(d, err)
	w.must(w.s.PublishDraft(w.ctx, tenantE, d.ID, nil, ActionPublished))
	w.must(w.s.SaveDraft(w.ctx, tenantE, d.ID, DraftInput{Body: body(`{"h":"b"}`)}))
	w.must(w.s.Discard(w.ctx, tenantE, d.ID, nil))
	w.must(w.s.SaveDraft(w.ctx, tenantE, d.ID, DraftInput{Body: body(`{"h":"b"}`)}))
	w.must(w.s.RestoreVersion(w.ctx, tenantE, d.ID, 1, nil))
	rows := w.Rows(tenantE)
	for _, r := range rows {
		if r.Target != component || r.TargetType != "global" || r.Kind != activity.Settings {
			w.Errorf("%s is about %s %s, want the component %s", r.Action, r.TargetType, r.Target, component)
		}
	}
	w.want("a global's life", "global.draft_saved header", "global.published header", "global.draft_saved header",
		"global.changes_discarded header", "global.draft_saved header", "global.version_restored header")
}

func TestMemoryActivity(t *testing.T) {
	runActivityContract(t, func(*testing.T) activityWorld {
		s, log := NewMemoryStore(), activity.NewMemoryStore()
		s.SetActivity(log)
		return activityWorld{s: s, Watch: &activitytest.Watch{Rows: log.Rows}}
	})
}

// A key plans for the person who made it, and an unknown planner is nobody.
func TestAKeysPlannedPublishIsItsOwners(t *testing.T) {
	for name, c := range map[string]struct {
		change Change
		want   uuid.UUID
	}{
		"a key":        {Change{Editor: "apikey:1", Person: writer.String()}, writer},
		"somebody old": {Change{Editor: "u1"}, uuid.Nil},
	} {
		t.Run(name, func(t *testing.T) {
			s, log := NewMemoryStore(), activity.NewMemoryStore()
			s.SetActivity(log)
			w := activityWorld{T: t, s: s, ctx: WithChange(context.Background(), c.change), Watch: &activitytest.Watch{Rows: log.Rows}}
			d := w.page("a", "A")
			due := time.Now().Add(time.Hour)
			w.must(s.SetSchedule(w.ctx, tenantE, d.ID, due))
			w.New(tenantE)
			w.must(s.RunDueSchedules(context.Background(), due, nil))
			w.By = activity.Actor{Kind: activity.BySchedule, Person: c.want}
			w.want("the planned publish", "document.published A")
		})
	}
}
