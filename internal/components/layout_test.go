package components

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/schema"
)

func shownWhenFilled(name, on string) schema.Field {
	return schema.Field{Name: name, Type: schema.TypeString, ShowWhen: on}
}

// US-R207: every component with where it is used, from one read. An empty
// content type nothing refers to is unused; one that a field refers to is not,
// and neither is a global component with stored values.
func TestListWithUsage(t *testing.T) {
	f := newFixture(t)
	f.put("quote", schema.KindNestable)
	f.put("card", schema.KindNestable)
	f.put("nested", schema.KindUniversal)
	f.put("page", schema.KindContentType,
		schema.Field{Name: "cards", Type: schema.TypeBlocks, Allow: []string{"card"}},
		schema.Field{Name: "about", Type: schema.TypeReference, Refs: []string{"release"}})
	f.put("release", schema.KindContentType)
	f.put("draftType", schema.KindContentType)
	f.put("Footer", schema.KindGlobal)
	f.put("Header", schema.KindGlobal)
	f.doc("Footer", "footer", `{"text":"x"}`)
	f.published("page", "home", `{"cards":[{"_type":"card","body":[{"_type":"nested"}]}]}`)

	got, err := f.svc.ListWithUsage(f.ctx, f.project)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"quote": true, "card": false, "nested": false, "page": false,
		"release": false, "draftType": true, "Footer": false, "Header": true,
	}
	names := []string{}
	for _, c := range got {
		names = append(names, c.Name)
		if c.Usage.Unused != want[c.Name] {
			t.Errorf("%s unused = %v (%+v), want %v", c.Name, c.Usage.Unused, c.Usage, want[c.Name])
		}
		// The list and the single answer say the same.
		one, err := f.svc.Usage(f.ctx, f.project, c.ID)
		if err != nil || !reflect.DeepEqual(one, c.Usage) {
			t.Errorf("%s: list %+v, single %+v, %v", c.Name, c.Usage, one, err)
		}
	}
	if len(names) != len(want) {
		t.Errorf("listed %v", names)
	}
	if len(f.changed) != 0 {
		t.Error("reading usage counted as a change")
	}
}

func TestListWithUsageFaults(t *testing.T) {
	f := newFixture(t)
	if got, err := f.svc.ListWithUsage(f.ctx, f.project); err != nil || got == nil || len(got) != 0 {
		t.Errorf("empty project = %v, %v; want an empty list", got, err)
	}
}

// A renamed field is followed by what names it: "Show only when", in deleted
// fields too, and the list columns.
func TestSave_RenameIsFollowed(t *testing.T) {
	f := newFixture(t)
	gone := shownWhenFilled("gone", "hasVideo")
	gone.Removed = true
	c := schema.Component{
		ID: uuid.New(), Name: "release", Kind: schema.KindContentType, Version: 1,
		Fields:      []schema.Field{str("hasVideo"), shownWhenFilled("videoUrl", "hasVideo"), gone},
		ListColumns: []string{"hasVideo", "slug"},
	}
	f.store.Put(f.project, c)

	got, err := f.svc.Save(f.ctx, f.project, c.ID, SaveInput{Version: 1, Fields: []FieldInput{
		{Field: str("video"), RenamedFrom: "hasVideo"},
		{Field: shownWhenFilled("videoUrl", "hasVideo")},
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, fl := range got.Fields[1:] {
		if fl.ShowWhen != "video" {
			t.Errorf("%s is shown when %q, want video", fl.Name, fl.ShowWhen)
		}
	}
	if want := []string{"video", "slug"}; !reflect.DeepEqual(got.ListColumns, want) {
		t.Errorf("list columns = %v, want %v", got.ListColumns, want)
	}
}

// US-R242: a name already used is refused, by a deleted field's name too.
func TestSave_FieldNameTaken(t *testing.T) {
	f := newFixture(t)
	c := f.put("release", schema.KindContentType, str("cover"),
		schema.Field{Name: "old", Type: schema.TypeString, Removed: true})
	for _, name := range []string{"cover", "old"} {
		_, err := f.svc.Save(f.ctx, f.project, c.ID, SaveInput{Version: 1, Fields: inputs(str("cover"), str(name))})
		if !errors.Is(err, ErrFieldTaken) {
			t.Errorf("a second %q: %v, want ErrFieldTaken", name, err)
		}
	}
}

// US-R241 and US-R243: a field that decides whether another is shown cannot be
// deleted before that is changed.
func TestRemoveField_RefusedWhileACondition(t *testing.T) {
	f := newFixture(t)
	c := f.put("release", schema.KindContentType, str("hasVideo"), shownWhenFilled("videoUrl", "hasVideo"))
	_, _, err := f.svc.RemoveField(f.ctx, f.project, c.ID, "hasVideo", 0)
	var ce *ConditionError
	if !errors.As(err, &ce) || !errors.Is(err, ErrCondition) || !reflect.DeepEqual(ce.Fields, []string{"videoUrl"}) {
		t.Fatalf("remove = %v, want a ConditionError naming videoUrl", err)
	}
	if !strings.Contains(err.Error(), "videoUrl") {
		t.Errorf("message = %q", err)
	}
	if _, _, err := f.svc.RemoveField(f.ctx, f.project, c.ID, "videoUrl", 0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.svc.RemoveField(f.ctx, f.project, c.ID, "hasVideo", 0); err != nil {
		t.Fatalf("remove when nothing depends on it: %v", err)
	}
	// Restoring the dependent field alone would point it at a deleted field.
	if ps := settingsProblems(t, second(f.svc.RestoreField(f.ctx, f.project, c.ID, "videoUrl", 0))); len(ps) != 1 || ps[0].Setting != "showWhen" {
		t.Errorf("restore = %+v", ps)
	}
}

func second(_ schema.Component, err error) error { return err }

// US-R240: a restored field is the title again only if no other field became
// it in the meantime.
func TestRestoreField_TitleTaken(t *testing.T) {
	titled := func(name string, removed bool) schema.Field {
		return schema.Field{Name: name, Type: schema.TypeString, UseAsTitle: true, Removed: removed}
	}
	f := newFixture(t)
	taken := f.put("a", schema.KindContentType, titled("name", false), titled("old", true))
	free := f.put("b", schema.KindContentType, str("name"), titled("old", true))
	for c, want := range map[*schema.Component]bool{&taken: false, &free: true} {
		got, err := f.svc.RestoreField(f.ctx, f.project, c.ID, "old", 0)
		if err != nil {
			t.Fatal(err)
		}
		if last := got.Fields[len(got.Fields)-1]; last.Name != "old" || last.UseAsTitle != want {
			t.Errorf("%s: restored = %+v, want title %v", c.Name, last, want)
		}
	}
}

// A component that is both a document and part of one counts each document
// once, and its values wherever they are.
func TestUniversalComponentCountsBothWays(t *testing.T) {
	f := newFixture(t)
	band := f.put("band", schema.KindUniversal, str("name"))
	f.put("page", schema.KindContentType)
	f.doc("band", "a", `{"name":"A","with":[{"_type":"band","name":"B"}]}`)
	f.doc("page", "b", `{"body":[{"_type":"band","name":"C"}]}`)
	f.doc("page", "c", `{"name":"not a band"}`)
	if u, err := f.svc.Usage(f.ctx, f.project, band.ID); err != nil || u.Documents != 2 {
		t.Errorf("usage = %+v, %v; want 2 documents", u, err)
	}
	if p, err := f.svc.PreviewType(f.ctx, f.project, band.ID, "name", PreviewInput{To: text("name")}); err != nil || p.Values != 3 {
		t.Errorf("values = %+v, %v; want 3", p, err)
	}
}
