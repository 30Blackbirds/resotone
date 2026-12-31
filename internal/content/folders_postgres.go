package content

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/activity"
)

// A change of folders takes the project's model lock alone, and a write of a
// document shares it (LockModel). So a document is never put in a folder that
// is being renamed or deleted, and its address is never read half way.

// inFolderTx is inTx for a change of folders.
func (s *PostgresStore) inFolderTx(ctx context.Context, tenantID uuid.UUID, fn func(pgx.Tx) error) error {
	return s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		if err := LockModel(ctx, tx, tenantID, true); err != nil {
			return err
		}
		return fn(tx)
	})
}

const folderQuery = `
	select f.id, f.parent_id, f.name, f.path, f.created_at, f.updated_at,
	       count(d.id), count(d.id) filter (where d.status = 'published')
	from resonans_app.document_folders f
	left join resonans_app.documents d
	  on d.tenant_id = f.tenant_id and d.folder_id = f.id and d.deleted_at is null
	where $1::uuid is null or f.id = $1
	group by f.id
	order by lower(f.name), f.path`

// readFolders reads one folder, or all of them when id is nil.
func readFolders(ctx context.Context, tx pgx.Tx, id *uuid.UUID) ([]Folder, error) {
	rows, err := tx.Query(ctx, folderQuery, id)
	if err != nil {
		return nil, fmt.Errorf("content: folders: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (f Folder, err error) {
		err = row.Scan(&f.ID, &f.ParentID, &f.Name, &f.Path, &f.CreatedAt, &f.UpdatedAt, &f.Pages, &f.Published)
		return f, err
	})
	if err != nil {
		return nil, fmt.Errorf("content: folders: %w", err)
	}
	return out, nil
}

func readFolder(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Folder, error) {
	fs, err := readFolders(ctx, tx, &id)
	if err != nil {
		return Folder{}, err
	}
	if len(fs) == 0 {
		return Folder{}, ErrFolderNotFound
	}
	return fs[0], nil
}

// Folders implements Folders.
func (s *PostgresStore) Folders(ctx context.Context, tenantID uuid.UUID) ([]Folder, error) {
	var out []Folder
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) (err error) {
		out, err = readFolders(ctx, tx, nil)
		return err
	})
	return out, err
}

// folders is how tx looks up a folder.
func (s *PostgresStore) folders(ctx context.Context, tx pgx.Tx) folderFinder {
	return folderFinder{
		byID: func(id uuid.UUID) (path string, err error) {
			err = tx.QueryRow(ctx, `select path from resonans_app.document_folders where id = $1`, id).Scan(&path)
			if errors.Is(err, pgx.ErrNoRows) {
				return "", ErrFolderNotFound
			}
			if err != nil {
				return "", fmt.Errorf("content: read folder: %w", err)
			}
			return path, nil
		},
		byPath: func(path string) (id uuid.UUID, err error) {
			err = tx.QueryRow(ctx, `select id from resonans_app.document_folders where path = $1`, path).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				return uuid.Nil, &NoFolderError{Path: path}
			}
			if err != nil {
				return uuid.Nil, fmt.Errorf("content: read folder: %w", err)
			}
			return id, nil
		},
	}
}

// pathFree is a FolderTakenError when another folder has path.
func pathFree(ctx context.Context, tx pgx.Tx, id uuid.UUID, path string) error {
	var name string
	err := tx.QueryRow(ctx, `select name from resonans_app.document_folders where path = $1 and id <> $2`, path, id).Scan(&name)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil
	case err != nil:
		return fmt.Errorf("content: check folder: %w", err)
	}
	return &FolderTakenError{Name: name}
}

// CreateFolder implements Folders.
func (s *PostgresStore) CreateFolder(ctx context.Context, tenantID uuid.UUID, name string, parent *uuid.UUID) (Folder, error) {
	name, path, err := cleanFolderName(name)
	if err != nil {
		return Folder{}, err
	}
	var out Folder
	err = s.inFolderTx(ctx, tenantID, func(tx pgx.Tx) error {
		if parent != nil {
			above, err := s.folders(ctx, tx).byID(*parent)
			if err != nil {
				return err
			}
			if folderDepth(above) >= MaxFolderDepth {
				return ErrFolderDepth
			}
			path = joinSlug(above, path)
		}
		if err := pathFree(ctx, tx, uuid.Nil, path); err != nil {
			return err
		}
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `
			insert into resonans_app.document_folders (tenant_id, parent_id, name, path)
			values ($1, $2, $3, $4) returning id`, tenantID, parent, name, path).Scan(&id); err != nil {
			return fmt.Errorf("content: create folder: %w", err)
		}
		if out, err = readFolder(ctx, tx, id); err != nil {
			return err
		}
		return activity.Record(ctx, tx, folderEntry(activity.FolderCreated, tenantID, out))
	})
	return out, err
}

// RenameFolder implements Folders.
func (s *PostgresStore) RenameFolder(ctx context.Context, tenantID, id uuid.UUID, name string) (Folder, error) {
	name, part, err := cleanFolderName(name)
	if err != nil {
		return Folder{}, err
	}
	var out Folder
	err = s.inFolderTx(ctx, tenantID, func(tx pgx.Tx) error {
		was, err := readFolder(ctx, tx, id)
		if err != nil {
			return err
		}
		old := was.Path
		above, _ := SplitSlug(old)
		path := joinSlug(above, part)
		if err := pathFree(ctx, tx, id, path); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			update resonans_app.document_folders set
			  path = $3 || substr(path, length($2) + 1),
			  name = case when id = $1 then $4 else name end,
			  updated_at = now()
			where id = $1 or starts_with(path, $2 || '/')
			returning id`, id, old, path, name)
		if err != nil {
			return fmt.Errorf("content: rename folder: %w", err)
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return fmt.Errorf("content: rename folder: %w", err)
		}
		if path != old {
			if err := followFolders(ctx, tx, ids); err != nil {
				return err
			}
		}
		if out, err = readFolder(ctx, tx, id); err != nil || out.Name == was.Name {
			return err
		}
		return activity.Record(ctx, tx, folderEntry(activity.FolderRenamed, tenantID, out))
	})
	return out, mapSlugViolation(err)
}

// movedPages is the documents outside the bin in the folders $1, each with the
// address its folder gives it.
const movedPages = `with moved as (
	select d.id, d.dataset, d.type, d.status, coalesce(dr.title, d.title) as title,
	       f.path || '/' || regexp_replace(coalesce(dr.slug, d.slug), '^.*/', '') as slug
	from resonans_app.documents d
	join resonans_app.document_folders f on f.tenant_id = d.tenant_id and f.id = d.folder_id
	left join resonans_app.document_drafts dr on dr.tenant_id = d.tenant_id and dr.document_id = d.id
	where d.folder_id = any($1) and d.deleted_at is null) `

// followFolders gives the pages in the folders the addresses the folders give
// them: in the draft of a page that is live, which gets one when it has none,
// and in the page itself when it is not. No version moves and History says
// nothing, so a person who has one of the pages open can still save.
func followFolders(ctx context.Context, tx pgx.Tx, folders []uuid.UUID) error {
	// The bin is the one write that does not wait for the model lock.
	if _, err := tx.Exec(ctx, `select 1 from resonans_app.documents
		where folder_id = any($1) and deleted_at is null order by id for update`, folders); err != nil {
		return fmt.Errorf("content: lock the folder's pages: %w", err)
	}
	var title string
	err := tx.QueryRow(ctx, movedPages+`select title from moved where length(slug) > $2 order by title limit 1`, folders, maxSlug).Scan(&title)
	if err == nil {
		return &AddressTooLongError{Title: title}
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("content: check addresses: %w", err)
	}
	// An address is taken by what is live at it, also a page that moves along,
	// and by the address of any page that stays.
	var h slugHolder
	err = tx.QueryRow(ctx, movedPages+`
		select h.id, coalesce(dr.title, h.title) from (
		  select d.id, d.tenant_id, d.title from moved m
		  join resonans_app.documents d on d.dataset = m.dataset and d.type = m.type and d.slug = m.slug
		  where d.id <> m.id and d.deleted_at is null
		    and (d.status = 'published' or not coalesce(d.folder_id = any($1), false))
		  union all
		  select d.id, d.tenant_id, d.title from moved m
		  join resonans_app.document_drafts o on o.slug = m.slug
		  join resonans_app.documents d on d.tenant_id = o.tenant_id and d.id = o.document_id
		    and d.dataset = m.dataset and d.type = m.type
		  where d.id <> m.id and d.deleted_at is null and not coalesce(d.folder_id = any($1), false)
		) h
		left join resonans_app.document_drafts dr on dr.tenant_id = h.tenant_id and dr.document_id = h.id
		order by 2 limit 1`, folders).Scan(&h.ID, &h.Title)
	if err == nil {
		return &SlugTakenError{By: h}
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("content: check addresses: %w", err)
	}
	for _, step := range []struct {
		what, sql string
		args      []any
	}{
		{"pages", movedPages + `update resonans_app.documents d set slug = m.slug, updated_at = now()
			from moved m where d.id = m.id and m.status <> 'published' and d.slug <> m.slug`, nil},
		{"drafts", movedPages + `update resonans_app.document_drafts dr set slug = m.slug, updated_at = now()
			from moved m where dr.document_id = m.id and dr.slug <> m.slug`, nil},
		{"new drafts", movedPages + `insert into resonans_app.document_drafts (tenant_id, document_id, title, slug, body, editor)
			select d.tenant_id, d.id, d.title, m.slug, d.body, $2
			from moved m join resonans_app.documents d on d.id = m.id
			where m.status = 'published' and d.slug <> m.slug
			on conflict (tenant_id, document_id) do nothing`, []any{changeFrom(ctx).Editor}},
		// A folder that got its old name back leaves nothing to publish.
		{"unchanged drafts", `delete from resonans_app.document_drafts dr using resonans_app.documents d
			where d.tenant_id = dr.tenant_id and d.id = dr.document_id and d.folder_id = any($1) and d.deleted_at is null
			  and d.status = 'published' and dr.slug = d.slug and dr.title = d.title and dr.body = d.body`, nil},
	} {
		if _, err := tx.Exec(ctx, step.sql, append([]any{folders}, step.args...)...); err != nil {
			return fmt.Errorf("content: address the folder's %s: %w", step.what, err)
		}
	}
	return nil
}

// DeleteFolder implements Folders.
func (s *PostgresStore) DeleteFolder(ctx context.Context, tenantID, id uuid.UUID) error {
	return s.inFolderTx(ctx, tenantID, func(tx pgx.Tx) error {
		f, err := readFolder(ctx, tx, id)
		if err != nil {
			return err
		}
		var below int
		if err := tx.QueryRow(ctx, `select count(*) from resonans_app.document_folders where parent_id = $1`, id).Scan(&below); err != nil {
			return fmt.Errorf("content: folders below: %w", err)
		}
		if f.Pages > 0 || below > 0 {
			return &FolderNotEmptyError{Pages: f.Pages, Folders: below}
		}
		if _, err := tx.Exec(ctx, `update resonans_app.documents set folder_id = null where folder_id = $1`, id); err != nil {
			return fmt.Errorf("content: empty folder: %w", err)
		}
		if _, err := tx.Exec(ctx, `delete from resonans_app.document_folders where id = $1`, id); err != nil {
			return fmt.Errorf("content: delete folder: %w", err)
		}
		return activity.Record(ctx, tx, folderEntry(activity.FolderDeleted, tenantID, f))
	})
}

// moveTo records the folder a document is in.
func moveTo(ctx context.Context, tx pgx.Tx, id uuid.UUID, folder *uuid.UUID) error {
	if _, err := tx.Exec(ctx, `update resonans_app.documents set folder_id = $2 where id = $1`, id, folder); err != nil {
		return fmt.Errorf("content: move document: %w", err)
	}
	return nil
}

// keepAddress remembers the address was, that the publish of d replaced. The
// address d has now is nobody's old one any more: the page that has an address
// answers at it, and when d leaves it, d is the last one that had it.
func keepAddress(ctx context.Context, tx pgx.Tx, was string, d Document) error {
	if _, err := tx.Exec(ctx, `delete from resonans_app.document_addresses a using resonans_app.documents d
		where a.slug = $1 and d.tenant_id = a.tenant_id and d.id = a.document_id and d.dataset = $2 and d.type = $3`,
		d.Slug, d.Dataset, d.Type); err != nil {
		return fmt.Errorf("content: drop old address: %w", err)
	}
	if was == "" || was == d.Slug {
		return nil
	}
	if _, err := tx.Exec(ctx, `insert into resonans_app.document_addresses (tenant_id, document_id, slug)
		values ($1, $2, $3) on conflict (tenant_id, document_id, slug) do update set replaced_at = now()`,
		d.TenantID, d.ID, was); err != nil {
		return fmt.Errorf("content: keep old address: %w", err)
	}
	return nil
}

// MovedTo implements Store.
func (s *PostgresStore) MovedTo(ctx context.Context, tenantID uuid.UUID, typ, slug string) (string, error) {
	var to string
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select d.slug from resonans_app.document_addresses a
			join resonans_app.documents d on d.tenant_id = a.tenant_id and d.id = a.document_id
			where a.slug = $3 and d.dataset = $1 and d.type = $2 and d.deleted_at is null and d.status = 'published'
			order by a.replaced_at desc limit 1`, DefaultDataset, typ, slug).Scan(&to)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("content: old address: %w", err)
	}
	return to, nil
}
