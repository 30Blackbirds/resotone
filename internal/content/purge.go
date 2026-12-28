package content

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// documentTables hold a document's other rows by document_id: its versions,
// draft, schedule, comments, old addresses and review. Purging a document deletes them with it.
var documentTables = []string{"document_comments", "document_schedules", "document_drafts", "document_versions", "document_addresses", "document_reviews"}

// PurgeBin removes for good the documents of one project that went to the bin
// before before, with their versions, drafts, schedules and comments, in one
// transaction. It reports how many documents went.
func (s *PostgresStore) PurgeBin(ctx context.Context, tenantID uuid.UUID, before time.Time) (int, error) {
	var n int
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) (err error) {
		n, err = purgeTx(ctx, tx, "deleted_at < $1", before)
		return err
	})
	return n, err
}

// Purge implements Store.
func (s *PostgresStore) Purge(ctx context.Context, tenantID, id uuid.UUID) error {
	return s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		n, err := purgeTx(ctx, tx, "id = $1 and deleted_at is not null", id)
		if err != nil || n > 0 {
			return err
		}
		if _, err := readState(ctx, tx, id); err != nil {
			return err
		}
		return ErrNotDeleted
	})
}

// purgeTx deletes the documents that where, a condition of this file's own
// over $1, selects, and everything that belongs to them. It reports how many
// went.
//
// The schedules are locked before the documents, the order every path that
// takes both keeps, so a purge waits for a restore or a planned publish of the
// same document.
func purgeTx(ctx context.Context, tx pgx.Tx, where string, arg any) (int, error) {
	if _, err := tx.Exec(ctx, `select 1 from resonans_app.document_schedules
		where document_id in (select id from resonans_app.documents where `+where+`)
		order by document_id for update`, arg); err != nil {
		return 0, fmt.Errorf("content: lock schedules to purge: %w", err)
	}
	rows, err := tx.Query(ctx, `select id from resonans_app.documents where `+where+` order by id for update`, arg)
	if err != nil {
		return 0, fmt.Errorf("content: documents to purge: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return 0, fmt.Errorf("content: documents to purge: %w", err)
	}
	if len(ids) == 0 {
		return 0, nil
	}
	for _, table := range documentTables {
		q := fmt.Sprintf(`delete from resonans_app.%s where document_id = any($1)`, pgx.Identifier{table}.Sanitize())
		if _, err := tx.Exec(ctx, q, ids); err != nil {
			return 0, fmt.Errorf("content: purge %s: %w", table, err)
		}
	}
	tag, err := tx.Exec(ctx, `delete from resonans_app.documents where id = any($1)`, ids)
	if err != nil {
		return 0, fmt.Errorf("content: purge documents: %w", err)
	}
	return int(tag.RowsAffected()), nil
}
