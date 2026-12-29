package components

import (
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/schema"
)

func TestSave_ReplacesFields(t *testing.T) {
	f := newFixture(t)
	c := f.put("post", schema.KindContentType, str("title"), schema.Field{Name: "old", Type: schema.TypeString, Removed: true})

	got, err := f.svc.Save(f.ctx, f.project, c.ID, SaveInput{
		Version:     1,
		Fields:      inputs(str("summary"), schema.Field{Name: "title", Type: schema.TypeString, Label: "Title"}),
		ListColumns: []string{"title"},
	})
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if want := []string{"summary", "title", "old(removed)"}; !reflect.DeepEqual(fieldNames(got), want) {
		t.Errorf("fields = %v, want %v (input order, removed kept last)", fieldNames(got), want)
	}
	if got.Fields[1].Label != "Title" || got.Version != 2 || !reflect.DeepEqual(got.ListColumns, []string{"title"}) {
		t.Errorf("saved = %+v", got)
	}
	if len(f.changed) != 1 {
		t.Errorf("Changed calls = %d", len(f.changed))
	}

	// ListColumns left out keeps the stored columns.
	got, err = f.svc.Save(f.ctx, f.project, c.ID, SaveInput{Version: 2, Fields: inputs(str("summary"), str("title"))})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.ListColumns, []string{"title"}) {
		t.Errorf("list columns = %v", got.ListColumns)
	}
}

func TestSave_Refusals(t *testing.T) {
	f := newFixture(t)
	c := f.put("post", schema.KindContentType, str("title"), str("body"))

	cases := []struct {
		name string
		in   SaveInput
		want error
	}{
		{"stale", SaveInput{Version: 2, Fields: inputs(str("title"), str("body"))}, ErrStale},
		{"dropped", SaveInput{Version: 1, Fields: inputs(str("title"))}, ErrFieldDropped},
		{"unknown source", SaveInput{Version: 1, Fields: []FieldInput{{Field: str("title")}, {Field: str("b"), RenamedFrom: "nope"}}}, ErrFieldNotFound},
	}
	for _, tc := range cases {
		if _, err := f.svc.Save(f.ctx, f.project, c.ID, tc.in); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
	}
	// One stored field given twice.
	_, err := f.svc.Save(f.ctx, f.project, c.ID, SaveInput{Version: 1, Fields: []FieldInput{
		{Field: str("title")}, {Field: str("body")}, {Field: str("again"), RenamedFrom: "title"},
	}})
	if ps := settingsProblems(t, err); len(ps) != 1 || ps[0].Field != "again" || ps[0].Setting != "name" {
		t.Errorf("twice: problems = %+v", ps)
	}
	// Settings that do not check.
	_, err = f.svc.Save(f.ctx, f.project, c.ID, SaveInput{Version: 1, Fields: inputs(str("title"), str("body"),
		schema.Field{Name: "blocks", Type: schema.TypeBlocks})})
	if ps := settingsProblems(t, err); len(ps) != 1 || ps[0].Setting != "allow" {
		t.Errorf("settings: problems = %+v", ps)
	}
	if _, err := f.svc.Save(f.ctx, f.project, uuid.New(), SaveInput{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown component: %v", err)
	}
	if got := f.get(c.ID); got.Version != 1 {
		t.Errorf("version = %d after refusals", got.Version)
	}
	if len(f.changed) != 0 {
		t.Errorf("Changed called on refusals")
	}
}

func TestSave_RenameMovesValues(t *testing.T) {
	f := newFixture(t)
	post := f.put("post", schema.KindContentType, str("title"), str("body"))
	d := f.published("post", "a", `{"title":"Hi","body":"B"}`)
	other := f.doc("page", "b", `{"title":"not a post"}`)

	got, err := f.svc.Save(f.ctx, f.project, post.ID, SaveInput{Version: 1, Fields: []FieldInput{
		{Field: str("heading"), RenamedFrom: "title"},
		{Field: str("body"), RenamedFrom: "body"}, // same name: no rename
	}})
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if want := []string{"heading", "body"}; !reflect.DeepEqual(fieldNames(got), want) {
		t.Errorf("fields = %v", fieldNames(got))
	}
	f.assertBody(d.ID, `{"heading":"Hi","body":"B"}`)
	f.assertBody(other.ID, `{"title":"not a post"}`)
}

func TestSave_RenameMovesNestedValues(t *testing.T) {
	f := newFixture(t)
	hero := f.put("hero", schema.KindNestable, str("text"))
	f.put("page", schema.KindContentType, schema.Field{Name: "blocks", Type: schema.TypeBlocks, Allow: []string{"hero"}}, str("text"))
	d := f.published("page", "home", `{"text":"page's own","blocks":[{"_type":"hero","text":"a"},{"_type":"quote","text":"q"}]}`)

	if _, err := f.svc.Save(f.ctx, f.project, hero.ID, SaveInput{Version: 1, Fields: []FieldInput{{Field: str("body"), RenamedFrom: "text"}}}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	f.assertBody(d.ID, `{"text":"page's own","blocks":[{"_type":"hero","body":"a"},{"_type":"quote","text":"q"}]}`)
}

// A content type and a nestable may share a name (migration 0020). A field
// rename in one must not touch the values of the other.
func TestSave_RenameWithSharedName(t *testing.T) {
	f := newFixture(t)
	docCard := f.put("card", schema.KindContentType, str("t"))
	blockCard := f.put("card", schema.KindNestable, str("t"))
	d := f.published("card", "c", `{"t":"root","inner":{"_type":"card","t":"nested"}}`)

	if _, err := f.svc.Save(f.ctx, f.project, blockCard.ID, SaveInput{Version: 1, Fields: []FieldInput{{Field: str("n"), RenamedFrom: "t"}}}); err != nil {
		t.Fatalf("Save nestable: %v", err)
	}
	f.assertBody(d.ID, `{"t":"root","inner":{"_type":"card","n":"nested"}}`)

	if _, err := f.svc.Save(f.ctx, f.project, docCard.ID, SaveInput{Version: 1, Fields: []FieldInput{{Field: str("r"), RenamedFrom: "t"}}}); err != nil {
		t.Fatalf("Save content type: %v", err)
	}
	f.assertBody(d.ID, `{"r":"root","inner":{"_type":"card","n":"nested"}}`)
}

// Two fields that swap names keep both values.
func TestSave_RenameSwapKeepsBothValues(t *testing.T) {
	f := newFixture(t)
	post := f.put("post", schema.KindContentType, str("a"), str("b"))
	d := f.published("post", "x", `{"a":"A","b":"B"}`)
	_, err := f.svc.Save(f.ctx, f.project, post.ID, SaveInput{Version: 1, Fields: []FieldInput{
		{Field: str("b"), RenamedFrom: "a"},
		{Field: str("a"), RenamedFrom: "b"},
	}})
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	f.assertBody(d.ID, `{"b":"A","a":"B"}`)
}

func TestPreviewType(t *testing.T) {
	f := newFixture(t)
	hero := f.put("hero", schema.KindNestable, str("v"), schema.Field{Name: "gone", Type: schema.TypeString, Removed: true})
	// Values nested in two documents, one value in a history body only.
	f.doc("page", "a", `{"blocks":[{"_type":"hero","v":"a"},{"_type":"hero","v":"zz"}]}`)
	f.published("page", "b", `{"blocks":[{"_type":"hero","v":"b"},{"_type":"hero"}]}`)

	p, err := f.svc.PreviewType(f.ctx, f.project, hero.ID, "v", PreviewInput{To: schema.Field{Name: "v", Type: schema.TypeEnum, Options: []string{"a", "b"}}})
	if err != nil {
		t.Fatal(err)
	}
	if p.Values != 3 || p.Convert != 2 || p.Lost != 1 || p.Live != 0 || p.Dropped.First[0].Path != "blocks[1].v" {
		t.Errorf("preview = %+v, want 3 values, one lost", p)
	}
	if _, err := f.svc.PreviewType(f.ctx, f.project, hero.ID, "nope", PreviewInput{To: str("nope")}); !errors.Is(err, ErrFieldNotFound) {
		t.Errorf("unknown field: %v", err)
	}
	if _, err := f.svc.PreviewType(f.ctx, f.project, hero.ID, "gone", PreviewInput{To: str("gone")}); !errors.Is(err, ErrFieldNotFound) {
		t.Errorf("removed field: %v", err)
	}
	if _, err := f.svc.PreviewType(f.ctx, f.project, uuid.New(), "v", PreviewInput{To: str("v")}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown component: %v", err)
	}
	if len(f.changed) != 0 {
		t.Errorf("a preview reported a change")
	}
}

func TestRemoveAndRestoreField(t *testing.T) {
	f := newFixture(t)
	post := f.put("post", schema.KindContentType, str("title"), str("sub"), str("body"))
	a := f.published("post", "a", `{"title":"A","sub":"s"}`)
	f.doc("post", "b", `{"title":"B"}`)
	f.doc("post", "c", `{"title":null}`)

	got, held, err := f.svc.RemoveField(f.ctx, f.project, post.ID, "title", 0)
	if err != nil {
		t.Fatalf("RemoveField: %v", err)
	}
	if held != 2 {
		t.Errorf("held = %d, want 2", held)
	}
	if want := []string{"title(removed)", "sub", "body"}; !reflect.DeepEqual(fieldNames(got), want) {
		t.Errorf("fields = %v, want %v", fieldNames(got), want)
	}
	if got.Version != 2 {
		t.Errorf("version = %d", got.Version)
	}
	f.assertBody(a.ID, `{"title":"A","sub":"s"}`)
	if _, _, err := f.svc.RemoveField(f.ctx, f.project, post.ID, "title", 0); !errors.Is(err, ErrFieldNotFound) {
		t.Errorf("remove twice: %v", err)
	}
	if _, err := f.svc.RestoreField(f.ctx, f.project, post.ID, "sub", 0); !errors.Is(err, ErrFieldNotFound) {
		t.Errorf("restore an active field: %v", err)
	}

	got, err = f.svc.RestoreField(f.ctx, f.project, post.ID, "title", 0)
	if err != nil {
		t.Fatalf("RestoreField: %v", err)
	}
	if want := []string{"sub", "body", "title"}; !reflect.DeepEqual(fieldNames(got), want) {
		t.Errorf("fields = %v, want %v (restored goes last)", fieldNames(got), want)
	}
	if len(f.changed) != 2 {
		t.Errorf("Changed calls = %d, want 2", len(f.changed))
	}
	if _, _, err := f.svc.RemoveField(f.ctx, f.project, uuid.New(), "x", 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown component: %v", err)
	}
}

// A field is deleted or restored in the component the caller read: when it
// changed since, nothing happens.
func TestRemoveAndRestoreField_Stale(t *testing.T) {
	f := newFixture(t)
	post := f.put("post", schema.KindContentType, str("title"), str("sub"))
	got, _, err := f.svc.RemoveField(f.ctx, f.project, post.ID, "sub", 1)
	if err != nil || got.Version != 2 {
		t.Fatalf("RemoveField at the version read = %+v, %v", got, err)
	}
	if _, _, err := f.svc.RemoveField(f.ctx, f.project, post.ID, "title", 1); !errors.Is(err, ErrStale) {
		t.Errorf("stale remove = %v, want ErrStale", err)
	}
	if _, err := f.svc.RestoreField(f.ctx, f.project, post.ID, "sub", 1); !errors.Is(err, ErrStale) {
		t.Errorf("stale restore = %v, want ErrStale", err)
	}
	if now, err := f.svc.Get(f.ctx, f.project, post.ID); err != nil || now.Version != 2 {
		t.Errorf("component = %+v, %v; want it untouched at version 2", now, err)
	}
}

// A document that holds the field in several nested copies counts once.
func TestRemoveField_CountsDocuments(t *testing.T) {
	f := newFixture(t)
	hero := f.put("hero", schema.KindNestable, str("v"))
	f.published("page", "a", `{"blocks":[{"_type":"hero","v":"1"},{"_type":"hero","v":"2"}]}`)
	f.doc("page", "b", `{"blocks":[{"_type":"hero","v":"3"}]}`)
	f.doc("page", "c", `{"blocks":[{"_type":"hero"}]}`)
	_, held, err := f.svc.RemoveField(f.ctx, f.project, hero.ID, "v", 0)
	if err != nil {
		t.Fatal(err)
	}
	if held != 2 {
		t.Errorf("held = %d, want 2 documents", held)
	}
}

// Restored fields go after every active field, wherever removed fields sit.
func TestRestoreField_GoesAfterActiveFields(t *testing.T) {
	f := newFixture(t)
	post := f.put("post", schema.KindContentType,
		schema.Field{Name: "a", Type: schema.TypeString, Removed: true},
		schema.Field{Name: "b", Type: schema.TypeString, Removed: true},
		str("c"),
	)
	got, err := f.svc.RestoreField(f.ctx, f.project, post.ID, "a", 0)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"b(removed)", "c", "a"}; !reflect.DeepEqual(fieldNames(got), want) {
		t.Errorf("fields = %v, want %v", fieldNames(got), want)
	}
}

func TestRestoreField_SettingsMustStillCheck(t *testing.T) {
	f := newFixture(t)
	post := f.put("post", schema.KindContentType,
		schema.Field{Name: "blocks", Type: schema.TypeBlocks, Allow: []string{"deleted"}, Removed: true})
	_, err := f.svc.RestoreField(f.ctx, f.project, post.ID, "blocks", 0)
	if ps := settingsProblems(t, err); len(ps) != 1 || ps[0].Setting != "allow" {
		t.Errorf("problems = %+v", ps)
	}
	if !f.get(post.ID).Fields[0].Removed {
		t.Error("field restored despite the problem")
	}
}

func TestAddField(t *testing.T) {
	f := newFixture(t)
	post := f.put("post", schema.KindContentType, str("title"), schema.Field{Name: "old", Type: schema.TypeString, Removed: true})
	got, err := f.svc.AddField(f.ctx, f.project, post.ID, FieldInput{Field: text("body")})
	if err != nil {
		t.Fatalf("AddField: %v", err)
	}
	if want := []string{"title", "body", "old(removed)"}; !reflect.DeepEqual(fieldNames(got), want) {
		t.Errorf("fields = %v, want %v", fieldNames(got), want)
	}
	for _, name := range []string{"title", "old"} {
		if _, err := f.svc.AddField(f.ctx, f.project, post.ID, FieldInput{Field: str(name)}); !errors.Is(err, ErrFieldTaken) {
			t.Errorf("AddField(%s) = %v, want ErrFieldTaken", name, err)
		}
	}
	if _, err := f.svc.AddField(f.ctx, f.project, post.ID, FieldInput{Field: str("bad name")}); err == nil {
		t.Error("AddField with a bad name succeeded")
	}
	if _, err := f.svc.AddField(f.ctx, f.project, uuid.New(), FieldInput{Field: str("x")}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown component: %v", err)
	}
}
