package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/rls"
)

const assetColumns = `id, tenant_id, kind, storage_key, filename, mime, size_bytes, width, height,
	folder_id, alt, copyright, hotspot, tags, created_at, updated_at, deleted_at,
	alt_texts, decorative, content_hash, pages, variants_failed`

// usedClause is true when a document of the project, or its pending draft,
// holds the asset's id as a JSON string anywhere in its body. Documents in the
// bin count (see Use). RLS scopes both tables to the asset's project.
const usedClause = `exists (
	select 1 from (select body from resonans_app.documents
	               union all
	               select body from resonans_app.document_drafts) b
	where jsonb_path_exists(b.body, '$.** ? (@ == $id)', jsonb_build_object('id', a.id::text)))`

// PostgresStore is the RLS-backed asset and folder store. Every operation runs
// in a tenant-scoped transaction (set_config('app.tenant_id', …, is_local)) so
// the RLS policies scope all rows. Same pattern as content.PostgresStore.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore wraps a pgx pool as an asset Store.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

var (
	_ Store          = (*PostgresStore)(nil)
	_ FolderStore    = (*PostgresStore)(nil)
	_ DocumentSource = (*PostgresStore)(nil)
	_ DeletionQueue  = (*PostgresStore)(nil)
)

func (s *PostgresStore) inTx(ctx context.Context, tenantID uuid.UUID, fn func(pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("media: begin tx: %w", err)
	}
	if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", tenantID.String()); err != nil {
		_ = tx.Rollback(ctx)
		return fmt.Errorf("media: set tenant guc: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("media: commit tx: %w", err)
	}
	return nil
}

func (s *PostgresStore) Create(ctx context.Context, tenantID uuid.UUID, a Asset) (Asset, error) {
	var out Asset
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		if a.Tags == nil {
			a.Tags = []string{}
		}
		row := tx.QueryRow(ctx, `
			insert into resonans_app.assets as a
			  (tenant_id, kind, storage_key, filename, mime, size_bytes, width, height,
			   folder_id, alt, copyright, hotspot, tags, search_text,
			   alt_texts, decorative, content_hash, pages)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
			returning `+assetColumns,
			tenantID, a.Kind, a.StorageKey, a.Filename, a.Mime, a.SizeBytes, a.Width, a.Height,
			a.FolderID, a.Alt, a.Copyright, focusJSON(a.Focus), a.Tags, SearchText(a),
			mergeTexts(a.AltTexts, nil), a.Decorative, a.ContentHash, a.Pages)
		var scanErr error
		if out, scanErr = scanAsset(row); scanErr != nil {
			return folderErr(scanErr)
		}
		return activity.Record(ctx, tx, activity.MediaUploaded.In(tenantID, out.ID, typeOf(out)))
	})
	return out, err
}

func (s *PostgresStore) Get(ctx context.Context, tenantID, id uuid.UUID) (Asset, error) {
	var out Asset
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		var err error
		out, err = getLive(ctx, tx, id, "")
		return err
	})
	return out, err
}

// GetAny implements Store.
func (s *PostgresStore) GetAny(ctx context.Context, tenantID, id uuid.UUID) (Asset, error) {
	var out Asset
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		var err error
		out, err = scanAsset(tx.QueryRow(ctx, "select "+assetColumns+" from resonans_app.assets a where id = $1", id))
		return err
	})
	return out, err
}

// liveKeyQuery is answered from assets_tenant_live_key_idx (0044).
const liveKeyQuery = `select exists(select 1 from resonans_app.assets
	where tenant_id = $1 and storage_key = $2 and deleted_at is null)`

// LiveKey implements LiveKeys. The key starts with its project's id
// (storageKey), which is the context the row is read in.
func (s *PostgresStore) LiveKey(ctx context.Context, key string) (bool, error) {
	tenantID, ok := keyTenant(key)
	if !ok {
		return false, nil
	}
	var live bool
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, liveKeyQuery, tenantID, key).Scan(&live)
	})
	return live, err
}

// getLive reads a live asset, telling "in the bin" from "not ours or never
// existed" in the SAME transaction, so RLS still scopes the second look.
func getLive(ctx context.Context, tx pgx.Tx, id uuid.UUID, lock string) (Asset, error) {
	row := tx.QueryRow(ctx, "select "+assetColumns+" from resonans_app.assets a where id = $1 and deleted_at is null"+lock, id)
	a, err := scanAsset(row)
	if errors.Is(err, ErrNotFound) {
		return Asset{}, classifyAssetMiss(ctx, tx, id)
	}
	return a, err
}

// where builds the filter of a listing. The cursor is left out, so the same
// clause counts the total.
func where(f ListFilter) (string, []any) {
	var conds []string
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	switch f.Deleted {
	case DeletedExclude:
		conds = append(conds, "a.deleted_at is null")
	case DeletedOnly:
		conds = append(conds, "a.deleted_at is not null")
	case DeletedInclude:
	}
	if len(f.IDs) > 0 {
		conds = append(conds, "a.id = any("+arg(f.IDs)+")")
	}
	if f.Folder != nil {
		conds = append(conds, "a.folder_id = "+arg(*f.Folder))
	}
	var kinds []string
	for _, k := range f.Kinds {
		if k == FilterDocument {
			kinds = append(kinds, "(a.mime not like 'image/%' and a.mime not like 'video/%' and a.mime not like 'audio/%')")
		} else {
			kinds = append(kinds, "a.mime like "+arg(string(k)+"/%"))
		}
	}
	if len(kinds) > 0 {
		conds = append(conds, "("+strings.Join(kinds, " or ")+")")
	}
	for _, w := range strings.Fields(f.Query) {
		conds = append(conds, `coalesce(nullif(a.search_text, ''), lower(a.filename)) like `+arg("%"+likeEscape(w)+"%")+` escape '\'`)
	}
	if f.Unused {
		conds = append(conds, "not "+usedClause)
	}
	if len(conds) == 0 {
		return "", args
	}
	return " where " + strings.Join(conds, " and "), args
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// Stored implements Store.
func (s *PostgresStore) Stored(ctx context.Context, tenantID uuid.UUID) (files int, bytes int64, err error) {
	err = s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `select count(*), coalesce(sum(size_bytes), 0)::bigint from resonans_app.assets
			where tenant_id = $1 and deleted_at is null`, tenantID).Scan(&files, &bytes); err != nil {
			return fmt.Errorf("media: read what is stored: %w", err)
		}
		return nil
	})
	return files, bytes, err
}

func (s *PostgresStore) List(ctx context.Context, tenantID uuid.UUID, f ListFilter) (Page, error) {
	page := Page{Assets: make([]Asset, 0)}
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		cond, args := where(f)
		if err := tx.QueryRow(ctx, "select count(*) from resonans_app.assets a"+cond, args...).Scan(&page.Total); err != nil {
			return fmt.Errorf("media: count: %w", err)
		}
		if f.After != nil {
			n := len(args)
			args = append(args, f.After.CreatedAt, f.After.ID)
			after := fmt.Sprintf("(a.created_at < $%d or (a.created_at = $%d and a.id > $%d))", n+1, n+1, n+2)
			if cond == "" {
				cond = " where " + after
			} else {
				cond += " and " + after
			}
		}
		q := "select " + assetColumns + " from resonans_app.assets a" + cond + " order by a.created_at desc, a.id asc"
		if f.Limit > 0 {
			q += " limit " + strconv.Itoa(f.Limit+1)
		}
		rows, err := tx.Query(ctx, q, args...)
		if err != nil {
			return fmt.Errorf("media: list: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			a, err := scanAsset(rows)
			if err != nil {
				return fmt.Errorf("media: list scan: %w", err)
			}
			page.Assets = append(page.Assets, a)
		}
		return rows.Err()
	})
	if err != nil {
		return Page{}, err
	}
	if f.Limit > 0 && len(page.Assets) > f.Limit {
		page.Assets = page.Assets[:f.Limit]
		last := page.Assets[f.Limit-1]
		page.Next = &Cursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	return page, nil
}

// Update applies the patch in Go (Patch.apply, shared with the memory store)
// to the row read FOR UPDATE, so two patches of one file cannot interleave and
// the last one wins per field.
func (s *PostgresStore) Update(ctx context.Context, tenantID, id uuid.UUID, p Patch) (Asset, error) {
	var out Asset
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		cur, err := getLive(ctx, tx, id, " for update")
		if err != nil {
			return err
		}
		a := p.apply(cur)
		row := tx.QueryRow(ctx, `
			update resonans_app.assets as a
			   set filename = $2, alt = $3, copyright = $4, tags = $5, folder_id = $6,
			       hotspot = $7, search_text = $8, alt_texts = $9, decorative = $10, updated_at = now()
			 where id = $1
			returning `+assetColumns,
			id, a.Filename, a.Alt, a.Copyright, a.Tags, a.FolderID, focusJSON(a.Focus), SearchText(a),
			a.AltTexts, a.Decorative)
		if out, err = scanAsset(row); err != nil {
			return folderErr(err)
		}
		return activity.Record(ctx, tx, updated(cur, out)...)
	})
	return out, err
}

func (s *PostgresStore) SetContent(ctx context.Context, tenantID, id uuid.UUID, c Content) (Asset, error) {
	var out Asset
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		var old string
		err := tx.QueryRow(ctx, `select storage_key from resonans_app.assets where id = $1 and deleted_at is null for update`, id).Scan(&old)
		if errors.Is(err, pgx.ErrNoRows) {
			return classifyAssetMiss(ctx, tx, id)
		}
		if err != nil {
			return fmt.Errorf("media: lock asset: %w", err)
		}
		row := tx.QueryRow(ctx, `
			update resonans_app.assets as a
			   set kind = $2, storage_key = $3, mime = $4, size_bytes = $5, width = $6, height = $7,
			       pages = $8, content_hash = $9, variants_failed = false, updated_at = now()
			 where id = $1 and deleted_at is null
			returning `+assetColumns,
			id, c.Kind, c.StorageKey, c.Mime, c.SizeBytes, c.Width, c.Height, c.Pages, c.Hash)
		if out, err = scanAsset(row); err != nil {
			return err
		}
		if old == c.StorageKey {
			return nil
		}
		if err := activity.Record(ctx, tx, activity.MediaReplaced.In(tenantID, id, typeOf(out))); err != nil {
			return err
		}
		return QueueDeletion(ctx, tx, tenantID, old)
	})
	return out, err
}

// SameContent implements Store.
func (s *PostgresStore) SameContent(ctx context.Context, tenantID uuid.UUID, hash string, size int64, limit int) ([]Asset, error) {
	var out []Asset
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "select "+assetColumns+` from resonans_app.assets a
			where a.tenant_id = $1 and a.size_bytes = $2 and a.deleted_at is null and a.content_hash in ($3, '')
			order by (a.content_hash = $3) desc, a.created_at desc, a.id limit $4`, tenantID, size, hash, limit)
		if err != nil {
			return fmt.Errorf("media: same content: %w", err)
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Asset, error) { return scanAsset(r) })
		return err
	})
	return out, err
}

// SetFacts implements Store.
func (s *PostgresStore) SetFacts(ctx context.Context, a Asset, f Facts) error {
	return s.inTx(ctx, a.TenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			update resonans_app.assets
			   set content_hash = coalesce($3, content_hash), variants_failed = coalesce($4, variants_failed)
			 where id = $1 and storage_key = $2`, a.ID, a.StorageKey, f.Hash, f.VariantsFailed)
		if err != nil {
			return fmt.Errorf("media: set facts: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// classifyAssetMiss answers why a lookup found nothing: the row is in the bin,
// or it does not exist for this tenant. It MUST run inside the caller's
// transaction, because that is where the tenant GUC is set — outside it, this
// query would either fail or answer about another tenant's row.
func classifyAssetMiss(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	var exists bool
	if err := tx.QueryRow(ctx,
		"select true from resonans_app.assets where id = $1 and deleted_at is not null", id,
	).Scan(&exists); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("media: classify miss: %w", err)
	}
	return ErrDeleted
}

// SoftDelete moves the asset to the bin. The `deleted_at is null` in the WHERE
// is what makes a second delete report ErrDeleted instead of silently rewriting
// the original timestamp.
func (s *PostgresStore) SoftDelete(ctx context.Context, tenantID, id uuid.UUID) (Asset, error) {
	var out Asset
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `
			update resonans_app.assets as a set deleted_at = now()
			where id = $1 and deleted_at is null
			returning `+assetColumns, id)
		var scanErr error
		out, scanErr = scanAsset(row)
		if errors.Is(scanErr, ErrNotFound) {
			return classifyAssetMiss(ctx, tx, id)
		}
		if scanErr != nil {
			return scanErr
		}
		return activity.Record(ctx, tx, fileEntry(activity.MediaDeleted, tenantID, id))
	})
	return out, err
}

// Purge removes an asset in the bin and queues its bytes for deletion, in one
// transaction.
func (s *PostgresStore) Purge(ctx context.Context, tenantID, id uuid.UUID) (Asset, error) {
	var out Asset
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		var err error
		out, err = scanAsset(tx.QueryRow(ctx, `
			delete from resonans_app.assets as a where id = $1 and deleted_at is not null
			returning `+assetColumns, id))
		if errors.Is(err, ErrNotFound) {
			var live bool
			if err := tx.QueryRow(ctx, `select true from resonans_app.assets where id = $1`, id).Scan(&live); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrNotFound
				}
				return fmt.Errorf("media: classify purge: %w", err)
			}
			return ErrNotDeleted
		}
		if err != nil {
			return err
		}
		if err := QueueDeletion(ctx, tx, tenantID, out.StorageKey); err != nil {
			return err
		}
		return activity.Record(ctx, tx, fileEntry(activity.MediaPurged, tenantID, id))
	})
	return out, err
}

// PurgeBin removes for good the files of one project that went to the bin
// before before, and queues their bytes for deletion, in one transaction. It
// reports how many files went.
func (s *PostgresStore) PurgeBin(ctx context.Context, tenantID uuid.UUID, before time.Time) (int, error) {
	var n int
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			with gone as (
				delete from resonans_app.assets where deleted_at < $1 returning id, storage_key, tenant_id
			), queued as (
				insert into resonans_app.storage_deletions (storage_key, tenant_id)
				select storage_key, tenant_id from gone
				on conflict (storage_key) do nothing
			)
			select id from gone`, before)
		if err != nil {
			return fmt.Errorf("media: purge bin: %w", err)
		}
		gone, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (activity.Entry, error) {
			var id uuid.UUID
			err := row.Scan(&id)
			return fileEntry(activity.MediaPurged, tenantID, id), err
		})
		if err != nil {
			return fmt.Errorf("media: purge bin: %w", err)
		}
		n = len(gone)
		return activity.Record(ctx, tx, gone...)
	})
	return n, err
}

// QueueDeletion adds a stored file to the deletion queue, in the caller's
// transaction under the project's scope.
func QueueDeletion(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, key string) error {
	if _, err := tx.Exec(ctx, `insert into resonans_app.storage_deletions (storage_key, tenant_id) values ($1, $2)
		on conflict (storage_key) do nothing`, key, tenantID); err != nil {
		return fmt.Errorf("media: queue file deletion: %w", err)
	}
	return nil
}

// inSweepTx runs fn under the sweep scope, which reads and settles queued
// deletions of every project.
func (s *PostgresStore) inSweepTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("media: begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := rls.Set(ctx, tx, "app.storage_sweep", "on"); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("media: commit tx: %w", err)
	}
	return nil
}

// DueDeletions implements DeletionQueue.
func (s *PostgresStore) DueDeletions(ctx context.Context, limit int) ([]Deletion, error) {
	var out []Deletion
	err := s.inSweepTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select storage_key, tenant_id, attempts from resonans_app.storage_deletions
			where next_attempt_at <= now() order by next_attempt_at, storage_key limit $1`, limit)
		if err != nil {
			return fmt.Errorf("media: due deletions: %w", err)
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Deletion, error) {
			var d Deletion
			return d, r.Scan(&d.Key, &d.TenantID, &d.Attempts)
		})
		return err
	})
	return out, err
}

// DeletionDone implements DeletionQueue.
func (s *PostgresStore) DeletionDone(ctx context.Context, d Deletion) error {
	return s.inSweepTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from resonans_app.storage_deletions where storage_key = $1`, d.Key); err != nil {
			return fmt.Errorf("media: deletion done: %w", err)
		}
		return nil
	})
}

// DeletionFailed implements DeletionQueue.
func (s *PostgresStore) DeletionFailed(ctx context.Context, d Deletion, next time.Time, reason string) error {
	return s.inSweepTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update resonans_app.storage_deletions
			set attempts = $2, next_attempt_at = $3, last_error = left($4, 500) where storage_key = $1`,
			d.Key, d.Attempts, next, reason); err != nil {
			return fmt.Errorf("media: deletion failed: %w", err)
		}
		return nil
	})
}

// Restore brings the asset back out of the bin.
func (s *PostgresStore) Restore(ctx context.Context, tenantID, id uuid.UUID) (Asset, error) {
	var out Asset
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `
			update resonans_app.assets as a set deleted_at = null
			where id = $1 and deleted_at is not null
			returning `+assetColumns, id)
		var scanErr error
		out, scanErr = scanAsset(row)
		if errors.Is(scanErr, ErrNotFound) {
			// Nothing to restore: either it is already live, or it is not ours.
			var live bool
			if err := tx.QueryRow(ctx,
				"select true from resonans_app.assets where id = $1 and deleted_at is null", id,
			).Scan(&live); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrNotFound
				}
				return fmt.Errorf("media: classify restore: %w", err)
			}
			return ErrNotDeleted
		}
		if scanErr != nil {
			return scanErr
		}
		return activity.Record(ctx, tx, fileEntry(activity.MediaRestored, tenantID, id))
	})
	return out, err
}

const folderColumns = `f.id, f.tenant_id, f.name,
	(select count(*) from resonans_app.assets a where a.folder_id = f.id and a.deleted_at is null),
	f.created_at, f.updated_at`

func (s *PostgresStore) ListFolders(ctx context.Context, tenantID uuid.UUID) ([]Folder, error) {
	out := make([]Folder, 0)
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "select "+folderColumns+" from resonans_app.asset_folders f order by lower(f.name), f.id")
		if err != nil {
			return fmt.Errorf("media: list folders: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			f, err := scanFolder(rows)
			if err != nil {
				return err
			}
			out = append(out, f)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *PostgresStore) CreateFolder(ctx context.Context, tenantID uuid.UUID, name string) (Folder, error) {
	var out Folder
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `insert into resonans_app.asset_folders as f (tenant_id, name) values ($1, $2)
			returning `+folderColumns, tenantID, name)
		var err error
		if out, err = scanFolder(row); err != nil {
			return nameErr(err)
		}
		return activity.Record(ctx, tx, folderEntry(activity.MediaFolderCreated, out))
	})
	return out, err
}

func (s *PostgresStore) RenameFolder(ctx context.Context, tenantID, id uuid.UUID, name string) (Folder, error) {
	var out Folder
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		var was string
		err := tx.QueryRow(ctx, `select name from resonans_app.asset_folders where id = $1 for update`, id).Scan(&was)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrFolderNotFound
		}
		if err != nil {
			return fmt.Errorf("media: lock folder: %w", err)
		}
		row := tx.QueryRow(ctx, `update resonans_app.asset_folders as f set name = $2, updated_at = now()
			where id = $1 returning `+folderColumns, id, name)
		if out, err = scanFolder(row); err != nil || out.Name == was {
			return nameErr(err)
		}
		return activity.Record(ctx, tx, folderEntry(activity.MediaFolderRenamed, out))
	})
	return out, err
}

func (s *PostgresStore) DeleteFolder(ctx context.Context, tenantID, id uuid.UUID) error {
	return s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		// The lock keeps a file from moving in between the count and the delete.
		var n int
		f := Folder{ID: id, TenantID: tenantID}
		err := tx.QueryRow(ctx, `select f.name, (select count(*) from resonans_app.assets a
				where a.folder_id = f.id and a.deleted_at is null)
			from resonans_app.asset_folders f where f.id = $1 for update`, id).Scan(&f.Name, &n)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrFolderNotFound
		}
		if err != nil {
			return fmt.Errorf("media: count folder: %w", err)
		}
		if n > 0 {
			return &FolderNotEmptyError{Count: n}
		}
		if _, err := tx.Exec(ctx, "update resonans_app.assets set folder_id = null where folder_id = $1", id); err != nil {
			return fmt.Errorf("media: empty folder: %w", err)
		}
		if _, err := tx.Exec(ctx, "delete from resonans_app.asset_folders where id = $1", id); err != nil {
			return folderErr(err)
		}
		return activity.Record(ctx, tx, folderEntry(activity.MediaFolderDeleted, f))
	})
}

// Candidates implements DocumentSource: the project's documents (bin
// included) that hold one of the ids as a JSON string anywhere in the body or
// in the body of their pending draft.
func (s *PostgresStore) Candidates(ctx context.Context, tenantID uuid.UUID, ids []uuid.UUID) ([]DocumentRef, error) {
	out := make([]DocumentRef, 0)
	strs := make([]string, len(ids))
	for i, id := range ids {
		strs[i] = id.String()
	}
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			select d.id, d.type, d.title, d.slug, d.status, d.deleted_at is not null, d.body, dr.body
			  from resonans_app.documents d
			  left join resonans_app.document_drafts dr on dr.tenant_id = d.tenant_id and dr.document_id = d.id
			 where exists (select 1 from unnest($1::text[]) as i(id), (values (d.body), (dr.body)) as b(body)
			               where jsonb_path_exists(b.body, '$.** ? (@ == $id)', jsonb_build_object('id', i.id)))`, strs)
		if err != nil {
			return fmt.Errorf("media: usage: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var d DocumentRef
			var body, pending json.RawMessage
			if err := rows.Scan(&d.ID, &d.Type, &d.Title, &d.Slug, &d.Status, &d.Deleted, &body, &pending); err != nil {
				return fmt.Errorf("media: usage scan: %w", err)
			}
			d.Bodies = []json.RawMessage{body}
			if pending != nil {
				d.Bodies = append(d.Bodies, pending)
			}
			out = append(out, d)
		}
		return rows.Err()
	})
	return out, err
}

type scanner interface {
	Scan(dest ...any) error
}

func scanAsset(sc scanner) (Asset, error) {
	var a Asset
	var focus []byte
	if err := sc.Scan(
		&a.ID, &a.TenantID, &a.Kind, &a.StorageKey, &a.Filename, &a.Mime,
		&a.SizeBytes, &a.Width, &a.Height, &a.FolderID, &a.Alt, &a.Copyright,
		&focus, &a.Tags, &a.CreatedAt, &a.UpdatedAt, &a.DeletedAt,
		&a.AltTexts, &a.Decorative, &a.ContentHash, &a.Pages, &a.VariantsFailed,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Asset{}, ErrNotFound
		}
		return Asset{}, err
	}
	a.Focus = parseFocus(focus)
	if a.Tags == nil {
		a.Tags = []string{}
	}
	return a, nil
}

func scanFolder(sc scanner) (Folder, error) {
	var f Folder
	if err := sc.Scan(&f.ID, &f.TenantID, &f.Name, &f.Count, &f.CreatedAt, &f.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Folder{}, ErrFolderNotFound
		}
		return Folder{}, err
	}
	return f, nil
}

// focusJSON stores a focus point in the hotspot column; {} when unset.
func focusJSON(f *Focus) []byte {
	if f == nil {
		return []byte(`{}`)
	}
	b, _ := json.Marshal(f) // two floats cannot fail to marshal
	return b
}

// parseFocus reads the hotspot column; anything but {x, y} is no focus point.
func parseFocus(b []byte) *Focus {
	var raw map[string]float64
	if json.Unmarshal(b, &raw) != nil {
		return nil
	}
	x, okX := raw["x"]
	y, okY := raw["y"]
	if !okX || !okY {
		return nil
	}
	f := Focus{X: x, Y: y}
	if !f.Valid() {
		return nil
	}
	return &f
}

// folderErr turns a foreign-key violation (a folder that is not this
// project's, or no longer exists) into ErrFolderNotFound.
func folderErr(err error) error {
	var pg *pgconn.PgError
	// The tag trigger raises 23503 too; it names itself, a folder key does not.
	if errors.As(err, &pg) && pg.ConstraintName == unknownTagConstraint {
		return &UnknownTagError{Tag: strings.TrimPrefix(pg.Message, "unknown tag ")}
	}
	if errors.As(err, &pg) && pg.Code == "23503" {
		return ErrFolderNotFound
	}
	return err
}

// nameErr turns the unique name index into ErrFolderNameTaken.
func nameErr(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return ErrFolderNameTaken
	}
	return err
}
