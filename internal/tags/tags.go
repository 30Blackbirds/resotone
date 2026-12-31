// Package tags is a project's tags: labels for documents, for filtering the
// page tree and the delivery API (US-R259, US-R260, US-R263).
//
// A tag has a technical name, which documents hold and the delivery API filters
// by, and a label people read. A document's tags live on the document
// (content.Document.Tags); renaming a tag's name renames it on every document,
// and deleting a tag removes it from every document, in one transaction. A
// document can never hold a tag the project does not have: the Postgres store
// is guarded by a trigger (migrations/0040), the memory store by a check.
package tags

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
)

// Sentinel errors; httpapi maps them to status codes.
var (
	ErrNotFound = errors.New("tags: tag not found")
	ErrConflict = errors.New("tags: a tag with this name already exists")
	ErrInvalid  = errors.New("tags: invalid input")
)

// maxLabel is the longest label, in characters; the table checks the same.
const maxLabel = 100

// Tag is one of a project's tags.
type Tag struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Label string    `json:"label"`
	// Documents is the number of live documents carrying the tag.
	Documents int `json:"documents"`
	// Files is the number of live files carrying the tag (US-R285).
	Files     int       `json:"files"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// NewTag is the input of Create. An empty label is the name.
type NewTag struct {
	Name  string `json:"name"`
	Label string `json:"label"`
}

// Patch is the input of Update; nil fields are left as they are.
type Patch struct {
	Name  *string `json:"name"`
	Label *string `json:"label"`
}

// Store keeps the tags. Every method is scoped to the tenant it is given and
// trusts its input: Service validates. A change writes its entry of Activity in
// the same transaction.
type Store interface {
	List(ctx context.Context, tenant uuid.UUID) ([]Tag, error)
	Create(ctx context.Context, tenant uuid.UUID, in NewTag) (Tag, error)
	// Update renames name, and the tag on every document when the name changes.
	Update(ctx context.Context, tenant uuid.UUID, name string, p Patch) (Tag, error)
	// Delete removes the tag and takes it off every document and file,
	// returning how many documents and files carried it.
	Delete(ctx context.Context, tenant uuid.UUID, name string) (int, error)
	// Missing returns the names among names the tenant has no tag for.
	Missing(ctx context.Context, tenant uuid.UUID, names []string) ([]string, error)
}

// Service is the tags' rules on top of a Store.
type Service struct {
	Store  Store
	Logger *slog.Logger
}

// List returns the tenant's tags, sorted by name.
func (s *Service) List(ctx context.Context, tenant uuid.UUID) ([]Tag, error) {
	return s.Store.List(ctx, tenant)
}

// Create adds a tag.
func (s *Service) Create(ctx context.Context, tenant uuid.UUID, in NewTag) (Tag, error) {
	in.Name = strings.TrimSpace(in.Name)
	if !content.ValidTagName(in.Name) {
		return Tag{}, invalidName()
	}
	label, err := cleanLabel(in.Label, in.Name)
	if err != nil {
		return Tag{}, err
	}
	in.Label = label
	t, err := s.Store.Create(ctx, tenant, in)
	if err == nil {
		s.event(ctx, "tag.created", tenant)
	}
	return t, err
}

// Update renames a tag's label and, when p.Name is set, its technical name.
func (s *Service) Update(ctx context.Context, tenant uuid.UUID, name string, p Patch) (Tag, error) {
	if p.Name != nil {
		n := strings.TrimSpace(*p.Name)
		if !content.ValidTagName(n) {
			return Tag{}, invalidName()
		}
		p.Name = &n
	}
	if p.Label != nil {
		l, err := cleanLabel(*p.Label, "")
		if err != nil {
			return Tag{}, err
		}
		p.Label = &l
	}
	t, err := s.Store.Update(ctx, tenant, name, p)
	if err == nil {
		s.event(ctx, "tag.renamed", tenant)
	}
	return t, err
}

// Delete removes a tag from the project and from every document and file.
func (s *Service) Delete(ctx context.Context, tenant uuid.UUID, name string) (int, error) {
	n, err := s.Store.Delete(ctx, tenant, name)
	if err == nil {
		s.event(ctx, "tag.deleted", tenant, "taken_off", n)
	}
	return n, err
}

// Missing returns the names the tenant has no tag for, so a document save can
// name them in its refusal.
func (s *Service) Missing(ctx context.Context, tenant uuid.UUID, names []string) ([]string, error) {
	if len(names) == 0 {
		return nil, nil
	}
	return s.Store.Missing(ctx, tenant, names)
}

// event logs a telemetry event: counts only, never names.
func (s *Service) event(ctx context.Context, name string, tenant uuid.UUID, kv ...any) {
	if s.Logger == nil {
		return
	}
	s.Logger.InfoContext(ctx, name, append([]any{"tenant.id", tenant.String()}, kv...)...)
}

func invalidName() error {
	return fmt.Errorf("%w: a tag is lowercase a-z, 0-9, '-' and '_' (1-63 characters, starting with a letter or digit)", ErrInvalid)
}

// cleanLabel trims a label; an empty one is def, and an empty def is refused.
func cleanLabel(label, def string) (string, error) {
	label = strings.TrimSpace(label)
	if label == "" {
		label = def
	}
	if label == "" || len([]rune(label)) > maxLabel {
		return "", fmt.Errorf("%w: a label is 1-%d characters", ErrInvalid, maxLabel)
	}
	return label, nil
}
