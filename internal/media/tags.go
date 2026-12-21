package media

import (
	"errors"
	"slices"

	"github.com/google/uuid"
)

// ErrUnknownTag is a file given a tag the project has no tag for (US-R285):
// files carry the project's tags, as documents do. It is an ErrInvalid.
var ErrUnknownTag = errors.New("media: unknown tag")

// UnknownTagError names the tag the project does not have.
type UnknownTagError struct{ Tag string }

func (e *UnknownTagError) Error() string { return "media: invalid: unknown tag: " + e.Tag }

// Is makes an UnknownTagError both an ErrUnknownTag and an ErrInvalid.
func (e *UnknownTagError) Is(target error) bool {
	return target == ErrUnknownTag || target == ErrInvalid
}

// unknownTagConstraint is what the assets_tags_known trigger (0042) raises.
const unknownTagConstraint = "assets_tags_known"

// SetTagCheck makes Update refuse a tag the project does not have, as the
// assets_tags_known trigger does in Postgres. Like the trigger, only a tag
// the update adds is checked.
func (s *MemoryStore) SetTagCheck(known func(tenant uuid.UUID, name string) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.knownTag = known
}

// checkTags is the memory form of the trigger; the caller holds s.mu.
func (s *MemoryStore) checkTags(tenant uuid.UUID, before, after []string) error {
	if s.knownTag == nil {
		return nil
	}
	for _, t := range after {
		if !slices.Contains(before, t) && !s.knownTag(tenant, t) {
			return &UnknownTagError{Tag: t}
		}
	}
	return nil
}

// RetagAll renames the tag from to `to` on every file of the tenant, the bin
// included, or removes it when to is "". The files' tag order is kept and a
// tag is never held twice. It returns how many files changed.
func (s *MemoryStore) RetagAll(tenant uuid.UUID, from, to string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for id, a := range s.byID {
		if a.TenantID != tenant || !slices.Contains(a.Tags, from) {
			continue
		}
		out := make([]string, 0, len(a.Tags))
		for _, t := range a.Tags {
			if t == from {
				t = to
			}
			if t != "" && !slices.Contains(out, t) {
				out = append(out, t)
			}
		}
		a.Tags = out
		s.byID[id] = a
		n++
	}
	return n
}

// TagCounts is how many live files carry each tag.
func (s *MemoryStore) TagCounts(tenant uuid.UUID) map[string]int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := map[string]int{}
	for _, a := range s.byID {
		if a.TenantID != tenant || a.IsDeleted() {
			continue
		}
		for _, t := range a.Tags {
			out[t]++
		}
	}
	return out
}
