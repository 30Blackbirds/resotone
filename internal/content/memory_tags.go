package content

import (
	"fmt"
	"slices"

	"github.com/google/uuid"
)

// SetTagCheck makes Update refuse a tag known reports the tenant does not
// have, as the Postgres trigger does. The tags package wires its own store.
func (s *MemoryStore) SetTagCheck(known func(tenantID uuid.UUID, name string) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.knownTag = known
}

// checkTags is ErrUnknownTag when the tenant has no tag of one of the names.
func (s *MemoryStore) checkTags(tenantID uuid.UUID, names []string) error {
	for _, t := range names {
		if s.knownTag != nil && !s.knownTag(tenantID, t) {
			return fmt.Errorf("%w: %s", ErrUnknownTag, t)
		}
	}
	return nil
}

// RetagAll renames the tag from to to on every document of the tenant, or
// removes it when to is "". It returns the number of documents changed.
// Bin documents are changed too: a restored document must not come back
// with a tag that no longer exists.
func (s *MemoryStore) RetagAll(tenantID uuid.UUID, from, to string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for id, d := range s.byID {
		if d.TenantID != tenantID || !slices.Contains(d.Tags, from) {
			continue
		}
		tags := slices.DeleteFunc(slices.Clone(d.Tags), func(t string) bool { return t == from })
		if to != "" {
			tags = append(tags, to)
		}
		d.Tags, _ = NormalizeTags(tags)
		s.byID[id] = d
		n++
	}
	return n
}

// TagCounts is the number of live documents carrying each tag.
func (s *MemoryStore) TagCounts(tenantID uuid.UUID) map[string]int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := map[string]int{}
	for _, d := range s.byID {
		if d.TenantID != tenantID || d.DeletedAt != nil {
			continue
		}
		for _, t := range d.Tags {
			out[t]++
		}
	}
	return out
}
