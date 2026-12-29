package components

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
)

func number(name string) schema.Field { return schema.Field{Name: name, Type: schema.TypeNumber} }

func translatedText(name string) schema.Field {
	return schema.Field{Name: name, Type: schema.TypeString, I18n: true}
}

func one(name, component string) schema.Field {
	return schema.Field{Name: name, Type: schema.TypeComponent, Component: component}
}

func asked(t *testing.T, err error) *ConfirmError {
	t.Helper()
	var ce *ConfirmError
	if !errors.As(err, &ce) {
		t.Fatalf("err = %v, want *ConfirmError", err)
	}
	return ce
}

func filledBy(t *testing.T, err error) []Filled {
	t.Helper()
	var fe *FilledError
	if !errors.As(err, &fe) {
		t.Fatalf("err = %v, want *FilledError", err)
	}
	return fe.Fields
}

func danishFirst(context.Context, uuid.UUID) ([]string, error) { return []string{"da", "en"}, nil }

// US-R219: what fits is converted and the rest is removed, live, in a draft
// and in the bin, once exactly that is confirmed. History keeps its values, and
// a version from it is converted when it is restored.
func TestTypeChangeAsksThenConverts(t *testing.T) {
	f := newFixture(t)
	album := f.put("album", schema.KindContentType, str("year"))
	live := f.published("album", "live", `{"year":"1991"}`)
	f.edit(live.ID, `{"year":"in spring"}`)
	odd := f.published("album", "odd", `{"year":"ca. 1977"}`)
	same := f.published("album", "same", `{"year":"unknown"}`)
	f.edit(same.ID, `{"year":"unknown","other":1}`)
	empty := f.doc("album", "empty", `{"year":""}`)
	binned := f.doc("album", "binned", `{"year":"1984"}`)
	if _, err := f.docs.SoftDelete(f.ctx, f.project, binned.ID); err != nil {
		t.Fatal(err)
	}
	in := FieldInput{Field: number("year")}

	got := asked(t, f.saveFields(album.ID, in))
	p := got.Preview
	if p.Values != 5 || p.Convert != 2 || p.Lost != 3 || p.Live != 2 || p.Dropped.Documents != 3 || got.Field != "year" {
		t.Fatalf("report = %+v", p)
	}
	var rows []string
	for _, r := range p.Dropped.First {
		rows = append(rows, fmt.Sprintf("%s %s %q live=%t draft=%t", r.Title, r.Path, r.Lost[0].Text, r.Published, r.Draft))
	}
	want := []string{
		`odd year "ca. 1977" live=true draft=false`, `same year "unknown" live=true draft=true`, `live year "in spring" live=false draft=true`,
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %q, want %q", rows, want)
	}
	assertJSON(t, "refused", f.document(live.ID).Body, `{"year":"1991"}`)
	if f.get(album.ID).Version != 1 || len(f.changed) != 0 {
		t.Error("the component changed without a confirmation")
	}
	if msg := got.Error(); !strings.Contains(msg, "year: 3 of 5") {
		t.Errorf("message = %s", msg)
	}

	in.ConfirmDropped = p.Dropped.Confirm
	if err := f.saveFields(album.ID, in); err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "live", f.document(live.ID).Body, `{"year":1991}`)
	assertJSON(t, "draft", f.draftOf(live.ID), `{}`)
	assertJSON(t, "odd", f.document(odd.ID).Body, `{}`)
	assertJSON(t, "same", f.draftOf(same.ID), `{"other":1}`)
	assertJSON(t, "empty", f.document(empty.ID).Body, `{}`)
	back, err := f.docs.Restore(f.ctx, f.project, binned.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "from the bin", back.Body, `{"year":1984}`)

	versions := versionsOf(f.ctx, t, f.docs, f.project, odd.ID)
	assertJSON(t, "history", versions[0].Body, `{"year":"ca. 1977"}`)
	reg := schema.WithRegistry(f.ctx, schema.Build([]schema.Component{f.get(album.ID)}))
	for id, want := range map[uuid.UUID]string{live.ID: `{"year":1991}`, odd.ID: `{}`} {
		all := versionsOf(f.ctx, t, f.docs, f.project, id) // the newest first
		first := all[len(all)-1].Version
		if _, err := f.docs.RestoreVersion(reg, f.project, id, first, nil); err != nil {
			t.Fatal(err)
		}
		assertJSON(t, "restored", f.draftOf(id), want)
	}
}

// The confirmation is for one report: every difference in what would go asks
// again, and what does not differ does not.
func TestConfirmationIsForExactlyThat(t *testing.T) {
	setup := func(t *testing.T) (*fixture, schema.Component, content.Document, FieldInput) {
		f := newFixture(t)
		album := f.put("album", schema.KindContentType, str("year"))
		d := f.published("album", "odd", `{"year":"ca. 1977"}`)
		f.doc("album", "fits", `{"year":"1991"}`)
		in := FieldInput{Field: number("year")}
		in.ConfirmDropped = asked(t, f.saveFields(album.ID, in)).Preview.Dropped.Confirm
		return f, album, d, in
	}
	for name, change := range map[string]func(f *fixture, d content.Document){
		"another value":     func(f *fixture, d content.Document) { f.edit(d.ID, `{"year":"ca. 1978"}`) },
		"one more document": func(f *fixture, _ content.Document) { f.doc("album", "new", `{"year":"soon"}`) },
		"one fewer": func(f *fixture, d content.Document) {
			raw := json.RawMessage(`{"year":"1977"}`)
			if _, err := f.docs.Update(f.ctx, f.project, d.ID, content.UpdateInput{Body: &raw}); err != nil {
				f.t.Fatal(err)
			}
			f.doc("album", "other", `{"year":"soon"}`)
		},
		"it is no longer live": func(f *fixture, d content.Document) {
			if _, err := f.docs.Unpublish(f.ctx, f.project, d.ID); err != nil {
				f.t.Fatal(err)
			}
		},
		"it went to the bin": func(f *fixture, d content.Document) {
			if _, err := f.docs.SoftDelete(f.ctx, f.project, d.ID); err != nil {
				f.t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			f, album, d, in := setup(t)
			change(f, d)
			before := in.ConfirmDropped
			again := asked(t, f.saveFields(album.ID, in)).Preview.Dropped
			if again.Confirm == before {
				t.Error("the same confirmation for something else")
			}
			if f.get(album.ID).Version != 1 {
				t.Error("saved")
			}
			in.ConfirmDropped = again.Confirm
			if err := f.saveFields(album.ID, in); err != nil {
				t.Errorf("confirmed anew: %v", err)
			}
		})
	}
	t.Run("another type", func(t *testing.T) {
		f, album, _, in := setup(t)
		in.Field = schema.Field{Name: "year", Type: schema.TypeDate}
		if again := asked(t, f.saveFields(album.ID, in)); again.Field != "year" {
			t.Errorf("asked about %q", again.Field)
		}
	})
	t.Run("a page whose value fits", func(t *testing.T) {
		f, album, _, in := setup(t)
		f.doc("album", "new", `{"year":"2001"}`)
		if err := f.saveFields(album.ID, in); err != nil {
			t.Errorf("asked again for nothing: %v", err)
		}
	})
	t.Run("another field than the one confirmed", func(t *testing.T) {
		f := newFixture(t)
		album := f.put("album", schema.KindContentType, str("a"), str("b"))
		f.doc("album", "x", `{"a":"one","b":"two"}`)
		a, b := FieldInput{Field: number("a")}, FieldInput{Field: number("b")}
		a.ConfirmDropped = asked(t, f.saveFields(album.ID, a, b)).Preview.Dropped.Confirm
		b.ConfirmDropped = a.ConfirmDropped
		second := asked(t, f.saveFields(album.ID, a, b))
		if second.Field != "b" {
			t.Fatalf("asked for %s", second.Field)
		}
		b.ConfirmDropped = second.Preview.Dropped.Confirm
		if err := f.saveFields(album.ID, a, b); err != nil {
			t.Error(err)
		}
	})
}

// The report and the save are one piece of code. For every pair of types the
// numbers of the report are what the save then does.
func TestPreviewAndSaveAgreeOnEveryPair(t *testing.T) {
	fields := map[schema.FieldType]schema.Field{}
	for _, info := range schema.FieldTypes {
		if info.Offered {
			fields[info.Type] = schema.Field{Name: "v", Type: info.Type}
		}
	}
	set := func(typ schema.FieldType, change func(*schema.Field)) { f := fields[typ]; change(&f); fields[typ] = f }
	set(schema.TypeEnum, func(f *schema.Field) { f.Options = []string{"rock", "1991"} })
	set(schema.TypeReference, func(f *schema.Field) { f.Ref = "album" })
	set(schema.TypeBlocks, func(f *schema.Field) { f.Allow = []string{"stage"} })
	set(schema.TypeComponent, func(f *schema.Field) { f.Component = "stage" })
	several := fields[schema.TypeEnum]
	several.Multiple = true
	values := []string{
		`"1991"`, `"rock"`, `"1991-08-12"`, `"https://example.com"`, `1991`, `true`, `["rock","1991"]`, `{"kind":"url","target":"https://example.com"}`,
		`[{"_type":"stage","_key":"a"},{"_type":"stage","_key":"b"}]`, `{"_type":"stage"}`,
	}
	for from, was := range fields {
		for to, now := range fields {
			for _, now := range []schema.Field{now, several} {
				if from == to && !now.Multiple || now.Multiple && to != schema.TypeEnum {
					continue
				}
				t.Run(fmt.Sprintf("%s to %s several=%t", from, to, now.Multiple), func(t *testing.T) {
					f := newFixture(t)
					f.put("stage", schema.KindNestable)
					album := f.put("album", schema.KindContentType, was)
					for i, v := range values {
						f.doc("album", fmt.Sprintf("d%d", i), `{"v":`+v+`}`)
					}
					p, err := f.svc.PreviewType(f.ctx, f.project, album.ID, "v", PreviewInput{To: now})
					if err != nil {
						t.Fatal(err)
					}
					in := FieldInput{Field: now}
					err = f.saveFields(album.ID, in)
					if p.Lost > 0 {
						ce := asked(t, err)
						if !reflect.DeepEqual(ce.Preview, p) {
							t.Fatalf("the save says %+v, the preview %+v", ce.Preview, p)
						}
						in.ConfirmDropped = p.Dropped.Confirm
						err = f.saveFields(album.ID, in)
					}
					var fe *FilledError
					if errors.As(err, &fe) {
						in.ConfirmFilled = fe.Fields[0].Confirm
						err = f.saveFields(album.ID, in)
					}
					if err != nil {
						t.Fatal(err)
					}
					after, err := f.svc.PreviewType(f.ctx, f.project, album.ID, "v", PreviewInput{To: now})
					if err != nil || after.Lost != 0 {
						t.Errorf("after the save %+v, %v; want nothing left to lose", after, err)
					}
					if to != schema.TypeComponent && after.Values < p.Convert {
						t.Errorf("%d values are left, the report said %d fit", after.Values, p.Convert)
					}
				})
			}
		}
	}
}

// US-R220, D2: one value for all languages.
func TestTranslatedOff(t *testing.T) {
	f := newFixture(t)
	f.svc.Languages = danishFirst
	album := f.put("album", schema.KindContentType, translatedText("title"))
	a, b := testfake.Album(0).Title, testfake.Album(1).Title
	both := f.published("album", "both", `{"title":{"da":"`+a+`","en":"`+b+`"}}`)
	english := f.published("album", "english", `{"title":{"da":"","en":"`+b+`"}}`)
	draft := f.doc("album", "draft", `{"title":{"en":"x","da":"y"}}`)
	f.doc("album", "danish", `{"title":{"da":"z"}}`)
	in := FieldInput{Field: str("title")}

	p := asked(t, f.saveFields(album.ID, in)).Preview
	if p.Values != 4 || p.Convert != 2 || p.Lost != 2 || p.Live != 1 {
		t.Fatalf("report = %+v", p)
	}
	da, en := p.Languages[0], p.Languages[1]
	if da.Locale != "da" || da.Kept != 3 || da.Lost != 0 || en.Locale != "en" || en.Kept != 1 || en.Lost != 2 || en.Live != 1 || en.First.DocumentID != english.ID {
		t.Errorf("languages = %+v, %+v", da, en)
	}
	if r := p.Dropped.First[0]; r.DocumentID != both.ID || r.Kept[0] != (schema.Part{Kind: "text", Locale: "da", Text: a}) || r.Lost[0] != (schema.Part{Kind: "text", Locale: "en", Text: b}) {
		t.Errorf("row = %+v", r)
	}
	in.ConfirmDropped = p.Dropped.Confirm
	if err := f.saveFields(album.ID, in); err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "both", f.document(both.ID).Body, `{"title":"`+a+`"}`)
	assertJSON(t, "english", f.document(english.ID).Body, `{"title":"`+b+`"}`)
	assertJSON(t, "draft", f.document(draft.ID).Body, `{"title":"y"}`)

	// On again: nothing is asked, the value is the main language's.
	if err := f.saveFields(album.ID, FieldInput{Field: translatedText("title")}); err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "on", f.document(english.ID).Body, `{"title":{"da":"`+b+`"}}`)
}

// A conversion reaches every place a rename does: components in components, a
// list, a navigation, and the settings of the site; and a document of a
// component that can be both.
func TestTypeChangeReachesNestedPlaces(t *testing.T) {
	blocks := schema.Field{Name: "inner", Type: schema.TypeBlocks, Allow: []string{"stage"}}
	stage := func(inner string) string { return `{"_type":"stage","size":"3","inner":[` + inner + `]}` }
	after := func(inner string) string { return `{"_type":"stage","capacity":3,"inner":[` + inner + `]}` }
	places := map[string]string{
		"page": `{"size":"kept","sections":[%s],"lead":%s}`,
		"site": `{"footer":%s,"list":[{"in":%s}]}`,
		"menu": `{"items":[{"label":"x","children":[%s]}],"more":%s}`,
	}
	f := newFixture(t)
	f.put("page", schema.KindContentType)
	f.put("site", schema.KindGlobal)
	f.put("menu", schema.KindGlobal)
	c := f.put("stage", schema.KindUniversal, str("size"), blocks)
	ids := map[string]uuid.UUID{}
	for typ, body := range places {
		ids[typ] = f.published(typ, typ, fmt.Sprintf(body, stage(stage("")), stage(""))).ID
	}
	own := f.doc("stage", "own", `{"size":"3","inner":[`+stage("")+`]}`)
	if err := f.saveFields(c.ID, FieldInput{Field: number("capacity"), RenamedFrom: "size"}, FieldInput{Field: blocks}); err != nil {
		t.Fatal(err)
	}
	for typ, body := range places {
		assertJSON(t, typ, f.document(ids[typ]).Body, fmt.Sprintf(body, after(after("")), after("")))
		// History follows the name and keeps the value.
		history := strings.ReplaceAll(fmt.Sprintf(body, stage(stage("")), stage("")), `"stage","size"`, `"stage","capacity"`)
		assertJSON(t, typ+" history", versionsOf(f.ctx, t, f.docs, f.project, ids[typ])[0].Body, history)
	}
	assertJSON(t, "own", f.document(own.ID).Body, `{"capacity":3,"inner":[`+after("")+`]}`)
}

// Two fields can swap names and types in one save.
func TestTypeChangeWithSwappedNames(t *testing.T) {
	f := newFixture(t)
	c := f.put("album", schema.KindContentType, str("a"), number("b"))
	d := f.doc("album", "x", `{"a":"1","b":2}`)
	err := f.saveFields(c.ID, FieldInput{Field: str("a"), RenamedFrom: "b"}, FieldInput{Field: number("b"), RenamedFrom: "a"})
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "swapped", f.document(d.ID).Body, `{"a":"2","b":1}`)
}

// A rich text an older version stored as HTML is converted from what it reads
// as, not dropped for its form.
func TestTypeChangeReadsOlderRichText(t *testing.T) {
	f := newFixture(t)
	c := f.put("album", schema.KindContentType, schema.Field{Name: "text", Type: schema.TypeRichText})
	d := f.doc("album", "x", `{"text":"<p>first</p><p>second</p>"}`)
	if err := f.saveFields(c.ID, FieldInput{Field: text("text")}); err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "text", f.document(d.ID).Body, `{"text":"first\nsecond"}`)
}

// A day gets 00:00 on the project's clock, or on that of the person who saves
// when the project has none, and the report names the clock.
func TestIncludeTimeUsesTheProjectsClock(t *testing.T) {
	moment := schema.Field{Name: "out", Type: schema.TypeDate, IncludeTime: true}
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		own          *time.Location
		person       string
		stored, zone string
	}{
		"the project's":        {tokyo, "Europe/Copenhagen", "2026-06-30T15:00:00Z", "Asia/Tokyo"},
		"the person's":         {nil, "Europe/Copenhagen", "2026-06-30T22:00:00Z", "Europe/Copenhagen"},
		"neither, so UTC's is": {nil, "", "2026-07-01T00:00:00Z", "UTC"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.svc.Zone = func(context.Context, uuid.UUID) (*time.Location, error) { return tc.own, nil }
			c := f.put("concert", schema.KindContentType, schema.Field{Name: "out", Type: schema.TypeDate})
			d := f.doc("concert", "x", `{"out":"2026-07-01"}`)
			p, err := f.svc.PreviewType(f.ctx, f.project, c.ID, "out", PreviewInput{To: moment, TimeZone: tc.person})
			if err != nil || p.TimeZone != tc.zone || p.Convert != 1 {
				t.Fatalf("preview = %+v, %v", p, err)
			}
			if _, err := f.svc.Save(f.ctx, f.project, c.ID, SaveInput{Version: 1, Fields: inputs(moment), TimeZone: tc.person}); err != nil {
				t.Fatal(err)
			}
			assertJSON(t, "with a time", f.document(d.ID).Body, `{"out":"`+tc.stored+`"}`)

			_, err = f.svc.Save(f.ctx, f.project, c.ID, SaveInput{Version: 2, Fields: inputs(schema.Field{Name: "out", Type: schema.TypeDate}), TimeZone: tc.person})
			ce := asked(t, err)
			if ce.Preview.TimeZone != tc.zone || ce.Preview.Dropped.First[0].Kept[0].Text != "2026-07-01" || ce.Preview.Dropped.First[0].Lost[0].Text != "00:00" {
				t.Errorf("off = %+v", ce.Preview)
			}
		})
	}
	f := newFixture(t)
	c := f.put("concert", schema.KindContentType, str("x"))
	var se *schema.SettingsError
	if _, err := f.svc.Save(f.ctx, f.project, c.ID, SaveInput{Version: 1, Fields: inputs(str("x")), TimeZone: "Local"}); !errors.As(err, &se) {
		t.Errorf("a zone that is none: %v", err)
	}
	if _, err := f.svc.PreviewType(f.ctx, f.project, c.ID, "x", PreviewInput{To: str("x"), TimeZone: "nope"}); !errors.As(err, &se) {
		t.Errorf("a zone that is none, in a preview: %v", err)
	}
}

// Text becomes a choice from a list only when the list has it.
func TestTextToAChoiceFromAList(t *testing.T) {
	f := newFixture(t)
	f.svc.Lists = fixedLists{"genres": {"rock"}}
	c := f.put("album", schema.KindContentType, str("genre"))
	f.doc("album", "a", `{"genre":"rock"}`)
	f.doc("album", "b", `{"genre":"polka"}`)
	to := schema.Field{Name: "genre", Type: schema.TypeEnum, List: "genres"}
	p, err := f.svc.PreviewType(f.ctx, f.project, c.ID, "genre", PreviewInput{To: to})
	if err != nil || p.Convert != 1 || p.Lost != 1 {
		t.Fatalf("preview = %+v, %v", p, err)
	}
	if ce := asked(t, f.saveFields(c.ID, FieldInput{Field: to})); ce.Preview.Dropped.Confirm != p.Dropped.Confirm {
		t.Error("the save and the preview disagree")
	}
}

type fixedLists map[string][]string

func (l fixedLists) AllEntries(_ context.Context, _ uuid.UUID, list string) ([]lists.Entry, error) {
	var out []lists.Entry
	for _, v := range l[list] {
		out = append(out, lists.Entry{Value: v})
	}
	return out, nil
}

// US-R233, D3: a new Component field is written with its defaults into every
// document that is there, once the save confirms which.
func TestNewComponentFieldFillsDocuments(t *testing.T) {
	f := newFixture(t)
	f.svc.Languages = danishFirst
	f.put("seo", schema.KindNestable,
		schema.Field{Name: "index", Type: schema.TypeBoolean, Default: json.RawMessage(`true`)},
		schema.Field{Name: "description", Type: schema.TypeString, Required: true},
		one("card", "card"))
	f.put("card", schema.KindNestable, schema.Field{Name: "size", Type: schema.TypeString, Default: json.RawMessage(`"large"`)})
	page := f.put("page", schema.KindContentType, str("title"))
	live := f.published("page", "live", `{"title":"a"}`)
	f.edit(live.ID, `{"title":"b"}`)
	draft := f.doc("page", "draft", `{}`)
	binned := f.published("page", "binned", `{}`)
	if _, err := f.docs.SoftDelete(f.ctx, f.project, binned.ID); err != nil {
		t.Fatal(err)
	}
	other := f.doc("other", "other", `{}`)
	in := []FieldInput{{Field: str("title")}, {Field: one("seo", "seo")}}

	got := filledBy(t, f.saveFields(page.ID, in...))
	if len(got) != 1 || got[0].Field != "seo" || got[0].Component != "seo" || got[0].Documents != 3 || got[0].Live != 1 || got[0].Places != 3 {
		t.Fatalf("report = %+v", got)
	}
	if len(got[0].Missing) != 1 || got[0].Missing[0].Field != "description" {
		t.Errorf("missing = %+v", got[0].Missing)
	}
	assertJSON(t, "refused", f.document(live.ID).Body, `{"title":"a"}`)

	// A document since: it is told anew.
	f.doc("page", "new", `{}`)
	in[1].ConfirmFilled = got[0].Confirm
	again := filledBy(t, f.saveFields(page.ID, in...))
	if again[0].Documents != 4 || again[0].Confirm == got[0].Confirm {
		t.Fatalf("after another document: %+v", again)
	}
	in[1].ConfirmFilled = again[0].Confirm
	if err := f.saveFields(page.ID, in...); err != nil {
		t.Fatal(err)
	}
	seo := `{"_type":"seo","index":true,"card":{"_type":"card","size":"large"}}`
	assertJSON(t, "live", f.document(live.ID).Body, `{"title":"a","seo":`+seo+`}`)
	assertJSON(t, "draft of it", f.draftOf(live.ID), `{"title":"b","seo":`+seo+`}`)
	assertJSON(t, "draft", f.document(draft.ID).Body, `{"seo":`+seo+`}`)
	back, err := f.docs.Restore(f.ctx, f.project, binned.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "from the bin", back.Body, `{"seo":`+seo+`}`)
	assertJSON(t, "another type", f.document(other.ID).Body, `{}`)
	assertJSON(t, "history", versionsOf(f.ctx, t, f.docs, f.project, live.ID)[0].Body, `{"title":"b"}`)

	// Nothing is asked of a save that gives nobody anything.
	in[1].ConfirmFilled = ""
	if err := f.saveFields(page.ID, in...); err != nil {
		t.Errorf("saved again: %v", err)
	}
}

// A Component field from before is filled the next time its component is saved,
// wherever the component is, and one that would hold itself is not.
func TestComponentFieldFromBefore(t *testing.T) {
	f := newFixture(t)
	f.put("card", schema.KindNestable)
	stage := f.put("stage", schema.KindNestable, str("name"), one("card", "card"), one("next", "stage"))
	d := f.published("page", "x", `{"card":"not ours","a":[{"_type":"stage"},{"_type":"stage","card":{"_type":"card","_key":"k"}}],"nav":{"items":[{"in":{"_type":"stage"}}]}}`)
	in := []FieldInput{{Field: text("name")}, {Field: one("card", "card")}, {Field: one("next", "stage")}}
	got := filledBy(t, f.saveFields(stage.ID, in...))
	if len(got) != 1 || got[0].Field != "card" || got[0].Documents != 1 || got[0].Live != 1 || got[0].Places != 2 {
		t.Fatalf("report = %+v", got)
	}
	in[1].ConfirmFilled = got[0].Confirm
	if err := f.saveFields(stage.ID, in...); err != nil {
		t.Fatal(err)
	}
	full := `{"_type":"stage","card":{"_type":"card"}}`
	assertJSON(t, "filled", f.document(d.ID).Body, `{"card":"not ours","a":[`+full+`,{"_type":"stage","card":{"_type":"card","_key":"k"}}],"nav":{"items":[{"in":`+full+`}]}}`)
}

// Adding the field on its own asks the same.
func TestAddComponentFieldAsks(t *testing.T) {
	f := newFixture(t)
	f.put("seo", schema.KindNestable)
	page := f.put("page", schema.KindContentType)
	f.doc("page", "x", `{}`)
	_, err := f.svc.AddField(f.ctx, f.project, page.ID, FieldInput{Field: one("seo", "seo")})
	got := filledBy(t, err)
	if !strings.Contains(err.Error(), "seo: 1 document(s), 0 live") {
		t.Errorf("message = %v", err)
	}
	if _, err := f.svc.AddField(f.ctx, f.project, page.ID, FieldInput{Field: one("seo", "seo"), ConfirmFilled: got[0].Confirm}); err != nil {
		t.Error(err)
	}
}

// A failure on the way leaves everything as it was.
func TestRemodelHandsFailuresBack(t *testing.T) {
	f := newFixture(t)
	c := f.put("album", schema.KindContentType, str("year"))
	d := f.doc("album", "x", `{"year":"1991"}`)
	f.svc.Languages = func(context.Context, uuid.UUID) ([]string, error) { return nil, errFault }
	if err := f.saveFields(c.ID, FieldInput{Field: number("year")}); !errors.Is(err, errFault) {
		t.Errorf("languages: %v", err)
	}
	if _, err := f.svc.PreviewType(f.ctx, f.project, c.ID, "year", PreviewInput{To: number("year")}); !errors.Is(err, errFault) {
		t.Errorf("languages in a preview: %v", err)
	}
	f.svc.Languages = nil
	for _, fail := range []string{"bodies", "update"} {
		f.svc.Store = &faultStore{MemoryStore: f.store, fail: fail}
		if err := f.saveFields(c.ID, FieldInput{Field: number("year")}); !errors.Is(err, errFault) {
			t.Errorf("%s: %v", fail, err)
		}
		if fail == "bodies" { // the memory store cannot take a written body back
			assertJSON(t, "document", f.document(d.ID).Body, `{"year":"1991"}`)
		}
	}
	if f.get(c.ID).Version != 1 {
		t.Error("the component changed")
	}
}
