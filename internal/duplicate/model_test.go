package duplicate

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// A project made from another gets its components and the lists their fields
// use, and nothing else of it (US-R043).
func TestCopyModel(t *testing.T) {
	ctx := context.Background()
	st, ls := components.NewMemoryStore(nil), lists.NewMemoryStore()
	from, to := uuid.New(), uuid.New()
	genre := lists.Entry{Value: "genre", Names: map[string]string{"en": testfake.Tag(0)}}
	for _, name := range []string{"genres", "moods", "unused"} {
		if _, err := ls.Create(ctx, from, lists.NewList{Name: name, Label: name}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ls.AddEntries(ctx, from, "genres", []lists.Entry{genre}); err != nil {
		t.Fatal(err)
	}
	svc := &components.Service{Store: st}
	if _, err := svc.Create(ctx, from, "album", schema.KindContentType,
		schema.Field{Name: "genre", Type: schema.TypeEnum, List: "genres"},
		schema.Field{Name: "tracks", Type: schema.TypeArray, Of: []schema.Field{
			{Name: "mood", Type: schema.TypeEnum, List: "moods"}, {Name: "gone", Type: schema.TypeEnum, List: "nowhere"},
		}}); err != nil {
		t.Fatal(err)
	}
	if err := (Model{st, ls}).Copy(ctx, from, to); err != nil {
		t.Fatal(err)
	}
	cs, err := st.List(ctx, to)
	if err != nil || len(cs) != 1 || cs[0].Name != "album" || len(cs[0].Fields) != 2 {
		t.Fatalf("copied components = %+v, %v", cs, err)
	}
	got, err := ls.Lists(ctx, to)
	if err != nil || len(got) != 2 {
		t.Fatalf("copied lists = %+v, %v; want genres and moods", got, err)
	}
	if es, err := ls.AllEntries(ctx, to, "genres"); err != nil || len(es) != 1 || es[0].Names["en"] != testfake.Tag(0) {
		t.Errorf("copied entries = %+v, %v", es, err)
	}
	if was, _ := st.List(ctx, from); len(was) != 1 || was[0].ID == cs[0].ID {
		t.Errorf("the copy is not its own component: %+v, %+v", was, cs)
	}
}

// A copy of the whole project has every list, also one that no field uses, and
// its default values are changed as the content is, at every depth (US-R319).
func TestCopyWholeModel(t *testing.T) {
	ctx := context.Background()
	st, ls := components.NewMemoryStore(nil), lists.NewMemoryStore()
	from, to := uuid.New(), uuid.New()
	if _, err := ls.Create(ctx, from, lists.NewList{Name: "unused", Label: "Unused"}); err != nil {
		t.Fatal(err)
	}
	text := func(name string) schema.Field {
		return schema.Field{Name: name, Type: schema.TypeString, Default: json.RawMessage(`"` + name + `"`)}
	}
	if _, err := (&components.Service{Store: st}).Create(ctx, from, "album", schema.KindContentType, text("one"),
		schema.Field{Name: "tracks", Type: schema.TypeArray, Of: []schema.Field{text("two")}}); err != nil {
		t.Fatal(err)
	}
	upper := func(v json.RawMessage) (json.RawMessage, error) {
		if len(v) == 0 {
			return v, nil
		}
		return json.RawMessage(`"changed"`), nil
	}
	if err := (Model{st, ls}).copyWhole(ctx, from, to, upper); err != nil {
		t.Fatal(err)
	}
	cs, _ := st.List(ctx, to)
	if len(cs) != 1 || string(cs[0].Fields[0].Default) != `"changed"` || string(cs[0].Fields[1].Of[0].Default) != `"changed"` {
		t.Errorf("components = %+v", cs)
	}
	if got, _ := ls.Lists(ctx, to); len(got) != 1 || got[0].Name != "unused" {
		t.Errorf("lists = %+v", got)
	}
	if was, _ := st.List(ctx, from); string(was[0].Fields[0].Default) != `"one"` {
		t.Errorf("the source was changed: %+v", was)
	}
	boom := errors.New("boom")
	if err := (Model{st, ls}).copyWhole(ctx, from, uuid.New(), func(json.RawMessage) (json.RawMessage, error) { return nil, boom }); !errors.Is(err, boom) {
		t.Errorf("a default that cannot be read: %v", err)
	}
}
