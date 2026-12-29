//go:build integration

package components_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
)

func pictures(several bool) schema.Field {
	return schema.Field{Name: "pictures", Type: schema.TypeAsset, Multiple: several}
}

// switchTo saves the component's one asset field as several files, or as one
// with the given confirmation.
func switchTo(p pg, project uuid.UUID, c schema.Component, several bool, confirm string) error {
	cur, err := p.svc.Get(context.Background(), project, c.ID)
	if err != nil {
		return err
	}
	_, err = p.svc.Save(context.Background(), project, c.ID, components.SaveInput{
		Version: cur.Version, Fields: []components.FieldInput{{Field: pictures(several), ConfirmDropped: confirm}},
	})
	return err
}

func mustSwitch(t *testing.T, p pg, project uuid.UUID, c schema.Component, several bool) {
	t.Helper()
	err := switchTo(p, project, c, several, "")
	var ce *components.ConfirmError
	if errors.As(err, &ce) {
		err = switchTo(p, project, c, several, ce.Preview.Dropped.Confirm)
	}
	if err != nil {
		t.Fatalf("switch (several: %t): %v", several, err)
	}
}

// albums is a content type with one asset field.
func albums(t *testing.T, p pg, project uuid.UUID, several bool) schema.Component {
	t.Helper()
	c := mustCreate(t, p.svc, project, "album", schema.KindContentType)
	return mustAdd(t, p.svc, project, c.ID, pictures(several))
}

// withModel is a request's context: the model it reads its rules from.
func withModel(t *testing.T, p pg, project uuid.UUID) context.Context {
	t.Helper()
	cs, err := p.store.List(context.Background(), project)
	if err != nil {
		t.Fatal(err)
	}
	return schema.WithRegistry(context.Background(), schema.Build(cs))
}

func wantBody(t *testing.T, what string, got json.RawMessage, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(g, w) {
		t.Errorf("%s = %s, want %s", what, got, want)
	}
}

// US-R228 AC-7: published content, its draft, a document waiting for its
// time, and one in the bin follow the switch in both directions; history does
// not, and gives a valid draft when it is restored.
func TestPostgresSwitchConvertsEveryPlace(t *testing.T) {
	ctx := context.Background()
	p := pgStores(t)
	project := uuid.New()
	c := albums(t, p, project, true)
	title := func(i int) string { return fmt.Sprintf("album-%d", i) }
	live := mustDoc(t, p.docs, project, "album", title(0), `{"pictures":["a","b"]}`)
	if _, err := p.docs.Publish(ctx, project, live.ID); err != nil {
		t.Fatal(err)
	}
	edited := json.RawMessage(`{"pictures":["c","a"]}`)
	if _, err := p.docs.SaveDraft(ctx, project, live.ID, content.DraftInput{Body: &edited}); err != nil {
		t.Fatal(err)
	}
	planned := mustDoc(t, p.docs, project, "album", title(1), `{"pictures":["d","e"]}`)
	due := time.Now().Add(time.Hour)
	if _, err := p.docs.SetSchedule(ctx, project, planned.ID, due); err != nil {
		t.Fatal(err)
	}
	binned := mustDoc(t, p.docs, project, "album", title(2), `{"pictures":["f","g"]}`)
	if _, err := p.docs.SoftDelete(ctx, project, binned.ID); err != nil {
		t.Fatal(err)
	}

	err := switchTo(p, project, c, false, "")
	var ce *components.ConfirmError
	if !errors.As(err, &ce) || ce.Preview.Dropped.Files != 4 || ce.Preview.Dropped.Documents != 3 {
		t.Fatalf("unconfirmed switch = %v, want 4 files of 3 documents", err)
	}
	if got, _ := p.docs.Get(ctx, project, live.ID); true {
		wantBody(t, "after a refusal", got.Body, `{"pictures":["a","b"]}`)
	}
	mustSwitch(t, p, project, c, false)

	got, err := p.docs.Get(ctx, project, live.ID)
	if err != nil || got.Status != content.StatusPublished {
		t.Fatalf("live = %+v, %v", got, err)
	}
	wantBody(t, "live", got.Body, `{"pictures":"a"}`)
	draft, err := p.docs.Draft(ctx, project, live.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantBody(t, "draft", draft.Body, `{"pictures":"c"}`)
	restored, err := p.docs.Restore(ctx, project, binned.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	wantBody(t, "from the bin", restored.Body, `{"pictures":"f"}`)
	if run, err := p.docs.RunDueSchedules(ctx, due.Add(time.Minute), nil); err != nil || run.Published != 1 {
		t.Fatalf("schedules = %+v, %v", run, err)
	}
	out, err := p.docs.Get(ctx, project, planned.ID)
	if err != nil || out.Status != content.StatusPublished {
		t.Fatalf("planned = %+v, %v", out, err)
	}
	wantBody(t, "planned", out.Body, `{"pictures":"d"}`)

	first, err := p.docs.VersionBody(ctx, project, live.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	wantBody(t, "history", first.Body, `{"pictures":["a","b"]}`)
	if _, err := p.docs.RestoreVersion(withModel(t, p, project), project, live.ID, 1, nil); err != nil {
		t.Fatal(err)
	}
	draft, _ = p.docs.Draft(ctx, project, live.ID)
	wantBody(t, "restored version", draft.Body, `{"pictures":"a"}`)

	mustSwitch(t, p, project, c, true)
	draft, _ = p.docs.Draft(ctx, project, live.ID)
	wantBody(t, "back to several", draft.Body, `{"pictures":["a"]}`)
}

// Another project's documents of the same type are neither named nor changed.
func TestPostgresSwitchStaysInItsProject(t *testing.T) {
	ctx := context.Background()
	p := pgStores(t)
	a, b := uuid.New(), uuid.New()
	mine, theirs := albums(t, p, a, true), albums(t, p, b, true)
	mustDoc(t, p.docs, a, "album", "mine", `{"pictures":["a"]}`)
	other := mustDoc(t, p.docs, b, "album", "theirs", `{"pictures":["x","y"]}`)

	if prev, err := p.svc.PreviewType(ctx, a, mine.ID, "pictures", components.PreviewInput{To: pictures(false)}); err != nil || prev.Values != 1 || prev.Dropped != nil {
		t.Fatalf("preview = %+v, %v; want project a's one value only", prev, err)
	}
	if _, err := p.svc.PreviewType(ctx, a, theirs.ID, "pictures", components.PreviewInput{To: pictures(false)}); !errors.Is(err, components.ErrNotFound) {
		t.Fatalf("preview of b's component from a = %v", err)
	}
	mustSwitch(t, p, a, mine, false)
	got, err := p.docs.Get(ctx, b, other.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantBody(t, "project b", got.Body, `{"pictures":["x","y"]}`)
	// b's writers are not checked against a's model.
	if _, err := p.docs.Create(withModel(t, p, b), b, content.CreateInput{Type: "album", Slug: "new", Title: "new", Body: json.RawMessage(`{"pictures":["x"]}`)}); err != nil {
		t.Fatalf("a write in b after a's switch = %v", err)
	}
}

// A body checked against the model from before a switch is not stored after it.
func TestPostgresWriteFromBeforeASwitchIsRefused(t *testing.T) {
	p := pgStores(t)
	project := uuid.New()
	c := albums(t, p, project, false)
	d := mustDoc(t, p.docs, project, "album", "one", `{"pictures":"a"}`)
	before := withModel(t, p, project)
	mustSwitch(t, p, project, c, true)

	old := json.RawMessage(`{"pictures":"b"}`)
	for name, write := range map[string]func(ctx context.Context) error{
		"create": func(ctx context.Context) error {
			_, err := p.docs.Create(ctx, project, content.CreateInput{Type: "album", Slug: "two", Title: "two", Body: old})
			return err
		},
		"save draft": func(ctx context.Context) error {
			_, err := p.docs.SaveDraft(ctx, project, d.ID, content.DraftInput{Body: &old})
			return err
		},
		"update": func(ctx context.Context) error {
			_, err := p.docs.Update(ctx, project, d.ID, content.UpdateInput{Body: &old})
			return err
		},
		"restore version": func(ctx context.Context) error {
			_, err := p.docs.RestoreVersion(ctx, project, d.ID, 1, nil)
			return err
		},
	} {
		if err := write(before); !errors.Is(err, content.ErrModelChanged) {
			t.Errorf("%s with the old model = %v, want ErrModelChanged", name, err)
		}
	}
	got, err := p.docs.Get(context.Background(), project, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantBody(t, "document", got.Body, `{"pictures":["a"]}`)
	fresh := json.RawMessage(`{"pictures":["b"]}`)
	if _, err := p.docs.SaveDraft(withModel(t, p, project), project, d.ID, content.DraftInput{Body: &fresh}); err != nil {
		t.Errorf("save with the new model = %v", err)
	}
	title := "renamed"
	if _, err := p.docs.SaveDraft(before, project, d.ID, content.DraftInput{Title: &title}); err != nil {
		t.Errorf("a save without a body = %v", err)
	}
}

// Editors who save while a field is switched back and forth end with every
// body in the shape of the field, whoever wins each round.
func TestPostgresSwitchWhileDocumentsAreSaved(t *testing.T) {
	ctx := context.Background()
	p := pgStores(t)
	project := uuid.New()
	c := albums(t, p, project, false)
	const editors, rounds = 4, 12
	docs := make([]content.Document, editors)
	for i := range docs {
		docs[i] = mustDoc(t, p.docs, project, "album", fmt.Sprintf("d%d", i), `{"pictures":"a"}`)
		if _, err := p.docs.Publish(ctx, project, docs[i].ID); err != nil {
			t.Fatal(err)
		}
	}
	done, failed := make(chan struct{}), make(chan error, editors)
	for _, d := range docs {
		go func() {
			failed <- func() error {
				for n := 0; ; n++ {
					select {
					case <-done:
						return nil
					default:
					}
					cs, err := p.store.List(ctx, project)
					if err != nil {
						return err
					}
					body := json.RawMessage(fmt.Sprintf(`{"pictures":"n%d"}`, n))
					if cs[0].Fields[0].Multiple {
						// The same files each time, so a confirmation can hold.
						body = json.RawMessage(`{"pictures":["a","m"]}`)
					}
					_, err = p.docs.SaveDraft(schema.WithRegistry(ctx, schema.Build(cs)), project, d.ID, content.DraftInput{Body: &body})
					if err != nil && !errors.Is(err, content.ErrModelChanged) {
						return err
					}
				}
			}()
		}()
	}
	several := false
	for range rounds {
		several = !several
		for {
			err := switchTo(p, project, c, several, "")
			var ce *components.ConfirmError
			if errors.As(err, &ce) {
				err = switchTo(p, project, c, several, ce.Preview.Dropped.Confirm)
			}
			if err == nil {
				break
			}
			if !errors.As(err, &ce) { // a save in between needs a new confirmation
				t.Fatalf("switch: %v", err)
			}
		}
		assertShapes(t, p, project, several)
	}
	close(done)
	for range docs {
		if err := <-failed; err != nil {
			t.Errorf("an editor: %v", err)
		}
	}
	assertShapes(t, p, project, several)
}

func assertShapes(t *testing.T, p pg, project uuid.UUID, several bool) {
	t.Helper()
	err := p.store.Change(context.Background(), project, func(tx components.Tx) error {
		return tx.Current("album", func(b content.Body) error {
			var v map[string]any
			if err := json.Unmarshal(b.Raw, &v); err != nil {
				return err
			}
			if _, isList := v["pictures"].([]any); isList != several {
				t.Errorf("document %s (draft: %t) holds %s, want several: %t", b.DocumentID, b.Draft, b.Raw, several)
			}
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Measures the switch in a large project. Only on request:
// RESONANS_MEASURE_DOCS=5000.
func TestPostgresMeasureSwitch(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("RESONANS_MEASURE_DOCS"))
	if n == 0 {
		t.Skip("set RESONANS_MEASURE_DOCS to measure")
	}
	ctx := context.Background()
	p := pgStores(t)
	project := uuid.New()
	c := albums(t, p, project, true)
	text := ""
	for i := range 20 {
		text += testfake.Text(i%3) + " "
	}
	filler, _ := json.Marshal(text)
	var one content.Document
	for i := range n {
		one = mustDoc(t, p.docs, project, "album", fmt.Sprintf("d%d", i), fmt.Sprintf(`{"text":%s,"pictures":[%q,%q,%q]}`, filler, uuid.New(), uuid.New(), uuid.New()))
		if i%2 == 0 {
			if _, err := p.docs.Publish(ctx, project, one.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	start := time.Now()
	prev, err := p.svc.PreviewType(ctx, project, c.ID, "pictures", components.PreviewInput{To: pictures(false)})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(prev)
	t.Logf("%d documents: preview %s, %d files, answer %d bytes", n, time.Since(start), prev.Dropped.Files, len(raw))
	for _, several := range []bool{false, true} {
		start = time.Now()
		waited := make(chan time.Duration, 1)
		go func() {
			time.Sleep(50 * time.Millisecond)
			from := time.Now()
			title := "waits"
			_, _ = p.docs.SaveDraft(ctx, project, one.ID, content.DraftInput{Title: &title})
			waited <- time.Since(from)
		}()
		if err := switchTo(p, project, c, several, prev.Dropped.Confirm); err != nil {
			t.Fatal(err)
		}
		t.Logf("switch to several=%t: %s, a save meanwhile waited %s", several, time.Since(start), <-waited)
	}
}
