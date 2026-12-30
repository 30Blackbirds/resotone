//go:build integration

package components_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/schema"
)

// meanwhile runs once, when a change has read everything it decides from and
// is about to write: a component, or the removal of a list value.
type meanwhile struct {
	components.Store
	run *func()
}

type meanwhileTx struct {
	components.Tx
	run *func()
}

type meanwhileLists struct {
	lists.Store
	run *func()
}

func once(run *func()) {
	if fn := *run; fn != nil {
		*run = nil
		fn()
	}
}

func (s meanwhile) Change(ctx context.Context, project uuid.UUID, fn func(components.Tx) error) error {
	return s.Store.Change(ctx, project, func(tx components.Tx) error { return fn(meanwhileTx{tx, s.run}) })
}

func (t meanwhileTx) Update(c schema.Component, ifVersion int) (schema.Component, error) {
	once(t.run)
	return t.Tx.Update(c, ifVersion)
}

func (t meanwhileTx) Lists() lists.Store { return meanwhileLists{t.Tx.Lists(), t.run} }

func (l meanwhileLists) DeleteEntry(ctx context.Context, project uuid.UUID, list, value string) error {
	once(l.run)
	return l.Store.DeleteEntry(ctx, project, list, value)
}

// listsPG is the lists and the components on one database, with one write that
// can be started in the middle of another.
type listsPG struct {
	pg
	t       *testing.T
	project uuid.UUID
	lists   *lists.Service
	run     func()
	other   chan error
}

func newListsPG(t *testing.T, values ...string) *listsPG {
	t.Helper()
	p := &listsPG{pg: pgStores(t), t: t, project: uuid.New(), other: make(chan error, 1)}
	p.svc.Store = meanwhile{p.svc.Store, &p.run}
	p.lists = &lists.Service{Store: lists.NewPostgresStore(p.app), Usage: components.ListUsage{Service: p.svc}}
	if _, err := p.lists.Create(context.Background(), p.project, lists.NewList{Name: "formats"}); err != nil {
		t.Fatal(err)
	}
	var in []lists.Entry
	for _, v := range values {
		in = append(in, lists.Entry{Value: v})
	}
	if _, err := p.lists.AddEntries(context.Background(), p.project, "formats", in); err != nil {
		t.Fatal(err)
	}
	return p
}

// mustWait has fn started in the middle of the next change, and fails when it
// gets through before that change is done.
func (p *listsPG) mustWait(fn func() error) {
	p.run = func() {
		go func() { p.other <- fn() }()
		select {
		case err := <-p.other:
			p.t.Errorf("the other write did not wait (%v)", err)
			p.other <- err
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func (p *listsPG) use(value string) lists.Use {
	p.t.Helper()
	u, err := p.lists.EntryUse(context.Background(), p.project, "formats", value)
	if err != nil {
		p.t.Fatal(err)
	}
	return u
}

func (p *listsPG) save(c schema.Component, f schema.Field) error {
	_, err := p.svc.Save(context.Background(), p.project, c.ID, components.SaveInput{Version: c.Version, Fields: []components.FieldInput{{Field: f}}})
	return err
}

func fromList(name, list string) schema.Field {
	return schema.Field{Name: name, Type: schema.TypeEnum, List: list}
}

// US-R255 on Postgres: live, changed and binned documents count once each,
// another project's not at all; the value goes with the confirmation of that,
// and the live document stays as it is.
func TestPostgresDeletingAUsedListValue(t *testing.T) {
	ctx := context.Background()
	p := newListsPG(t, "lp", "tape")
	c := mustCreate(t, p.svc, p.project, "album", schema.KindContentType)
	mustAdd(t, p.svc, p.project, c.ID, fromList("format", "formats"))
	live := mustDoc(t, p.docs, p.project, "album", "live", `{"format":"tape"}`)
	if _, err := p.docs.Publish(ctx, p.project, live.ID); err != nil {
		t.Fatal(err)
	}
	edited := json.RawMessage(`{"format":"lp"}`)
	if _, err := p.docs.SaveDraft(ctx, p.project, live.ID, content.DraftInput{Body: &edited}); err != nil {
		t.Fatal(err)
	}
	binned := mustDoc(t, p.docs, p.project, "album", "binned", `{"format":"tape"}`)
	if _, err := p.docs.SoftDelete(ctx, p.project, binned.ID); err != nil {
		t.Fatal(err)
	}
	mustDoc(t, p.docs, uuid.New(), "album", "theirs", `{"format":"tape"}`)

	u := p.use("tape")
	if u.Documents != 2 || u.Live != 1 || len(u.Fields) != 1 {
		t.Fatalf("use = %+v; want 2 documents, 1 live, 1 field", u)
	}
	if err := p.lists.DeleteEntry(ctx, p.project, "formats", "tape", ""); !errors.Is(err, lists.ErrInUse) {
		t.Fatalf("unconfirmed = %v", err)
	}
	if err := p.lists.DeleteEntry(ctx, p.project, "formats", "tape", u.Confirm); err != nil {
		t.Fatal(err)
	}
	got, err := p.docs.Get(ctx, p.project, live.ID)
	if err != nil || got.Status != content.StatusPublished {
		t.Fatalf("live = %+v, %v", got, err)
	}
	wantBody(t, "live", got.Body, `{"format":"tape"}`)
}

// A document picks the value while it is deleted. One saved before the count
// asks again; one that comes after it waits until the value is gone.
func TestPostgresDeletingAListValueThatIsBeingPicked(t *testing.T) {
	ctx := context.Background()
	p := newListsPG(t, "lp", "tape")
	c := mustCreate(t, p.svc, p.project, "album", schema.KindContentType)
	mustAdd(t, p.svc, p.project, c.ID, fromList("format", "formats"))
	mustDoc(t, p.docs, p.project, "album", "first", `{"format":"tape"}`)
	old := p.use("tape").Confirm
	mustDoc(t, p.docs, p.project, "album", "second", `{"format":"tape"}`)
	var in *lists.InUseError
	if err := p.lists.DeleteEntry(ctx, p.project, "formats", "tape", old); !errors.As(err, &in) || in.Use.Documents != 2 {
		t.Fatalf("with the confirmation of one document = %v", err)
	}
	p.mustWait(func() error {
		_, err := p.docs.Create(ctx, p.project, content.CreateInput{Type: "album", Slug: "third", Title: "third", Body: json.RawMessage(`{"format":"tape"}`)})
		return err
	})
	if err := p.lists.DeleteEntry(ctx, p.project, "formats", "tape", in.Use.Confirm); err != nil {
		t.Fatal(err)
	}
	if err := <-p.other; err != nil {
		t.Errorf("the document that waited = %v", err)
	}
}

// A field becomes an option field with the list while a value is deleted. The
// one that comes second decides from what the first one stored: the value is in
// use now, or it is not in the list any more.
func TestPostgresATypeChangeAndTheRemovalOfAListValue(t *testing.T) {
	ctx := context.Background()
	setup := func(t *testing.T) (*listsPG, schema.Component, string) {
		p := newListsPG(t, "lp", "tape")
		c := mustCreate(t, p.svc, p.project, "album", schema.KindContentType)
		c = mustAdd(t, p.svc, p.project, c.ID, field("format", schema.TypeString))
		mustDoc(t, p.docs, p.project, "album", "first", `{"format":"tape"}`)
		u := p.use("tape")
		if u.Documents != 0 {
			t.Fatalf("a text is no use of the value: %+v", u)
		}
		return p, c, u.Confirm
	}
	t.Run("the type first", func(t *testing.T) {
		p, c, free := setup(t)
		p.mustWait(func() error { return p.lists.DeleteEntry(ctx, p.project, "formats", "tape", free) })
		if err := p.save(c, fromList("format", "formats")); err != nil {
			t.Fatal(err)
		}
		var in *lists.InUseError
		if err := <-p.other; !errors.As(err, &in) || in.Use.Documents != 1 {
			t.Errorf("the removal that waited = %v; want it to ask about 1 document", err)
		}
	})
	t.Run("the removal first", func(t *testing.T) {
		p, c, free := setup(t)
		p.mustWait(func() error { return p.save(c, fromList("format", "formats")) })
		if err := p.lists.DeleteEntry(ctx, p.project, "formats", "tape", free); err != nil {
			t.Fatal(err)
		}
		var ce *components.ConfirmError
		if err := <-p.other; !errors.As(err, &ce) || ce.Preview.Lost != 1 {
			t.Errorf("the change that waited = %v; want it to ask about 1 lost value", err)
		}
	})
}

// US-R252 on Postgres: the fields follow the list's new name in one
// transaction, a save that waits for it does not bring the old name back, and
// no field gets a list that is being deleted.
func TestPostgresFieldsFollowAListsNewName(t *testing.T) {
	ctx := context.Background()
	p := newListsPG(t, "lp", "tape")
	c := mustCreate(t, p.svc, p.project, "album", schema.KindContentType)
	c = mustAdd(t, p.svc, p.project, c.ID, fromList("format", "formats"))
	plain := mustCreate(t, p.svc, p.project, "single", schema.KindContentType)
	doc := mustDoc(t, p.docs, p.project, "album", "first", `{"format":"tape"}`)

	name := "carriers"
	p.mustWait(func() error { return p.save(plain, fromList("format", "formats")) })
	if _, err := p.lists.Update(ctx, p.project, "formats", lists.Patch{Name: &name}); err != nil {
		t.Fatal(err)
	}
	var se *schema.SettingsError
	if err := <-p.other; !errors.As(err, &se) || se.Problems[0].Setting != "list" {
		t.Errorf("a save with the old name = %v", err)
	}
	if err := p.save(c, fromList("format", "formats")); !errors.Is(err, components.ErrStale) {
		t.Errorf("a save of what was open before the rename = %v", err)
	}
	got, err := p.svc.Get(ctx, p.project, c.ID)
	if err != nil || got.Fields[0].List != name {
		t.Fatalf("album = %+v, %v", got, err)
	}
	if now, err := p.docs.Get(ctx, p.project, doc.ID); err != nil || now.Version != doc.Version {
		t.Errorf("the document = %+v, %v", now, err)
	}

	// A name that is taken takes nothing with it.
	if _, err := p.lists.Create(ctx, p.project, lists.NewList{Name: "moods"}); err != nil {
		t.Fatal(err)
	}
	taken := "moods"
	if _, err := p.lists.Update(ctx, p.project, name, lists.Patch{Name: &taken}); !errors.Is(err, lists.ErrConflict) {
		t.Errorf("onto a taken name = %v", err)
	}

	p.mustWait(func() error { return p.lists.Delete(ctx, p.project, "moods") })
	if err := p.save(plain, fromList("mood", "moods")); err != nil {
		t.Fatal(err)
	}
	if err := <-p.other; !errors.Is(err, lists.ErrInUse) {
		t.Errorf("the delete that waited = %v; want the list in use", err)
	}
}

// A value that 10,000 documents hold, in a list of 5,000 values. The time is
// logged; the limit is only there to notice a removal that got slow.
func TestPostgresDeletingAListValueManyDocumentsHold(t *testing.T) {
	ctx := context.Background()
	p := newListsPG(t, "lp", "tape")
	const values, documents = 5000, 10000
	more := lists.File{Languages: []string{"da"}}
	for i := range values - 2 {
		more.Rows = append(more.Rows, lists.Row{Value: fmt.Sprintf("format-%d", i), Names: map[string]string{"da": fmt.Sprintf("Format %d", i)}})
	}
	timed := func(what string, fn func() error) {
		t.Helper()
		start := time.Now()
		if err := fn(); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		took := time.Since(start)
		t.Logf("%s in %s", what, took.Round(time.Millisecond))
		if took > 30*time.Second {
			t.Errorf("%s: %s", what, took)
		}
	}
	timed("imported 4,998 new rows", func() error {
		_, err := p.lists.Import(ctx, p.project, "formats", more, "")
		return err
	})
	for i := range more.Rows {
		more.Rows[i].Names = map[string]string{"da": "Changed"}
	}
	timed("imported 4,998 changed rows", func() error {
		_, err := p.lists.Import(ctx, p.project, "formats", more, "")
		return err
	})
	timed("checked 4,998 rows", func() error {
		_, err := p.lists.CheckImport(ctx, p.project, "formats", more)
		return err
	})

	c := mustCreate(t, p.svc, p.project, "album", schema.KindContentType)
	mustAdd(t, p.svc, p.project, c.ID, fromList("format", "formats"))
	if _, err := p.pool.Exec(ctx, `insert into resonans_app.documents (tenant_id, dataset, type, slug, title, body, status, published_at)
		select $1, $2, 'album', 'album-' || i, 'Album ' || i, jsonb_build_object('format', 'tape', 'text', repeat('All the same. ', 400)), 'published', now()
		from generate_series(1, $3) i`, p.project, content.DefaultDataset, documents); err != nil {
		t.Fatal(err)
	}
	var u lists.Use
	timed("counted 10,000 documents", func() error { u = p.use("tape"); return nil })
	if u.Documents != documents || u.Live != documents {
		t.Fatalf("use = %d documents, %d live", u.Documents, u.Live)
	}
	timed("deleted the value", func() error { return p.lists.DeleteEntry(ctx, p.project, "formats", "tape", u.Confirm) })
	name := "carriers"
	timed("gave the list another name", func() error {
		_, err := p.lists.Update(ctx, p.project, "formats", lists.Patch{Name: &name})
		return err
	})
}
