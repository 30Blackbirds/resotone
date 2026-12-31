package comments

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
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
	resolved_at, coalesce(resolved_by, ''), created_at, edited_at, deleted_at`

// notBinned keeps comments (c) on documents that are not in the bin.
const notBinned = `not exists (select 1 from resonans_app.documents d
	where d.tenant_id = c.tenant_id and d.id = c.document_id and d.deleted_at is not null)`

// scan reads cols, and what a query selects after them into more.
func scan(row pgx.Row, more ...any) (Comment, error) {
	var c Comment
	err := row.Scan(append([]any{
		&c.ID, &c.DocumentID, &c.ParentID, &c.ComponentKey, &c.Text, &c.Author, &c.Mentions,
		&c.ResolvedAt, &c.ResolvedBy, &c.CreatedAt, &c.EditedAt, &c.DeletedAt,
	}, more...)...)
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
	var c Comment
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		var err error
		if c, err = s.AddTx(ctx, tx, tenant, in); err != nil {
			return err
		}
		return record(ctx, tx, tenant, added(c), c.DocumentID, c.ID)
	})
	return c, err
}

// AddTx implements Store.
func (s *PostgresStore) AddTx(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, in New) (Comment, error) {
	var err error
	if in.Text, in.Mentions, err = normalize(in.Text, in.Mentions); err != nil {
		return Comment{}, err
	}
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
			return Comment{}, ErrNotFound
		}
		if err != nil {
			return Comment{}, fmt.Errorf("comments: parent: %w", err)
		}
		in.ParentID, in.ComponentKey = &root, key
	}
	c, err := one(scan(tx.QueryRow(ctx, `insert into resonans_app.document_comments
		(tenant_id, id, document_id, parent_id, component_key, body, author, mentions)
		values ($1, $2, $3, $4, $5, $6, $7, $8) returning `+cols,
		tenant, uuid.New(), in.DocumentID, in.ParentID, in.ComponentKey, in.Text, in.Author, in.Mentions)))
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23503" {
		// The comment it answers was deleted a moment ago.
		return Comment{}, ErrNotFound
	}
	return c, err
}

// SetResolved implements Store.
func (s *PostgresStore) SetResolved(ctx context.Context, tenant, id uuid.UUID, resolved bool, by string) (Comment, error) {
	var c Comment
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		var err error
		var was bool
		c, err = one(scan(tx.QueryRow(ctx, `update resonans_app.document_comments set
			resolved_at = case when $3 then now() end,
			resolved_by = case when $3 then $4 end
			from (select id as old, resolved_at is not null as was from resonans_app.document_comments
				where tenant_id = $1 and id = $2 for update) o
			where tenant_id = $1 and id = old returning `+cols+`, was`, tenant, id, resolved, by), &was))
		if err != nil || was == resolved {
			return err
		}
		return record(ctx, tx, tenant, resolves(resolved), c.DocumentID, id)
	})
	return c, err
}

// Edit implements Store.
func (s *PostgresStore) Edit(ctx context.Context, tenant, id uuid.UUID, in Edit) (Comment, error) {
	text, mentions, err := normalize(in.Text, in.Mentions)
	if err != nil {
		return Comment{}, err
	}
	var c Comment
	err = s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		var err error
		var same bool
		c, err = one(scan(tx.QueryRow(ctx, `update resonans_app.document_comments set
			edited_at = case when body = $3 then edited_at else now() end, body = $3, mentions = $4
			from (select id as old, body = $3 and mentions = $4 as same from resonans_app.document_comments
				where tenant_id = $1 and id = $2 and deleted_at is null for update) o
			where tenant_id = $1 and id = old returning `+cols+`, same`, tenant, id, text, mentions), &same))
		if err != nil || same {
			return err
		}
		return record(ctx, tx, tenant, activity.CommentEdited, c.DocumentID, id)
	})
	return c, err
}

// Delete implements Store. The top of the thread is locked first: a reply that
// is being added holds a lock on it through its foreign key, so it is either
// seen here or finds the comment gone.
func (s *PostgresStore) Delete(ctx context.Context, tenant, id uuid.UUID) error {
	return s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `select 1 from resonans_app.document_comments
			where tenant_id = $1 and id = (select coalesce(parent_id, id) from resonans_app.document_comments
				where tenant_id = $1 and id = $2) for update`, tenant, id); err != nil {
			return fmt.Errorf("comments: lock: %w", err)
		}
		const childless = `not exists (select 1 from resonans_app.document_comments r
			where r.tenant_id = c.tenant_id and r.parent_id = c.id)`
		var parent *uuid.UUID
		var doc uuid.UUID
		err := tx.QueryRow(ctx, `delete from resonans_app.document_comments c
			where tenant_id = $1 and id = $2 and deleted_at is null and `+childless+` returning parent_id, document_id`, tenant, id).Scan(&parent, &doc)
		if errors.Is(err, pgx.ErrNoRows) {
			err := tx.QueryRow(ctx, `update resonans_app.document_comments set
				body = '', author = '', mentions = '{}', resolved_by = null, deleted_at = now()
				where tenant_id = $1 and id = $2 and deleted_at is null returning document_id`, tenant, id).Scan(&doc)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return fmt.Errorf("comments: delete: %w", err)
			}
			return record(ctx, tx, tenant, activity.CommentDeleted, doc, id)
		}
		if err == nil && parent != nil {
			_, err = tx.Exec(ctx, `delete from resonans_app.document_comments c
				where tenant_id = $1 and id = $2 and deleted_at is not null and `+childless, tenant, *parent)
		}
		if err != nil {
			return fmt.Errorf("comments: delete: %w", err)
		}
		return record(ctx, tx, tenant, activity.CommentDeleted, doc, id)
	})
}

// Mentioning implements Store.
func (s *PostgresStore) Mentioning(ctx context.Context, tenant, user uuid.UUID, limit int) ([]Comment, error) {
	var out []Comment
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		var err error
		out, err = collect(tx.Query(ctx, `select `+cols+` from resonans_app.document_comments c
			where tenant_id = $1 and $2 = any(mentions) and `+notBinned+` order by created_at desc, id desc limit $3`,
			tenant, user, clampLimit(limit)))
		return err
	})
	return out, err
}

// Waiting implements Store.
func (s *PostgresStore) Waiting(ctx context.Context, tenant, user uuid.UUID) (Waiting, error) {
	var w Waiting
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		c, err := scan(tx.QueryRow(ctx, `select `+cols+`, count(*) over () from resonans_app.document_comments c
			where tenant_id = $1 and $2 = any(mentions) and author <> $2::text and `+notBinned+`
			and not exists (select 1 from resonans_app.document_comments t
				where t.tenant_id = c.tenant_id and coalesce(t.parent_id, t.id) = coalesce(c.parent_id, c.id)
				and (t.parent_id is null and t.resolved_at is not null or t.author = $2::text and t.created_at > c.created_at))
			order by created_at, id limit 1`, tenant, user), &w.Count)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("comments: waiting: %w", err)
		}
		w.First = &c
		return nil
	})
	return w, err
}
