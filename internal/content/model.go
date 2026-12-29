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
// the project no longer has: a component it holds was given another name, or a
// field of one another name, type or shape, in the meantime. Nothing was
// written; the same call checks it anew.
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

// checkModel returns a body as it can be written. The body was checked against
// the model on ctx; when a component in it keeps its values in another way by
// now, it is ErrModelChanged (schema.Changed). Anything else that changed does
// not stop the write, and a Component field that was added gets its component
// here, as the documents that were there got theirs. It runs under LockModel, so
// its answer holds until the write commits. A caller without a stored model on
// ctx (a tool, a seed) is not checked.
func checkModel(ctx context.Context, tx pgx.Tx, docType string, body json.RawMessage) (json.RawMessage, error) {
	read := schema.FromContext(ctx).Components()
	if len(read) == 0 {
		return body, nil
	}
	same, err := sameVersions(ctx, tx, read)
	if err != nil || same {
		return body, err
	}
	rows, err := tx.Query(ctx, `select id, name, kind, fields from resonans_app.components`)
	if err != nil {
		return nil, fmt.Errorf("content: read the content model: %w", err)
	}
	now, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (schema.Component, error) {
		var c schema.Component
		var fields []byte
		if err := row.Scan(&c.ID, &c.Name, &c.Kind, &fields); err != nil {
			return c, err
		}
		return c, json.Unmarshal(fields, &c.Fields)
	})
	if err != nil {
		return nil, fmt.Errorf("content: read the content model: %w", err)
	}
	return bodyFor(read, now, docType, body)
}

// sameVersions reports whether the project's components are the ones that were
// read, none of them saved since.
func sameVersions(ctx context.Context, tx pgx.Tx, read []schema.Component) (bool, error) {
	rows, err := tx.Query(ctx, `select id, version from resonans_app.components`)
	if err != nil {
		return false, fmt.Errorf("content: read the content model: %w", err)
	}
	versions := make(map[uuid.UUID]int, len(read))
	for _, c := range read {
		versions[c.ID] = c.Version
	}
	same, found := true, 0
	var id uuid.UUID
	var version int
	_, err = pgx.ForEachRow(rows, []any{&id, &version}, func() error {
		v, ok := versions[id]
		same = same && ok && v == version
		found++
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("content: read the content model: %w", err)
	}
	return same && found == len(read), nil
}

// bodyFor is a body made for one reading of the model as it is written under
// another.
func bodyFor(read, now []schema.Component, docType string, body json.RawMessage) (json.RawMessage, error) {
	changed := schema.Changed(read, now)
	stale := changed[docType]
	var v any
	if len(body) > 0 {
		if err := json.Unmarshal(body, &v); err != nil {
			return nil, fmt.Errorf("content: decode body: %w", err)
		}
	}
	schema.VisitComponents(v, func(obj map[string]any, _ string, isRoot bool) {
		name, _ := obj["_type"].(string)
		stale = stale || !isRoot && changed[name]
	})
	if stale {
		return nil, ErrModelChanged
	}
	if !schema.Build(now).FillComponents(docType, v, nil, nil) {
		return body, nil
	}
	return json.Marshal(v)
}

// fitVersion is the body of an old version as it can be restored. History keeps
// a version as it was, so a field that has another type or shape since holds the
// old one there; what has no room now is still in that version.
func fitVersion(ctx context.Context, docType string, body json.RawMessage) (json.RawMessage, error) {
	return schema.FromContext(ctx).FitVersion(docType, readBody(ctx, docType, body), schema.ConversionFrom(ctx))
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
