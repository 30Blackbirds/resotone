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

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/rls"
	"github.com/30blackbirds/resotone/internal/schema"
)

// PostgresStore keeps components in resonans_app.components. Every
// transaction sets app.tenant_id to the project, so row level security scopes
// the components and the documents a change rewrites.
type PostgresStore struct {
	pool   *pgxpool.Pool
	outbox content.Outbox // nil = documents that go are not reported
}

// NewPostgresStore wraps a pool.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore { return &PostgresStore{pool: pool} }

var _ Store = (*PostgresStore)(nil)

// SetOutbox makes the store report the documents a change takes off the site to
// o, the content store's. Call it before the store is used.
func (s *PostgresStore) SetOutbox(o content.Outbox) { s.outbox = o }

// componentColumns ends with the name a renamed global component's document is
// still delivered under, which its document holds (schema.Component.LiveName).
const componentColumns = `id, name, kind, fields, list_columns, version,
	coalesce((select d.live_name from resonans_app.documents d
	           where components.kind = 'global' and d.type = components.name
	             and d.live_name is not null and d.status = 'published' and d.deleted_at is null limit 1), '')`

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
		return fn(&pgTx{ctx: ctx, tx: tx, project: project, outbox: s.outbox})
	})
}

func (s *PostgresStore) inTx(ctx context.Context, project uuid.UUID, mode pgx.TxAccessMode, fn func(pgx.Tx) error) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: mode})
	if err != nil {
		return fmt.Errorf("components: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := rls.Set(ctx, tx, "app.tenant_id", project.String(), "app.actor", content.Actor(ctx)); err != nil {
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
	outbox  content.Outbox
}

func scanComponent(row pgx.Row) (schema.Component, error) {
	var c schema.Component
	var kind string
	var fields, cols []byte
	if err := row.Scan(&c.ID, &c.Name, &kind, &fields, &cols, &c.Version, &c.LiveName); err != nil {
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

// Lock implements Tx.
func (t *pgTx) Lock() error { return content.LockModel(t.ctx, t.tx, t.project, true) }

// Lists implements Tx.
func (t *pgTx) Lists() lists.Store { return lists.InTx(t.tx) }

// Record implements Tx.
func (t *pgTx) Record(entries ...activity.Entry) error {
	return activity.Record(t.ctx, t.tx, entries...)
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

// PurgeType implements Tx.
func (t *pgTx) PurgeType(docType string) error {
	return content.PurgeType(t.ctx, t.tx, t.outbox, docType)
}

// bodyQuery reads the bodies of one table as (row id, document id, type,
// title, address, published, deleted, body). $1 is a document type, or "" for every type.
type bodyQuery struct {
	table, sql string
	write      string // stores bodies $2 in the rows with ids $1
}

var (
	documentBodies = bodyQuery{"documents", `select d.id, d.id, d.type, d.title, d.slug, d.status = 'published', d.deleted_at is not null, d.body
	  from resonans_app.documents d
	 where $1 = '' or d.type = $1
	 order by d.id`, `update resonans_app.documents t set body = n.body::jsonb
	  from unnest($1::uuid[], $2::text[]) n(id, body) where t.id = n.id`}
	historyBodies = bodyQuery{"document_versions", `select v.id, v.document_id, d.type, v.title, d.slug, false, d.deleted_at is not null, v.body
	  from resonans_app.document_versions v
	  join resonans_app.documents d on d.id = v.document_id
	 where $1 = '' or d.type = $1
	 order by v.id`, `update resonans_app.document_versions t set body = n.body::jsonb
	  from unnest($1::uuid[], $2::text[]) n(id, body) where t.id = n.id`}
	// A draft's row is its document (one draft per document).
	draftBodies = bodyQuery{"document_drafts", `select dr.document_id, dr.document_id, d.type, dr.title, dr.slug, false, d.deleted_at is not null, dr.body
	  from resonans_app.document_drafts dr
	  join resonans_app.documents d on d.id = dr.document_id
	 where $1 = '' or d.type = $1
	 order by dr.document_id`, `update resonans_app.document_drafts t set body = n.body::jsonb
	  from unnest($1::uuid[], $2::text[]) n(id, body) where t.document_id = n.id`}
)

func (t *pgTx) read(q bodyQuery, docType string, fn func(rowID uuid.UUID, b content.Body) error) error {
	rows, err := t.tx.Query(t.ctx, q.sql, docType)
	if err != nil {
		return fmt.Errorf("components: read bodies: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		b := content.Body{History: q.table == historyBodies.table, Draft: q.table == draftBodies.table}
		var rowID uuid.UUID
		if err := rows.Scan(&rowID, &b.DocumentID, &b.Type, &b.Title, &b.Slug, &b.Published, &b.Deleted, &b.Raw); err != nil {
			return fmt.Errorf("components: scan body: %w", err)
		}
		if err := fn(rowID, b); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (t *pgTx) Current(docType string, fn func(content.Body) error) error {
	for _, q := range []bodyQuery{documentBodies, draftBodies} {
		if err := t.read(q, docType, func(_ uuid.UUID, b content.Body) error { return fn(b) }); err != nil {
			return err
		}
	}
	return nil
}

// Held counts in the database, so no body leaves it. A component inside a
// document is an object below the root whose "_type" names it.
func (t *pgTx) Held() (map[string]Held, error) {
	rows, err := t.tx.Query(t.ctx, `
	select name, count(distinct id) filter (where root), count(distinct id) filter (where not root), count(distinct id)
	  from (select id, type as name, true as root from resonans_app.documents
	        union all
	        select b.id, v #>> '{}', false
	          from (select id, body from resonans_app.documents
	                union all
	                select document_id, body from resonans_app.document_drafts) b
	         cross join lateral jsonb_path_query(b.body, '$.*.**."_type"') v
	         where jsonb_typeof(v) = 'string') held
	 group by name`)
	if err != nil {
		return nil, fmt.Errorf("components: count documents: %w", err)
	}
	defer rows.Close()
	out := map[string]Held{}
	for rows.Next() {
		var name string
		var h Held
		if err := rows.Scan(&name, &h.AsDocument, &h.Inside, &h.Either); err != nil {
			return nil, fmt.Errorf("components: count documents: %w", err)
		}
		out[name] = h
	}
	return out, rows.Err()
}

// writeBatch is how many bodies one update statement writes. A large project is
// rewritten while its writers wait, so it is not one round trip per document.
const writeBatch = 500

// Bodies reads the bodies of a table first and writes the changed ones after,
// so the visitor never runs while a result set is open on the connection.
func (t *pgTx) Bodies(history bool, fn content.BodyVisitor) error {
	queries := []bodyQuery{documentBodies, draftBodies}
	if history {
		queries = append(queries, historyBodies)
	}
	for _, q := range queries {
		var ids []uuid.UUID
		var bodies []string
		err := t.read(q, "", func(rowID uuid.UUID, b content.Body) error {
			nb, changed, err := fn(b)
			if changed {
				ids, bodies = append(ids, rowID), append(bodies, string(nb))
			}
			return err
		})
		if err != nil {
			return err
		}
		for len(ids) > 0 {
			n := min(writeBatch, len(ids))
			if _, err := t.tx.Exec(t.ctx, q.write, ids[:n], bodies[:n]); err != nil {
				return fmt.Errorf("components: write bodies: %w", err)
			}
			ids, bodies = ids[n:], bodies[n:]
		}
	}
	return nil
}

func (t *pgTx) MoveSingleton(from, to string) error {
	slug := schema.SingletonSlug(to)
	if _, err := t.tx.Exec(t.ctx,
		`update resonans_app.document_drafts dr set slug = $2
		   from resonans_app.documents d
		  where d.id = dr.document_id and d.tenant_id = dr.tenant_id and d.type = $1`, to, slug); err != nil {
		return fmt.Errorf("components: move singleton drafts: %w", err)
	}
	if _, err := t.tx.Exec(t.ctx,
		`update resonans_app.documents
		    set slug = $2, live_name = case when status = 'published' then nullif(coalesce(live_name, $3), $1) end
		  where type = $1`, to, slug, from); err != nil {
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
		                           from jsonb_array_elements(enabled_types) e),
		        default_type = case when default_type = $1 then $2 else default_type end
		  where enabled_types @> jsonb_build_array($1::text) or default_type = $1`, from, to); err != nil {
		return fmt.Errorf("components: rename type in settings: %w", err)
	}
	return nil
}
