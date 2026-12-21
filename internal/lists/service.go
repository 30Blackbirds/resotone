package lists

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"
)

// Store keeps the lists. Every method is scoped to the tenant it is given and
// trusts its input: Service validates and checks usage.
type Store interface {
	Lists(ctx context.Context, tenant uuid.UUID) ([]List, error)
	// Get returns one list with its Languages.
	Get(ctx context.Context, tenant uuid.UUID, name string) (List, error)
	Create(ctx context.Context, tenant uuid.UUID, in NewList) (List, error)
	Update(ctx context.Context, tenant uuid.UUID, name string, p Patch) (List, error)
	// Delete removes a list and its entries.
	Delete(ctx context.Context, tenant uuid.UUID, name string) error
	Entries(ctx context.Context, tenant uuid.UUID, list string, q Query) (Page, error)
	// AllEntries is every entry of a list, in order: export and option fields.
	AllEntries(ctx context.Context, tenant uuid.UUID, list string) ([]Entry, error)
	// AddEntries appends entries at the end of the list, all or none:
	// ErrConflict when a value is already in it.
	AddEntries(ctx context.Context, tenant uuid.UUID, list string, in []Entry) ([]Entry, error)
	UpdateEntry(ctx context.Context, tenant uuid.UUID, list, value string, p EntryPatch) (Entry, error)
	// MoveEntry puts an entry at position to (clamped), shifting the others.
	MoveEntry(ctx context.Context, tenant uuid.UUID, list, value string, to int) error
	DeleteEntry(ctx context.Context, tenant uuid.UUID, list, value string) error
	// Import adds the values the list lacks at its end and, for the values it
	// has, replaces their names in locales and keeps the others; all or none.
	// It never deletes an entry.
	Import(ctx context.Context, tenant uuid.UUID, list string, in []Entry, locales []string) (ImportResult, error)
}

// Service is the lists' rules on top of a Store.
type Service struct {
	Store Store
	// Usage answers what uses a list; nil is NoUsage.
	Usage  Usage
	Logger *slog.Logger
}

func (s *Service) usage() Usage {
	if s.Usage == nil {
		return NoUsage{}
	}
	return s.Usage
}

// event logs a telemetry event: counts only, never values or names.
func (s *Service) event(ctx context.Context, name string, tenant uuid.UUID, kv ...any) {
	if s.Logger == nil {
		return
	}
	s.Logger.InfoContext(ctx, name, append([]any{"tenant.id", tenant.String()}, kv...)...)
}

// Lists returns the tenant's lists, sorted by label.
func (s *Service) Lists(ctx context.Context, tenant uuid.UUID) ([]List, error) {
	out, err := s.Store.Lists(ctx, tenant)
	if err == nil {
		s.event(ctx, "lists.viewed", tenant, "lists", len(out))
	}
	return out, err
}

// Get returns one list.
func (s *Service) Get(ctx context.Context, tenant uuid.UUID, name string) (List, error) {
	return s.Store.Get(ctx, tenant, name)
}

// Create adds an empty list.
func (s *Service) Create(ctx context.Context, tenant uuid.UUID, in NewList) (List, error) {
	in.Name = strings.TrimSpace(in.Name)
	if !ValidName(in.Name) {
		return List{}, invalidName()
	}
	label, err := cleanLabel(in.Label, in.Name)
	if err != nil {
		return List{}, err
	}
	in.Label = label
	l, err := s.Store.Create(ctx, tenant, in)
	if err == nil {
		s.event(ctx, "list.created", tenant)
	}
	return l, err
}

// Update renames a list. Its label can always change; its technical name only
// while no field uses the list, so a field never points at a list that is not
// there (US-R252).
func (s *Service) Update(ctx context.Context, tenant uuid.UUID, name string, p Patch) (List, error) {
	if p.Label != nil {
		l, err := cleanLabel(*p.Label, "")
		if err != nil {
			return List{}, err
		}
		p.Label = &l
	}
	if p.Name != nil {
		n := strings.TrimSpace(*p.Name)
		if !ValidName(n) {
			return List{}, invalidName()
		}
		p.Name = &n
		if n != name {
			if err := s.refuseIfUsed(ctx, tenant, name); err != nil {
				return List{}, err
			}
		}
	}
	l, err := s.Store.Update(ctx, tenant, name, p)
	if err == nil {
		s.event(ctx, "list.renamed", tenant)
	}
	return l, err
}

// Delete removes a list no field uses, and its entries.
func (s *Service) Delete(ctx context.Context, tenant uuid.UUID, name string) error {
	if _, err := s.Store.Get(ctx, tenant, name); err != nil {
		return err
	}
	if err := s.refuseIfUsed(ctx, tenant, name); err != nil {
		return err
	}
	err := s.Store.Delete(ctx, tenant, name)
	if err == nil {
		s.event(ctx, "list.deleted", tenant)
	}
	return err
}

func (s *Service) refuseIfUsed(ctx context.Context, tenant uuid.UUID, name string) error {
	fields, err := s.usage().FieldsUsing(ctx, tenant, name)
	if err != nil {
		return err
	}
	if len(fields) > 0 {
		return &InUseError{Fields: fields}
	}
	return nil
}

// Used returns the fields that take their choices from a list (US-R258).
func (s *Service) Used(ctx context.Context, tenant uuid.UUID, name string) ([]FieldRef, error) {
	if _, err := s.Store.Get(ctx, tenant, name); err != nil {
		return nil, err
	}
	fields, err := s.usage().FieldsUsing(ctx, tenant, name)
	if fields == nil {
		fields = []FieldRef{}
	}
	return fields, err
}

// Entries returns a page of a list's entries.
func (s *Service) Entries(ctx context.Context, tenant uuid.UUID, list string, q Query) (Page, error) {
	return s.Store.Entries(ctx, tenant, list, clampQuery(q))
}

// AddEntries appends entries, all or none.
func (s *Service) AddEntries(ctx context.Context, tenant uuid.UUID, list string, in []Entry) ([]Entry, error) {
	if len(in) == 0 {
		return nil, fmt.Errorf("%w: no entries", ErrInvalid)
	}
	clean, err := cleanEntries(in)
	if err != nil {
		return nil, err
	}
	if err := s.fits(ctx, tenant, list, len(clean)); err != nil {
		return nil, err
	}
	out, err := s.Store.AddEntries(ctx, tenant, list, clean)
	if err == nil {
		s.event(ctx, "list.entries_added", tenant, "count", len(out))
	}
	return out, err
}

// fits refuses adding n entries to a list that would then hold more than
// MaxEntries.
func (s *Service) fits(ctx context.Context, tenant uuid.UUID, list string, n int) error {
	l, err := s.Store.Get(ctx, tenant, list)
	if err != nil {
		return err
	}
	if l.Entries+n > MaxEntries {
		return fmt.Errorf("%w: a list holds at most %d entries", ErrInvalid, MaxEntries)
	}
	return nil
}

// UpdateEntry changes an entry's names, and its value while no document
// holds it: a value documents hold is what they store, so changing it would
// leave them holding a value the list no longer has.
func (s *Service) UpdateEntry(ctx context.Context, tenant uuid.UUID, list, value string, p EntryPatch) (Entry, error) {
	if p.Names != nil {
		names, err := cleanNames(*p.Names)
		if err != nil {
			return Entry{}, err
		}
		p.Names = &names
	}
	if p.Value != nil {
		v, err := cleanValue(*p.Value)
		if err != nil {
			return Entry{}, err
		}
		p.Value = &v
		if v != value {
			if err := s.refuseIfHeld(ctx, tenant, list, value); err != nil {
				return Entry{}, err
			}
		}
	}
	e, err := s.Store.UpdateEntry(ctx, tenant, list, value, p)
	if err == nil {
		s.event(ctx, "list.entry_updated", tenant)
	}
	return e, err
}

// MoveEntry changes an entry's place in the list.
func (s *Service) MoveEntry(ctx context.Context, tenant uuid.UUID, list, value string, to int) error {
	if to < 0 {
		return fmt.Errorf("%w: a position is 0 or more", ErrInvalid)
	}
	return s.Store.MoveEntry(ctx, tenant, list, value, to)
}

// DeleteEntry removes an entry no document holds (US-R255: refused with the
// count while documents hold it).
func (s *Service) DeleteEntry(ctx context.Context, tenant uuid.UUID, list, value string) error {
	if err := s.refuseIfHeld(ctx, tenant, list, value); err != nil {
		if errorsIsInUse(err) {
			s.event(ctx, "list.entry_delete_refused", tenant)
		}
		return err
	}
	err := s.Store.DeleteEntry(ctx, tenant, list, value)
	if err == nil {
		s.event(ctx, "list.entry_deleted", tenant)
	}
	return err
}

func (s *Service) refuseIfHeld(ctx context.Context, tenant uuid.UUID, list, value string) error {
	if _, err := s.Store.Get(ctx, tenant, list); err != nil {
		return err
	}
	n, fields, err := s.usage().DocumentsHolding(ctx, tenant, list, value)
	if err != nil {
		return err
	}
	if n > 0 {
		if fields == nil {
			fields = []FieldRef{}
		}
		return &InUseError{Documents: n, Fields: fields}
	}
	return nil
}

// Import reads a CSV file into a list: new values are added at the end, the
// names of existing values in the file's languages (locales) are replaced and
// their names in other languages kept, nothing is deleted. A file with any
// problem changes nothing.
func (s *Service) Import(ctx context.Context, tenant uuid.UUID, list string, entries []Entry, locales []string) (ImportResult, error) {
	for _, loc := range locales {
		if !ValidLocale(loc) {
			return ImportResult{}, fmt.Errorf("%w: %q is not a language code", ErrInvalid, loc)
		}
	}
	clean, err := cleanEntries(entries)
	if err != nil {
		return ImportResult{}, err
	}
	l, err := s.Store.Get(ctx, tenant, list)
	if err != nil {
		return ImportResult{}, err
	}
	if len(clean) > MaxEntries || l.Entries+len(clean) > MaxEntries {
		// An upper bound: values already in the list do not grow it. The
		// exact count is the store's, inside its transaction.
		existing, err := s.Store.AllEntries(ctx, tenant, list)
		if err != nil {
			return ImportResult{}, err
		}
		if newValues(existing, clean)+len(existing) > MaxEntries {
			return ImportResult{}, fmt.Errorf("%w: a list holds at most %d entries", ErrInvalid, MaxEntries)
		}
	}
	res, err := s.Store.Import(ctx, tenant, list, clean, locales)
	if err == nil {
		s.event(ctx, "list.imported", tenant, "added", res.Added, "updated", res.Updated)
	}
	return res, err
}

// Export returns every entry of a list and the languages to write.
func (s *Service) Export(ctx context.Context, tenant uuid.UUID, list string) ([]Entry, error) {
	out, err := s.Store.AllEntries(ctx, tenant, list)
	if err == nil {
		s.event(ctx, "list.exported", tenant, "count", len(out))
	}
	return out, err
}

func newValues(existing, in []Entry) int {
	have := make(map[string]bool, len(existing))
	for _, e := range existing {
		have[e.Value] = true
	}
	n := 0
	for _, e := range in {
		if !have[e.Value] {
			n++
		}
	}
	return n
}
