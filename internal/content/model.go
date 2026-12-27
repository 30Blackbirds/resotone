package content

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/schema"
)

// ErrModelChanged is a write of a body that was checked against a content model
// the project no longer has: a field was switched between one file and several
// in the meantime. Nothing was written; the same call checks it anew.
var ErrModelChanged = errors.New("content: the content model changed while the document was saved")

// LockModel makes changes to a project's content model and writes of its
// documents wait for each other until tx ends. A change of the model rewrites
// stored bodies, so it takes the lock alone (change); a write of a document
// shares it with the other writes. It is taken before any row is locked.
func LockModel(ctx context.Context, tx pgx.Tx, project uuid.UUID, change bool) error {
	fn := "pg_advisory_xact_lock_shared"
	if change {
		fn = "pg_advisory_xact_lock"
	}
	if _, err := tx.Exec(ctx, "select "+fn+"(hashtextextended('resonans.model:' || $1, 0))", project.String()); err != nil {
		return fmt.Errorf("content: lock the content model: %w", err)
	}
	return nil
}

// inWriteTx is inTx for a write of a document's content.
func (s *PostgresStore) inWriteTx(ctx context.Context, tenantID uuid.UUID, fn func(pgx.Tx) error) error {
	return s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		if err := LockModel(ctx, tx, tenantID, false); err != nil {
			return err
		}
		return fn(tx)
	})
}

// checkModel is ErrModelChanged when the model on ctx, which the body to write
// was checked against, no longer says which asset fields take several files. It
// runs under LockModel, so its answer holds until the write commits. A caller
// without a stored model on ctx (a tool, a seed) is not checked.
func checkModel(ctx context.Context, tx pgx.Tx) error {
	read := schema.FromContext(ctx).Components()
	if len(read) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `select id, fields from resonans_app.components
		where fields @? '$.** ? (@.type == "asset" && @.multiple == true)'`)
	if err != nil {
		return fmt.Errorf("content: read the content model: %w", err)
	}
	now, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (schema.Component, error) {
		var c schema.Component
		var fields []byte
		if err := row.Scan(&c.ID, &fields); err != nil {
			return c, err
		}
		return c, json.Unmarshal(fields, &c.Fields)
	})
	if err != nil {
		return fmt.Errorf("content: read the content model: %w", err)
	}
	if schema.Galleries(now) != schema.Galleries(read) {
		return ErrModelChanged
	}
	return nil
}

// fitVersion is the body of an old version as it can be restored. History keeps
// a version as it was, so an asset field that was switched since holds the other
// shape there; what a single field has no room for is still in that version.
func fitVersion(ctx context.Context, docType string, body json.RawMessage) (json.RawMessage, error) {
	return schema.FromContext(ctx).FitAssets(docType, readBody(ctx, docType, body))
}

// readBody is a stored body with every rich text in its one format, so what an
// older version stored reads right before richtext-backfill has rewritten it.
// A body that cannot be read is given as it is.
func readBody(ctx context.Context, docType string, body json.RawMessage) json.RawMessage {
	res, err := schema.FromContext(ctx).ReadRichText(docType, body)
	if err != nil {
		return body
	}
	return res.Body
}

// read gives the item's body, and the field its title is in, as readBody does.
func (it *TreeItem) read(ctx context.Context, f TreeFilter) {
	it.Body = readBody(ctx, it.Type, it.Body)
	field := f.TitleFields[it.Type]
	if field == "" || len(it.TitleValue) == 0 {
		return
	}
	one, err := json.Marshal(map[string]json.RawMessage{field: it.TitleValue})
	if err == nil {
		it.TitleValue = fieldValue(readBody(ctx, it.Type, one), field)
	}
}
