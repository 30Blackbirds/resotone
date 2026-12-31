package content

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/query"
)

// uniqueViolation is the Postgres SQLSTATE for a unique-constraint breach.
const uniqueViolation = "23505"

// unknownTag is the constraint name migrations/0040's trigger raises with.
const unknownTag = "documents_tags_known"

// tagError turns the tag trigger's refusal into ErrUnknownTag.
func tagError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == unknownTag {
		return fmt.Errorf("%w: %s", ErrUnknownTag, strings.TrimPrefix(pgErr.Message, "unknown tag "))
	}
	return err
}

const documentColumns = `id, tenant_id, dataset, type, slug, title, body, status, version, published_at, created_at, updated_at, deleted_at, tags, folder_id`

// columnsWithoutBody is documentColumns with an empty body (ListFilter.NoBody).
var columnsWithoutBody = strings.Replace(documentColumns, " body,", " '{}'::jsonb as body,", 1)

// PostgresStore is the persistent, RLS-backed Store. Every operation runs in a
// transaction that first sets the tenant GUC (set_config('app.tenant_id', …,
// is_local=true)), so the documents_tenant_isolation RLS policy scopes all rows
// to the caller's tenant. The GUC is transaction-local and never leaks to other
// pooled connections.
type PostgresStore struct {
	pool   *pgxpool.Pool
	outbox Outbox // nil = changes are not reported
}

// NewPostgresStore wraps a pgx pool as a content Store.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

var _ Store = (*PostgresStore)(nil)

// inTx runs fn inside a transaction with app.tenant_id set to tenantID for the
// duration of the transaction (drives RLS), and app.actor to who makes the
// change (migrations/0054).
func (s *PostgresStore) inTx(ctx context.Context, tenantID uuid.UUID, fn func(pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("content: begin tx: %w", err)
	}
	if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true), set_config('app.actor', $2, true)", tenantID.String(), Actor(ctx)); err != nil {
		_ = tx.Rollback(ctx)
		return fmt.Errorf("content: set tenant guc: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("content: commit tx: %w", err)
	}
	return nil
}

func (s *PostgresStore) List(ctx context.Context, tenantID uuid.UUID, f ListFilter) ([]Document, error) {
	q, args := listQuery(f)
	out := make([]Document, 0)
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, q, args...)
		if err != nil {
			return fmt.Errorf("content: list: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			d, err := scanDoc(ctx, rows)
			if err != nil {
				return fmt.Errorf("content: list scan: %w", err)
			}
			out = append(out, d)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// listConds is the WHERE conditions of List(f) and Count(f), without the
// cursor, and their arguments.
func listConds(f ListFilter) ([]string, *query.Builder) {
	var (
		conds = []string{"dataset = '" + DefaultDataset + "'"}
		args  []any
	)
	if f.Type != "" {
		args = append(args, f.Type)
		conds = append(conds, fmt.Sprintf("type = $%d", len(args)))
	}
	if len(f.NotTypes) > 0 {
		args = append(args, f.NotTypes)
		conds = append(conds, fmt.Sprintf("type <> all($%d::text[])", len(args)))
	}
	if f.Slug != "" {
		args = append(args, f.Slug)
		conds = append(conds, fmt.Sprintf("slug = $%d", len(args)))
	}
	if f.Status != "" {
		args = append(args, f.Status)
		conds = append(conds, fmt.Sprintf("status = $%d", len(args)))
	}
	if len(f.IDs) > 0 {
		args = append(args, f.IDs)
		conds = append(conds, fmt.Sprintf("id = any($%d::uuid[])", len(args)))
	}
	if len(f.Tags) > 0 {
		args = append(args, f.Tags)
		conds = append(conds, fmt.Sprintf("tags @> $%d::text[]", len(args)))
	}
	// The bin is its own axis, not a status: a deleted document keeps the
	// status it had, so a status filter alone would list it again.
	switch f.Deleted {
	case DeletedExclude:
		conds = append(conds, "deleted_at is null")
	case DeletedOnly:
		conds = append(conds, "deleted_at is not null")
	case DeletedInclude:
	}
	b := query.NewBuilder(args)
	if f.Where != nil {
		conds = append(conds, f.Where.SQL(b, f.Locale))
	}
	return conds, b
}

const documentsFrom = " from resonans_app.documents " + query.DocAlias + " where "

// listQuery is the SQL and arguments for List(f).
func listQuery(f ListFilter) (string, []any) {
	conds, b := listConds(f)
	order := "created_at desc, id asc"
	switch {
	case f.Sort != nil:
		order = f.Sort.SQL(b, f.Locale)
	case f.Order == OrderPublished:
		order = "published_at desc nulls last, id asc"
	}
	args := b.Args()
	if f.After != nil && f.Sort == nil {
		var cond string
		cond, args = afterCond(f.Order, *f.After, args)
		conds = append(conds, cond)
	}
	columns := documentColumns
	if f.NoBody {
		columns = columnsWithoutBody
	}
	q := "select " + columns + documentsFrom + strings.Join(conds, " and ") + " order by " + order
	if f.Limit > 0 {
		args = append(args, f.Limit)
		q += fmt.Sprintf(" limit $%d", len(args))
	}
	if f.Offset > 0 {
		args = append(args, f.Offset)
		q += fmt.Sprintf(" offset $%d", len(args))
	}
	return q, args
}

// Count is the number of documents f selects, ignoring its cursor, offset and limit.
func (s *PostgresStore) Count(ctx context.Context, tenantID uuid.UUID, f ListFilter) (int, error) {
	conds, b := listConds(f)
	q := "select count(*)" + documentsFrom + strings.Join(conds, " and ")
	var n int
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, q, b.Args()...).Scan(&n); err != nil {
			return fmt.Errorf("content: count: %w", err)
		}
		return nil
	})
	return n, err
}

// afterCond is the condition for the rows after cursor c in order o, with its
// arguments appended to args.
func afterCond(o ListOrder, c ListCursor, args []any) (string, []any) {
	args = append(args, c.ID)
	idArg := len(args)
	if o == OrderPublished && c.At.IsZero() {
		// The cursor sits among the documents without a publish date, which
		// sort last: only those with a greater id remain.
		return fmt.Sprintf("(published_at is null and id > $%d)", idArg), args
	}
	key := "created_at"
	if o == OrderPublished {
		key = "published_at"
	}
	args = append(args, c.At)
	cond := fmt.Sprintf("(%[1]s < $%[2]d or (%[1]s = $%[2]d and id > $%[3]d)", key, len(args), idArg)
	if o == OrderPublished {
		cond += " or published_at is null"
	}
	return cond + ")", args
}

func (s *PostgresStore) Get(ctx context.Context, tenantID, id uuid.UUID) (Document, error) {
	var d Document
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx,
			"select "+documentColumns+" from resonans_app.documents where id = $1", id)
		var scanErr error
		d, scanErr = scanDocRow(ctx, row)
		return scanErr
	})
	return d, err
}

func (s *PostgresStore) GetPublished(ctx context.Context, tenantID uuid.UUID, typ, slug string) (Document, error) {
	var d Document
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx,
			"select "+documentColumns+" from resonans_app.documents "+
				"where dataset = $1 and type = $2 and slug = $3 and status = 'published' and deleted_at is null",
			DefaultDataset, typ, slug)
		var scanErr error
		d, scanErr = scanDocRow(ctx, row)
		return scanErr
	})
	return d, err
}

// GetBySlug is the preview read: the editor's draft, found by its draft slug,
// so a preview shows what was saved and not what is live.
func (s *PostgresStore) GetBySlug(ctx context.Context, tenantID uuid.UUID, typ, slug string) (Document, error) {
	return s.savedDocument(ctx, tenantID, "d.type = $2 and coalesce(dr.slug, d.slug) = $3", typ, slug)
}

func (s *PostgresStore) GetDraft(ctx context.Context, tenantID, id uuid.UUID) (Document, error) {
	return s.savedDocument(ctx, tenantID, "d.id = $2", id)
}

// savedDocument reads one document outside the bin with its draft on top.
// where is a condition of this package's own over $2 and up.
func (s *PostgresStore) savedDocument(ctx context.Context, tenantID uuid.UUID, where string, args ...any) (Document, error) {
	var d Document
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `
			select d.id, d.tenant_id, d.dataset, d.type, coalesce(dr.slug, d.slug), coalesce(dr.title, d.title),
			       coalesce(dr.body, d.body), d.status, d.version, d.published_at, d.created_at,
			       coalesce(dr.updated_at, d.updated_at), d.deleted_at, d.tags, d.folder_id,
			       dr.document_id is not null
			from resonans_app.documents d
			left join resonans_app.document_drafts dr on dr.tenant_id = d.tenant_id and dr.document_id = d.id
			where d.dataset = $1 and d.deleted_at is null and `+where, append([]any{DefaultDataset}, args...)...)
		var hasDraft bool
		var scanErr error
		d, scanErr = scanDocRow(ctx, row, &hasDraft)
		d.HasDraft = hasDraft
		return scanErr
	})
	return d, err
}

func (s *PostgresStore) Create(ctx context.Context, tenantID uuid.UUID, in CreateInput) (Document, error) {
	if err := in.Validate(); err != nil {
		return Document{}, err
	}
	var d Document
	err := s.inWriteTx(ctx, tenantID, func(tx pgx.Tx) error {
		body, err := checkModel(ctx, tx, in.Type, in.Body)
		if err != nil {
			return err
		}
		folder, slug, err := s.folders(ctx, tx).place(in.placement(), in.Slug)
		if err != nil {
			return err
		}
		// An address a page takes at its next publish is taken too.
		if err := checkSlugFree(ctx, tx, Document{Dataset: DefaultDataset, Type: in.Type}, slug); err != nil {
			return err
		}
		row := tx.QueryRow(ctx, `
			insert into resonans_app.documents (tenant_id, dataset, type, slug, title, body, status, tags, folder_id)
			values ($1, $2, $3, $4, $5, $6, 'draft', coalesce($7, '{}'::text[]), $8)
			returning `+documentColumns,
			tenantID, DefaultDataset, in.Type, slug, in.Title, []byte(body), in.Tags, folder)
		var scanErr error
		d, scanErr = scanDocRow(ctx, row)
		if scanErr != nil {
			return scanErr
		}
		if err := recordHistory(ctx, tx, d, ActionCreated, d.Title, d.Slug, d.Body, d.Status); err != nil {
			return err
		}
		if err := record(ctx, tx, d, in.created()); err != nil || !in.SavedDraft {
			return err
		}
		return s.emit(ctx, tx, EventDraftSaved, d, d)
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
			return Document{}, ErrSlugConflict
		}
		return Document{}, tagError(err)
	}
	return d, nil
}

func (s *PostgresStore) Update(ctx context.Context, tenantID, id uuid.UUID, in UpdateInput) (Document, error) {
	if err := in.Validate(); err != nil {
		return Document{}, err
	}
	var d Document
	err := s.inWriteTx(ctx, tenantID, func(tx pgx.Tx) error {
		// The row is locked here, so its status and version hold until commit.
		st, err := loadState(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := in.allowed(st.doc); err != nil {
			return err
		}
		var body any
		if in.Body != nil {
			docType := st.doc.Type
			if in.Type != nil {
				docType = *in.Type
			}
			checked, err := checkModel(ctx, tx, docType, *in.Body)
			if err != nil {
				return err
			}
			body = []byte(checked)
		}
		if st.doc.Status == StatusPublished && in.changesPage() {
			// It would be live at once, so nobody can have approved it.
			p, err := pageStateTx(ctx, tx, st.doc, in.types(st.doc.Type)...)
			if err != nil {
				return err
			}
			if p.required {
				return ErrApprovalRequired
			}
		}
		d, err = scanDocRow(ctx, tx.QueryRow(ctx, `
			update resonans_app.documents set
			  type       = coalesce($2, type),
			  title      = coalesce($3, title),
			  body       = coalesce($4, body),
			  tags       = coalesce($5, tags),
			  version    = version + 1,
			  updated_at = now()
			where id = $1
			returning `+documentColumns,
			id, in.Type, in.Title, body, in.Tags))
		if err != nil {
			return err
		}
		if err := record(ctx, tx, d, in.updated(st.doc, d)...); err != nil {
			return err
		}
		if d.Status != StatusPublished {
			if !in.changesPage() {
				return nil
			}
			return s.emit(ctx, tx, EventDraftSaved, d, d)
		}
		// An edit of a published document is served at once, so it is a
		// publication: in History, and for a listener.
		if err := recordHistory(ctx, tx, d, ActionPublished, d.Title, d.Slug, d.Body, d.Status); err != nil {
			return err
		}
		return s.emit(ctx, tx, EventPublished, st.doc, d)
	})
	return d, tagError(err)
}

// Publish makes the document's draft live, even when it is live already
// (the API's publish has always republished). It shares publishTx with the
// editor's PublishDraft, so a pending draft is what goes live either way.
func (s *PostgresStore) Publish(ctx context.Context, tenantID, id uuid.UUID) (Document, error) {
	var d Document
	err := s.inWriteTx(ctx, tenantID, func(tx pgx.Tx) error {
		st, err := loadState(ctx, tx, id)
		if err != nil {
			return err
		}
		d, err = s.publishTx(ctx, tx, st, ActionPublished, true)
		return err
	})
	return d, mapSlugViolation(err)
}

// Unpublish takes a document back to a draft; a pending draft becomes its
// content, so nothing the editor saved is lost. Unpublishing a draft is a
// no-op that reports no event.
func (s *PostgresStore) Unpublish(ctx context.Context, tenantID, id uuid.UUID) (Document, error) {
	var d Document
	err := s.inWriteTx(ctx, tenantID, func(tx pgx.Tx) error {
		st, err := loadState(ctx, tx, id)
		if err != nil {
			return err
		}
		d, err = s.unpublishTx(ctx, tx, st)
		return err
	})
	return d, mapSlugViolation(err)
}

type scanner interface {
	Scan(dest ...any) error
}

// scanDoc reads documentColumns, and into more the columns after them.
func scanDoc(ctx context.Context, sc scanner, more ...any) (Document, error) {
	var d Document
	if err := sc.Scan(append([]any{
		&d.ID, &d.TenantID, &d.Dataset, &d.Type, &d.Slug, &d.Title,
		&d.Body, &d.Status, &d.Version, &d.PublishedAt, &d.CreatedAt, &d.UpdatedAt, &d.DeletedAt, &d.Tags, &d.FolderID,
	}, more...)...); err != nil {
		return Document{}, err
	}
	d.Body = readBody(ctx, d.Type, d.Body)
	return d, nil
}

func scanDocRow(ctx context.Context, row pgx.Row, more ...any) (Document, error) {
	d, err := scanDoc(ctx, row, more...)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Document{}, ErrNotFound
		}
		return Document{}, fmt.Errorf("content: scan: %w", err)
	}
	return d, nil
}

// SoftDelete puts a document in the bin. `version` is deliberately NOT bumped:
// deleting is not an edit of the content, and the version numbers the history
// snapshots. The row, its versions and its history stay.
func (s *PostgresStore) SoftDelete(ctx context.Context, tenantID, id uuid.UUID) (Document, error) {
	return s.softDelete(ctx, tenantID, id, false)
}

// SoftDeleteDraft implements Store.
func (s *PostgresStore) SoftDeleteDraft(ctx context.Context, tenantID, id uuid.UUID) (Document, error) {
	return s.softDelete(ctx, tenantID, id, true)
}

func (s *PostgresStore) softDelete(ctx context.Context, tenantID, id uuid.UUID, draftOnly bool) (Document, error) {
	var d Document
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		// The row is locked first, so what is decided here still holds when the
		// document is moved.
		st, err := loadState(ctx, tx, id)
		if err != nil {
			return err
		}
		if draftOnly && st.doc.Status == StatusPublished {
			return ErrPublished
		}
		d, err = scanDocRow(ctx, tx.QueryRow(ctx, `
			update resonans_app.documents set deleted_at = now(), updated_at = now()
			where id = $1
			returning `+documentColumns, id))
		if err != nil {
			return err
		}
		if err := record(ctx, tx, st.edited(), activity.DocumentDeleted); err != nil || d.Status != StatusPublished {
			return err
		}
		return s.emit(ctx, tx, EventDeleted, st.doc, d)
	})
	if err != nil {
		return Document{}, err
	}
	return d, nil
}

// Restore implements Store.
func (s *PostgresStore) Restore(ctx context.Context, tenantID, id uuid.UUID, slug string) (Document, error) {
	if slug != "" && !ValidSlug(slug) {
		return Document{}, ErrInvalidSlug
	}
	var d Document
	err := s.inWriteTx(ctx, tenantID, func(tx pgx.Tx) error {
		// The schedule goes first: runSchedule locks it before the document.
		if _, err := tx.Exec(ctx, `delete from resonans_app.document_schedules where document_id = $1`, id); err != nil {
			return fmt.Errorf("content: clear schedule: %w", err)
		}
		st, err := readState(ctx, tx, id)
		if err != nil {
			return err
		}
		if st.doc.DeletedAt == nil {
			return ErrNotDeleted
		}
		_, own, _ := st.current()
		// Its folder may have another address since, or be gone.
		to := &Placement{ID: st.doc.FolderID}
		if slug != "" {
			to = nil
		} else {
			slug = own
		}
		folder, slug, err := s.folders(ctx, tx).place(to, slug)
		if err != nil {
			return err
		}
		if err := moveTo(ctx, tx, id, folder); err != nil {
			return err
		}
		if err := checkSlugFree(ctx, tx, st.doc, slug); err != nil {
			return withFreeSlug(ctx, tx, st.doc, slug, err)
		}
		if st.doc.Status == StatusPublished || slug != own {
			d, err = toDraftTx(ctx, tx, st, slug, ActionRestored)
		} else {
			d, err = scanDocRow(ctx, tx.QueryRow(ctx, `
				update resonans_app.documents set deleted_at = null, updated_at = now()
				where id = $1
				returning `+documentColumns, id))
		}
		if err != nil {
			return err
		}
		return record(ctx, tx, d, activity.DocumentRestored)
	})
	if err != nil {
		return Document{}, mapSlugViolation(err)
	}
	return d, nil
}
