package content

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
)

var _ Editorial = (*MemoryStore)(nil)

type memSchedule struct {
	tenant uuid.UUID
	// planner is the person who planned it, or made the key that did.
	planner string
	Schedule
}

// The m* helpers mirror the Postgres store's transaction steps; the caller
// holds s.mu for writing.

func (s *MemoryStore) mstate(ctx context.Context, tenantID, id uuid.UUID) (editState, error) {
	st, err := s.mread(ctx, tenantID, id)
	if err == nil && st.doc.DeletedAt != nil {
		return editState{}, ErrDeleted
	}
	return st, err
}

// mread is mstate for a document that may be in the bin.
func (s *MemoryStore) mread(ctx context.Context, tenantID, id uuid.UUID) (editState, error) {
	d, ok := s.byID[id]
	if !ok || d.TenantID != tenantID {
		return editState{}, ErrNotFound
	}
	st := editState{doc: readDoc(ctx, d)}
	if dr, ok := s.drafts[id]; ok {
		dr.Body = readBody(ctx, d.Type, append(json.RawMessage(nil), dr.Body...))
		st.draft = &dr
	}
	return st, nil
}

func (s *MemoryStore) mcheckBase(st editState, base *int) error {
	if base == nil || *base == st.doc.Version {
		return nil
	}
	c := &VersionConflictError{Version: st.doc.Version, UpdatedAt: st.doc.UpdatedAt}
	for i := len(s.versions) - 1; i >= 0; i-- {
		if v := s.versions[i]; v.DocumentID == st.doc.ID {
			c.Editor, c.UpdatedAt = v.Editor, v.CreatedAt
			break
		}
	}
	return c
}

func (s *MemoryStore) mhistory(ctx context.Context, d Document, action, title, slug string, body json.RawMessage, status string) {
	s.versions = append(s.versions, Version{
		ID: s.newUUID(), DocumentID: d.ID, Version: d.Version, Title: title, Slug: slug,
		Body: append(json.RawMessage(nil), body...), Status: status, CreatedAt: s.now().UTC(),
		Action: action, Editor: changeFrom(ctx).Editor,
	})
}

func (s *MemoryStore) mslugFree(d Document, slug string) error {
	for _, o := range s.byID {
		if o.ID == d.ID || o.TenantID != d.TenantID || o.Dataset != d.Dataset || o.Type != d.Type || o.DeletedAt != nil {
			continue
		}
		title := o.Title
		dr, hasDraft := s.drafts[o.ID]
		if hasDraft {
			title = dr.Title
		}
		if o.Slug == slug || (hasDraft && dr.Slug == slug) {
			return &SlugTakenError{By: slugHolder{ID: o.ID, Title: title}}
		}
	}
	return nil
}

// mwithFreeSlug adds the first free slug like slug to a SlugTakenError.
func (s *MemoryStore) mwithFreeSlug(d Document, slug string, err error) error {
	var taken *SlugTakenError
	if errors.As(err, &taken) {
		for _, c := range SlugCandidates(slug) {
			if s.mslugFree(d, c) == nil {
				taken.Free = c
				break
			}
		}
	}
	return err
}

// mslugIndex is the unique index on live slugs: ErrSlugConflict when another
// document outside the bin has slug.
func (s *MemoryStore) mslugIndex(d Document, slug string) error {
	for _, o := range s.byID {
		if o.ID != d.ID && o.TenantID == d.TenantID && o.Dataset == d.Dataset && o.Type == d.Type && o.Slug == slug && o.DeletedAt == nil {
			return ErrSlugConflict
		}
	}
	return nil
}

func (s *MemoryStore) mwriteDraft(ctx context.Context, st editState, title, slug string, body json.RawMessage, action string) error {
	if _, cur, _ := st.current(); slug != cur {
		if err := s.mslugFree(st.doc, slug); err != nil {
			return err
		}
	}
	d := s.byID[st.doc.ID]
	now := s.now().UTC()
	if d.Status == StatusPublished {
		if sameContent(d, title, slug, body) {
			delete(s.drafts, d.ID)
		} else {
			s.drafts[d.ID] = draftRow{
				Title: title, Slug: slug, Body: append(json.RawMessage(nil), body...),
				Editor: changeFrom(ctx).Editor, UpdatedAt: now,
			}
		}
	} else {
		d.Title, d.Slug, d.Body, d.UpdatedAt = title, slug, append(json.RawMessage(nil), body...), now
	}
	d.Version++
	s.byID[d.ID] = d
	s.mhistory(ctx, d, action, title, slug, body, editorStatus(d.Status, !sameContent(d, title, slug, body)))
	saved := draftSaved(d, title, slug, body)
	s.emit(ctx, EventDraftSaved, saved, saved)
	return nil
}

func (s *MemoryStore) mpublish(ctx context.Context, st editState, action string, force bool) (Document, error) {
	if !force && s.liveNames[st.doc.ID] == "" && st.doc.Status == StatusPublished && st.draft == nil {
		return st.doc, ErrAlreadyPublished
	}
	if st.pending() {
		if err := s.mcheckApproved(ctx, st.doc); err != nil {
			return Document{}, err
		}
	}
	title, slug, body := st.current()
	if err := s.mslugIndex(st.doc, slug); err != nil {
		return Document{}, err
	}
	d := s.byID[st.doc.ID]
	now := s.now().UTC()
	d.Title, d.Slug, d.Body = title, slug, append(json.RawMessage(nil), body...)
	d.Status, d.PublishedAt, d.UpdatedAt = StatusPublished, &now, now
	d.Version++
	s.byID[d.ID] = d
	delete(s.drafts, d.ID)
	delete(s.liveNames, d.ID)
	s.mhistory(ctx, d, action, d.Title, d.Slug, d.Body, d.Status)
	was := ""
	if st.doc.Status == StatusPublished {
		was = st.doc.Slug
	}
	s.mkeepAddress(was, d)
	s.mrecord(ctx, d, activity.DocumentPublished)
	s.emit(ctx, EventPublished, st.doc, d)
	return readDoc(ctx, d), nil
}

func (s *MemoryStore) munpublish(ctx context.Context, st editState) (Document, error) {
	_, slug, _ := st.current()
	d, err := s.mtoDraft(ctx, st, slug, ActionUnpublished)
	if err == nil && st.doc.Status == StatusPublished {
		s.mrecord(ctx, d, activity.DocumentUnpublished)
		s.emit(ctx, EventUnpublished, st.doc, d)
	}
	return d, err
}

func (s *MemoryStore) mtoDraft(ctx context.Context, st editState, slug, action string) (Document, error) {
	title, own, body := st.current()
	if err := s.mslugIndex(st.doc, slug); err != nil {
		return Document{}, err
	}
	d := s.byID[st.doc.ID]
	d.Title, d.Slug, d.Body = title, slug, append(json.RawMessage(nil), body...)
	d.Status, d.DeletedAt = StatusDraft, nil
	d.Version++
	d.UpdatedAt = s.now().UTC()
	s.byID[d.ID] = d
	delete(s.drafts, d.ID)
	if st.doc.Status == StatusPublished || slug != own {
		s.mhistory(ctx, d, action, d.Title, d.Slug, d.Body, d.Status)
	}
	return readDoc(ctx, d), nil
}

func (s *MemoryStore) meditor(ctx context.Context, tenantID, id uuid.UUID) (EditorDocument, error) {
	st, err := s.mstate(ctx, tenantID, id)
	if err != nil {
		return EditorDocument{}, err
	}
	var sc *Schedule
	if m, ok := s.schedules[id]; ok {
		c := m.Schedule
		sc = &c
	}
	return s.mpageState(ctx, st.doc).view(st.editor(sc), st.pending()), nil
}

// editorOp runs one locked step against a live document and returns the
// editor's view afterwards.
func (s *MemoryStore) editorOp(ctx context.Context, tenantID, id uuid.UUID, base *int, op func(st editState) error) (EditorDocument, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.mstate(ctx, tenantID, id)
	if err != nil {
		return EditorDocument{}, err
	}
	if err := s.mcheckBase(st, base); err != nil {
		return EditorDocument{}, err
	}
	count := s.mwatch(ctx)
	if err := op(st); err != nil {
		return EditorDocument{}, err
	}
	count()
	return s.meditor(ctx, tenantID, id)
}

// Draft implements Editorial.
func (s *MemoryStore) Draft(ctx context.Context, tenantID, id uuid.UUID) (EditorDocument, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.meditor(ctx, tenantID, id)
}

// SaveDraft implements Editorial.
func (s *MemoryStore) SaveDraft(ctx context.Context, tenantID, id uuid.UUID, in DraftInput) (EditorDocument, error) {
	if err := in.Validate(); err != nil {
		return EditorDocument{}, err
	}
	return s.editorOp(ctx, tenantID, id, in.BaseVersion, func(st editState) error {
		title, slug, body := st.current()
		if in.Title != nil {
			title = *in.Title
		}
		if in.Slug != nil {
			slug = *in.Slug
		}
		folder := st.doc.FolderID
		if in.Slug != nil || in.Folder != nil {
			var err error
			if folder, slug, err = s.mfolders(tenantID).place(in.Folder, slug); err != nil {
				return err
			}
		}
		if in.Body != nil {
			body = *in.Body
		}
		if err := s.mwriteDraft(ctx, st, title, slug, body, ActionSaved); err != nil {
			return err
		}
		s.mmoveTo(id, folder)
		now := draftSaved(st.doc, title, slug, body)
		now.FolderID = folder
		s.mrecord(ctx, now, saved(in.saves(), st.edited(), now)...)
		return nil
	})
}

// PublishDraft implements Editorial.
func (s *MemoryStore) PublishDraft(ctx context.Context, tenantID, id uuid.UUID, base *int, action string) (EditorDocument, error) {
	return s.editorOp(ctx, tenantID, id, base, func(st editState) error {
		_, err := s.mpublish(ctx, st, action, false)
		return err
	})
}

// UnpublishDraft implements Editorial.
func (s *MemoryStore) UnpublishDraft(ctx context.Context, tenantID, id uuid.UUID, base *int) (EditorDocument, error) {
	return s.editorOp(ctx, tenantID, id, base, func(st editState) error {
		if st.doc.Status != StatusPublished {
			return ErrNotPublished
		}
		_, err := s.munpublish(ctx, st)
		return err
	})
}

// Discard implements Editorial.
func (s *MemoryStore) Discard(ctx context.Context, tenantID, id uuid.UUID, base *int) (EditorDocument, error) {
	return s.editorOp(ctx, tenantID, id, base, func(st editState) error {
		if st.doc.Status != StatusPublished || st.draft == nil {
			return ErrNothingToDiscard
		}
		folder, slug, err := s.mfolders(tenantID).place(nil, st.doc.Slug)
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
		s.mmoveTo(id, folder)
		d := s.byID[id]
		if slug == d.Slug {
			delete(s.drafts, id)
		} else {
			s.drafts[id] = draftRow{Title: d.Title, Slug: slug, Body: append(json.RawMessage(nil), d.Body...), Editor: changeFrom(ctx).Editor, UpdatedAt: s.now().UTC()}
		}
		d.Version++
		s.byID[id] = d
		s.mhistory(ctx, d, ActionDiscarded, st.draft.Title, st.draft.Slug, st.draft.Body, StatusChanged)
		s.mrecord(ctx, st.doc, activity.DocumentChangesDiscarded)
		return nil
	})
}

// RestoreVersion implements Editorial.
func (s *MemoryStore) RestoreVersion(ctx context.Context, tenantID, id uuid.UUID, version int, base *int) (EditorDocument, error) {
	return s.editorOp(ctx, tenantID, id, base, func(st editState) error {
		v, ok := s.mversion(id, version)
		if !ok {
			return ErrNotFound
		}
		body, err := fitVersion(ctx, st.doc.Type, v.Body)
		if err != nil {
			return err
		}
		_, slug, _ := st.current()
		if err := s.mwriteDraft(ctx, st, v.Title, slug, body, ActionRestored); err != nil {
			return err
		}
		now := draftSaved(st.doc, v.Title, slug, body)
		s.mrecord(ctx, now, saved(activity.DocumentVersionRestored, st.edited(), now)...)
		return nil
	})
}

func (s *MemoryStore) mversion(id uuid.UUID, version int) (Version, bool) {
	for _, v := range s.versions {
		if v.DocumentID == id && v.Version == version {
			v.Body = append(json.RawMessage(nil), v.Body...)
			return v, true
		}
	}
	return Version{}, false
}

// History implements Editorial.
func (s *MemoryStore) History(_ context.Context, tenantID, id uuid.UUID, p HistoryPage) ([]HistoryEntry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if d, ok := s.byID[id]; !ok || d.TenantID != tenantID {
		return nil, ErrNotFound
	}
	out := make([]HistoryEntry, 0)
	for i := len(s.versions) - 1; i >= 0 && len(out) < p.limit(); i-- {
		v := s.versions[i]
		if v.DocumentID != id || (p.Before != 0 && v.Version >= p.Before) {
			continue
		}
		action := v.Action
		if action == "" {
			action = ActionPublished
		}
		out = append(out, HistoryEntry{Version: v.Version, Action: action, Editor: v.Editor, Title: v.Title, Slug: v.Slug, CreatedAt: v.CreatedAt})
	}
	return out, nil
}

// VersionBody implements Editorial.
func (s *MemoryStore) VersionBody(ctx context.Context, tenantID, id uuid.UUID, version int) (Version, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if d, ok := s.byID[id]; !ok || d.TenantID != tenantID {
		return Version{}, ErrNotFound
	}
	v, ok := s.mversion(id, version)
	if !ok {
		return Version{}, ErrNotFound
	}
	v.Body = readBody(ctx, s.byID[id].Type, v.Body)
	return v, nil
}

// fieldValue is one field of a body, nil when it has none.
func fieldValue(body json.RawMessage, field string) json.RawMessage {
	var m map[string]json.RawMessage
	if field == "" || json.Unmarshal(body, &m) != nil {
		return nil
	}
	return m[field]
}

// leafContains reports whether a text or number anywhere in a value contains
// q, which is lower case.
func leafContains(raw json.RawMessage, q string) bool {
	var v any
	if len(raw) == 0 || json.Unmarshal(raw, &v) != nil {
		return false
	}
	var walk func(any) bool
	walk = func(v any) bool {
		switch t := v.(type) {
		case string:
			return strings.Contains(strings.ToLower(t), q)
		case float64:
			return strings.Contains(strconv.FormatFloat(t, 'f', -1, 64), q)
		case []any:
			return slices.ContainsFunc(t, walk)
		case map[string]any:
			for _, el := range t {
				if walk(el) {
					return true
				}
			}
		}
		return false
	}
	return walk(v)
}

// Binned says whether a document is in the bin.
func (s *MemoryStore) Binned(_ context.Context, tenantID, id uuid.UUID) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.byID[id]
	return ok && d.TenantID == tenantID && d.DeletedAt != nil
}

// Tree implements Editorial.
func (s *MemoryStore) Tree(ctx context.Context, tenantID uuid.UUID, f TreeFilter) ([]TreeItem, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	q := strings.ToLower(strings.TrimSpace(f.Q))
	out := make([]TreeItem, 0)
	for _, d := range s.byID {
		if d.TenantID != tenantID || d.DeletedAt != nil || (len(f.Types) > 0 && !slices.Contains(f.Types, d.Type)) || !d.HasTags(f.Tags) ||
			(f.IDs != nil && !slices.Contains(f.IDs, d.ID)) {
			continue
		}
		it := TreeItem{ID: d.ID, Type: d.Type, Title: d.Title, Slug: d.Slug, FolderID: d.FolderID, Status: d.Status, UpdatedAt: d.UpdatedAt}
		body := d.Body
		if dr, ok := s.drafts[d.ID]; ok {
			it.Title, it.Slug, it.UpdatedAt = dr.Title, dr.Slug, dr.UpdatedAt
			it.Status = editorStatus(d.Status, true)
			body = dr.Body
		}
		it.TitleValue = fieldValue(body, f.TitleFields[d.Type])
		if f.Body {
			it.Body = body
		}
		it.read(ctx, f)
		if q != "" && !strings.Contains(strings.ToLower(it.Title), q) && !strings.Contains(strings.ToLower(it.Slug), q) && !leafContains(it.TitleValue, q) {
			continue
		}
		sc, planned := s.schedules[d.ID]
		if planned {
			it.ScheduledAt, it.ScheduleFailed = &sc.PublishAt, sc.FailedAt != nil
		}
		if (f.Status == StatusChanged && it.Status != StatusChanged) || (f.Status == StatusScheduled && (!planned || sc.FailedAt != nil)) {
			continue
		}
		if p := s.mpageState(ctx, d); p.review != nil && (p.review.State != ReviewApproved || p.approved()) {
			it.Review, it.SentAt = p.review.State, &p.review.SentAt
		}
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Slug != out[j].Slug {
			return out[i].Slug < out[j].Slug
		}
		return out[i].ID.String() < out[j].ID.String()
	})
	return out, nil
}

// SetSchedule implements Editorial.
func (s *MemoryStore) SetSchedule(ctx context.Context, tenantID, id uuid.UUID, at time.Time) (Schedule, error) {
	if !at.After(s.now()) {
		return Schedule{}, ErrPastTime
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.mstate(ctx, tenantID, id)
	if err == nil && st.pending() {
		err = s.mcheckApproved(ctx, st.doc)
	}
	if err != nil {
		return Schedule{}, err
	}
	sc := Schedule{PublishAt: at.UTC(), Editor: changeFrom(ctx).Editor, CreatedAt: s.now().UTC()}
	s.schedules[id] = memSchedule{tenant: tenantID, planner: Actor(ctx), Schedule: sc}
	s.mrecord(ctx, st.edited(), activity.DocumentScheduled)
	return sc, nil
}

// GetSchedule implements Editorial.
func (s *MemoryStore) GetSchedule(_ context.Context, tenantID, id uuid.UUID) (Schedule, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sc, ok := s.schedules[id]
	if !ok || sc.tenant != tenantID {
		return Schedule{}, ErrNoSchedule
	}
	return sc.Schedule, nil
}

// CancelSchedule implements Editorial.
func (s *MemoryStore) CancelSchedule(ctx context.Context, tenantID, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sc, ok := s.schedules[id]
	if !ok || sc.tenant != tenantID {
		return ErrNoSchedule
	}
	st, err := s.mread(ctx, tenantID, id)
	if err != nil {
		return err
	}
	delete(s.schedules, id)
	s.mrecord(ctx, st.edited(), activity.DocumentScheduleCancelled)
	return nil
}

// RunDueSchedules implements Editorial.
func (s *MemoryStore) RunDueSchedules(ctx context.Context, now time.Time, check ScheduleCheck) (ScheduleRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.mwatch(ctx)()
	var run ScheduleRun
	for id, sc := range s.schedules {
		if sc.FailedAt != nil || sc.PublishAt.After(now) {
			continue
		}
		var planner *uuid.UUID
		if person, err := uuid.Parse(sc.planner); err == nil {
			planner = &person
		}
		ctx := scheduled(ctx, sc.Editor, planner)
		st, err := s.mstate(ctx, sc.tenant, id)
		if err != nil {
			delete(s.schedules, id)
			continue
		}
		reason := error(nil)
		if check != nil {
			reason = check(ctx, sc.tenant, st.editor(nil))
		}
		if reason == nil {
			if _, err := s.mpublish(ctx, st, ActionScheduledPublish, false); err != nil && !errors.Is(err, ErrAlreadyPublished) {
				reason = err
			}
		}
		if reason != nil {
			t := now.UTC()
			sc.LastError, sc.FailedAt = reason.Error(), &t
			s.schedules[id] = sc
			run.add(outcomeFailed)
			continue
		}
		delete(s.schedules, id)
		run.add(outcomePublished)
	}
	return run, nil
}
