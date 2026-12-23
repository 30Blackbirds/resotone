package content

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// documentTables hold a document's other rows by document_id: its versions,
// draft, schedule and comments. Purging a document deletes them with it.
var documentTables = []string{"document_comments", "document_schedules", "document_drafts", "document_versions"}

// PurgeBin removes for good the documents of one project that went to the bin
// before before, with their versions, drafts, schedules and comments, in one
// transaction. It reports how many documents went.
//
// The schedules are locked before the documents, the order every path that
// takes both keeps, so a purge waits for a restore or a planned publish of the
// same document.
func (s *PostgresStore) PurgeBin(ctx context.Context, tenantID uuid.UUID, before time.Time) (int, error) {
	var n int
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `select 1 from resonans_app.document_schedules
			where document_id in (select id from resonans_app.documents where deleted_at < $1)
			order by document_id for update`, before); err != nil {
			return fmt.Errorf("content: lock expired schedules: %w", err)
		}
		rows, err := tx.Query(ctx, `select id from resonans_app.documents where deleted_at < $1 order by id for update`, before)
		if err != nil {
			return fmt.Errorf("content: expired documents: %w", err)
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return fmt.Errorf("content: expired documents: %w", err)
		}
		if len(ids) == 0 {
			return nil
		}
		for _, table := range documentTables {
			q := fmt.Sprintf(`delete from resonans_app.%s where document_id = any($1)`, pgx.Identifier{table}.Sanitize())
			if _, err := tx.Exec(ctx, q, ids); err != nil {
				return fmt.Errorf("content: purge %s: %w", table, err)
			}
		}
		tag, err := tx.Exec(ctx, `delete from resonans_app.documents where id = any($1)`, ids)
		if err != nil {
			return fmt.Errorf("content: purge documents: %w", err)
		}
		n = int(tag.RowsAffected())
		return nil
	})
	return n, err
}
