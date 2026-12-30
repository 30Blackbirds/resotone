package components

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

var errFault = errors.New("fault")

// faultStore wraps a MemoryStore and fails the named step of a transaction.
type faultStore struct {
	*MemoryStore
	fail string // "list", "lock", "components", "insert", "update", "bodies", "renameType", "purge"
	// extra bodies a visitor sees after the store's own (to feed it bodies
	// the content store would refuse, such as one that is not JSON).
	extra []content.Body
}

func (s *faultStore) List(ctx context.Context, project uuid.UUID) ([]schema.Component, error) {
	if s.fail == "list" {
		return nil, errFault
	}
	return s.MemoryStore.List(ctx, project)
}

func (s *faultStore) Change(ctx context.Context, project uuid.UUID, fn func(Tx) error) error {
	return s.MemoryStore.Change(ctx, project, func(tx Tx) error {
		return fn(&faultTx{Tx: tx, s: s})
	})
}

type faultTx struct {
	Tx
	s *faultStore
}

func (t *faultTx) Lock() error {
	if t.s.fail == "lock" {
		return errFault
	}
	return t.Tx.Lock()
}

func (t *faultTx) Components() ([]schema.Component, error) {
	if t.s.fail == "components" {
		return nil, errFault
	}
	return t.Tx.Components()
}

func (t *faultTx) Insert(c schema.Component) (schema.Component, error) {
	if t.s.fail == "insert" {
		return schema.Component{}, errFault
	}
	return t.Tx.Insert(c)
}

func (t *faultTx) Update(c schema.Component, v int) (schema.Component, error) {
	if t.s.fail == "update" {
		return schema.Component{}, errFault
	}
	return t.Tx.Update(c, v)
}

func (t *faultTx) Bodies(history bool, fn content.BodyVisitor) error {
	if t.s.fail == "bodies" {
		return errFault
	}
	for _, b := range t.s.extra {
		if _, _, err := fn(b); err != nil {
			return err
		}
	}
	return t.Tx.Bodies(history, fn)
}

func (t *faultTx) Current(docType string, fn func(content.Body) error) error {
	if t.s.fail == "bodies" {
		return errFault
	}
	for _, b := range t.s.extra {
		if err := fn(b); err != nil {
			return err
		}
	}
	return t.Tx.Current(docType, fn)
}

func (t *faultTx) Held() (map[string]Held, error) {
	if t.s.fail == "bodies" {
		return nil, errFault
	}
	return t.Tx.Held()
}

func (t *faultTx) PurgeType(docType string) error {
	if t.s.fail == "purge" {
		return errFault
	}
	return t.Tx.PurgeType(docType)
}

func (t *faultTx) RenameType(from, to string) error {
	if t.s.fail == "renameType" {
		return errFault
	}
	return t.Tx.RenameType(from, to)
}

// TestServiceFaults checks every operation hands a store failure back and
// reports no change.
func TestServiceFaults(t *testing.T) {
	type op func(f *fixture, ids map[string]uuid.UUID) error
	ops := map[string]op{
		"List": func(f *fixture, _ map[string]uuid.UUID) error { _, err := f.svc.List(f.ctx, f.project); return err },
		"Get": func(f *fixture, ids map[string]uuid.UUID) error {
			_, err := f.svc.Get(f.ctx, f.project, ids["post"])
			return err
		},
		"Create": func(f *fixture, _ map[string]uuid.UUID) error {
			_, err := f.svc.Create(f.ctx, f.project, "fresh", schema.KindContentType)
			return err
		},
		"RenameDoc": func(f *fixture, ids map[string]uuid.UUID) error {
			_, err := f.svc.Rename(f.ctx, f.project, ids["post"], "article", 0)
			return err
		},
		"RenameNested": func(f *fixture, ids map[string]uuid.UUID) error {
			_, err := f.svc.Rename(f.ctx, f.project, ids["hero"], "banner", 0)
			return err
		},
		"Usage": func(f *fixture, ids map[string]uuid.UUID) error {
			_, err := f.svc.Usage(f.ctx, f.project, ids["hero"])
			return err
		},
		"Delete": func(f *fixture, ids map[string]uuid.UUID) error { return f.svc.Delete(f.ctx, f.project, ids["lonely"]) },
		"RemoveNavigation": func(f *fixture, ids map[string]uuid.UUID) error {
			return f.svc.RemoveNavigation(f.ctx, f.project, ids["menu"])
		},
		"SaveRename": func(f *fixture, ids map[string]uuid.UUID) error {
			_, err := f.svc.Save(f.ctx, f.project, ids["post"], SaveInput{Version: 1, Fields: []FieldInput{{Field: str("heading"), RenamedFrom: "title"}}})
			return err
		},
		"SaveType": func(f *fixture, ids map[string]uuid.UUID) error {
			_, err := f.svc.Save(f.ctx, f.project, ids["post"], SaveInput{Version: 1, Fields: inputs(text("title"))})
			return err
		},
		"PreviewType": func(f *fixture, ids map[string]uuid.UUID) error {
			_, err := f.svc.PreviewType(f.ctx, f.project, ids["post"], "title", PreviewInput{To: text("title")})
			return err
		},
		"RemoveField": func(f *fixture, ids map[string]uuid.UUID) error {
			_, _, err := f.svc.RemoveField(f.ctx, f.project, ids["post"], "title", 0)
			return err
		},
		"AddField": func(f *fixture, ids map[string]uuid.UUID) error {
			_, err := f.svc.AddField(f.ctx, f.project, ids["post"], FieldInput{Field: str("x")})
			return err
		},
		"Ensure": func(f *fixture, _ map[string]uuid.UUID) error {
			_, err := Ensure(f.ctx, f.svc.Store, f.project, []schema.Component{{Name: "fresh", Kind: schema.KindContentType}})
			return err
		},
	}
	// Which failures each operation reaches.
	reach := map[string][]string{
		"List":             {"list"},
		"Get":              {"list"},
		"Create":           {"components", "insert"},
		"RenameDoc":        {"components", "update", "renameType"},
		"RenameNested":     {"components", "update", "bodies"},
		"Usage":            {"components", "bodies"},
		"Delete":           {"components", "bodies"},
		"RemoveNavigation": {"components", "purge"},
		"SaveRename":       {"components", "bodies", "update"},
		"SaveType":         {"components", "bodies", "update"},
		"PreviewType":      {"components", "bodies"},
		"RemoveField":      {"components", "bodies", "update"},
		"AddField":         {"list"},
		"Ensure":           {"components", "insert"},
	}
	for name, fails := range reach {
		for _, fail := range fails {
			t.Run(name+"/"+fail, func(t *testing.T) {
				f := newFixture(t)
				ids := map[string]uuid.UUID{
					"post":   f.put("post", schema.KindContentType, str("title")).ID,
					"hero":   f.put("hero", schema.KindNestable).ID,
					"lonely": f.put("lonely", schema.KindNestable).ID,
					"menu":   f.put("menu", schema.KindGlobal, schema.NewNavigation("menu").Fields...).ID,
				}
				f.put("page", schema.KindContentType,
					schema.Field{Name: "blocks", Type: schema.TypeBlocks, Allow: []string{"hero"}},
					schema.Field{Name: "rel", Type: schema.TypeReference, Ref: "post"})
				f.doc("post", "a", `{"title":"x"}`)
				f.svc.Store = &faultStore{MemoryStore: f.store, fail: fail}
				if err := ops[name](f, ids); !errors.Is(err, errFault) {
					t.Fatalf("err = %v, want the store's fault", err)
				}
				if len(f.changed) != 0 {
					t.Errorf("Changed called after a failure")
				}
				f.svc.Store = f.store
				if got := f.get(ids["post"]); got.Name != "post" || got.Version != 1 {
					t.Errorf("post changed: %+v", got)
				}
			})
		}
	}
}

// A body that is not JSON holds no values: it is skipped, never an error.
func TestBodyNotJSONIsSkipped(t *testing.T) {
	f := newFixture(t)
	post := f.put("post", schema.KindContentType, str("title"))
	hero := f.put("hero", schema.KindNestable, str("t"))
	bad := content.Body{DocumentID: uuid.New(), Type: "post", Raw: json.RawMessage(`{not json`)}
	f.svc.Store = &faultStore{MemoryStore: f.store, extra: []content.Body{bad}}

	p, err := f.svc.PreviewType(f.ctx, f.project, post.ID, "title", PreviewInput{To: text("title")})
	if err != nil || p.Values != 0 {
		t.Errorf("PreviewType = %+v, %v", p, err)
	}
	if _, err := f.svc.Save(f.ctx, f.project, post.ID, SaveInput{Version: 1, Fields: []FieldInput{{Field: str("h"), RenamedFrom: "title"}}}); err != nil {
		t.Errorf("Save rename: %v", err)
	}
	if _, held, err := f.svc.RemoveField(f.ctx, f.project, post.ID, "h", 0); err != nil || held != 0 {
		t.Errorf("RemoveField = %d, %v", held, err)
	}
	if _, err := f.svc.Rename(f.ctx, f.project, hero.ID, "banner", 0); err != nil {
		t.Errorf("Rename: %v", err)
	}
	if u, err := f.svc.Usage(f.ctx, f.project, hero.ID); err != nil || !u.Unused {
		t.Errorf("Usage = %+v, %v", u, err)
	}
}

func TestMemoryStore_Tx(t *testing.T) {
	ctx := context.Background()
	project := uuid.New()
	m := NewMemoryStore(nil)
	m.Put(project, schema.Component{Name: "post", Kind: schema.KindContentType}, schema.Component{Name: "hero", Kind: schema.KindNestable})
	all, _ := m.List(ctx, project)
	if len(all) != 2 || all[0].ID == uuid.Nil || all[0].Version != 1 {
		t.Fatalf("Put = %+v", all)
	}
	post, hero := all[0], all[1]

	err := m.Change(ctx, project, func(tx Tx) error {
		// No content store: bodies and type renames are no-ops.
		calls := 0
		if err := tx.Bodies(true, func(content.Body) (json.RawMessage, bool, error) { calls++; return nil, false, nil }); err != nil || calls != 0 {
			t.Errorf("Bodies = %v, %d calls", err, calls)
		}
		if err := tx.RenameType("post", "x"); err != nil {
			t.Errorf("RenameType: %v", err)
		}
		if _, err := tx.Update(schema.Component{ID: uuid.New()}, 1); !errors.Is(err, ErrNotFound) {
			t.Errorf("Update unknown: %v", err)
		}
		if _, err := tx.Update(post, 2); !errors.Is(err, ErrStale) {
			t.Errorf("Update stale: %v", err)
		}
		// The store's indexes: one name per group, case ignored.
		p := post
		p.Name = "Hero"
		if _, err := tx.Update(p, 1); err != nil {
			t.Errorf("a content type may share a nestable's name: %v", err)
		}
		if _, err := tx.Insert(schema.Component{Name: "HERO", Kind: schema.KindUniversal}); !errors.Is(err, ErrNameTaken) {
			t.Errorf("Insert into a taken group: %v", err)
		}
		h := hero
		h.Name = "other"
		if _, err := tx.Insert(schema.Component{Name: "other", Kind: schema.KindNestable}); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Update(h, 1); !errors.Is(err, ErrNameTaken) {
			t.Errorf("Update into a taken name: %v", err)
		}
		if err := tx.Delete(uuid.New()); !errors.Is(err, ErrNotFound) {
			t.Errorf("Delete unknown: %v", err)
		}
		return tx.Delete(hero.ID)
	})
	if err != nil {
		t.Fatalf("Change: %v", err)
	}
	all, _ = m.List(ctx, project)
	if len(all) != 2 || all[0].Name != "Hero" || all[0].Version != 2 || all[1].Name != "other" {
		t.Errorf("after change = %+v", all)
	}

	// A failed change keeps nothing.
	err = m.Change(ctx, project, func(tx Tx) error {
		if _, err := tx.Insert(schema.Component{Name: "kept", Kind: schema.KindGlobal}); err != nil {
			return err
		}
		return errFault
	})
	if !errors.Is(err, errFault) {
		t.Fatalf("err = %v", err)
	}
	if after, _ := m.List(ctx, project); len(after) != 2 {
		t.Errorf("a failed change kept rows: %+v", after)
	}

	// List hands out copies.
	all[0].Fields = append(all[0].Fields, str("x"))
	if again, _ := m.List(ctx, project); len(again[0].Fields) != 0 {
		t.Error("List shares rows with the caller")
	}
}
