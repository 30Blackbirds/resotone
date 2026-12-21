package content

import (
	"encoding/json"

	"github.com/google/uuid"
)

// Body is one stored document body as a change to the content model sees it:
// a document's current body, or a body kept in its history.
type Body struct {
	DocumentID uuid.UUID
	Type       string
	// History marks a snapshot in document_versions, not the live body.
	History bool
	// Deleted marks a document in the bin.
	Deleted bool
	Raw     json.RawMessage
}

// BodyVisitor sees one body and returns the new body when it changed it.
type BodyVisitor func(Body) (json.RawMessage, bool, error)

// VisitBodies runs fn over every body of the tenant, live, in the bin and in
// history, and stores the bodies fn changed. Nothing is stored unless every
// call succeeds. A component rename or a field rename goes through here.
func (s *MemoryStore) VisitBodies(tenantID uuid.UUID, fn BodyVisitor) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	docs := map[uuid.UUID]json.RawMessage{}
	vers := map[int]json.RawMessage{}
	for id, d := range s.byID {
		if d.TenantID != tenantID {
			continue
		}
		nb, changed, err := fn(Body{DocumentID: id, Type: d.Type, Deleted: d.DeletedAt != nil, Raw: d.Body})
		if err != nil {
			return err
		}
		if changed {
			docs[id] = nb
		}
	}
	for i, v := range s.versions {
		d, ok := s.byID[v.DocumentID]
		if !ok || d.TenantID != tenantID {
			continue
		}
		nb, changed, err := fn(Body{DocumentID: v.DocumentID, Type: d.Type, History: true, Deleted: d.DeletedAt != nil, Raw: v.Body})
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
	return nil
}

// RenameType moves every document of type from to type to.
func (s *MemoryStore) RenameType(tenantID uuid.UUID, from, to string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, d := range s.byID {
		if d.TenantID == tenantID && d.Type == from {
			d.Type = to
			s.byID[id] = d
		}
	}
}
