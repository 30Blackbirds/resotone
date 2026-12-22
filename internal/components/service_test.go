package components

import (
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

func settingsProblems(t *testing.T, err error) []schema.SettingProblem {
	t.Helper()
	var se *schema.SettingsError
	if !errors.As(err, &se) {
		t.Fatalf("err = %v, want *schema.SettingsError", err)
	}
	return se.Problems
}

func TestCreate(t *testing.T) {
	f := newFixture(t)
	c, err := f.svc.Create(f.ctx, f.project, "post", schema.KindContentType)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if c.ID == uuid.Nil || c.Name != "post" || c.Kind != schema.KindContentType || c.Version != 1 || c.Fields == nil || len(c.Fields) != 0 {
		t.Errorf("created = %+v", c)
	}
	if len(f.changed) != 1 || f.changed[0] != f.project {
		t.Errorf("Changed calls = %v, want one for the project", f.changed)
	}
	if got := f.get(c.ID); got.Name != "post" {
		t.Errorf("stored = %+v", got)
	}
}

func TestCreate_RefusesBadNames(t *testing.T) {
	for _, tc := range []struct {
		name string
		want error
	}{
		{"", schema.ErrNameRequired},
		{"1post", schema.ErrNameInvalid},
		{"has-dash", schema.ErrNameInvalid},
		{"schema", schema.ErrNameReserved},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			_, err := f.svc.Create(f.ctx, f.project, tc.name, schema.KindContentType)
			ps := settingsProblems(t, err)
			if len(ps) != 1 || ps[0].Setting != "name" || !strings.Contains(ps[0].Message, tc.want.Error()) {
				t.Errorf("problems = %+v, want one name problem saying %q", ps, tc.want)
			}
			if len(f.changed) != 0 {
				t.Errorf("Changed called on a refused create")
			}
			if all, _ := f.svc.List(f.ctx, f.project); len(all) != 0 {
				t.Errorf("stored %d components", len(all))
			}
		})
	}
}

func TestCreate_RefusesUnknownKind(t *testing.T) {
	f := newFixture(t)
	_, err := f.svc.Create(f.ctx, f.project, "post", schema.Kind("page"))
	ps := settingsProblems(t, err)
	if len(ps) != 1 || ps[0].Setting != "kind" {
		t.Errorf("problems = %+v", ps)
	}
}

// One name means one component: the service refuses a name any component of
// the project has, case ignored, across kinds (US-R210), even though the
// store would let a document kind and a nestable kind share it.
func TestCreate_NameTaken(t *testing.T) {
	for _, tc := range []struct {
		name     string
		existing schema.Kind
		kind     schema.Kind
	}{
		{"Post", schema.KindContentType, schema.KindContentType},
		{"POST", schema.KindContentType, schema.KindGlobal},
		{"post", schema.KindContentType, schema.KindNestable},
		{"post", schema.KindNestable, schema.KindUniversal},
	} {
		t.Run(string(tc.existing)+"_"+string(tc.kind), func(t *testing.T) {
			f := newFixture(t)
			f.put("post", tc.existing)
			if _, err := f.svc.Create(f.ctx, f.project, tc.name, tc.kind); !errors.Is(err, ErrNameTaken) {
				t.Fatalf("err = %v, want ErrNameTaken", err)
			}
			if len(f.changed) != 0 {
				t.Errorf("Changed called on a refused create")
			}
		})
	}
}

func TestCreate_OtherProjectDoesNotCount(t *testing.T) {
	f := newFixture(t)
	f.store.Put(uuid.New(), schema.Component{Name: "post", Kind: schema.KindContentType})
	if _, err := f.svc.Create(f.ctx, f.project, "post", schema.KindContentType); err != nil {
		t.Fatalf("Create: %v", err)
	}
}

func TestListAndGet(t *testing.T) {
	f := newFixture(t)
	f.put("zeta", schema.KindContentType)
	a := f.put("alpha", schema.KindNestable)
	f.put("mid", schema.KindGlobal)
	all, err := f.svc.List(f.ctx, f.project)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range all {
		names = append(names, c.Name)
	}
	if !reflect.DeepEqual(names, []string{"alpha", "mid", "zeta"}) {
		t.Errorf("List = %v, want sorted by name", names)
	}
	if got := f.get(a.ID); got.Name != "alpha" {
		t.Errorf("Get = %+v", got)
	}
	if _, err := f.svc.Get(f.ctx, f.project, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get unknown = %v, want ErrNotFound", err)
	}
}

func TestSetKind(t *testing.T) {
	f := newFixture(t)
	c := f.put("post", schema.KindContentType)
	if err := f.svc.SetKind(f.ctx, f.project, c.ID, schema.KindNestable); !errors.Is(err, ErrKindChange) {
		t.Fatalf("err = %v, want ErrKindChange", err)
	}
	if got := f.get(c.ID); got.Kind != schema.KindContentType {
		t.Errorf("kind = %s", got.Kind)
	}
}

func TestRename_DocumentType(t *testing.T) {
	f := newFixture(t)
	post := f.put("post", schema.KindContentType, str("title"))
	page := f.put("page", schema.KindContentType,
		schema.Field{Name: "related", Type: schema.TypeReference, Refs: []string{"post", "page"}},
		schema.Field{Name: "main", Type: schema.TypeReference, Ref: "post"},
		schema.Field{Name: "rows", Type: schema.TypeArray, Of: []schema.Field{{Name: "r", Type: schema.TypeReference, Ref: "post"}}},
		schema.Field{Name: "notes", Type: schema.TypeString},
	)
	untouched := f.put("other", schema.KindContentType, str("x"))
	d := f.published("post", "p1", `{"title":"Hello"}`)
	pd := f.doc("page", "home", `{"notes":"post"}`)

	got, err := f.svc.Rename(f.ctx, f.project, post.ID, "article", post.Version)
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if got.Name != "article" || got.Version != 2 {
		t.Errorf("renamed = %+v", got)
	}
	if typ := f.document(d.ID).Type; typ != "article" {
		t.Errorf("document type = %q, want article", typ)
	}
	if typ := f.document(pd.ID).Type; typ != "page" {
		t.Errorf("other document type = %q", typ)
	}
	f.assertBody(pd.ID, `{"notes":"post"}`)

	p := f.get(page.ID)
	if p.Version != 2 {
		t.Errorf("page version = %d, want 2 (its references changed)", p.Version)
	}
	if !reflect.DeepEqual(p.Fields[0].Refs, []string{"article", "page"}) {
		t.Errorf("refs = %v", p.Fields[0].Refs)
	}
	if p.Fields[1].Ref != "article" {
		t.Errorf("ref = %q", p.Fields[1].Ref)
	}
	if p.Fields[2].Of[0].Ref != "article" {
		t.Errorf("array element ref = %q", p.Fields[2].Of[0].Ref)
	}
	if o := f.get(untouched.ID); o.Version != 1 {
		t.Errorf("a component that does not name post was updated: %+v", o)
	}
	if len(f.changed) != 1 {
		t.Errorf("Changed calls = %d, want 1", len(f.changed))
	}
}

func TestRename_Nestable(t *testing.T) {
	f := newFixture(t)
	hero := f.put("hero", schema.KindNestable, str("text"))
	page := f.put("page", schema.KindContentType,
		schema.Field{Name: "blocks", Type: schema.TypeBlocks, Allow: []string{"hero", "quote"}},
		schema.Field{Name: "top", Type: schema.TypeComponent, Component: "hero"},
		schema.Field{Name: "ref", Type: schema.TypeReference, Ref: "hero"},
	)
	f.put("quote", schema.KindNestable, str("q"))
	body := `{"_type":"hero","blocks":[{"_type":"hero","text":"a"},{"_type":"quote","q":"b"}],"top":{"_type":"hero","text":"c"}}`
	d := f.published("page", "home", body)

	if _, err := f.svc.Rename(f.ctx, f.project, hero.ID, "banner", 0); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	// The root object is the document itself, never a nested copy.
	f.assertBody(d.ID, `{"_type":"hero","blocks":[{"_type":"banner","text":"a"},{"_type":"quote","q":"b"}],"top":{"_type":"banner","text":"c"}}`)
	if typ := f.document(d.ID).Type; typ != "page" {
		t.Errorf("document type = %q", typ)
	}
	p := f.get(page.ID)
	if !reflect.DeepEqual(p.Fields[0].Allow, []string{"banner", "quote"}) || p.Fields[1].Component != "banner" {
		t.Errorf("page fields = %+v", p.Fields)
	}
	// A reference names a content type; a nestable's rename leaves it.
	if p.Fields[2].Ref != "hero" {
		t.Errorf("reference followed a nestable rename: %q", p.Fields[2].Ref)
	}
}

// A nestable that can hold itself (a section of sections) names itself in its
// own fields; the rename must follow there too.
func TestRename_SelfReference(t *testing.T) {
	f := newFixture(t)
	sec := f.put("section", schema.KindNestable, schema.Field{Name: "children", Type: schema.TypeBlocks, Allow: []string{"section"}})
	got, err := f.svc.Rename(f.ctx, f.project, sec.ID, "group", 0)
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if !reflect.DeepEqual(got.Fields[0].Allow, []string{"group"}) {
		t.Errorf("own allow = %v, want [group]", got.Fields[0].Allow)
	}
	if err := schema.CheckComponent([]schema.Component{got}, got); err != nil {
		t.Errorf("renamed component no longer checks: %v", err)
	}
}

func TestRename_Universal(t *testing.T) {
	f := newFixture(t)
	card := f.put("card", schema.KindUniversal, str("t"))
	page := f.put("page", schema.KindContentType,
		schema.Field{Name: "blocks", Type: schema.TypeBlocks, Allow: []string{"card"}},
		schema.Field{Name: "ref", Type: schema.TypeReference, Ref: "card"},
	)
	cd := f.doc("card", "c1", `{"t":"x"}`)
	pd := f.doc("page", "p1", `{"blocks":[{"_type":"card","t":"y"}]}`)
	if _, err := f.svc.Rename(f.ctx, f.project, card.ID, "tile", 1); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if typ := f.document(cd.ID).Type; typ != "tile" {
		t.Errorf("card document type = %q", typ)
	}
	f.assertBody(pd.ID, `{"blocks":[{"_type":"tile","t":"y"}]}`)
	p := f.get(page.ID)
	if p.Fields[0].Allow[0] != "tile" || p.Fields[1].Ref != "tile" {
		t.Errorf("page fields = %+v", p.Fields)
	}
}

func TestRename_Refusals(t *testing.T) {
	f := newFixture(t)
	post := f.put("post", schema.KindContentType)
	f.put("hero", schema.KindNestable)

	if _, err := f.svc.Rename(f.ctx, f.project, post.ID, "article", 7); !errors.Is(err, ErrStale) {
		t.Errorf("stale: %v", err)
	}
	if _, err := f.svc.Rename(f.ctx, f.project, post.ID, "HERO", 1); !errors.Is(err, ErrNameTaken) {
		t.Errorf("taken: %v", err)
	}
	if _, err := f.svc.Rename(f.ctx, f.project, uuid.New(), "x", 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown: %v", err)
	}
	for _, bad := range []string{"", "9x", "preview"} {
		ps := settingsProblems(t, func() error { _, err := f.svc.Rename(f.ctx, f.project, post.ID, bad, 1); return err }())
		if len(ps) != 1 || ps[0].Setting != "name" {
			t.Errorf("%q: problems = %+v", bad, ps)
		}
	}
	if got := f.get(post.ID); got.Name != "post" || got.Version != 1 {
		t.Errorf("after refusals = %+v", got)
	}
	if len(f.changed) != 0 {
		t.Errorf("Changed called %d times on refusals", len(f.changed))
	}
}

func TestRename_SameNameIsNoChange(t *testing.T) {
	f := newFixture(t)
	post := f.put("post", schema.KindContentType)
	got, err := f.svc.Rename(f.ctx, f.project, post.ID, "post", 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 1 || got.Name != "post" {
		t.Errorf("got %+v, want the component unchanged", got)
	}
}

// A case-only rename is allowed: the only component with that name is itself.
func TestRename_CaseOnly(t *testing.T) {
	f := newFixture(t)
	post := f.put("post", schema.KindContentType)
	got, err := f.svc.Rename(f.ctx, f.project, post.ID, "Post", 1)
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if got.Name != "Post" {
		t.Errorf("name = %q", got.Name)
	}
}

func TestUsageAndDelete(t *testing.T) {
	f := newFixture(t)
	post := f.put("post", schema.KindContentType)
	hero := f.put("hero", schema.KindNestable, str("t"))
	quote := f.put("quote", schema.KindNestable)
	lonely := f.put("lonely", schema.KindNestable)
	ghost := f.put("ghost", schema.KindNestable)
	f.put("page", schema.KindContentType,
		schema.Field{Name: "blocks", Type: schema.TypeBlocks, Allow: []string{"hero"}},
		schema.Field{Name: "rel", Type: schema.TypeReference, Refs: []string{"post"}},
		schema.Field{Name: "old", Type: schema.TypeBlocks, Allow: []string{"ghost"}, Removed: true},
	)
	f.put("list", schema.KindContentType,
		schema.Field{Name: "rows", Type: schema.TypeArray, Of: []schema.Field{{Name: "h", Type: schema.TypeComponent, Component: "hero"}}},
	)
	// Two posts, one published (its history must not count twice) and one
	// in the bin, which still counts.
	f.published("post", "a", `{}`)
	binned := f.doc("post", "b", `{}`)
	if _, err := f.docs.SoftDelete(f.ctx, f.project, binned.ID); err != nil {
		t.Fatal(err)
	}
	f.published("page", "home", `{"blocks":[{"_type":"quote"},{"_type":"quote"}]}`)

	for _, tc := range []struct {
		c    schema.Component
		want Usage
	}{
		{post, Usage{Fields: []string{"page.rel"}, Documents: 2}},
		{hero, Usage{Fields: []string{"list.rows", "page.blocks"}, Documents: 0}},
		{quote, Usage{Fields: []string{}, Documents: 1}},
		{lonely, Usage{Fields: []string{}, Unused: true}},
		{ghost, Usage{Fields: []string{}, Unused: true}}, // a removed field does not count
	} {
		u, err := f.svc.Usage(f.ctx, f.project, tc.c.ID)
		if err != nil {
			t.Fatalf("Usage(%s): %v", tc.c.Name, err)
		}
		if !reflect.DeepEqual(u, tc.want) {
			t.Errorf("Usage(%s) = %+v, want %+v", tc.c.Name, u, tc.want)
		}
		err = f.svc.Delete(f.ctx, f.project, tc.c.ID)
		if tc.want.Unused {
			if err != nil {
				t.Errorf("Delete(%s): %v", tc.c.Name, err)
			}
			if _, gerr := f.svc.Get(f.ctx, f.project, tc.c.ID); !errors.Is(gerr, ErrNotFound) {
				t.Errorf("%s still stored after delete", tc.c.Name)
			}
			continue
		}
		var inUse *InUseError
		if !errors.As(err, &inUse) {
			t.Fatalf("Delete(%s) = %v, want *InUseError", tc.c.Name, err)
		}
		if !reflect.DeepEqual(inUse.Usage, tc.want) {
			t.Errorf("InUseError usage = %+v", inUse.Usage)
		}
		want := "components: the component is used by " + strconv.Itoa(tc.want.Documents) + " document(s) and " + strconv.Itoa(len(tc.want.Fields)) + " field(s)"
		if inUse.Error() != want {
			t.Errorf("Error() = %q, want %q", inUse.Error(), want)
		}
		f.get(tc.c.ID) // still there
	}
	// Two deletes succeeded, nothing else changed the project.
	if len(f.changed) != 2 {
		t.Errorf("Changed calls = %d, want 2", len(f.changed))
	}
	if _, err := f.svc.Usage(f.ctx, f.project, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Errorf("Usage unknown: %v", err)
	}
	if err := f.svc.Delete(f.ctx, f.project, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Errorf("Delete unknown: %v", err)
	}
}

func TestEnsure(t *testing.T) {
	f := newFixture(t)
	existing := f.put("post", schema.KindContentType, str("title"))
	want := []schema.Component{
		{Name: "post", Kind: schema.KindContentType, Fields: []schema.Field{str("other")}},
		{Name: "post", Kind: schema.KindNestable, Fields: []schema.Field{}},
		{Name: "page", Kind: schema.KindContentType, Fields: []schema.Field{}},
	}
	n, err := Ensure(f.ctx, f.store, f.project, want)
	if err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if n != 2 {
		t.Errorf("added %d, want 2", n)
	}
	got := f.get(existing.ID)
	if got.Version != 1 || got.Fields[0].Name != "title" {
		t.Errorf("existing component changed: %+v", got)
	}
	all, _ := f.svc.List(f.ctx, f.project)
	if len(all) != 3 {
		t.Errorf("components = %d, want 3", len(all))
	}
	if n, err := Ensure(f.ctx, f.store, f.project, want); err != nil || n != 0 {
		t.Errorf("second Ensure = %d, %v, want 0, nil", n, err)
	}
}

func TestEnsure_InsertRefusedRollsBack(t *testing.T) {
	f := newFixture(t)
	f.put("post", schema.KindContentType)
	_, err := Ensure(f.ctx, f.store, f.project, []schema.Component{
		{Name: "page", Kind: schema.KindContentType},
		{Name: "POST", Kind: schema.KindGlobal}, // same group, other case
	})
	if !errors.Is(err, ErrNameTaken) {
		t.Fatalf("err = %v, want ErrNameTaken", err)
	}
	if all, _ := f.svc.List(f.ctx, f.project); len(all) != 1 {
		t.Errorf("components = %d, want 1 (nothing kept)", len(all))
	}
}

// Unpublished changes of a published page follow a rename too: otherwise
// publishing them would bring the old name back.
func TestRename_ReachesDrafts(t *testing.T) {
	f := newFixture(t)
	hero := f.put("hero", schema.KindNestable, str("text"))
	f.put("page", schema.KindContentType,
		schema.Field{Name: "blocks", Type: schema.TypeBlocks, Allow: []string{"hero"}},
	)
	d := f.published("page", "home", `{"blocks":[]}`)
	edited := json.RawMessage(`{"blocks":[{"_type":"hero","text":"a"}]}`)
	if _, err := f.docs.SaveDraft(f.ctx, f.project, d.ID, content.DraftInput{Body: &edited}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Rename(f.ctx, f.project, hero.ID, "banner", 0); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	dr, err := f.docs.Draft(f.ctx, f.project, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "draft body", dr.Body, `{"blocks":[{"_type":"banner","text":"a"}]}`)
}

// A body that is not JSON holds nothing to rename and is left as it is; one
// the rename does not touch is not written back.
func TestRewriteLeavesWhatItCannotRead(t *testing.T) {
	if b, changed, err := rewrite(json.RawMessage(`not json`), func(any) bool { return true }); b != nil || changed || err != nil {
		t.Errorf("not JSON = %s, %v, %v", b, changed, err)
	}
	if b, changed, err := rewrite(json.RawMessage(`{"a":1}`), func(any) bool { return false }); b != nil || changed || err != nil {
		t.Errorf("untouched = %s, %v, %v", b, changed, err)
	}
}

// Renaming a global moves its one document to the new type and to the slug
// the new name gives it, so the site finds it under the new name only.
func TestRename_GlobalMovesItsDocument(t *testing.T) {
	f := newFixture(t)
	nav := f.put("Header", schema.KindGlobal, schema.NewNavigation("Header").Fields...)
	d := f.published("Header", schema.SingletonSlug("Header"), `{"items":[]}`)

	if _, err := f.svc.Rename(f.ctx, f.project, nav.ID, "Top", nav.Version); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	got := f.document(d.ID)
	if got.Type != "Top" || got.Slug != schema.SingletonSlug("Top") {
		t.Errorf("document = %s %s, want Top %s", got.Type, got.Slug, schema.SingletonSlug("Top"))
	}
}
