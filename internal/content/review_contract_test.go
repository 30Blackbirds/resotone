package content

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// The people of these cells. They are ids: the store knows no names.
var (
	writer    = uuid.MustParse("00000000-0000-0000-0000-00000000000a")
	reviewer  = uuid.MustParse("00000000-0000-0000-0000-00000000000b")
	reviewer2 = uuid.MustParse("00000000-0000-0000-0000-00000000000c")
	publisher = uuid.MustParse("00000000-0000-0000-0000-00000000000d")
)

// globalType is a global component in both stores.
const globalType = "header"

func as(who uuid.UUID) context.Context {
	return WithChange(context.Background(), Change{Editor: who.String()})
}

// reviewWorld is a store, and the project's setting.
type reviewWorld struct {
	*testing.T
	s       editorialStore
	require func(on bool)
}

func runReviewContract(t *testing.T, newWorld func(t *testing.T) reviewWorld) {
	t.Helper()
	for name, cell := range map[string]func(w reviewWorld){
		"US-R164 a page is sent for review with a message and a person": contractSend,
		"US-R164 a page with nothing to publish is not sent":            contractSendNothing,
		"US-R164 a stale version is not sent":                           contractSendStale,
		"US-R164 an approved page can be sent again":                    contractSendAgain,
		"US-R165 the first of two answers counts":                       contractFirstAnswer,
		"US-R165 sending back stores the comment with it":               contractSendBack,
		"US-R165 a page that changed while it was read is not approved": contractChangedWhileRead,
		"US-R165 every change to a draft ends the approval":             contractChangesEndApproval,
		"US-R165 what is not a change keeps the approval":               contractKeepsApproval,
		"US-R165 publishing, discarding and the bin end the review":     contractReviewEnds,
		"US-R166 no way to publish without an approval":                 contractPublishingRefused,
		"US-R166 an approved page is published by every way":            contractPublishingAllowed,
		"US-R166 nobody approves their own last change":                 contractOwnChange,
		"US-R166 a key's change is its owner's":                         contractKeyChange,
		"US-R166 an approval by who changed the page last is no good":   contractSettingTurnedOnLater,
		"US-R166 a planned publish that lost its approval says why":     contractScheduleLostApproval,
		"US-R166 a live page is not changed directly":                   contractLiveChangeRefused,
		"US-R166 unpublish and the bin are not held back":               contractNotHeldBack,
		"US-R166 global settings are not pages":                         contractGlobalExempt,
		"US-R167 the longest waiting page is first":                     contractOpenReviews,
		"US-R167 the tree shows the state":                              contractTreeReview,
	} {
		t.Run(name, func(t *testing.T) { cell(newWorld(t)) })
	}
}

func TestMemoryReviewContract(t *testing.T) {
	runReviewContract(t, func(t *testing.T) reviewWorld {
		s := NewMemoryStore()
		required := false
		s.SetApprovalRequired(func(_ context.Context, tenant uuid.UUID) bool { return required && tenant == tenantE })
		return reviewWorld{T: t, s: s, require: func(on bool) { required = on }}
	})
}

func (w reviewWorld) page(slug string) EditorDocument {
	w.Helper()
	d, err := w.s.Create(as(writer), tenantE, CreateInput{Type: "page", Slug: slug, Title: testfake.Album(0).Title, Body: json.RawMessage(`{"h":"a"}`)})
	if err != nil {
		w.Fatal(err)
	}
	return w.read(d.ID)
}

// published is a page that is live, with a change that is not when changed.
func (w reviewWorld) published(slug string, changed bool) EditorDocument {
	w.Helper()
	d := w.page(slug)
	if _, err := w.s.PublishDraft(as(publisher), tenantE, d.ID, nil, ActionPublished); err != nil {
		w.Fatal(err)
	}
	if changed {
		w.save(writer, d.ID, DraftInput{Body: body(`{"h":"b"}`)})
	}
	return w.read(d.ID)
}

func (w reviewWorld) read(id uuid.UUID) EditorDocument {
	w.Helper()
	d, err := w.s.Draft(as(writer), tenantE, id)
	if err != nil {
		w.Fatal(err)
	}
	return d
}

func (w reviewWorld) save(who, id uuid.UUID, in DraftInput) EditorDocument {
	w.Helper()
	d, err := w.s.SaveDraft(as(who), tenantE, id, in)
	if err != nil {
		w.Fatal(err)
	}
	return d
}

func (w reviewWorld) send(id uuid.UUID) EditorDocument {
	w.Helper()
	d, err := w.s.SendForReview(as(writer), tenantE, id, ReviewRequest{By: writer.String()})
	if err != nil {
		w.Fatalf("send: %v", err)
	}
	return d
}

func (w reviewWorld) answer(who, id uuid.UUID, approve bool, revision int) (EditorDocument, error) {
	in := ReviewAnswer{By: who, Approve: approve, Revision: revision}
	if !approve {
		in.Comment = func(context.Context, pgx.Tx) (uuid.UUID, error) { return uuid.New(), nil }
	}
	return w.s.AnswerReview(as(who), tenantE, id, in)
}

// approved sends the page and approves it as it is.
func (w reviewWorld) approved(id uuid.UUID) EditorDocument {
	w.Helper()
	d := w.send(id)
	d, err := w.answer(reviewer, id, true, d.Revision)
	if err != nil {
		w.Fatalf("approve: %v", err)
	}
	if d.Review == nil || d.Review.State != ReviewApproved || d.Review.Changed {
		w.Fatalf("review = %+v, want approved", d.Review)
	}
	return d
}

func (w reviewWorld) wantErr(err, want error) {
	w.Helper()
	if !errors.Is(err, want) {
		w.Errorf("err = %v, want %v", err, want)
	}
}

func contractSend(w reviewWorld) {
	d := w.page("a")
	if d.Review != nil {
		w.Fatalf("a new page has a review: %+v", d.Review)
	}
	d, err := w.s.SendForReview(as(writer), tenantE, d.ID, ReviewRequest{By: writer.String(), Asked: &reviewer, Message: testfake.Text(0), BaseVersion: &d.Version})
	if err != nil {
		w.Fatal(err)
	}
	r := d.Review
	if r == nil || r.State != ReviewWaiting || r.SentBy != writer.String() || r.Asked == nil || *r.Asked != reviewer || r.Message != testfake.Text(0) || r.SentAt.IsZero() {
		w.Errorf("review = %+v", r)
	}
	if d.Status != StatusDraft {
		w.Errorf("status = %s, the review changed the lamp", d.Status)
	}
	// The other tenant has no such page.
	_, err = w.s.SendForReview(as(writer), tenantF, d.ID, ReviewRequest{By: writer.String()})
	w.wantErr(err, ErrNotFound)
	_, err = w.s.AnswerReview(as(reviewer), tenantF, d.ID, ReviewAnswer{By: reviewer, Approve: true, Revision: d.Revision})
	w.wantErr(err, ErrNotFound)
}

func contractSendNothing(w reviewWorld) {
	d := w.published("a", false)
	_, err := w.s.SendForReview(as(writer), tenantE, d.ID, ReviewRequest{By: writer.String()})
	w.wantErr(err, ErrNothingToReview)
}

func contractSendStale(w reviewWorld) {
	d := w.published("a", false)
	old := d.Version
	w.save(reviewer, d.ID, DraftInput{Body: body(`{"h":"c"}`)})
	_, err := w.s.SendForReview(as(writer), tenantE, d.ID, ReviewRequest{By: writer.String(), BaseVersion: &old})
	w.wantErr(err, ErrVersionConflict)
}

func contractSendAgain(w reviewWorld) {
	d := w.approved(w.page("a").ID)
	d = w.send(d.ID)
	if d.Review.State != ReviewWaiting || d.Review.AnsweredBy != nil || d.Review.AnsweredAt != nil {
		w.Errorf("review = %+v, want a new one", d.Review)
	}
}

func contractFirstAnswer(w reviewWorld) {
	d := w.page("a")
	_, err := w.answer(reviewer, d.ID, true, d.Revision)
	w.wantErr(err, ErrNotInReview)
	d = w.send(d.ID)
	if _, err := w.answer(reviewer, d.ID, false, d.Revision); err != nil {
		w.Fatal(err)
	}
	_, err = w.answer(reviewer2, d.ID, true, d.Revision)
	w.wantErr(err, ErrNotInReview)
	if r := w.read(d.ID).Review; r.State != ReviewSentBack || *r.AnsweredBy != reviewer {
		w.Errorf("review = %+v", r)
	}
}

func contractSendBack(w reviewWorld) {
	d := w.send(w.page("a").ID)
	refused := errors.New("no text")
	_, err := w.s.AnswerReview(as(reviewer), tenantE, d.ID, ReviewAnswer{By: reviewer, Revision: d.Revision, Comment: func(context.Context, pgx.Tx) (uuid.UUID, error) { return uuid.Nil, refused }})
	w.wantErr(err, refused)
	if r := w.read(d.ID).Review; r.State != ReviewWaiting {
		w.Fatalf("a refused comment changed the review: %+v", r)
	}
	comment := uuid.New()
	d, err = w.s.AnswerReview(as(reviewer), tenantE, d.ID, ReviewAnswer{By: reviewer, Revision: d.Revision, Comment: func(context.Context, pgx.Tx) (uuid.UUID, error) { return comment, nil }})
	if err != nil {
		w.Fatal(err)
	}
	if r := d.Review; r.State != ReviewSentBack || r.CommentID == nil || *r.CommentID != comment || r.AnsweredAt == nil {
		w.Errorf("review = %+v", r)
	}
	// It stays sent back while the writer works on it.
	if d = w.save(writer, d.ID, DraftInput{Body: body(`{"h":"c"}`)}); d.Review == nil || d.Review.State != ReviewSentBack {
		w.Errorf("review after a save = %+v", d.Review)
	}
}

func contractChangedWhileRead(w reviewWorld) {
	d := w.send(w.page("a").ID)
	w.save(writer, d.ID, DraftInput{Body: body(`{"h":"c"}`)})
	for _, approve := range []bool{true, false} {
		_, err := w.answer(reviewer, d.ID, approve, d.Revision)
		w.wantErr(err, ErrChangedSinceRead)
	}
	if r := w.read(d.ID).Review; r.State != ReviewWaiting {
		w.Errorf("review = %+v", r)
	}
}

// contractChangesEndApproval walks every way a draft can change, for a page
// that is live and for one that never was.
func contractChangesEndApproval(w reviewWorld) {
	folder, err := w.s.CreateFolder(as(writer), tenantE, testfake.Album(3).Title, nil)
	if err != nil {
		w.Fatal(err)
	}
	in := folder.Path + "/"
	changes := map[string]func(d EditorDocument) error{
		"save the text": func(d EditorDocument) error {
			_, err := w.s.SaveDraft(as(reviewer2), tenantE, d.ID, DraftInput{Body: body(`{"h":"z"}`)})
			return err
		},
		"rename": func(d EditorDocument) error {
			_, err := w.s.SaveDraft(as(reviewer2), tenantE, d.ID, DraftInput{Title: strp(testfake.Album(1).Title)})
			return err
		},
		"change the address": func(d EditorDocument) error {
			_, err := w.s.SaveDraft(as(reviewer2), tenantE, d.ID, DraftInput{Slug: strp(d.Slug + "-2")})
			return err
		},
		"restore a version": func(d EditorDocument) error {
			_, err := w.s.RestoreVersion(as(reviewer2), tenantE, d.ID, d.Version-1, nil)
			return err
		},
	}
	n := 0
	for _, live := range []bool{false, true} {
		for name, change := range changes {
			n++
			d := w.page(in + "p" + string(rune('a'+n)))
			if live {
				if _, err := w.s.PublishDraft(as(publisher), tenantE, d.ID, nil, ActionPublished); err != nil {
					w.Fatal(err)
				}
			}
			w.save(writer, d.ID, DraftInput{Body: body(`{"h":"earlier"}`)})
			w.save(writer, d.ID, DraftInput{Body: body(`{"h":"b"}`)})
			w.approved(d.ID)
			if err := change(w.read(d.ID)); err != nil {
				w.Fatalf("%s: %v", name, err)
			}
			w.wantChanged(name, d.ID, reviewer2)
		}
	}
	// PUT and PATCH write a draft that never was live in place.
	for name, up := range map[string]UpdateInput{"body": {Body: body(`{"h":"z"}`)}, "title": {Title: strp("Z")}, "type": {Type: strp("post")}} {
		n++
		d := w.approved(w.page(in + "p" + string(rune('a'+n))).ID)
		if _, err := w.s.Update(as(reviewer2), tenantE, d.ID, up); err != nil {
			w.Fatal(err)
		}
		w.wantChanged("update "+name, d.ID, reviewer2)
	}
	// Renaming the folder changes the address of the pages in it.
	never, live := w.page(in+"never"), w.published(in+"live", true)
	w.approved(never.ID)
	w.approved(live.ID)
	if _, err := w.s.RenameFolder(as(reviewer2), tenantE, folder.ID, testfake.Album(4).Title); err != nil {
		w.Fatal(err)
	}
	w.wantChanged("rename the folder, never published", never.ID, reviewer2)
	w.wantChanged("rename the folder, published", live.ID, reviewer2)
}

func (w reviewWorld) wantChanged(name string, id, by uuid.UUID) {
	w.Helper()
	d := w.read(id)
	if d.Review == nil || d.Review.State != ReviewApproved || !d.Review.Changed {
		w.Errorf("%s: review = %+v, want an approval that is over", name, d.Review)
	}
	if d.ChangedBy != by.String() {
		w.Errorf("%s: changed by %q", name, d.ChangedBy)
	}
}

func contractKeepsApproval(w reviewWorld) {
	d := w.published("a", true)
	d = w.approved(d.ID)
	w.save(reviewer2, d.ID, DraftInput{Title: &d.Title, Body: &d.Body})
	if _, err := w.s.Update(as(reviewer2), tenantE, d.ID, UpdateInput{Tags: &[]string{}}); err != nil {
		w.Fatal(err)
	}
	if _, err := w.s.UnpublishDraft(as(publisher), tenantE, d.ID, nil); err != nil {
		w.Fatal(err)
	}
	got := w.read(d.ID)
	if got.Review == nil || got.Review.State != ReviewApproved || got.Review.Changed || got.Revision != d.Revision || got.ChangedBy != writer.String() {
		w.Errorf("after a save of the same, tags and unpublish: %+v revision %d, was %d", got.Review, got.Revision, d.Revision)
	}
}

func contractReviewEnds(w reviewWorld) {
	for name, end := range map[string]func(d EditorDocument) error{
		"publish": func(d EditorDocument) error {
			_, err := w.s.PublishDraft(as(publisher), tenantE, d.ID, nil, ActionPublished)
			return err
		},
		"discard": func(d EditorDocument) error { _, err := w.s.Discard(as(writer), tenantE, d.ID, nil); return err },
		"bin": func(d EditorDocument) error {
			if _, err := w.s.SoftDelete(as(publisher), tenantE, d.ID); err != nil {
				return err
			}
			_, err := w.s.Restore(as(publisher), tenantE, d.ID, "")
			return err
		},
	} {
		d := w.send(w.published(Slugify(name), true).ID)
		if err := end(d); err != nil {
			w.Fatalf("%s: %v", name, err)
		}
		if r := w.read(d.ID).Review; r != nil {
			w.Errorf("%s: review = %+v", name, r)
		}
	}
	if open, err := w.s.OpenReviews(as(writer), tenantE); err != nil || len(open) != 0 {
		w.Errorf("open = %+v %v", open, err)
	}
}

// publishRoutes are the ways a draft goes live. Each gets its own page.
var publishRoutes = map[string]func(w reviewWorld, d EditorDocument) error{
	"publish": func(w reviewWorld, d EditorDocument) error {
		_, err := w.s.PublishDraft(as(publisher), tenantE, d.ID, nil, ActionPublished)
		return err
	},
	"store publish": func(w reviewWorld, d EditorDocument) error {
		_, err := w.s.Publish(as(publisher), tenantE, d.ID)
		return err
	},
	"plan": func(w reviewWorld, d EditorDocument) error {
		_, err := w.s.SetSchedule(as(publisher), tenantE, d.ID, time.Now().Add(time.Hour))
		return err
	},
}

func contractPublishingRefused(w reviewWorld) {
	pages := map[string][]EditorDocument{}
	for name := range publishRoutes {
		pages[name] = []EditorDocument{w.page(Slugify(name) + "-never"), w.published(Slugify(name)+"-live", true)}
	}
	w.require(true)
	for name, route := range publishRoutes {
		for _, d := range pages[name] {
			refuse := func(state string) {
				w.Helper()
				if err := route(w, d); !errors.Is(err, ErrApprovalRequired) {
					w.Errorf("%s, %s, %s: err = %v", name, d.Slug, state, err)
				}
				if got := w.read(d.ID); got.Status != d.Status || !got.ApprovalMissing {
					w.Errorf("%s, %s, %s: status %s, approvalMissing %v", name, d.Slug, state, got.Status, got.ApprovalMissing)
				}
			}
			refuse("no review")
			sent := w.send(d.ID)
			refuse("in review")
			if _, err := w.answer(reviewer, d.ID, false, sent.Revision); err != nil {
				w.Fatal(err)
			}
			refuse("sent back")
			w.approved(d.ID)
			w.save(writer, d.ID, DraftInput{Body: body(`{"h":"later"}`)})
			refuse("changed since")
		}
	}
}

func contractPublishingAllowed(w reviewWorld) {
	w.require(true)
	for name, route := range publishRoutes {
		d := w.approved(w.page(Slugify(name)).ID)
		if d.ApprovalMissing {
			w.Errorf("%s: approval missing on an approved page", name)
		}
		if err := route(w, d); err != nil {
			w.Errorf("%s: %v", name, err)
		}
	}
	run, err := w.s.RunDueSchedules(context.Background(), time.Now().Add(2*time.Hour), nil)
	if err != nil || run.Published != 1 {
		w.Errorf("run = %+v %v", run, err)
	}
	// Nothing to publish is not refused: it is published already.
	for _, it := range w.tree() {
		if it.Status != StatusPublished {
			w.Errorf("%s is %s", it.Slug, it.Status)
		}
		_, err := w.s.PublishDraft(as(publisher), tenantE, it.ID, nil, ActionPublished)
		w.wantErr(err, ErrAlreadyPublished)
	}
}

func (w reviewWorld) tree() []TreeItem {
	w.Helper()
	items, err := w.s.Tree(as(writer), tenantE, TreeFilter{})
	if err != nil {
		w.Fatal(err)
	}
	return items
}

func contractOwnChange(w reviewWorld) {
	// Without the setting, review is a help and a person may answer their own.
	d := w.send(w.page("free").ID)
	if _, err := w.answer(writer, d.ID, true, d.Revision); err != nil {
		w.Errorf("setting off: %v", err)
	}
	w.require(true)
	d = w.send(w.page("held").ID)
	_, err := w.answer(writer, d.ID, true, d.Revision)
	w.wantErr(err, ErrOwnChange)
	// Sending back is never an approval, so it is open to anyone who reviews.
	if _, err := w.answer(writer, d.ID, false, d.Revision); err != nil {
		w.Errorf("send back: %v", err)
	}
	// Once someone else has changed it, the first writer is not the last.
	w.save(reviewer, d.ID, DraftInput{Body: body(`{"h":"b"}`)})
	d = w.send(d.ID)
	_, err = w.answer(reviewer, d.ID, true, d.Revision)
	w.wantErr(err, ErrOwnChange)
	if _, err := w.answer(writer, d.ID, true, d.Revision); err != nil {
		w.Error(err)
	}
}

func contractKeyChange(w reviewWorld) {
	w.require(true)
	d := w.page("a")
	key := WithChange(context.Background(), Change{Editor: "apikey:1", Person: reviewer.String()})
	if _, err := w.s.SaveDraft(key, tenantE, d.ID, DraftInput{Body: body(`{"h":"k"}`)}); err != nil {
		w.Fatal(err)
	}
	d = w.send(d.ID)
	_, err := w.answer(reviewer, d.ID, true, d.Revision)
	w.wantErr(err, ErrOwnChange)
	h, err := w.s.History(as(writer), tenantE, d.ID, HistoryPage{Limit: 1})
	if err != nil || h[0].Editor != "apikey:1" {
		w.Errorf("history = %+v %v, want the key", h, err)
	}
}

func contractSettingTurnedOnLater(w reviewWorld) {
	d := w.send(w.page("a").ID)
	if _, err := w.answer(writer, d.ID, true, d.Revision); err != nil {
		w.Fatal(err)
	}
	w.require(true)
	_, err := w.s.PublishDraft(as(publisher), tenantE, d.ID, nil, ActionPublished)
	w.wantErr(err, ErrApprovalRequired)
}

func contractScheduleLostApproval(w reviewWorld) {
	at := time.Now().Add(time.Hour)
	plan := func(slug string) EditorDocument {
		d := w.approved(w.page(slug).ID)
		if _, err := w.s.SetSchedule(as(publisher), tenantE, d.ID, at); err != nil {
			w.Fatal(err)
		}
		return d
	}
	before := plan("planned-before")
	w.save(writer, before.ID, DraftInput{Body: body(`{"h":"b"}`)})
	w.require(true)
	changed := plan("changed")
	w.save(writer, changed.ID, DraftInput{Body: body(`{"h":"b"}`)})
	plan("kept")
	run, err := w.s.RunDueSchedules(context.Background(), at.Add(time.Second), nil)
	if err != nil || run.Published != 1 || run.Failed != 2 {
		w.Fatalf("run = %+v %v", run, err)
	}
	for _, d := range []EditorDocument{before, changed} {
		got := w.read(d.ID)
		if got.Status != StatusDraft || got.Schedule == nil || got.Schedule.FailedAt == nil || got.Schedule.LastError != ErrApprovalRequired.Error() {
			w.Errorf("%s: status %s, schedule %+v", got.Slug, got.Status, got.Schedule)
		}
	}
}

func contractLiveChangeRefused(w reviewWorld) {
	d := w.published("a", false)
	w.require(true)
	for name, in := range map[string]UpdateInput{
		"body": {Body: body(`{"h":"z"}`)}, "title": {Title: strp("Z")}, "type": {Type: strp("post")},
		"to a global component": {Type: strp(globalType)},
	} {
		if _, err := w.s.Update(as(publisher), tenantE, d.ID, in); !errors.Is(err, ErrApprovalRequired) {
			w.Errorf("%s: err = %v", name, err)
		}
	}
	live, err := w.s.GetPublished(as(writer), tenantE, "page", "a")
	if err != nil || !jsonEqual(live.Body, d.Body) || live.Title != d.Title {
		w.Errorf("live = %+v %v", live, err)
	}
	if _, err := w.s.Update(as(publisher), tenantE, d.ID, UpdateInput{Tags: &[]string{}}); err != nil {
		w.Errorf("tags: %v", err)
	}
}

func contractNotHeldBack(w reviewWorld) {
	a, b := w.published("a", false), w.published("b", false)
	w.require(true)
	if _, err := w.s.UnpublishDraft(as(publisher), tenantE, a.ID, nil); err != nil {
		w.Errorf("unpublish: %v", err)
	}
	// It takes an approval to come back.
	_, err := w.s.PublishDraft(as(publisher), tenantE, a.ID, nil, ActionPublished)
	w.wantErr(err, ErrApprovalRequired)
	if _, err := w.s.SoftDelete(as(publisher), tenantE, b.ID); err != nil {
		w.Errorf("bin: %v", err)
	}
	if _, err := w.s.Restore(as(publisher), tenantE, b.ID, ""); err != nil {
		w.Errorf("restore: %v", err)
	}
	if d := w.read(b.ID); d.Status != StatusDraft || !d.ApprovalMissing {
		w.Errorf("from the bin: %s, approvalMissing %v", d.Status, d.ApprovalMissing)
	}
	// The other project's setting is off.
	other, err := w.s.Create(as(writer), tenantF, CreateInput{Type: "page", Slug: "a", Title: "A", Body: json.RawMessage(`{}`)})
	if err != nil {
		w.Fatal(err)
	}
	if _, err := w.s.PublishDraft(as(writer), tenantF, other.ID, nil, ActionPublished); err != nil {
		w.Errorf("another project: %v", err)
	}
}

func contractGlobalExempt(w reviewWorld) {
	w.require(true)
	ctx := schema.WithRegistry(as(publisher), schema.Build([]schema.Component{{Name: globalType, Kind: schema.KindGlobal}, {Name: "page"}}))
	d, err := w.s.Create(ctx, tenantE, CreateInput{Type: globalType, Slug: globalType, Title: globalType, Body: json.RawMessage(`{}`)})
	if err != nil {
		w.Fatal(err)
	}
	if _, err := w.s.PublishDraft(ctx, tenantE, d.ID, nil, ActionPublished); err != nil {
		w.Errorf("publish: %v", err)
	}
	if _, err := w.s.Update(ctx, tenantE, d.ID, UpdateInput{Body: body(`{"a":"b"}`)}); err != nil {
		w.Errorf("update: %v", err)
	}
	// It does not become a page on the way.
	_, err = w.s.Update(ctx, tenantE, d.ID, UpdateInput{Type: strp("page")})
	w.wantErr(err, ErrApprovalRequired)
}

func contractOpenReviews(w reviewWorld) {
	a, b, c := w.page("a"), w.page("b"), w.page("c")
	w.send(b.ID)
	w.send(a.ID)
	sent := w.send(c.ID)
	if _, err := w.answer(reviewer, c.ID, false, sent.Revision); err != nil {
		w.Fatal(err)
	}
	w.approved(w.page("d").ID)
	open, err := w.s.OpenReviews(as(reviewer), tenantE)
	if err != nil || len(open) != 3 || open[0].DocumentID != b.ID || open[1].DocumentID != a.ID || open[2].State != ReviewSentBack {
		w.Errorf("open = %+v %v", open, err)
	}
	if open, err := w.s.OpenReviews(as(reviewer), tenantF); err != nil || len(open) != 0 {
		w.Errorf("another project sees %+v %v", open, err)
	}
}

func contractTreeReview(w reviewWorld) {
	w.page("none")
	w.send(w.page("waiting").ID)
	back := w.send(w.page("back").ID)
	if _, err := w.answer(reviewer, back.ID, false, back.Revision); err != nil {
		w.Fatal(err)
	}
	w.approved(w.page("approved").ID)
	w.save(writer, w.approved(w.page("changed").ID).ID, DraftInput{Body: body(`{"h":"z"}`)})
	want := map[string]string{"none": "", "waiting": ReviewWaiting, "back": ReviewSentBack, "approved": ReviewApproved, "changed": ""}
	items := w.tree()
	if len(items) != len(want) {
		w.Fatalf("%d items", len(items))
	}
	for _, it := range items {
		if it.Review != want[it.Slug] || (it.SentAt == nil) != (it.Review == "") {
			w.Errorf("%s: review %q sent %v", it.Slug, it.Review, it.SentAt)
		}
	}
}
