package backfill

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStore reads across tenants, so it must run as the migrator role
// (BYPASSRLS), like `resotone migrate`. Writes still set app.tenant_id per row,
// so an update can only ever touch the row's own tenant.
type PostgresStore struct{ Pool *pgxpool.Pool }

var scanSQL = map[string]string{
	TableDocuments: `select id, tenant_id, type, body from resonans_app.documents order by id`,
	TableDrafts: `select dr.document_id, dr.tenant_id, d.type, dr.body
	                from resonans_app.document_drafts dr
	                join resonans_app.documents d on d.id = dr.document_id and d.tenant_id = dr.tenant_id
	               order by dr.document_id`,
}

// `and body = $4`: only if the row still holds the body that was SCANNED. An
// editor's save between scan and update must not be overwritten with the older
// text. updated_at and version stay: nobody edited the document, and the site
// already gets this text (see the package comment), so its ETag stays too.
var updateSQL = map[string]string{
	TableDocuments: `update resonans_app.documents set body = $1 where id = $2 and tenant_id = $3 and body = $4::jsonb`,
	TableDrafts:    `update resonans_app.document_drafts set body = $1 where document_id = $2 and tenant_id = $3 and body = $4::jsonb`,
}

func (s PostgresStore) Scan(ctx context.Context, table string, fn func(Row) error) error {
	q, ok := scanSQL[table]
	if !ok {
		return fmt.Errorf("backfill: unknown table %q", table)
	}
	rows, err := s.Pool.Query(ctx, q)
	if err != nil {
		return fmt.Errorf("backfill: scan %s: %w", table, err)
	}
	// Collect first: fn may write, and a pgx connection cannot run another
	// statement while rows are still being read on it.
	var all []Row
	for rows.Next() {
		var r Row
		var body []byte
		if err := rows.Scan(&r.ID, &r.TenantID, &r.Type, &body); err != nil {
			rows.Close()
			return fmt.Errorf("backfill: read %s: %w", table, err)
		}
		r.Body = json.RawMessage(body)
		all = append(all, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("backfill: rows %s: %w", table, err)
	}
	for _, r := range all {
		if err := fn(r); err != nil {
			return err
		}
	}
	return nil
}

func (s PostgresStore) Update(ctx context.Context, table string, row Row, body json.RawMessage) error {
	q, ok := updateSQL[table]
	if !ok {
		return fmt.Errorf("backfill: unknown table %q", table)
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", row.TenantID.String()); err != nil {
			return fmt.Errorf("set tenant guc: %w", err)
		}
		tag, err := tx.Exec(ctx, q, []byte(body), row.ID, row.TenantID, []byte(row.Body))
		if err != nil {
			return err
		}
		switch tag.RowsAffected() {
		case 1:
			return nil
		case 0:
			return ErrConcurrentChange
		default:
			return fmt.Errorf("expected 1 row updated, got %d", tag.RowsAffected())
		}
	})
}

func (s PostgresStore) ScanSlugs(ctx context.Context, fn func(SlugRow) error) error {
	rows, err := s.Pool.Query(ctx, `select id, tenant_id, type, slug from resonans_app.documents order by id`)
	if err != nil {
		return fmt.Errorf("backfill: scan slugs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var r SlugRow
		if err := rows.Scan(&r.ID, &r.TenantID, &r.Type, &r.Slug); err != nil {
			return fmt.Errorf("backfill: read slug: %w", err)
		}
		if err := fn(r); err != nil {
			return err
		}
	}
	return rows.Err()
}
