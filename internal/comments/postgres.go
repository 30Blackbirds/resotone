package comments

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStore is the RLS-backed Store: every call runs in a transaction
// that sets app.tenant_id, so the policy scopes every row.
type PostgresStore struct{ pool *pgxpool.Pool }

// NewPostgresStore wraps a pgx pool.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore { return &PostgresStore{pool: pool} }

var _ Store = (*PostgresStore)(nil)

func (s *PostgresStore) inTx(ctx context.Context, tenant uuid.UUID, fn func(pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("comments: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", tenant.String()); err != nil {
		return fmt.Errorf("comments: set tenant: %w", err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("comments: commit: %w", err)
	}
	return nil
}

const cols = `id, document_id, parent_id, component_key, body, author, mentions,
	resolved_at, coalesce(resolved_by, ''), created_at`

func scan(row pgx.Row) (Comment, error) {
	var c Comment
	err := row.Scan(&c.ID, &c.DocumentID, &c.ParentID, &c.ComponentKey, &c.Text, &c.Author, &c.Mentions,
		&c.ResolvedAt, &c.ResolvedBy, &c.CreatedAt)
	if c.Mentions == nil {
		c.Mentions = []uuid.UUID{}
	}
	return c, err
}

func collect(rows pgx.Rows, err error) ([]Comment, error) {
	if err != nil {
		return nil, fmt.Errorf("comments: query: %w", err)
	}
	defer rows.Close()
	out := []Comment{}
	for rows.Next() {
		c, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("comments: scan: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func one(c Comment, err error) (Comment, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return Comment{}, ErrNotFound
	}
	if err != nil {
		return Comment{}, fmt.Errorf("comments: %w", err)
	}
	return c, nil
}

// List implements Store.
func (s *PostgresStore) List(ctx context.Context, tenant, documentID uuid.UUID) ([]Comment, error) {
	var out []Comment
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		var err error
		out, err = collect(tx.Query(ctx, `select `+cols+` from resonans_app.document_comments
			where tenant_id = $1 and document_id = $2 order by created_at, id`, tenant, documentID))
		return err
	})
	return out, err
}

// Get implements Store.
func (s *PostgresStore) Get(ctx context.Context, tenant, id uuid.UUID) (Comment, error) {
	var c Comment
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		var err error
		c, err = one(scan(tx.QueryRow(ctx, `select `+cols+` from resonans_app.document_comments
			where tenant_id = $1 and id = $2`, tenant, id)))
		return err
	})
	return c, err
}

// Add implements Store.
func (s *PostgresStore) Add(ctx context.Context, tenant uuid.UUID, in New) (Comment, error) {
	in, err := in.normalize()
	if err != nil {
		return Comment{}, err
	}
	var c Comment
	err = s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		if in.ParentID != nil {
			// The top-level comment of the parent, on the same document.
			var root uuid.UUID
			var key string
			err := tx.QueryRow(ctx, `select coalesce(p.parent_id, p.id), coalesce(r.component_key, p.component_key)
				from resonans_app.document_comments p
				left join resonans_app.document_comments r on r.tenant_id = p.tenant_id and r.id = p.parent_id
				where p.tenant_id = $1 and p.id = $2 and p.document_id = $3`,
				tenant, *in.ParentID, in.DocumentID).Scan(&root, &key)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return fmt.Errorf("comments: parent: %w", err)
			}
			in.ParentID, in.ComponentKey = &root, key
		}
		var err error
		c, err = one(scan(tx.QueryRow(ctx, `insert into resonans_app.document_comments
			(tenant_id, id, document_id, parent_id, component_key, body, author, mentions)
			values ($1, $2, $3, $4, $5, $6, $7, $8) returning `+cols,
			tenant, uuid.New(), in.DocumentID, in.ParentID, in.ComponentKey, in.Text, in.Author, in.Mentions)))
		return err
	})
	return c, err
}

// SetResolved implements Store.
func (s *PostgresStore) SetResolved(ctx context.Context, tenant, id uuid.UUID, resolved bool, by string) (Comment, error) {
	var c Comment
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		var err error
		c, err = one(scan(tx.QueryRow(ctx, `update resonans_app.document_comments set
			resolved_at = case when $3 then now() end,
			resolved_by = case when $3 then $4 end
			where tenant_id = $1 and id = $2 returning `+cols, tenant, id, resolved, by)))
		return err
	})
	return c, err
}

// Mentioning implements Store.
func (s *PostgresStore) Mentioning(ctx context.Context, tenant, user uuid.UUID, limit int) ([]Comment, error) {
	var out []Comment
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		var err error
		out, err = collect(tx.Query(ctx, `select `+cols+` from resonans_app.document_comments
			where tenant_id = $1 and $2 = any(mentions) order by created_at desc, id desc limit $3`,
			tenant, user, clampLimit(limit)))
		return err
	})
	return out, err
}
