//go:build integration

// The Postgres lists store against a real Postgres, as the app role WITHOUT
// bypassrls (testpg.AppPool), so row level security is what keeps one
// project's lists from another's.
package lists

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/testpg"
)

func pgService(t *testing.T) (*Service, *PostgresStore) {
	t.Helper()
	pool, dsn := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(context.Background(), pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	app := NewPostgresStore(testpg.AppPool(t, pool, dsn, "lists_it_app"))
	return &Service{Store: app}, NewPostgresStore(pool)
}

func TestPostgresListsLifecycle(t *testing.T) {
	ctx := context.Background()
	s, _ := pgService(t)
	tenant := uuid.New()
	if got, err := s.Lists(ctx, tenant); err != nil || len(got) != 0 {
		t.Fatalf("empty = %v, %v", got, err)
	}
	if _, err := s.Create(ctx, tenant, NewList{Name: "venues", Label: "Venues"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(ctx, tenant, NewList{Name: "venues"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate = %v", err)
	}
	added, err := s.AddEntries(ctx, tenant, "venues", []Entry{
		{Value: vegaValue, Names: map[string]string{"da": vegaName, "en": vegaName}},
		{Value: loppenValue, Names: map[string]string{"da": loppenName}},
		{Value: rustValue},
	})
	if err != nil || len(added) != 3 || added[2].Position != 2 || added[2].Names == nil {
		t.Fatalf("add = %+v, %v", added, err)
	}
	if _, err := s.AddEntries(ctx, tenant, "venues", []Entry{{Value: "new"}, {Value: vegaValue}}); !errors.Is(err, ErrConflict) {
		t.Fatalf("add with a taken value = %v", err)
	}
	l, err := s.Get(ctx, tenant, "venues")
	if err != nil || l.Entries != 3 || strings.Join(l.Languages, ",") != "da,en" {
		t.Fatalf("get = %+v, %v (the refused add must have added nothing)", l, err)
	}

	// Search keeps the real position; it matches names and escapes LIKE.
	page, err := s.Entries(ctx, tenant, "venues", Query{Search: strings.ToUpper(loppenName[:3])})
	if err != nil || page.Total != 1 || page.Entries[0].Value != loppenValue || page.Entries[0].Position != 1 {
		t.Fatalf("search = %+v, %v", page, err)
	}
	if page, _ := s.Entries(ctx, tenant, "venues", Query{Search: "%"}); page.Total != 0 {
		t.Fatalf("a %% matched %d entries; LIKE is not escaped", page.Total)
	}
	page, _ = s.Entries(ctx, tenant, "venues", Query{Limit: 1, Offset: 2})
	if page.Total != 3 || len(page.Entries) != 1 || page.Entries[0].Value != rustValue {
		t.Fatalf("page = %+v", page)
	}

	// Move, rename a value, rename names.
	if err := s.MoveEntry(ctx, tenant, "venues", rustValue, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.MoveEntry(ctx, tenant, "venues", vegaValue, 99); err != nil {
		t.Fatal(err)
	}
	v, names := rustValue+"-cph", map[string]string{"da": rustName}
	e, err := s.UpdateEntry(ctx, tenant, "venues", rustValue, EntryPatch{Value: &v, Names: &names})
	if err != nil || e.Value != rustValue+"-cph" || e.Names["da"] != rustName || e.Position != 0 {
		t.Fatalf("update = %+v, %v", e, err)
	}
	taken := loppenValue
	if _, err := s.UpdateEntry(ctx, tenant, "venues", rustValue+"-cph", EntryPatch{Value: &taken}); !errors.Is(err, ErrConflict) {
		t.Fatalf("revalue onto taken = %v", err)
	}
	if _, err := s.UpdateEntry(ctx, tenant, "venues", "nope", EntryPatch{Names: &names}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update unknown = %v", err)
	}
	if err := s.MoveEntry(ctx, tenant, "venues", "nope", 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("move unknown = %v", err)
	}
	all, err := s.Export(ctx, tenant, "venues")
	if err != nil || order(all) != rustValue+"-cph,"+loppenValue+","+vegaValue {
		t.Fatalf("order = %s, %v", order(all), err)
	}

	// Import: adds, updates the file's languages only, all or nothing.
	res, err := s.Import(ctx, tenant, "venues", file(t, "value,da\n"+vegaValue+","+vegaName+" DK\npumpehuset,Pumpehuset\n"), "")
	if err != nil || res != (ImportResult{Added: 1, Updated: 1}) {
		t.Fatalf("import = %+v, %v", res, err)
	}
	all, _ = s.Export(ctx, tenant, "venues")
	if order(all) != rustValue+"-cph,"+loppenValue+","+vegaValue+",pumpehuset" || all[2].Names["en"] != vegaName || all[2].Names["da"] != vegaName+" DK" {
		t.Fatalf("after import = %s %+v", order(all), all[2])
	}

	// Delete an entry, rename and delete the list; entries go with it.
	if err := s.DeleteEntry(ctx, tenant, "venues", loppenValue, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteEntry(ctx, tenant, "venues", loppenValue, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete twice = %v", err)
	}
	name, label := "places", "Places"
	if l, err := s.Update(ctx, tenant, "venues", Patch{Name: &name, Label: &label}); err != nil || l.Name != "places" || l.Entries != 3 {
		t.Fatalf("rename = %+v, %v", l, err)
	}
	if _, err := s.Create(ctx, tenant, NewList{Name: "genres"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(ctx, tenant, "places", Patch{Name: ptr("genres")}); !errors.Is(err, ErrConflict) {
		t.Fatalf("rename onto taken = %v", err)
	}
	got, _ := s.Lists(ctx, tenant)
	if len(got) != 2 || got[0].Name != "genres" || got[1].Entries != 3 {
		t.Fatalf("lists = %+v", got)
	}
	if err := s.Delete(ctx, tenant, "places"); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.Delete(ctx, tenant, "places"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete twice = %v", err)
	}
	if _, err := s.Entries(ctx, tenant, "places", Query{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("entries of deleted = %v", err)
	}
	if _, err := s.Get(ctx, tenant, "places"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get deleted = %v", err)
	}
	if _, err := s.Store.Update(ctx, tenant, "places", Patch{Label: &label}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update deleted = %v", err)
	}
	if _, err := s.Store.AllEntries(ctx, tenant, "places"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("all entries of deleted = %v", err)
	}
	if _, err := s.Import(ctx, tenant, "places", file(t, "value\nx\n"), ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("import into deleted = %v", err)
	}
	if err := s.Store.DeleteEntry(ctx, tenant, "places", "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete entry of deleted = %v", err)
	}
}

func ptr(s string) *string { return &s }

func order(es []Entry) string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.Value
	}
	return strings.Join(out, ",")
}

// Two projects with a list of the same name never see each other's entries,
// and the database refuses an entry pointed at another project's list.
func TestPostgresListsAreProjectScoped(t *testing.T) {
	ctx := context.Background()
	s, migrator := pgService(t)
	a, b := uuid.New(), uuid.New()
	for _, tenant := range []uuid.UUID{a, b} {
		if _, err := s.Create(ctx, tenant, NewList{Name: "genres"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.AddEntries(ctx, a, "genres", []Entry{{Value: rockValue}}); err != nil {
		t.Fatal(err)
	}
	if page, _ := s.Entries(ctx, b, "genres", Query{}); page.Total != 0 {
		t.Fatalf("b sees a's entries: %+v", page)
	}
	if got, _ := s.Lists(ctx, uuid.New()); len(got) != 0 {
		t.Fatalf("a third project sees %v", got)
	}
	// Control: the migrator, which bypasses row level security, reads a's row
	if l, err := migrator.Get(ctx, a, "genres"); err != nil || l.Entries != 1 {
		t.Fatalf("control = %+v, %v", l, err)
	}
	// The composite key holds even for a writer that names b's list id under a.
	lb, _ := migrator.Get(ctx, b, "genres")
	err := migrator.inTx(ctx, a, func(tx pgxTx) error {
		_, err := tx.Exec(ctx, `insert into resonans_app.list_entries (tenant_id, list_id, value, position)
			values ($1, $2, 'x', 0)`, a, lb.ID)
		return err
	})
	if err == nil {
		t.Fatal("an entry of project a was stored in project b's list")
	}
}

// Concurrent adds to one list serialize on its row: every add lands, each at
// its own position.
func TestPostgresConcurrentAdds(t *testing.T) {
	ctx := context.Background()
	s, _ := pgService(t)
	tenant := uuid.New()
	if _, err := s.Create(ctx, tenant, NewList{Name: "big"}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 10)
	for i := range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.Store.AddEntries(ctx, tenant, "big", []Entry{{Value: fmt.Sprintf("v%d", i), Names: map[string]string{}}})
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	all, _ := s.Export(ctx, tenant, "big")
	for i, e := range all {
		if e.Position != i {
			t.Fatalf("positions = %+v", all)
		}
	}
	if len(all) != 10 {
		t.Fatalf("%d entries", len(all))
	}
}

// US-R256: an import does what its check said, or asks again. An entry that is
// added while the import decides waits for it, and one row that cannot be
// stored stores none.
func TestPostgresImportIsHeldAgainstItsCheck(t *testing.T) {
	ctx := context.Background()
	s, _ := pgService(t)
	tenant := uuid.New()
	mustCreate(t, s, tenant, "venues", vegaValue)
	f := file(t, "value,da\n"+vegaValue+","+vegaName+"\n"+rustValue+","+rustName+"\n")
	c, err := s.CheckImport(ctx, tenant, "venues", f)
	if err != nil || c.Added != 1 || c.Updated != 1 {
		t.Fatalf("check = %+v, %v", c, err)
	}

	other := make(chan error, 1)
	err = s.Store.Put(ctx, tenant, "venues", func(have []Entry) ([]Entry, error) {
		go func() {
			_, err := s.Store.AddEntries(ctx, tenant, "venues", []Entry{{Value: rustValue, Names: map[string]string{}}})
			other <- err
		}()
		select {
		case err := <-other:
			t.Errorf("an entry was added while an import decided (%v)", err)
			other <- err
		case <-time.After(500 * time.Millisecond):
		}
		return []Entry{{Value: loppenValue, Names: map[string]string{"da": loppenName}}, {Value: "a\tb", Names: map[string]string{}}}, nil
	})
	if err == nil {
		t.Error("a value the table refuses was stored")
	}
	if err := <-other; err != nil {
		t.Fatalf("the entry that waited = %v", err)
	}
	if got := values(t, s, tenant, "venues"); got != vegaValue+","+rustValue {
		t.Fatalf("after the failed import = %s", got)
	}

	var changed *CheckChangedError
	if _, err := s.Import(ctx, tenant, "venues", f, c.Confirm); !errors.As(err, &changed) || changed.Check.Added != 0 || changed.Check.Updated != 2 {
		t.Fatalf("import with an old check = %v", err)
	}
	if res, err := s.Import(ctx, tenant, "venues", f, changed.Check.Confirm); err != nil || res.Updated != 2 {
		t.Fatalf("import = %+v, %v", res, err)
	}
}

// An export read back gives the same list, a name that looks like a formula
// included (US-R257).
func TestPostgresExportRoundTrip(t *testing.T) {
	ctx := context.Background()
	s, _ := pgService(t)
	tenant := uuid.New()
	mustCreate(t, s, tenant, "venues")
	in := []Entry{
		{Value: "=1", Names: map[string]string{"da": "+" + vegaName, "pt-BR": "'=" + rustName}},
		{Value: "'-2", Names: map[string]string{"pt-BR": "'" + loppenName}},
		{Value: vegaValue, Names: map[string]string{"da": vegaName + "; \"" + rustName + "\", é"}},
	}
	if _, err := s.AddEntries(ctx, tenant, "venues", in); err != nil {
		t.Fatal(err)
	}
	export := func(list string) string {
		t.Helper()
		all, err := s.Export(ctx, tenant, list)
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		if err := WriteCSV(&b, all, []string{"da", "pt-BR"}); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	mustCreate(t, s, tenant, "copy")
	first := export("venues")
	if _, err := s.Import(ctx, tenant, "copy", file(t, first), ""); err != nil {
		t.Fatal(err)
	}
	if again := export("copy"); again != first {
		t.Fatalf("round trip:\n%s\nvs\n%s", again, first)
	}
	all, err := s.Export(ctx, tenant, "copy")
	if err != nil || render(all) != render(in) {
		t.Fatalf("read back %s\n     want %s", render(all), render(in))
	}
}
