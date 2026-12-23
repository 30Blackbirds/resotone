package media

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A database that does not answer is an error from every method, never "no
// such file" or an empty list: the asset route turns the first into a 503 and
// the second into a 404, and a sweep must not take silence for "nothing due".
func TestPostgresStoreReportsADatabaseThatDoesNotAnswer(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, "postgres://nobody@127.0.0.1:1/none?sslmode=disable&connect_timeout=2")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := NewPostgresStore(pool)
	id, now := uuid.New(), time.Now()
	for name, call := range map[string]func() error{
		"LiveKey":        func() error { _, err := s.LiveKey(ctx, tenantA.String()+"/x.png"); return err },
		"Get":            func() error { _, err := s.Get(ctx, tenantA, id); return err },
		"GetAny":         func() error { _, err := s.GetAny(ctx, tenantA, id); return err },
		"List":           func() error { _, err := s.List(ctx, tenantA, ListFilter{}); return err },
		"Create":         func() error { _, err := s.Create(ctx, tenantA, Asset{}); return err },
		"Update":         func() error { _, err := s.Update(ctx, tenantA, id, Patch{}); return err },
		"SetContent":     func() error { _, err := s.SetContent(ctx, tenantA, id, Content{}); return err },
		"SoftDelete":     func() error { _, err := s.SoftDelete(ctx, tenantA, id); return err },
		"Restore":        func() error { _, err := s.Restore(ctx, tenantA, id); return err },
		"Purge":          func() error { _, err := s.Purge(ctx, tenantA, id); return err },
		"PurgeBin":       func() error { _, err := s.PurgeBin(ctx, tenantA, now); return err },
		"DueDeletions":   func() error { _, err := s.DueDeletions(ctx, 1); return err },
		"DeletionDone":   func() error { return s.DeletionDone(ctx, Deletion{}) },
		"DeletionFailed": func() error { return s.DeletionFailed(ctx, Deletion{}, now, "") },
		"ListFolders":    func() error { _, err := s.ListFolders(ctx, tenantA); return err },
		"CreateFolder":   func() error { _, err := s.CreateFolder(ctx, tenantA, "x"); return err },
		"RenameFolder":   func() error { _, err := s.RenameFolder(ctx, tenantA, id, "x"); return err },
		"DeleteFolder":   func() error { return s.DeleteFolder(ctx, tenantA, id) },
		"Candidates":     func() error { _, err := s.Candidates(ctx, tenantA, []uuid.UUID{id}); return err },
	} {
		if err := call(); err == nil || errors.Is(err, ErrNotFound) || errors.Is(err, ErrDeleted) {
			t.Errorf("%s = %v, want the database's failure", name, err)
		}
	}
}
