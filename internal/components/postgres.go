package components

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/rls"
	"github.com/30blackbirds/resotone/internal/schema"
)

// PostgresStore keeps components in resonans_app.components. Every
// transaction sets app.tenant_id to the project, so row level security scopes
// the components and the documents a change rewrites.
type PostgresStore struct{ pool *pgxpool.Pool }

// NewPostgresStore wraps a pool.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore { return &PostgresStore{pool: pool} }

var _ Store = (*PostgresStore)(nil)

const componentColumns = `id, name, kind, fields, list_columns, version`

// List reads the project's components.
func (s *PostgresStore) List(ctx context.Context, project uuid.UUID) ([]schema.Component, error) {
	var out []schema.Component
	err := s.inTx(ctx, project, pgx.ReadOnly, func(tx pgx.Tx) error {
		var err error
		out, err = (&pgTx{ctx: ctx, tx: tx}).Components()
		return err
	})
	return out, err
}

// Change runs fn in one read-write transaction.
func (s *PostgresStore) Change(ctx context.Context, project uuid.UUID, fn func(Tx) error) error {
	return s.inTx(ctx, project, pgx.ReadWrite, func(tx pgx.Tx) error {
		return fn(&pgTx{ctx: ctx, tx: tx, project: project})
	})
}

func (s *PostgresStore) inTx(ctx context.Context, project uuid.UUID, mode pgx.TxAccessMode, fn func(pgx.Tx) error) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: mode})
	if err != nil {
		return fmt.Errorf("components: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := rls.Set(ctx, tx, "app.tenant_id", project.String()); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("components: commit: %w", err)
	}
	return nil
}

type pgTx struct {
	ctx     context.Context
	tx      pgx.Tx
	project uuid.UUID
}

func scanComponent(row pgx.Row) (schema.Component, error) {
	var c schema.Component
	var kind string
	var fields, cols []byte
	if err := row.Scan(&c.ID, &c.Name, &kind, &fields, &cols, &c.Version); err != nil {
		return c, err
	}
	c.Kind = schema.Kind(kind)
	if err := json.Unmarshal(fields, &c.Fields); err != nil {
		return c, fmt.Errorf("components: decode fields of %s: %w", c.Name, err)
	}
	if err := json.Unmarshal(cols, &c.ListColumns); err != nil {
		return c, fmt.Errorf("components: decode list columns of %s: %w", c.Name, err)
	}
	if len(c.ListColumns) == 0 {
		c.ListColumns = nil
	}
	return c, nil
}

func (t *pgTx) Components() ([]schema.Component, error) {
	rows, err := t.tx.Query(t.ctx, `select `+componentColumns+` from resonans_app.components order by created_at, name`)
	if err != nil {
		return nil, fmt.Errorf("components: list: %w", err)
	}
	defer rows.Close()
	out := []schema.Component{}
	for rows.Next() {
		c, err := scanComponent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func encode(c schema.Component) ([]byte, []byte, error) {
	fields := c.Fields
	if fields == nil {
		fields = []schema.Field{}
	}
	f, err := json.Marshal(fields)
	if err != nil {
		return nil, nil, fmt.Errorf("components: encode fields: %w", err)
	}
	cols := c.ListColumns
	if cols == nil {
		cols = []string{}
	}
	l, err := json.Marshal(cols)
	if err != nil {
		return nil, nil, fmt.Errorf("components: encode list columns: %w", err)
	}
	return f, l, nil
}

func nameConflict(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return ErrNameTaken
	}
	return err
}

func (t *pgTx) Insert(c schema.Component) (schema.Component, error) {
	f, l, err := encode(c)
	if err != nil {
		return c, err
	}
	row := t.tx.QueryRow(t.ctx,
		`insert into resonans_app.components (tenant_id, name, kind, fields, list_columns)
		 values ($1, $2, $3, $4, $5) returning `+componentColumns,
		t.project, c.Name, string(c.Kind), f, l)
	out, err := scanComponent(row)
	if err != nil {
		return out, fmt.Errorf("components: insert: %w", nameConflict(err))
	}
	return out, nil
}

func (t *pgTx) Update(c schema.Component, ifVersion int) (schema.Component, error) {
	f, l, err := encode(c)
	if err != nil {
		return c, err
	}
	row := t.tx.QueryRow(t.ctx,
		`update resonans_app.components
		    set name = $2, fields = $3, list_columns = $4, version = version + 1, updated_at = now()
		  where id = $1 and version = $5
		  returning `+componentColumns,
		c.ID, c.Name, f, l, ifVersion)
	out, err := scanComponent(row)
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if qerr := t.tx.QueryRow(t.ctx, `select exists(select 1 from resonans_app.components where id = $1)`, c.ID).Scan(&exists); qerr != nil {
			return out, fmt.Errorf("components: update: %w", qerr)
		}
		if exists {
			return out, ErrStale
		}
		return out, ErrNotFound
	}
	if err != nil {
		return out, fmt.Errorf("components: update: %w", nameConflict(err))
	}
	return out, nil
}

func (t *pgTx) Delete(id uuid.UUID) error {
	tag, err := t.tx.Exec(t.ctx, `delete from resonans_app.components where id = $1`, id)
	if err != nil {
		return fmt.Errorf("components: delete: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Bodies reads every body first and writes the changed ones after, so the
// visitor never runs while a result set is open on the connection.
func (t *pgTx) Bodies(fn content.BodyVisitor) error {
	type change struct {
		table string // "documents", "document_versions" or "document_drafts"
		id    uuid.UUID
		body  json.RawMessage
	}
	var changes []change
	visit := func(sql, table string) error {
		rows, err := t.tx.Query(t.ctx, sql)
		if err != nil {
			return fmt.Errorf("components: read bodies: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var b content.Body
			var rowID uuid.UUID
			if err := rows.Scan(&rowID, &b.DocumentID, &b.Type, &b.Deleted, &b.Raw); err != nil {
				return fmt.Errorf("components: scan body: %w", err)
			}
			b.History = table == "document_versions"
			b.Draft = table == "document_drafts"
			nb, changed, err := fn(b)
			if err != nil {
				return err
			}
			if changed {
				changes = append(changes, change{table: table, id: rowID, body: nb})
			}
		}
		return rows.Err()
	}
	if err := visit(`select id, id, type, deleted_at is not null, body from resonans_app.documents order by id`, "documents"); err != nil {
		return err
	}
	if err := visit(`select v.id, v.document_id, d.type, d.deleted_at is not null, v.body
	                   from resonans_app.document_versions v
	                   join resonans_app.documents d on d.id = v.document_id
	                  order by v.id`, "document_versions"); err != nil {
		return err
	}
	// A draft's row is its document (one draft per document).
	if err := visit(`select dr.document_id, dr.document_id, d.type, d.deleted_at is not null, dr.body
	                   from resonans_app.document_drafts dr
	                   join resonans_app.documents d on d.id = dr.document_id
	                  order by dr.document_id`, "document_drafts"); err != nil {
		return err
	}
	for _, c := range changes {
		var sql string
		switch c.table {
		case "document_versions":
			sql = `update resonans_app.document_versions set body = $2 where id = $1`
		case "document_drafts":
			sql = `update resonans_app.document_drafts set body = $2 where document_id = $1`
		default:
			sql = `update resonans_app.documents set body = $2 where id = $1`
		}
		if _, err := t.tx.Exec(t.ctx, sql, c.id, []byte(c.body)); err != nil {
			return fmt.Errorf("components: write body: %w", err)
		}
	}
	return nil
}

func (t *pgTx) MoveSingleton(docType, slug string) error {
	if _, err := t.tx.Exec(t.ctx,
		`update resonans_app.document_drafts dr set slug = $2
		   from resonans_app.documents d
		  where d.id = dr.document_id and d.tenant_id = dr.tenant_id and d.type = $1`, docType, slug); err != nil {
		return fmt.Errorf("components: move singleton drafts: %w", err)
	}
	if _, err := t.tx.Exec(t.ctx, `update resonans_app.documents set slug = $2 where type = $1`, docType, slug); err != nil {
		return fmt.Errorf("components: move singleton: %w", err)
	}
	return nil
}

func (t *pgTx) RenameType(from, to string) error {
	if _, err := t.tx.Exec(t.ctx, `update resonans_app.documents set type = $2 where type = $1`, from, to); err != nil {
		return fmt.Errorf("components: rename documents: %w", err)
	}
	if _, err := t.tx.Exec(t.ctx,
		`update resonans_app.tenant_settings
		    set enabled_types = (select coalesce(jsonb_agg(case when e = to_jsonb($1::text) then to_jsonb($2::text) else e end), '[]'::jsonb)
		                           from jsonb_array_elements(enabled_types) e)
		  where enabled_types @> jsonb_build_array($1::text)`, from, to); err != nil {
		return fmt.Errorf("components: rename enabled type: %w", err)
	}
	return nil
}
