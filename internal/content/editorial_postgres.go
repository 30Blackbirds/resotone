package content

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/30blackbirds/resotone/internal/activity"
)

var _ Editorial = (*PostgresStore)(nil)

// draftRow is a pending draft of a published document.
type draftRow struct {
	Title     string
	Slug      string
	Body      json.RawMessage
	Editor    string
	UpdatedAt time.Time
}

// editState is a document's live row and its pending draft, read together.
type editState struct {
	doc   Document
	draft *draftRow
}

// current is the content the editor edits: the draft, or the live row.
func (st editState) current() (title, slug string, body json.RawMessage) {
	if st.draft != nil {
		return st.draft.Title, st.draft.Slug, st.draft.Body
	}
	return st.doc.Title, st.doc.Slug, st.doc.Body
}

func (st editState) editor(s *Schedule) EditorDocument {
	title, slug, body := st.current()
	out := EditorDocument{
		ID: st.doc.ID, Type: st.doc.Type, Title: title, Slug: slug, FolderID: st.doc.FolderID,
		Body:   append(json.RawMessage(nil), body...),
		Status: editorStatus(st.doc.Status, st.draft != nil), Version: st.doc.Version,
		PublishedAt: st.doc.PublishedAt, CreatedAt: st.doc.CreatedAt, UpdatedAt: st.doc.UpdatedAt,
		Tags:     append([]string{}, st.doc.Tags...),
		Schedule: s,
	}
	if st.draft != nil {
		out.UpdatedAt = st.draft.UpdatedAt
		if st.doc.Status == StatusPublished && st.draft.Slug != st.doc.Slug {
			out.LiveSlug = st.doc.Slug
		}
	}
	return out
}

// sameContent reports whether a draft holds exactly the live content, so it
// can be dropped instead of showing "changed" for nothing.
func sameContent(d Document, title, slug string, body json.RawMessage) bool {
	if d.Title != title || d.Slug != slug {
		return false
	}
	return jsonEqual(d.Body, body)
}

func jsonEqual(a, b json.RawMessage) bool {
	if bytes.Equal(a, b) {
		return true
	}
	var va, vb any
	if json.Unmarshal(a, &va) != nil || json.Unmarshal(b, &vb) != nil {
		return false
	}
	ja, _ := json.Marshal(va)
	jb, _ := json.Marshal(vb)
	return bytes.Equal(ja, jb)
}

// loadState is readState for a document that is not in the bin. A binned one
// is ErrDeleted, so nothing edits it before it is restored.
func loadState(ctx context.Context, tx pgx.Tx, id uuid.UUID) (editState, error) {
	st, err := readState(ctx, tx, id)
	if err != nil {
		return editState{}, err
	}
	if st.doc.DeletedAt != nil {
		return editState{}, ErrDeleted
	}
	return st, nil
}

// readState reads the document's row (locked) and its draft, binned or not.
func readState(ctx context.Context, tx pgx.Tx, id uuid.UUID) (editState, error) {
	row := tx.QueryRow(ctx, "select "+documentColumns+" from resonans_app.documents where id = $1 for update", id)
	d, err := scanDocRow(ctx, row)
	if err != nil {
		return editState{}, err
	}
	st := editState{doc: d}
	var dr draftRow
	err = tx.QueryRow(ctx, `select title, slug, body, editor, updated_at
		from resonans_app.document_drafts where document_id = $1`, id).
		Scan(&dr.Title, &dr.Slug, &dr.Body, &dr.Editor, &dr.UpdatedAt)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return editState{}, fmt.Errorf("content: read draft: %w", err)
	default:
		dr.Body = readBody(ctx, d.Type, dr.Body)
		st.draft = &dr
	}
	return st, nil
}

// checkBase is ErrVersionConflict, with who saved last, when the editor's
// version is not the document's.
func checkBase(ctx context.Context, tx pgx.Tx, st editState, base *int) error {
	if base == nil || *base == st.doc.Version {
		return nil
	}
	c := &VersionConflictError{Version: st.doc.Version, UpdatedAt: st.doc.UpdatedAt}
	err := tx.QueryRow(ctx, `select editor, created_at from resonans_app.document_versions
		where document_id = $1 order by version desc limit 1`, st.doc.ID).Scan(&c.Editor, &c.UpdatedAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("content: read last editor: %w", err)
	}
	return c
}

// checkSlugFree is a SlugTakenError when another live document of the same
// type has slug, as its live slug or in its draft.
func checkSlugFree(ctx context.Context, tx pgx.Tx, d Document, slug string) error {
	var h slugHolder
	err := tx.QueryRow(ctx, `
		select d.id, coalesce(dr.title, d.title)
		from resonans_app.documents d
		left join resonans_app.document_drafts dr on dr.tenant_id = d.tenant_id and dr.document_id = d.id
		where d.deleted_at is null and d.dataset = $1 and d.type = $2 and d.id <> $3
		  and (d.slug = $4 or dr.slug = $4)
		limit 1`, d.Dataset, d.Type, d.ID, slug).Scan(&h.ID, &h.Title)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil
	case err != nil:
		return fmt.Errorf("content: check slug: %w", err)
	}
	return &SlugTakenError{By: h}
}

// withFreeSlug adds the first free slug like slug to a SlugTakenError.
func withFreeSlug(ctx context.Context, tx pgx.Tx, d Document, slug string, err error) error {
	var taken *SlugTakenError
	if !errors.As(err, &taken) {
		return err
	}
	scanErr := tx.QueryRow(ctx, `
		select c.slug from unnest($1::text[]) with ordinality as c(slug, n)
		where not exists (
		  select 1 from resonans_app.documents d
		  left join resonans_app.document_drafts dr on dr.tenant_id = d.tenant_id and dr.document_id = d.id
		  where d.deleted_at is null and d.dataset = $2 and d.type = $3 and d.id <> $4
		    and (d.slug = c.slug or dr.slug = c.slug))
		order by c.n limit 1`, SlugCandidates(slug), d.Dataset, d.Type, d.ID).Scan(&taken.Free)
	if scanErr != nil && !errors.Is(scanErr, pgx.ErrNoRows) {
		return fmt.Errorf("content: find a free slug: %w", scanErr)
	}
	return taken
}

// recordHistory appends a History entry holding the content it describes.
func recordHistory(ctx context.Context, tx pgx.Tx, d Document, action, title, slug string, body json.RawMessage, status string) error {
	_, err := tx.Exec(ctx, `
		insert into resonans_app.document_versions (tenant_id, document_id, version, title, body, status, action, editor, slug)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		d.TenantID, d.ID, d.Version, title, []byte(body), status, action, changeFrom(ctx).Editor, slug)
	if err != nil {
		return fmt.Errorf("content: record history: %w", err)
	}
	return nil
}

func (s *PostgresStore) scheduleOf(ctx context.Context, tx pgx.Tx, id uuid.UUID) (*Schedule, error) {
	var sc Schedule
	err := tx.QueryRow(ctx, `select publish_at, editor, created_at, last_error, failed_at
		from resonans_app.document_schedules where document_id = $1`, id).
		Scan(&sc.PublishAt, &sc.Editor, &sc.CreatedAt, &sc.LastError, &sc.FailedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("content: read schedule: %w", err)
	}
	return &sc, nil
}

// editorTx reads the state and builds the editor's view inside tx.
func (s *PostgresStore) editorTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (EditorDocument, error) {
	st, err := loadState(ctx, tx, id)
	if err != nil {
		return EditorDocument{}, err
	}
	sc, err := s.scheduleOf(ctx, tx, id)
	if err != nil {
		return EditorDocument{}, err
	}
	p, err := pageStateTx(ctx, tx, st.doc)
	if err != nil {
		return EditorDocument{}, err
	}
	return p.view(st.editor(sc), st.pending()), nil
}

// Draft implements Editorial.
func (s *PostgresStore) Draft(ctx context.Context, tenantID, id uuid.UUID) (EditorDocument, error) {
	var out EditorDocument
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) (err error) {
		out, err = s.editorTx(ctx, tx, id)
		return err
	})
	return out, err
}

// SaveDraft implements Editorial.
func (s *PostgresStore) SaveDraft(ctx context.Context, tenantID, id uuid.UUID, in DraftInput) (EditorDocument, error) {
	if err := in.Validate(); err != nil {
		return EditorDocument{}, err
	}
	var out EditorDocument
	err := s.inWriteTx(ctx, tenantID, func(tx pgx.Tx) error {
		st, err := loadState(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := checkBase(ctx, tx, st, in.BaseVersion); err != nil {
			return err
		}
		was := st.edited()
		title, slug, body := st.current()
		if in.Title != nil {
			title = *in.Title
		}
		if in.Slug != nil {
			slug = *in.Slug
		}
		if in.Slug != nil || in.Folder != nil {
			folder := st.doc.FolderID
			if st.doc.FolderID, slug, err = s.folders(ctx, tx).place(in.Folder, slug); err != nil {
				return err
			}
			if !sameFolder(folder, st.doc.FolderID) {
				if err := moveTo(ctx, tx, id, st.doc.FolderID); err != nil {
					return err
				}
			}
		}
		if in.Body != nil {
			if body, err = checkModel(ctx, tx, st.doc.Type, *in.Body); err != nil {
				return err
			}
		}
		if err := s.writeDraft(ctx, tx, st, title, slug, body, ActionSaved); err != nil {
			return err
		}
		now := draftSaved(st.doc, title, slug, body)
		if err := record(ctx, tx, now, saved(in.saves(), was, now)...); err != nil {
			return err
		}
		out, err = s.editorTx(ctx, tx, id)
		return err
	})
	return out, mapSlugViolation(err)
}

// writeDraft stores title, slug and body as the editor's draft and records
// the History entry. A live document keeps serving its content.
func (s *PostgresStore) writeDraft(ctx context.Context, tx pgx.Tx, st editState, title, slug string, body json.RawMessage, action string) error {
	_, curSlug, _ := st.current()
	if slug != curSlug {
		if err := checkSlugFree(ctx, tx, st.doc, slug); err != nil {
			return err
		}
	}
	d := st.doc
	if d.Status == StatusPublished {
		if sameContent(d, title, slug, body) {
			if _, err := tx.Exec(ctx, `delete from resonans_app.document_drafts where document_id = $1`, d.ID); err != nil {
				return fmt.Errorf("content: drop draft: %w", err)
			}
		} else if _, err := tx.Exec(ctx, `
			insert into resonans_app.document_drafts (tenant_id, document_id, title, slug, body, editor, updated_at)
			values ($1, $2, $3, $4, $5, $6, now())
			on conflict (tenant_id, document_id) do update set
			  title = excluded.title, slug = excluded.slug, body = excluded.body,
			  editor = excluded.editor, updated_at = now()`,
			d.TenantID, d.ID, title, slug, []byte(body), changeFrom(ctx).Editor); err != nil {
			return fmt.Errorf("content: save draft: %w", err)
		}
		// The version moves so a second editor's save is a conflict; the
		// live content and its updated_at do not.
		if err := tx.QueryRow(ctx, `update resonans_app.documents set version = version + 1
			where id = $1 returning version`, d.ID).Scan(&d.Version); err != nil {
			return fmt.Errorf("content: bump version: %w", err)
		}
	} else if err := tx.QueryRow(ctx, `
		update resonans_app.documents set title = $2, slug = $3, body = $4,
		  version = version + 1, updated_at = now()
		where id = $1 returning version`, d.ID, title, slug, []byte(body)).Scan(&d.Version); err != nil {
		return fmt.Errorf("content: save draft: %w", err)
	}
	if err := recordHistory(ctx, tx, d, action, title, slug, body, editorStatus(d.Status, !sameContent(d, title, slug, body))); err != nil {
		return err
	}
	saved := draftSaved(d, title, slug, body)
	return s.emit(ctx, tx, EventDraftSaved, saved, saved)
}

// mapSlugViolation turns the unique index's refusal into ErrSlugConflict.
func mapSlugViolation(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return ErrSlugConflict
	}
	return err
}

// publishTx makes the draft live. With force false, a document that is live
// and unchanged is left alone and the result says so (ErrAlreadyPublished).
func (s *PostgresStore) publishTx(ctx context.Context, tx pgx.Tx, st editState, action string, force bool) (Document, error) {
	if !force && st.doc.Status == StatusPublished && st.draft == nil {
		// A new name of a global component is something to publish (US-R154).
		var renamed bool
		if err := tx.QueryRow(ctx, `select live_name is not null from resonans_app.documents where id = $1`, st.doc.ID).Scan(&renamed); err != nil {
			return Document{}, fmt.Errorf("content: read live name: %w", err)
		}
		if !renamed {
			return st.doc, ErrAlreadyPublished
		}
	}
	if st.pending() {
		if err := checkApproved(ctx, tx, st.doc); err != nil {
			return Document{}, err
		}
	}
	title, slug, body := st.current()
	row := tx.QueryRow(ctx, `
		update resonans_app.documents set
		  title = $2, slug = $3, body = $4, live_name = null,
		  status = 'published', published_at = now(), version = version + 1, updated_at = now()
		where id = $1
		returning `+documentColumns, st.doc.ID, title, slug, []byte(body))
	d, err := scanDocRow(ctx, row)
	if err != nil {
		return Document{}, err
	}
	if _, err := tx.Exec(ctx, `delete from resonans_app.document_drafts where document_id = $1`, d.ID); err != nil {
		return Document{}, fmt.Errorf("content: clear draft: %w", err)
	}
	if err := recordHistory(ctx, tx, d, action, d.Title, d.Slug, d.Body, d.Status); err != nil {
		return Document{}, err
	}
	was := ""
	if st.doc.Status == StatusPublished {
		was = st.doc.Slug
	}
	if err := keepAddress(ctx, tx, was, d); err != nil {
		return Document{}, err
	}
	if err := record(ctx, tx, d, activity.DocumentPublished); err != nil {
		return Document{}, err
	}
	return d, s.emit(ctx, tx, EventPublished, st.doc, d)
}

// ErrAlreadyPublished is a publish of a document that is live and unchanged
// (US-R131 "Already published"): nothing was written.
var ErrAlreadyPublished = errors.New("content: already published")

// PublishDraft implements Editorial.
func (s *PostgresStore) PublishDraft(ctx context.Context, tenantID, id uuid.UUID, base *int, action string) (EditorDocument, error) {
	var out EditorDocument
	err := s.inWriteTx(ctx, tenantID, func(tx pgx.Tx) error {
		st, err := loadState(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := checkBase(ctx, tx, st, base); err != nil {
			return err
		}
		if _, err := s.publishTx(ctx, tx, st, action, false); err != nil {
			return err
		}
		out, err = s.editorTx(ctx, tx, id)
		return err
	})
	return out, mapSlugViolation(err)
}

// unpublishTx takes the document off the live site; its draft becomes the row.
func (s *PostgresStore) unpublishTx(ctx context.Context, tx pgx.Tx, st editState) (Document, error) {
	_, slug, _ := st.current()
	d, err := toDraftTx(ctx, tx, st, slug, ActionUnpublished)
	if err != nil || st.doc.Status != StatusPublished {
		return d, err
	}
	if err := record(ctx, tx, d, activity.DocumentUnpublished); err != nil {
		return Document{}, err
	}
	return d, s.emit(ctx, tx, EventUnpublished, st.doc, d)
}

// toDraftTx makes the document a draft at slug outside the bin, holding its
// pending draft when it has one. If it was published, or slug is a new one,
// History records action.
func toDraftTx(ctx context.Context, tx pgx.Tx, st editState, slug, action string) (Document, error) {
	title, own, body := st.current()
	d, err := scanDocRow(ctx, tx.QueryRow(ctx, `
		update resonans_app.documents set
		  title = $2, slug = $3, body = $4, status = 'draft', deleted_at = null,
		  version = version + 1, updated_at = now()
		where id = $1
		returning `+documentColumns, st.doc.ID, title, slug, []byte(body)))
	if err != nil {
		return Document{}, err
	}
	if _, err := tx.Exec(ctx, `delete from resonans_app.document_drafts where document_id = $1`, d.ID); err != nil {
		return Document{}, fmt.Errorf("content: clear draft: %w", err)
	}
	if st.doc.Status != StatusPublished && slug == own {
		return d, nil
	}
	return d, recordHistory(ctx, tx, d, action, d.Title, d.Slug, d.Body, d.Status)
}

// UnpublishDraft implements Editorial.
func (s *PostgresStore) UnpublishDraft(ctx context.Context, tenantID, id uuid.UUID, base *int) (EditorDocument, error) {
	var out EditorDocument
	err := s.inWriteTx(ctx, tenantID, func(tx pgx.Tx) error {
		st, err := loadState(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := checkBase(ctx, tx, st, base); err != nil {
			return err
		}
		if st.doc.Status != StatusPublished {
			return ErrNotPublished
		}
		if _, err := s.unpublishTx(ctx, tx, st); err != nil {
			return err
		}
		out, err = s.editorTx(ctx, tx, id)
		return err
	})
	return out, mapSlugViolation(err)
}

// Discard implements Editorial.
func (s *PostgresStore) Discard(ctx context.Context, tenantID, id uuid.UUID, base *int) (EditorDocument, error) {
	var out EditorDocument
	err := s.inWriteTx(ctx, tenantID, func(tx pgx.Tx) error {
		st, err := loadState(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := checkBase(ctx, tx, st, base); err != nil {
			return err
		}
		if st.doc.Status != StatusPublished || st.draft == nil {
			return ErrNothingToDiscard
		}
		// The page goes back to the folder its live address names. When no folder
		// has that address now, it stays in the one it is in, and so does the
		// address that folder gives it.
		folder, slug, err := s.folders(ctx, tx).place(nil, st.doc.Slug)
		var gone *NoFolderError
		if errors.As(err, &gone) {
			folder, slug, err = st.doc.FolderID, st.draft.Slug, nil
			if sameContent(st.doc, st.draft.Title, st.doc.Slug, st.draft.Body) {
				err = ErrNothingToDiscard
			}
		}
		if err != nil {
			return err
		}
		if err := moveTo(ctx, tx, id, folder); err != nil {
			return err
		}
		if slug == st.doc.Slug {
			_, err = tx.Exec(ctx, `delete from resonans_app.document_drafts where document_id = $1`, id)
		} else {
			_, err = tx.Exec(ctx, `update resonans_app.document_drafts set title = $2, body = $3, editor = $4, updated_at = now()
				where document_id = $1`, id, st.doc.Title, []byte(st.doc.Body), changeFrom(ctx).Editor)
		}
		if err != nil {
			return fmt.Errorf("content: discard: %w", err)
		}
		d := st.doc
		if err := tx.QueryRow(ctx, `update resonans_app.documents set version = version + 1
			where id = $1 returning version`, id).Scan(&d.Version); err != nil {
			return fmt.Errorf("content: bump version: %w", err)
		}
		// The discarded draft stays in History, so it can be restored (C46).
		if err := recordHistory(ctx, tx, d, ActionDiscarded, st.draft.Title, st.draft.Slug, st.draft.Body, StatusChanged); err != nil {
			return err
		}
		if err := record(ctx, tx, st.doc, activity.DocumentChangesDiscarded); err != nil {
			return err
		}
		out, err = s.editorTx(ctx, tx, id)
		return err
	})
	return out, err
}

// RestoreVersion implements Editorial.
func (s *PostgresStore) RestoreVersion(ctx context.Context, tenantID, id uuid.UUID, version int, base *int) (EditorDocument, error) {
	var out EditorDocument
	err := s.inWriteTx(ctx, tenantID, func(tx pgx.Tx) error {
		st, err := loadState(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := checkBase(ctx, tx, st, base); err != nil {
			return err
		}
		var title string
		var body json.RawMessage
		err = tx.QueryRow(ctx, `select title, body from resonans_app.document_versions
			where document_id = $1 and version = $2`, id, version).Scan(&title, &body)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("content: read version: %w", err)
		}
		if body, err = fitVersion(ctx, st.doc.Type, body); err != nil {
			return err
		}
		if body, err = checkModel(ctx, tx, st.doc.Type, body); err != nil {
			return err
		}
		// The current slug stays: an old one may belong to another page now (C50).
		_, slug, _ := st.current()
		if err := s.writeDraft(ctx, tx, st, title, slug, body, ActionRestored); err != nil {
			return err
		}
		now := draftSaved(st.doc, title, slug, body)
		if err := record(ctx, tx, now, saved(activity.DocumentVersionRestored, st.edited(), now)...); err != nil {
			return err
		}
		out, err = s.editorTx(ctx, tx, id)
		return err
	})
	return out, err
}

// History implements Editorial.
func (s *PostgresStore) History(ctx context.Context, tenantID, id uuid.UUID, p HistoryPage) ([]HistoryEntry, error) {
	out := make([]HistoryEntry, 0)
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `select exists(select 1 from resonans_app.documents where id = $1)`, id).Scan(&exists); err != nil {
			return fmt.Errorf("content: history: %w", err)
		}
		if !exists {
			return ErrNotFound
		}
		rows, err := tx.Query(ctx, `
			select version, action, editor, title, slug, created_at
			from resonans_app.document_versions
			where document_id = $1 and ($2 = 0 or version < $2)
			order by version desc limit $3`, id, p.Before, p.limit())
		if err != nil {
			return fmt.Errorf("content: history: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var e HistoryEntry
			if err := rows.Scan(&e.Version, &e.Action, &e.Editor, &e.Title, &e.Slug, &e.CreatedAt); err != nil {
				return fmt.Errorf("content: history scan: %w", err)
			}
			out = append(out, e)
		}
		return rows.Err()
	})
	return out, err
}

// VersionBody implements Editorial.
func (s *PostgresStore) VersionBody(ctx context.Context, tenantID, id uuid.UUID, version int) (Version, error) {
	var v Version
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		var docType string
		err := tx.QueryRow(ctx, `select v.id, v.document_id, v.version, v.title, v.body, v.status, v.created_at, v.action, v.editor, v.slug, d.type
			from resonans_app.document_versions v
			join resonans_app.documents d on d.id = v.document_id
			where v.document_id = $1 and v.version = $2`, id, version).
			Scan(&v.ID, &v.DocumentID, &v.Version, &v.Title, &v.Body, &v.Status, &v.CreatedAt, &v.Action, &v.Editor, &v.Slug, &docType)
		v.Body = readBody(ctx, docType, v.Body)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	return v, err
}

// Tree implements Editorial.
func (s *PostgresStore) Tree(ctx context.Context, tenantID uuid.UUID, f TreeFilter) ([]TreeItem, error) {
	conds := []string{"d.deleted_at is null", "d.dataset = $1"}
	titles := f.TitleFields
	if titles == nil {
		titles = map[string]string{}
	}
	args := []any{DefaultDataset, titles}
	const titleValue = `(coalesce(dr.body, d.body) -> ($2::jsonb ->> d.type))`
	if len(f.Types) > 0 {
		args = append(args, f.Types)
		conds = append(conds, fmt.Sprintf("d.type = any($%d)", len(args)))
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		args = append(args, "%"+likeEscape(strings.ToLower(q))+"%")
		conds = append(conds, fmt.Sprintf(
			`(lower(coalesce(dr.title, d.title)) like $%[1]d escape '\' or lower(coalesce(dr.slug, d.slug)) like $%[1]d escape '\'
			  or exists (select 1 from jsonb_path_query(%[2]s, '$.**') leaf
			    where jsonb_typeof(leaf) in ('string', 'number') and lower(leaf #>> '{}') like $%[1]d escape '\'))`, len(args), titleValue))
	}
	if len(f.Tags) > 0 {
		args = append(args, f.Tags)
		conds = append(conds, fmt.Sprintf("d.tags @> $%d", len(args)))
	}
	if f.IDs != nil {
		args = append(args, f.IDs)
		conds = append(conds, fmt.Sprintf("d.id = any($%d)", len(args)))
	}
	switch f.Status {
	case StatusChanged:
		conds = append(conds, "d.status = '"+StatusPublished+"' and dr.document_id is not null")
	case StatusScheduled:
		conds = append(conds, "sc.publish_at is not null and sc.failed_at is null")
	}
	body := "null::jsonb"
	if f.Body {
		body = "coalesce(dr.body, d.body)"
	}
	q := `
		select d.id, d.type, coalesce(dr.title, d.title), coalesce(dr.slug, d.slug), d.folder_id, d.status,
		       dr.document_id is not null, coalesce(dr.updated_at, d.updated_at), sc.publish_at, sc.failed_at is not null,
		       case when rv.state <> 'approved' or rv.revision = d.revision then rv.state else '' end, rv.sent_at,
		       ` + titleValue + `, ` + body + `
		from resonans_app.documents d
		left join resonans_app.document_drafts dr on dr.tenant_id = d.tenant_id and dr.document_id = d.id
		left join resonans_app.document_schedules sc on sc.tenant_id = d.tenant_id and sc.document_id = d.id
		left join resonans_app.document_reviews rv on rv.tenant_id = d.tenant_id and rv.document_id = d.id
		where ` + strings.Join(conds, " and ") + `
		order by coalesce(dr.slug, d.slug), d.id`
	out := make([]TreeItem, 0)
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, q, args...)
		if err != nil {
			return fmt.Errorf("content: tree: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var it TreeItem
			var hasDraft bool
			var review *string
			if err := rows.Scan(&it.ID, &it.Type, &it.Title, &it.Slug, &it.FolderID, &it.Status, &hasDraft, &it.UpdatedAt, &it.ScheduledAt, &it.ScheduleFailed, &review, &it.SentAt, &it.TitleValue, &it.Body); err != nil {
				return fmt.Errorf("content: tree scan: %w", err)
			}
			it.Status = editorStatus(it.Status, hasDraft)
			it.reviewed(review)
			it.read(ctx, f)
			out = append(out, it)
		}
		return rows.Err()
	})
	return out, err
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// SetSchedule implements Editorial.
func (s *PostgresStore) SetSchedule(ctx context.Context, tenantID, id uuid.UUID, at time.Time) (Schedule, error) {
	if !at.After(time.Now()) {
		return Schedule{}, ErrPastTime
	}
	var sc Schedule
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		// A schedule it replaces is locked before the document, as runSchedule does.
		if _, err := tx.Exec(ctx, `select 1 from resonans_app.document_schedules where document_id = $1 for update`, id); err != nil {
			return fmt.Errorf("content: lock schedule: %w", err)
		}
		st, err := loadState(ctx, tx, id)
		if err != nil {
			return err
		}
		if st.pending() {
			if err := checkApproved(ctx, tx, st.doc); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(ctx, `
			insert into resonans_app.document_schedules (tenant_id, document_id, publish_at, editor)
			values ($1, $2, $3, $4)
			on conflict (tenant_id, document_id) do update set
			  publish_at = excluded.publish_at, editor = excluded.editor, created_at = now(),
			  last_error = '', failed_at = null
			returning publish_at, editor, created_at, last_error, failed_at`,
			tenantID, id, at.UTC(), changeFrom(ctx).Editor).
			Scan(&sc.PublishAt, &sc.Editor, &sc.CreatedAt, &sc.LastError, &sc.FailedAt); err != nil {
			return fmt.Errorf("content: schedule: %w", err)
		}
		return record(ctx, tx, st.edited(), activity.DocumentScheduled)
	})
	return sc, err
}

// GetSchedule implements Editorial.
func (s *PostgresStore) GetSchedule(ctx context.Context, tenantID, id uuid.UUID) (Schedule, error) {
	var out Schedule
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		sc, err := s.scheduleOf(ctx, tx, id)
		if err != nil {
			return err
		}
		if sc == nil {
			return ErrNoSchedule
		}
		out = *sc
		return nil
	})
	return out, err
}

// CancelSchedule implements Editorial.
func (s *PostgresStore) CancelSchedule(ctx context.Context, tenantID, id uuid.UUID) error {
	return s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `delete from resonans_app.document_schedules where document_id = $1`, id)
		if err != nil {
			return fmt.Errorf("content: cancel schedule: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNoSchedule
		}
		st, err := readState(ctx, tx, id)
		if err != nil {
			return err
		}
		return record(ctx, tx, st.edited(), activity.DocumentScheduleCancelled)
	})
}

// maxScheduleTenants bounds one pass of the runner; the rest is due next pass.
const maxScheduleTenants = 100

// RunDueSchedules implements Editorial. The tenants with due work are read
// through the runner policy (tenant ids only); each schedule then runs in its
// own tenant transaction, locked with skip locked so two processes never
// publish the same schedule.
func (s *PostgresStore) RunDueSchedules(ctx context.Context, now time.Time, check ScheduleCheck) (ScheduleRun, error) {
	var run ScheduleRun
	tenants, err := s.dueScheduleTenants(ctx, now)
	if err != nil {
		return run, err
	}
	for _, tenant := range tenants {
		var due []uuid.UUID
		err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `select document_id from resonans_app.document_schedules
				where failed_at is null and publish_at <= $1 order by publish_at limit 50`, now)
			if err != nil {
				return err
			}
			due, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
			return err
		})
		if err != nil {
			return run, fmt.Errorf("content: due schedules: %w", err)
		}
		for _, id := range due {
			outcome, err := s.runSchedule(ctx, tenant, id, now, check)
			if err != nil {
				return run, err
			}
			run.add(outcome)
		}
	}
	return run, nil
}

func (s *PostgresStore) dueScheduleTenants(ctx context.Context, now time.Time) ([]uuid.UUID, error) {
	var out []uuid.UUID
	err := s.inTx(ctx, uuid.Nil, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "select set_config('app.schedule_runner', 'on', true)"); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select distinct tenant_id from resonans_app.document_schedules
			where failed_at is null and publish_at <= $1 limit $2`, now, maxScheduleTenants)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("content: schedule tenants: %w", err)
	}
	return out, nil
}

// runSchedule publishes one due schedule, or records why it could not.
func (s *PostgresStore) runSchedule(ctx context.Context, tenant, id uuid.UUID, now time.Time, check ScheduleCheck) (scheduleOutcome, error) {
	outcome := outcomeSkipped
	err := s.inWriteTx(ctx, tenant, func(tx pgx.Tx) error {
		var editor string
		var planner *uuid.UUID
		err := tx.QueryRow(ctx, `select s.editor, coalesce(
			  (select l.person_id from resonans_app.person_legacy_users l
			    where l.tenant_id = s.tenant_id and l.legacy_user_id::text = s.editor),
			  (select k.created_by from resonans_app.api_keys k
			    where k.tenant_id = s.tenant_id and 'apikey:' || k.id::text = s.editor))
			from resonans_app.document_schedules s
			where s.document_id = $1 and s.failed_at is null and s.publish_at <= $2 for update skip locked`, id, now).Scan(&editor, &planner)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // another process has it, or it was canceled
		}
		if err != nil {
			return err
		}
		if planner == nil {
			// Not an earlier user id, nor a key: it is the person's own.
			if person, err := uuid.Parse(editor); err == nil {
				planner = &person
			}
		}
		ctx := scheduled(ctx, editor, planner)
		st, err := loadState(ctx, tx, id)
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrDeleted) {
			_, err = tx.Exec(ctx, `delete from resonans_app.document_schedules where document_id = $1`, id)
			return err
		}
		if err != nil {
			return err
		}
		if check != nil {
			if reason := check(ctx, tenant, st.editor(nil)); reason != nil {
				outcome = outcomeFailed
				return failSchedule(ctx, tx, id, reason.Error())
			}
		}
		_, err = s.publishTx(ctx, tx, st, ActionScheduledPublish, false)
		if errors.Is(err, ErrApprovalRequired) {
			outcome = outcomeFailed
			return failSchedule(ctx, tx, id, err.Error())
		}
		if err != nil && !errors.Is(err, ErrAlreadyPublished) {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from resonans_app.document_schedules where document_id = $1`, id); err != nil {
			return err
		}
		outcome = outcomePublished
		return nil
	})
	if errors.Is(mapSlugViolation(err), ErrSlugConflict) {
		// Another document took the draft's slug: tell the person instead of
		// trying again every pass.
		err = s.inTx(ctx, tenant, func(tx pgx.Tx) error { return failSchedule(ctx, tx, id, ErrSlugConflict.Error()) })
		outcome = outcomeFailed
	}
	if err != nil {
		return outcomeSkipped, fmt.Errorf("content: run schedule: %w", err)
	}
	return outcome, nil
}

func failSchedule(ctx context.Context, tx pgx.Tx, id uuid.UUID, reason string) error {
	_, err := tx.Exec(ctx, `update resonans_app.document_schedules
		set last_error = $2, failed_at = now() where document_id = $1`, id, reason)
	return err
}
