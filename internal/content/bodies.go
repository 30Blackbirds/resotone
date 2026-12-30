package content

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
)

// Body is one stored document body as a change to the content model sees it:
// a document's current body, its unpublished draft, or a body kept in its
// history.
type Body struct {
	DocumentID uuid.UUID
	Type       string
	Title      string
	Slug       string // the whole address, as Document.Slug
	// Published marks what is live now: not a draft, nor a version in history.
	Published bool
	// History marks a snapshot in document_versions, not the live body.
	History bool
	// Draft marks the unpublished changes of a published document
	// (document_drafts): a rename must reach them too, or the next publish
	// would bring the old name back.
	Draft bool
	// Deleted marks a document in the bin.
	Deleted bool
	Raw     json.RawMessage
}

// BodyVisitor sees one body and returns the new body when it changed it.
type BodyVisitor func(Body) (json.RawMessage, bool, error)

// PendingBodies are the bodies of the tenant's pending drafts by document, the
// bin included.
func (s *MemoryStore) PendingBodies(tenantID uuid.UUID) map[uuid.UUID]json.RawMessage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := map[uuid.UUID]json.RawMessage{}
	for id, dr := range s.drafts {
		if s.byID[id].TenantID == tenantID {
			out[id] = append(json.RawMessage(nil), dr.Body...)
		}
	}
	return out
}

// VisitBodies runs fn over every body of the tenant, live, in the bin, in a
// draft and in history, and stores the bodies fn changed. Nothing is stored unless every
// call succeeds. A component rename or a field rename goes through here.
func (s *MemoryStore) VisitBodies(ctx context.Context, tenantID uuid.UUID, fn BodyVisitor) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.mwatch(ctx)()
	docs := map[uuid.UUID]json.RawMessage{}
	vers := map[int]json.RawMessage{}
	drafts := map[uuid.UUID]json.RawMessage{}
	for id, d := range s.byID {
		if d.TenantID != tenantID {
			continue
		}
		nb, changed, err := fn(Body{DocumentID: id, Type: d.Type, Title: d.Title, Slug: d.Slug, Published: d.Status == StatusPublished, Deleted: d.DeletedAt != nil, Raw: d.Body})
		if err != nil {
			return err
		}
		if changed {
			docs[id] = nb
		}
	}
	for id, dr := range s.drafts {
		d, ok := s.byID[id]
		if !ok || d.TenantID != tenantID {
			continue
		}
		nb, changed, err := fn(Body{DocumentID: id, Type: d.Type, Title: dr.Title, Slug: dr.Slug, Draft: true, Deleted: d.DeletedAt != nil, Raw: dr.Body})
		if err != nil {
			return err
		}
		if changed {
			drafts[id] = nb
		}
	}
	for i, v := range s.versions {
		d, ok := s.byID[v.DocumentID]
		if !ok || d.TenantID != tenantID {
			continue
		}
		nb, changed, err := fn(Body{DocumentID: v.DocumentID, Type: d.Type, Title: v.Title, Slug: d.Slug, History: true, Deleted: d.DeletedAt != nil, Raw: v.Body})
		if err != nil {
			return err
		}
		if changed {
			vers[i] = nb
		}
	}
	for id, b := range docs {
		d := s.byID[id]
		d.Body = b
		s.byID[id] = d
	}
	for i, b := range vers {
		s.versions[i].Body = b
	}
	for id, b := range drafts {
		dr := s.drafts[id]
		dr.Body = b
		s.drafts[id] = dr
	}
	return nil
}

// MoveSingleton puts the documents of a singleton type, and their drafts, at
// the type's fixed slug: a renamed global component keeps its one document
// reachable, under its old name on the site until it is published again
// (US-R154).
func (s *MemoryStore) MoveSingleton(ctx context.Context, tenantID uuid.UUID, from, to, slug string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.mwatch(ctx)()
	for id, d := range s.byID {
		if d.TenantID != tenantID || d.Type != to {
			continue
		}
		if was := s.liveNames[id]; d.Status != StatusPublished || was == to {
			delete(s.liveNames, id)
		} else if was == "" {
			s.liveNames[id] = from
		}
		d.Slug = slug
		s.byID[id] = d
		if dr, ok := s.drafts[id]; ok {
			dr.Slug = slug
			s.drafts[id] = dr
		}
	}
}

// LiveName is the name a renamed global component's document is still
// delivered under, or "".
func (s *MemoryStore) LiveName(tenantID uuid.UUID, docType string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for id, name := range s.liveNames {
		if d := s.byID[id]; d.TenantID == tenantID && d.Type == docType && d.Status == StatusPublished && d.DeletedAt == nil {
			return name
		}
	}
	return ""
}

// RenameType moves every document of type from to type to.
func (s *MemoryStore) RenameType(ctx context.Context, tenantID uuid.UUID, from, to string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.mwatch(ctx)()
	for id, d := range s.byID {
		if d.TenantID == tenantID && d.Type == from {
			d.Type = to
			s.byID[id] = d
		}
	}
}
