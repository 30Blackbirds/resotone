//go:build integration

package components_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// saveConfirmed saves a component's fields and confirms what it is told.
func saveConfirmed(p pg, project, id uuid.UUID, fields ...components.FieldInput) error {
	ctx := context.Background()
	for {
		cur, err := p.svc.Get(ctx, project, id)
		if err != nil {
			return err
		}
		_, err = p.svc.Save(ctx, project, id, components.SaveInput{Version: cur.Version, Fields: fields})
		var ce *components.ConfirmError
		var fe *components.FilledError
		switch {
		case errors.As(err, &ce):
			for i := range fields {
				if fields[i].Name == ce.Field || fields[i].RenamedFrom == ce.Field {
					fields[i].ConfirmDropped = ce.Preview.Dropped.Confirm
				}
			}
		case errors.As(err, &fe):
			for i := range fields {
				if fields[i].Name == fe.Fields[0].Field {
					fields[i].ConfirmFilled = fe.Fields[0].Confirm
				}
			}
		default:
			return err
		}
	}
}

// crossing is a field before and after a change, a body made for the field as
// it was, and what may be stored of it.
type crossing struct {
	was, now schema.Field
	more     []schema.Field // fields the save adds
	body     string
	want     string // "": the write is refused
}

// crossings covers what a write that was checked against the old fields may
// do once a save of the component is through.
func crossings() map[string]crossing {
	album := testfake.Album(0).Title
	enum := func(several bool, options ...string) schema.Field {
		return schema.Field{Name: "v", Type: schema.TypeEnum, Options: options, Multiple: several}
	}
	str, translated := field("v", schema.TypeString), schema.Field{Name: "v", Type: schema.TypeString, I18n: true}
	moment := schema.Field{Name: "v", Type: schema.TypeDate, IncludeTime: true}
	withLabel := str
	withLabel.Label = album
	return map[string]crossing{
		"a type":           {was: str, now: field("v", schema.TypeNumber), body: `{"v":"soon"}`},
		"translated on":    {was: str, now: translated, body: `{"v":"x"}`},
		"translated off":   {was: translated, now: str, body: `{"v":{"da":"x"}}`},
		"include time":     {was: field("v", schema.TypeDate), now: moment, body: `{"v":"2026-07-01"}`},
		"several choices":  {was: enum(false, "lp"), now: enum(true, "lp"), body: `{"v":"lp"}`},
		"a label":          {was: str, now: withLabel, body: `{"v":"x"}`, want: `{"v":"x"}`},
		"text to textarea": {was: str, now: field("v", schema.TypeText), body: `{"v":"x"}`, want: `{"v":"x"}`},
		"a removed choice": {was: enum(false, "lp", "tape"), now: enum(false, "lp"), body: `{"v":"tape"}`, want: `{"v":"tape"}`},
		"a new field":      {was: str, now: str, more: []schema.Field{field("n", schema.TypeNumber)}, body: `{"v":"x"}`, want: `{"v":"x"}`},
		"a new Component field": {
			was: str, now: str, more: []schema.Field{{Name: "seo", Type: schema.TypeComponent, Component: "seo"}},
			body: `{"v":"x"}`, want: `{"v":"x","seo":{"_type":"seo","index":true}}`,
		},
	}
}

// Each kind of write of a body is held back until the save of the component
// has counted the documents and is about to commit. It waits, and then a body
// made for the old fields is refused when it would be wrong, and only then.
func TestPostgresWriteThatCrossesAChange(t *testing.T) {
	writes := map[string]func(ctx context.Context, p pg, project, doc uuid.UUID, body json.RawMessage) (uuid.UUID, error){
		"create": func(ctx context.Context, p pg, project, _ uuid.UUID, body json.RawMessage) (uuid.UUID, error) {
			d, err := p.docs.Create(ctx, project, content.CreateInput{Type: "album", Slug: "new", Title: "new", Body: body})
			return d.ID, err
		},
		"update": func(ctx context.Context, p pg, project, doc uuid.UUID, body json.RawMessage) (uuid.UUID, error) {
			_, err := p.docs.Update(ctx, project, doc, content.UpdateInput{Body: &body})
			return doc, err
		},
		"save draft": func(ctx context.Context, p pg, project, doc uuid.UUID, body json.RawMessage) (uuid.UUID, error) {
			_, err := p.docs.SaveDraft(ctx, project, doc, content.DraftInput{Body: &body})
			return doc, err
		},
	}
	p := pgStores(t)
	store := p.svc.Store
	for name, c := range crossings() {
		for how, write := range writes {
			t.Run(name+"/"+how, func(t *testing.T) {
				project := uuid.New()
				p.svc.Store = store
				seo := mustCreate(t, p.svc, project, "seo", schema.KindNestable)
				mustAdd(t, p.svc, project, seo.ID, schema.Field{Name: "index", Type: schema.TypeBoolean, Default: json.RawMessage(`true`)})
				album := mustCreate(t, p.svc, project, "album", schema.KindContentType)
				mustAdd(t, p.svc, project, album.ID, c.was)
				doc := mustDoc(t, p.docs, project, "album", "there", `{}`)
				before := withModel(t, p, project)

				type result struct {
					id  uuid.UUID
					err error
				}
				wrote := make(chan result, 1)
				p.svc.Store = pickStore{store, func() {
					go func() {
						id, err := write(before, p, project, doc.ID, json.RawMessage(c.body))
						wrote <- result{id, err}
					}()
					select {
					case r := <-wrote:
						t.Errorf("a body was written between the count and the change (%v)", r.err)
						wrote <- r
					case <-time.After(300 * time.Millisecond):
					}
				}}
				fields := []components.FieldInput{{Field: c.now}}
				for _, f := range c.more {
					fields = append(fields, components.FieldInput{Field: f})
				}
				if err := saveConfirmed(p, project, album.ID, fields...); err != nil {
					t.Fatalf("save the component: %v", err)
				}
				r := <-wrote
				if c.want == "" {
					if !errors.Is(r.err, content.ErrModelChanged) {
						t.Fatalf("the crossing write = %v, want ErrModelChanged", r.err)
					}
					assertNowhere(t, p, project, c.body)
					return
				}
				if r.err != nil {
					t.Fatalf("the crossing write was refused: %v", r.err)
				}
				d, err := p.docs.Draft(context.Background(), project, r.id)
				if err != nil {
					t.Fatal(err)
				}
				wantBody(t, "stored", d.Body, c.want)
			})
		}
	}
}

// assertNowhere fails when a document, draft or version holds the body.
func assertNowhere(t *testing.T, p pg, project uuid.UUID, body string) {
	t.Helper()
	var want any
	if err := json.Unmarshal([]byte(body), &want); err != nil {
		t.Fatal(err)
	}
	err := p.store.Change(context.Background(), project, func(tx components.Tx) error {
		return tx.Bodies(true, func(b content.Body) (json.RawMessage, bool, error) {
			var got any
			if err := json.Unmarshal(b.Raw, &got); err != nil {
				return nil, false, err
			}
			if fmt.Sprint(got) == fmt.Sprint(want) {
				t.Errorf("the refused body is stored (draft: %t, history: %t)", b.Draft, b.History)
			}
			return nil, false, nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A body is refused for a component it holds, at any depth, and not for one it
// does not.
func TestPostgresCrossingWriteIsRefusedOnlyForWhatItHolds(t *testing.T) {
	ctx := context.Background()
	p := pgStores(t)
	project := uuid.New()
	stage := mustCreate(t, p.svc, project, "stage", schema.KindNestable)
	mustAdd(t, p.svc, project, stage.ID, field("size", schema.TypeString))
	mustCreate(t, p.svc, project, "page", schema.KindContentType)
	before := withModel(t, p, project)
	if err := saveConfirmed(p, project, stage.ID, components.FieldInput{Field: field("size", schema.TypeNumber)}); err != nil {
		t.Fatal(err)
	}
	create := func(slug, body string) error {
		_, err := p.docs.Create(before, project, content.CreateInput{Type: "page", Slug: slug, Title: slug, Body: json.RawMessage(body)})
		return err
	}
	if err := create("with", `{"a":{"b":[{"_type":"stage","size":"x"}]}}`); !errors.Is(err, content.ErrModelChanged) {
		t.Errorf("a page with the component = %v", err)
	}
	if err := create("without", `{"a":[{"_type":"other","size":"x"}]}`); err != nil {
		t.Errorf("a page without it = %v", err)
	}
	// Two saves of the component since, the last one back to what it was.
	if err := saveConfirmed(p, project, stage.ID, components.FieldInput{Field: field("size", schema.TypeString)}); err != nil {
		t.Fatal(err)
	}
	if err := create("back", `{"a":[{"_type":"stage","size":"x"}]}`); err != nil {
		t.Errorf("after the change was undone = %v", err)
	}
	// A new name for the field: the body still has the old one.
	if err := saveConfirmed(p, project, stage.ID, components.FieldInput{Field: field("room", schema.TypeString), RenamedFrom: "size"}); err != nil {
		t.Fatal(err)
	}
	if err := create("renamed", `{"a":[{"_type":"stage","size":"x"}]}`); !errors.Is(err, content.ErrModelChanged) {
		t.Errorf("after a rename = %v", err)
	}
	if _, err := p.docs.Create(ctx, project, content.CreateInput{Type: "page", Slug: "tool", Title: "tool", Body: json.RawMessage(`{}`)}); err != nil {
		t.Errorf("a caller without a model = %v", err)
	}
}

// The other way round: a write that is under way when the change is confirmed.
// The change waits for it, counts it, and asks again.
func TestPostgresChangeWaitsForAWriteAndAsksAgain(t *testing.T) {
	ctx := context.Background()
	p := pgStores(t)
	project := uuid.New()
	c := mustCreate(t, p.svc, project, "album", schema.KindContentType)
	mustAdd(t, p.svc, project, c.ID, field("year", schema.TypeString))
	d := mustDoc(t, p.docs, project, "album", "x", `{"year":"soon"}`)
	number := components.FieldInput{Field: field("year", schema.TypeNumber)}
	save := func() error {
		_, err := p.svc.Save(ctx, project, c.ID, components.SaveInput{Version: 2, Fields: []components.FieldInput{number}})
		return err
	}
	var ce *components.ConfirmError
	if err := save(); !errors.As(err, &ce) {
		t.Fatalf("unconfirmed = %v", err)
	}
	number.ConfirmDropped = ce.Preview.Dropped.Confirm

	tx, err := p.app.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", project.String()); err != nil {
		t.Fatal(err)
	}
	if err := content.LockModel(ctx, tx, project, false); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `update resonans_app.documents set body = '{"year":"next spring"}' where id = $1`, d.ID); err != nil {
		t.Fatal(err)
	}
	saved := make(chan error, 1)
	go func() { saved <- save() }()
	select {
	case err := <-saved:
		t.Fatalf("the change did not wait for the write: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-saved; !errors.As(err, &ce) || ce.Preview.Dropped.First[0].Lost[0].Text != "next spring" {
		t.Fatalf("after the write = %v, want the new value asked for", err)
	}
	got, err := p.docs.Get(ctx, project, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantBody(t, "document", got.Body, `{"year":"next spring"}`)
}

// Published content, its draft, a planned document and one in the bin are
// converted and get a new Component field at once; history keeps what it had
// and a version of it is converted when it is restored. A failure at the last
// step leaves all of it as it was.
func TestPostgresTypeChangeReachesEveryPlace(t *testing.T) {
	ctx := context.Background()
	p := pgStores(t)
	project := uuid.New()
	seo := mustCreate(t, p.svc, project, "seo", schema.KindNestable)
	mustAdd(t, p.svc, project, seo.ID, schema.Field{Name: "index", Type: schema.TypeBoolean, Default: json.RawMessage(`true`)})
	c := mustCreate(t, p.svc, project, "album", schema.KindContentType)
	mustAdd(t, p.svc, project, c.ID, field("year", schema.TypeString))
	live := mustDoc(t, p.docs, project, "album", "live", `{"year":"1991"}`)
	if _, err := p.docs.Publish(ctx, project, live.ID); err != nil {
		t.Fatal(err)
	}
	edited := json.RawMessage(`{"year":"ca. 1992"}`)
	if _, err := p.docs.SaveDraft(ctx, project, live.ID, content.DraftInput{Body: &edited}); err != nil {
		t.Fatal(err)
	}
	planned := mustDoc(t, p.docs, project, "album", "planned", `{"year":"2027"}`)
	due := time.Now().Add(time.Hour)
	if _, err := p.docs.SetSchedule(ctx, project, planned.ID, due); err != nil {
		t.Fatal(err)
	}
	binned := mustDoc(t, p.docs, project, "album", "binned", `{"year":"1984"}`)
	if _, err := p.docs.SoftDelete(ctx, project, binned.ID); err != nil {
		t.Fatal(err)
	}
	fields := []components.FieldInput{{Field: field("year", schema.TypeNumber)}, {Field: schema.Field{Name: "seo", Type: schema.TypeComponent, Component: "seo"}}}

	store := p.svc.Store
	broken := errors.New("the last step failed")
	p.svc.Store = failingUpdate{store, broken}
	if err := saveConfirmed(p, project, c.ID, fields...); !errors.Is(err, broken) {
		t.Fatalf("save = %v", err)
	}
	p.svc.Store = store
	if got, _ := p.docs.Get(ctx, project, live.ID); true {
		wantBody(t, "after a failure", got.Body, `{"year":"1991"}`)
	}
	if err := saveConfirmed(p, project, c.ID, fields...); err != nil {
		t.Fatal(err)
	}

	with := func(year string) string { return `{` + year + `"seo":{"_type":"seo","index":true}}` }
	got, err := p.docs.Get(ctx, project, live.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantBody(t, "live", got.Body, with(`"year":1991,`))
	draft, err := p.docs.Draft(ctx, project, live.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantBody(t, "draft", draft.Body, with(``))
	restored, err := p.docs.Restore(ctx, project, binned.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	wantBody(t, "from the bin", restored.Body, with(`"year":1984,`))
	if run, err := p.docs.RunDueSchedules(ctx, due.Add(time.Minute), nil); err != nil || run.Published != 1 {
		t.Fatalf("schedules = %+v, %v", run, err)
	}
	out, err := p.docs.Get(ctx, project, planned.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantBody(t, "planned", out.Body, with(`"year":2027,`))
	first, err := p.docs.VersionBody(ctx, project, live.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	wantBody(t, "history", first.Body, `{"year":"1991"}`)
	if _, err := p.docs.RestoreVersion(withModel(t, p, project), project, live.ID, 1, nil); err != nil {
		t.Fatal(err)
	}
	draft, _ = p.docs.Draft(ctx, project, live.ID)
	wantBody(t, "restored version", draft.Body, with(`"year":1991,`))
}

type failingUpdate struct {
	components.Store
	err error
}

type failingUpdateTx struct {
	components.Tx
	err error
}

func (s failingUpdate) Change(ctx context.Context, project uuid.UUID, fn func(components.Tx) error) error {
	return s.Store.Change(ctx, project, func(tx components.Tx) error { return fn(failingUpdateTx{tx, s.err}) })
}

func (t failingUpdateTx) Update(schema.Component, int) (schema.Component, error) {
	return schema.Component{}, t.err
}

// Measures a type change, and a new Component field, in a large project. Only
// on request: RESONANS_MEASURE_DOCS=20000.
func TestPostgresMeasureTypeChange(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("RESONANS_MEASURE_DOCS"))
	if n == 0 {
		t.Skip("set RESONANS_MEASURE_DOCS to measure")
	}
	ctx := context.Background()
	p := pgStores(t)
	project := uuid.New()
	seo := mustCreate(t, p.svc, project, "seo", schema.KindNestable)
	mustAdd(t, p.svc, project, seo.ID, schema.Field{Name: "index", Type: schema.TypeBoolean, Default: json.RawMessage(`true`)})
	c := mustCreate(t, p.svc, project, "album", schema.KindContentType)
	mustAdd(t, p.svc, project, c.ID, field("year", schema.TypeString))
	text := ""
	for i := range 20 {
		text += testfake.Text(i%3) + " "
	}
	filler, _ := json.Marshal(text)
	var last content.Document
	for i := range n {
		year := strconv.Itoa(1950 + i%80)
		if i%10 == 0 {
			year = "ca. " + year
		}
		last = mustDoc(t, p.docs, project, "album", fmt.Sprintf("d%d", i), fmt.Sprintf(`{"text":%s,"year":%q}`, filler, year))
		if i%2 == 0 {
			if _, err := p.docs.Publish(ctx, project, last.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	start := time.Now()
	prev, err := p.svc.PreviewType(ctx, project, c.ID, "year", components.PreviewInput{To: field("year", schema.TypeNumber)})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(prev)
	t.Logf("%d documents: preview %s, %d of %d lost, answer %d bytes", n, time.Since(start), prev.Lost, prev.Values, len(raw))

	timed := func(what string, version int, fields ...components.FieldInput) {
		waited := make(chan time.Duration, 1)
		go func() {
			time.Sleep(50 * time.Millisecond)
			from, title := time.Now(), "waits"
			_, _ = p.docs.SaveDraft(ctx, project, last.ID, content.DraftInput{Title: &title})
			waited <- time.Since(from)
		}()
		start := time.Now()
		if _, err := p.svc.Save(ctx, project, c.ID, components.SaveInput{Version: version, Fields: fields}); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		t.Logf("%s: %s, a save meanwhile waited %s", what, time.Since(start), <-waited)
	}
	number := components.FieldInput{Field: field("year", schema.TypeNumber), ConfirmDropped: prev.Dropped.Confirm}
	timed("type change", 2, number)
	one := components.FieldInput{Field: schema.Field{Name: "seo", Type: schema.TypeComponent, Component: "seo"}}
	_, err = p.svc.Save(ctx, project, c.ID, components.SaveInput{Version: 3, Fields: []components.FieldInput{number, one}})
	var fe *components.FilledError
	if !errors.As(err, &fe) {
		t.Fatalf("unconfirmed field = %v", err)
	}
	one.ConfirmFilled = fe.Fields[0].Confirm
	timed("new Component field", 3, number, one)
	timed("a label, nothing to write", 4, number, one)
}
