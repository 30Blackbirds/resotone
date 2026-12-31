package content

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/activity"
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

// PurgeType removes every document of a type for good, in the bin or not, with
// all that belongs to them, in a transaction that also removes the type. One
// that visitors could see is reported to o as deleted; one in the bin was
// reported when it left the site. The caller holds LockModel for a change.
func PurgeType(ctx context.Context, tx pgx.Tx, o Outbox, docType string) error {
	ids, err := lockToPurge(ctx, tx, "type = $1", docType)
	if err != nil || len(ids) == 0 {
		return err
	}
	rows, err := tx.Query(ctx, "select "+documentColumns+` from resonans_app.documents
		where id = any($1) and status = 'published' and deleted_at is null order by id`, ids)
	if err != nil {
		return fmt.Errorf("content: published documents to purge: %w", err)
	}
	live, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Document, error) { return scanDocRow(ctx, row) })
	if err != nil {
		return fmt.Errorf("content: published documents to purge: %w", err)
	}
	for _, d := range live {
		if err := report(ctx, tx, o, EventDeleted, d, d); err != nil {
			return err
		}
	}
	_, err = purgeLocked(ctx, tx, ids)
	return err
}

// purgeTx deletes the documents that where, a condition of this file's own
// over $1, selects, and everything that belongs to them, with an entry for each.
// It reports how many went.
func purgeTx(ctx context.Context, tx pgx.Tx, where string, arg any) (int, error) {
	ids, err := lockToPurge(ctx, tx, where, arg)
	if err != nil || len(ids) == 0 {
		return 0, err
	}
	gone, err := purgedEntries(ctx, tx, ids)
	if err != nil {
		return 0, err
	}
	n, err := purgeLocked(ctx, tx, ids)
	if err != nil {
		return 0, err
	}
	return n, activity.Record(ctx, tx, gone...)
}

// purgedEntries is the entries of documents that are about to go: afterwards
// nothing tells what they were called.
func purgedEntries(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) ([]activity.Entry, error) {
	docs, err := editedTx(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]activity.Entry, len(docs))
	for i, d := range docs {
		out[i] = entry(ctx, activity.DocumentPurged, d)
	}
	return out, nil
}

// lockToPurge finds and locks the documents that where selects.
//
// The schedules are locked before the documents, the order every path that
// takes both keeps, so a purge waits for a restore or a planned publish of the
// same document.
func lockToPurge(ctx context.Context, tx pgx.Tx, where string, arg any) ([]uuid.UUID, error) {
	if _, err := tx.Exec(ctx, `select 1 from resonans_app.document_schedules
		where document_id in (select id from resonans_app.documents where `+where+`)
		order by document_id for update`, arg); err != nil {
		return nil, fmt.Errorf("content: lock schedules to purge: %w", err)
	}
	rows, err := tx.Query(ctx, `select id from resonans_app.documents where `+where+` order by id for update`, arg)
	if err != nil {
		return nil, fmt.Errorf("content: documents to purge: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("content: documents to purge: %w", err)
	}
	return ids, nil
}

// purgeLocked deletes documents and everything that belongs to them.
func purgeLocked(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) (int, error) {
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
