// Package duplicate copies a project to a new one (US-R319): its components,
// lists, tags, global settings and the settings that shape content, and by
// choice its pages and media. docs/project-duplicate.md says what is copied.
//
// Row security sees two projects here. The one that is copied is read in one
// transaction, of one moment and read only, in its own scope. The new one is
// written in short transactions in its scope, each only while this process
// holds the job. No transaction sees both.
package duplicate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/jobs"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/rls"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/spool"
)

// CodeNoContent is the job's error code when the storage cannot read its files
// back, so the content cannot be copied.
const CodeNoContent = "content_unavailable"

// How many rows are written at a time, and how many bytes of them. It bounds
// what is in memory.
const (
	batchRows  = 200
	batchBytes = 1 << 20
)

// Copier copies projects.
type Copier struct {
	Pool *pgxpool.Pool
	Jobs *jobs.Store
	// Files is nil when the storage cannot read its files back. A project is
	// then copied without its content.
	Files media.PrivateStore
	Model Model
	Log   *slog.Logger
}

// file is a media file to copy.
type file struct {
	Asset    uuid.UUID
	From, To string
	Size     int64
}

// copying is one copy being made.
type copying struct {
	*Copier
	job      jobs.Job
	from, to uuid.UUID
	content  bool
	// globals are the types of the global settings that are copied without
	// the content.
	globals  []string
	ids      ids
	files    *spool.List[file]
	done     int64
	total    int64
	progress func(done, total int64)
}

// Run does a job of the kind jobs.KindCopy. It returns how many bytes of media
// it copied.
func (c *Copier) Run(ctx context.Context, j jobs.Job, progress func(done, total int64)) (int64, error) {
	var in jobs.CopyInput
	if err := json.Unmarshal(j.Input, &in); err != nil {
		return 0, fmt.Errorf("duplicate: input: %w", err)
	}
	if in.Content && c.Files == nil {
		return 0, &jobs.Failure{Code: CodeNoContent, Err: errors.New("the storage cannot read its files back")}
	}
	files, err := spool.New[file]()
	if err != nil {
		return 0, err
	}
	defer files.Close()
	x := &copying{
		Copier: c, job: j, from: j.TenantID, to: *j.TargetID, content: in.Content,
		ids: ids{j.TenantID: *j.TargetID}, files: files, progress: progress,
	}
	if err := x.rows(ctx); err != nil {
		return 0, err
	}
	var size int64
	err = files.Each(func(f file) error {
		n, err := x.file(ctx, f)
		size += n
		if err != nil {
			return fmt.Errorf("duplicate: file %s: %w", f.Asset, err)
		}
		return nil
	})
	return size, jobs.StorageErr(err)
}

func (x *copying) step(n int64) {
	x.done += n
	x.progress(x.done, x.total)
}

// rows copies everything in Postgres.
func (x *copying) rows(ctx context.Context) error {
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	return pgx.BeginTxFunc(ctx, x.Pool, opts, func(src pgx.Tx) error {
		// The components are read by their own store, not in src. The lock keeps
		// them as they are until they are copied, and src sees the moment of
		// its first query, which is under the lock too.
		err := x.Jobs.Held(ctx, x.job, func(tx pgx.Tx) error {
			if err := content.LockModel(ctx, tx, x.from, false); err != nil {
				return err
			}
			if err := rls.Set(ctx, src, "app.tenant_id", x.from.String()); err != nil {
				return err
			}
			if err := x.survey(ctx, src); err != nil {
				return err
			}
			if err := x.Model.copyWhole(ctx, x.from, x.to, x.ids.raw); err != nil {
				return fmt.Errorf("duplicate: components: %w", err)
			}
			return nil
		})
		if err != nil {
			return err
		}
		for _, t := range tables {
			if t.content && !x.content {
				continue
			}
			if err := x.table(ctx, src, t, insertSQL(t), x.from); err != nil {
				return fmt.Errorf("duplicate: %s: %w", t.name, err)
			}
		}
		if err := x.table(ctx, src, documents, documentsSQL, x.from, x.content, x.globals); err != nil {
			return fmt.Errorf("duplicate: documents: %w", err)
		}
		return nil
	})
}

// survey finds what there is to copy, gives each its new id, and counts it.
func (x *copying) survey(ctx context.Context, src pgx.Tx) error {
	if err := x.findGlobals(ctx, src); err != nil {
		return err
	}
	var id uuid.UUID
	var copied bool
	var key string
	each := func(q string, dst []any, fn func(), args ...any) error {
		rows, err := src.Query(ctx, q, append([]any{x.from}, args...)...)
		if err != nil {
			return err
		}
		_, err = pgx.ForEachRow(rows, dst, func() error { fn(); return nil })
		return err
	}
	note := func() {
		if copied {
			x.ids.copied(id)
			x.total++
		} else {
			x.ids.left(id)
		}
	}
	err := errors.Join(
		each(`select id, deleted_at is null and ($2 or type = any($3)) from resonans_app.documents where tenant_id = $1`,
			[]any{&id, &copied}, note, x.content, x.globals),
		each(`select id, $2::boolean from resonans_app.document_folders where tenant_id = $1
			union all select id, $2 from resonans_app.asset_folders where tenant_id = $1`, []any{&id, &copied}, note, x.content),
		each(`select id, storage_key, $2 and deleted_at is null from resonans_app.assets where tenant_id = $1`,
			[]any{&id, &key, &copied}, func() {
				note()
				// The file has an id of its own, which is in its address.
				if id = media.KeyID(key); id != uuid.Nil && copied {
					x.ids.copied(id)
				} else if id != uuid.Nil {
					x.ids.left(id)
				}
			}, x.content),
	)
	if err != nil {
		return fmt.Errorf("duplicate: survey: %w", err)
	}
	if x.content {
		var steps int64
		if err := src.QueryRow(ctx, `select `+jobs.StepsSQL("size_bytes")+` from resonans_app.assets where tenant_id = $1 and deleted_at is null`,
			x.from).Scan(&steps); err != nil {
			return fmt.Errorf("duplicate: survey: %w", err)
		}
		x.total += steps
	}
	x.step(0)
	return nil
}

// findGlobals finds the global settings that are not navigations: a navigation
// comes with the pages it leads to.
func (x *copying) findGlobals(ctx context.Context, src pgx.Tx) error {
	x.globals = []string{}
	rows, err := src.Query(ctx, `select name, kind, fields from resonans_app.components where tenant_id = $1 and kind = 'global'`, x.from)
	if err != nil {
		return fmt.Errorf("duplicate: global settings: %w", err)
	}
	var c schema.Component
	_, err = pgx.ForEachRow(rows, []any{&c.Name, &c.Kind, &c.Fields}, func() error {
		if !c.IsNavigation() {
			x.globals = append(x.globals, c.Name)
		}
		c = schema.Component{}
		return nil
	})
	if err != nil {
		return fmt.Errorf("duplicate: global settings: %w", err)
	}
	return nil
}

func insertSQL(t table) string {
	return `insert into resonans_app.` + t.name + ` (` + t.columns + `)
		select ` + t.columns + ` from jsonb_populate_recordset(null::resonans_app.` + t.name + `, $1::jsonb)`
}

// documentsSQL also begins the history of each page, as making one by hand does.
var documentsSQL = `with d as (` + insertSQL(documents) + ` returning *)
	insert into resonans_app.document_versions (tenant_id, document_id, version, title, slug, body, status, action, editor)
	select tenant_id, id, version, title, slug, body, status, '` + content.ActionCreated + `', coalesce(changed_by, '') from d`

// table copies the rows of a table, some at a time.
func (x *copying) table(ctx context.Context, src pgx.Tx, t table, insert string, args ...any) error {
	rows, err := src.Query(ctx, `select row_to_json(r)::text from (select `+t.read+` from `+t.from+`) r`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	batch, size := []any{}, 0
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		data, err := json.Marshal(batch)
		if err != nil {
			return err
		}
		if err := x.write(ctx, insert, data); err != nil {
			return err
		}
		x.step(int64(len(batch)))
		batch, size = batch[:0], 0
		return nil
	}
	for rows.Next() {
		data := rows.RawValues()[0]
		row, err := x.row(t, data)
		if err != nil {
			return err
		}
		batch, size = append(batch, row), size+len(data)
		if len(batch) >= batchRows || size >= batchBytes {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return flush()
}

// pointers are the columns that may lead to something that is not copied, and
// are empty then. A name that happens to hold such an id only loses the id.
var pointers = []string{"home_document_id", "folder_id"}

// row is one row as the copy has it.
func (x *copying) row(t table, data []byte) (any, error) {
	v, err := decode(data)
	if err != nil {
		return nil, err
	}
	row, _ := v.(map[string]any)
	key, _ := row["storage_key"].(string)
	size, _ := row["size_bytes"].(json.Number)
	id, _ := row["id"].(string)
	for col, v := range row {
		to, keep := x.ids.value(v)
		if !keep && slices.Contains(pointers, col) {
			to = nil
		}
		row[col] = to
	}
	if key == "" {
		return row, nil
	}
	n, err := size.Int64()
	if err != nil {
		return nil, fmt.Errorf("size: %w", err)
	}
	name := x.ids[media.KeyID(key)]
	if name == uuid.Nil {
		name = uuid.New()
	}
	f := file{Asset: uuid.MustParse(id), From: key, To: media.CopyKey(key, x.to, name), Size: n}
	row["storage_key"] = f.To
	return row, x.files.Add(f)
}

// write runs one insert in the new project, by the person who asked for it.
func (x *copying) write(ctx context.Context, insert string, rows []byte) error {
	return x.Jobs.Held(ctx, x.job, func(tx pgx.Tx) error {
		if err := rls.Set(ctx, tx, "app.tenant_id", x.to.String(), "app.actor", x.job.RequestedBy.String()); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, insert, string(rows))
		return err
	})
}

// file copies one media file. One the storage does not have is counted: the
// page that shows it is the same in both projects.
func (x *copying) file(ctx context.Context, f file) (int64, error) {
	r, _, err := x.Files.Open(f.From)
	if errors.Is(err, fs.ErrNotExist) {
		x.Log.Warn("project.copy.file_missing", "tenant", x.from.String(), "job", x.job.ID.String(), "asset", f.Asset.String())
		x.step(jobs.FileSteps(f.Size))
		return 0, x.Jobs.AddMissing(ctx, x.job)
	}
	if err != nil {
		return 0, err
	}
	defer func() { _ = r.Close() }()
	w, err := x.Files.Create(f.To)
	if err != nil {
		return 0, err
	}
	n, err := jobs.CopyFile(ctx, w, r, f.Size, x.step)
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	return n, errors.Join(err, x.claim(ctx, f.To))
}

// claim makes sure that the file at key has a row that leads to it. While the
// job is held it has. When it is not, another process may have taken the row
// away before the file was there, and nobody else would delete the file.
func (x *copying) claim(ctx context.Context, key string) error {
	ctx = context.WithoutCancel(ctx)
	err := x.Jobs.Held(ctx, x.job, func(pgx.Tx) error { return nil })
	if !errors.Is(err, jobs.ErrLost) {
		return err
	}
	return errors.Join(err, pgx.BeginFunc(ctx, x.Pool, func(tx pgx.Tx) error {
		if err := rls.Set(ctx, tx, "app.tenant_id", x.to.String()); err != nil {
			return err
		}
		return media.QueueDeletion(ctx, tx, x.to, key)
	}))
}
