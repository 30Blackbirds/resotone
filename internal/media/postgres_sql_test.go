package media

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// The SQL the listing builds, without a database: which filters become which
// conditions, and that user text only ever travels as an argument.
func TestListingSQL(t *testing.T) {
	if cond, args := where(ListFilter{Deleted: DeletedInclude}); cond != "" || len(args) != 0 {
		t.Errorf("no filter = %q %v", cond, args)
	}
	folder := uuid.New()
	cond, args := where(ListFilter{
		Folder: &folder, Kinds: []KindFilter{FilterImage}, Query: "50% off_x", Unused: true,
	})
	for _, want := range []string{"a.deleted_at is null", "a.folder_id = $1", "a.mime like $2", "like $3", "like $4", "not exists"} {
		if !strings.Contains(cond, want) {
			t.Errorf("condition lacks %q: %s", want, cond)
		}
	}
	if len(args) != 4 || args[1] != "image/%" || args[2] != `%50\%%` || args[3] != `%off\_x%` {
		t.Errorf("args = %#v", args)
	}
	if strings.Contains(cond, "50") {
		t.Error("user text reached the SQL itself")
	}
	if cond, _ := where(ListFilter{Deleted: DeletedOnly, Kinds: []KindFilter{FilterDocument}}); !strings.Contains(cond, "deleted_at is not null") ||
		!strings.Contains(cond, "not like 'video/%'") {
		t.Errorf("bin + documents = %s", cond)
	}
	if got := likeEscape(`a\b`); got != `a\\b` {
		t.Errorf("likeEscape = %s", got)
	}
}

func TestPostgresErrorMapping(t *testing.T) {
	fk := &pgconn.PgError{Code: "23503"}
	unique := &pgconn.PgError{Code: "23505"}
	other := errors.New("boom")
	if !errors.Is(folderErr(fk), ErrFolderNotFound) || !errors.Is(folderErr(other), other) || folderErr(nil) != nil {
		t.Error("folderErr")
	}
	if !errors.Is(nameErr(unique), ErrFolderNameTaken) || !errors.Is(nameErr(fk), fk) {
		t.Error("nameErr")
	}
	if string(focusJSON(nil)) != "{}" || string(focusJSON(&Focus{X: 0.5, Y: 1})) != `{"x":0.5,"y":1}` {
		t.Errorf("focusJSON = %s", focusJSON(&Focus{X: 0.5, Y: 1}))
	}
}

type scanErr struct{ err error }

func (s scanErr) Scan(...any) error { return s.err }

func TestScanMisses(t *testing.T) {
	if _, err := scanAsset(scanErr{pgx.ErrNoRows}); !errors.Is(err, ErrNotFound) {
		t.Errorf("asset miss = %v", err)
	}
	if _, err := scanFolder(scanErr{pgx.ErrNoRows}); !errors.Is(err, ErrFolderNotFound) {
		t.Errorf("folder miss = %v", err)
	}
	boom := errors.New("boom")
	if _, err := scanAsset(scanErr{boom}); !errors.Is(err, boom) {
		t.Errorf("asset error = %v", err)
	}
	if _, err := scanFolder(scanErr{boom}); !errors.Is(err, boom) {
		t.Errorf("folder error = %v", err)
	}
}
