// Package export writes a project to one zip archive (US-R318): its content
// and settings as JSON, and its media files. docs/project-export.md describes
// the format.
//
// Nothing of the project is held in memory: rows go from Postgres into the
// archive one by one, and files in small pieces. All JSON is read in one
// transaction, so it is one moment's content; the files are copied after it,
// so none is open while they are.
package export

import (
	"archive/zip"
	"bufio"
	"compress/flate"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/jobs"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/rls"
	"github.com/30blackbirds/resotone/internal/spool"
)

const (
	// Format and FormatVersion name the archive's form in its manifest. The
	// version goes up when a reader of the last one would misread the new.
	Format        = "resotone-project"
	FormatVersion = 1
	// Keep is how long an archive is kept.
	Keep = 7 * 24 * time.Hour
)

// Exporter writes archives.
type Exporter struct {
	Pool  *pgxpool.Pool
	Files media.PrivateStore
}

// Handler does the export jobs.
func (e *Exporter) Handler() jobs.Handler {
	return jobs.Handler{
		// Not under the project's own media: an address of the library never
		// has this form.
		Key:    func(j jobs.Job) string { return "exports/" + j.TenantID.String() + "/" + uuid.NewString() + ".zip" },
		Run:    e.run,
		Keep:   Keep,
		Finish: finish,
	}
}

// finish tells in Activity that the project was exported, by whoever asked for
// it. An export that fails gives nobody anything, and is not told of.
func finish(ctx context.Context, tx pgx.Tx, j jobs.Job) error {
	var name string
	if err := tx.QueryRow(ctx, `select name from resonans_app.projects where id = $1`, j.TenantID).Scan(&name); err != nil {
		return fmt.Errorf("export: read the project: %w", err)
	}
	return activity.Record(activity.WithActor(ctx, activity.Actor{Kind: activity.ByPerson, Person: j.RequestedBy}), tx,
		activity.ProjectExported.In(j.TenantID, j.TenantID, name, activity.None{}))
}

func (e *Exporter) run(ctx context.Context, j jobs.Job, progress func(done, total int64)) (int64, error) {
	f, err := e.Files.Create(j.StorageKey)
	if err != nil {
		return 0, jobs.StorageErr(err)
	}
	size := &countingWriter{w: f}
	err = e.write(ctx, j.TenantID, size, progress)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return size.n, jobs.StorageErr(err)
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// manifest is manifest.json, the archive's table of contents.
type manifest struct {
	Format        string         `json:"format"`
	FormatVersion int            `json:"formatVersion"`
	CreatedAt     time.Time      `json:"createdAt"`
	ProjectID     uuid.UUID      `json:"projectId"`
	Files         []manifestFile `json:"files"`
	Media         manifestMedia  `json:"media"`
}

type manifestFile struct {
	Path  string `json:"path"`
	Count int64  `json:"count"`
}

type manifestMedia struct {
	Count int64 `json:"count"`
	// Missing are the files the storage did not have.
	Missing []missingFile `json:"missing"`
}

type missingFile struct {
	ID   uuid.UUID `json:"id"`
	Path string    `json:"file"`
}

// archive is one archive being written.
type archive struct {
	zip      *zip.Writer
	manifest manifest
	done     int64
	total    int64
	progress func(done, total int64)
}

func (a *archive) step(n int64) {
	a.done += n
	a.progress(a.done, a.total)
}

// write writes the project's archive to w.
func (e *Exporter) write(ctx context.Context, project uuid.UUID, w io.Writer, progress func(done, total int64)) error {
	buf := bufio.NewWriterSize(w, 256<<10)
	a := &archive{zip: zip.NewWriter(buf), progress: progress, manifest: manifest{
		Format: Format, FormatVersion: FormatVersion, ProjectID: project, Media: manifestMedia{Missing: []missingFile{}},
	}}
	a.zip.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, flate.BestSpeed) })

	// The files to copy are listed on disk, not in memory.
	list, err := spool.New[listed]()
	if err != nil {
		return fmt.Errorf("export: list of files: %w", err)
	}
	defer list.Close()
	if err := e.content(ctx, project, a, list); err != nil {
		return err
	}
	if err := list.Each(func(l listed) error {
		if err := e.copyFile(ctx, a, l); err != nil {
			return fmt.Errorf("export: file %s: %w", l.ID, err)
		}
		return nil
	}); err != nil {
		return err
	}
	if err := a.writeManifest(); err != nil {
		return err
	}
	if err := a.zip.Close(); err != nil {
		return fmt.Errorf("export: close archive: %w", err)
	}
	if err := buf.Flush(); err != nil {
		return fmt.Errorf("export: close archive: %w", err)
	}
	return nil
}

// content writes every section, and the list of the files to copy, from one
// snapshot of the database.
func (e *Exporter) content(ctx context.Context, project uuid.UUID, a *archive, list *spool.List[listed]) error {
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	return pgx.BeginTxFunc(ctx, e.Pool, opts, func(tx pgx.Tx) error {
		if err := rls.Set(ctx, tx, "app.tenant_id", project.String()); err != nil {
			return err
		}
		// Times in the archive are in UTC, whatever the server's own zone is.
		if _, err := tx.Exec(ctx, `set local time zone 'UTC'`); err != nil {
			return fmt.Errorf("export: time zone: %w", err)
		}
		if err := tx.QueryRow(ctx, `select now()`).Scan(&a.manifest.CreatedAt); err != nil {
			return fmt.Errorf("export: time: %w", err)
		}
		a.manifest.CreatedAt = a.manifest.CreatedAt.UTC()
		if err := a.count(ctx, tx, project); err != nil {
			return err
		}
		for _, s := range sections {
			if err := a.section(ctx, tx, project, s); err != nil {
				return fmt.Errorf("export: %s: %w", s.path, err)
			}
		}
		if err := listMedia(ctx, tx, project, list); err != nil {
			return fmt.Errorf("export: list of files: %w", err)
		}
		return nil
	})
}

// count finds how much there is to do.
func (a *archive) count(ctx context.Context, tx pgx.Tx, project uuid.UUID) error {
	for _, s := range sections {
		var n int64
		if err := tx.QueryRow(ctx, `select count(*) from `+s.from, project).Scan(&n); err != nil {
			return fmt.Errorf("export: count %s: %w", s.path, err)
		}
		a.manifest.Files = append(a.manifest.Files, manifestFile{Path: s.path, Count: n})
		a.total += n
	}
	var steps int64
	if err := tx.QueryRow(ctx, `select `+jobs.StepsSQL("a.size_bytes")+` from `+mediaRows, project).Scan(&steps); err != nil {
		return fmt.Errorf("export: count files: %w", err)
	}
	a.total += steps
	a.step(0)
	return nil
}

// section writes the rows of one section as they come from the database.
func (a *archive) section(ctx context.Context, tx pgx.Tx, project uuid.UUID, s section) error {
	w, err := a.create(s.path, zip.Deflate)
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `select json_build_object(`+s.fields+`)::text from `+s.from+` order by `+s.order, project)
	if err != nil {
		return err
	}
	defer rows.Close()
	sep := "[\n"
	for rows.Next() {
		if _, err := io.WriteString(w, sep); err != nil {
			return err
		}
		// The driver's own bytes, which are good until the next row.
		if _, err := w.Write(rows.RawValues()[0]); err != nil {
			return err
		}
		sep = ",\n"
		a.step(1)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	end := "\n]\n"
	if sep == "[\n" {
		end = "[]\n"
	}
	_, err = io.WriteString(w, end)
	return err
}

// create starts a file in the archive, dated when its content was read.
func (a *archive) create(path string, method uint16) (io.Writer, error) {
	return a.zip.CreateHeader(&zip.FileHeader{Name: path, Method: method, Modified: a.manifest.CreatedAt})
}

// listed is a line of the list of files to copy.
type listed struct {
	ID        uuid.UUID
	Path, Key string
	Size      int64
}

func listMedia(ctx context.Context, tx pgx.Tx, project uuid.UUID, list *spool.List[listed]) error {
	rows, err := tx.Query(ctx, `select a.id, `+mediaPath+`, a.storage_key, a.size_bytes from `+mediaRows+` order by a.id`, project)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var l listed
		if err := rows.Scan(&l.ID, &l.Path, &l.Key, &l.Size); err != nil {
			return err
		}
		if err := list.Add(l); err != nil {
			return err
		}
	}
	return rows.Err()
}

// copyFile copies one media file. One the storage does not have is written
// down as missing.
func (e *Exporter) copyFile(ctx context.Context, a *archive, l listed) error {
	f, _, err := e.Files.Open(l.Key)
	if errors.Is(err, fs.ErrNotExist) {
		a.manifest.Media.Missing = append(a.manifest.Media.Missing, missingFile{ID: l.ID, Path: l.Path})
		a.step(jobs.FileSteps(l.Size))
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	// Pictures, films and sound are compressed already.
	w, err := a.create(l.Path, zip.Store)
	if err != nil {
		return err
	}
	if _, err := jobs.CopyFile(ctx, w, f, l.Size, a.step); err != nil {
		return err
	}
	a.manifest.Media.Count++
	return nil
}

func (a *archive) writeManifest() error {
	w, err := a.create("manifest.json", zip.Deflate)
	if err != nil {
		return fmt.Errorf("export: manifest: %w", err)
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(a.manifest); err != nil {
		return fmt.Errorf("export: manifest: %w", err)
	}
	return nil
}
