package lists

import (
	"context"
	"errors"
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
	// Entry returns one entry by its value.
	Entry(ctx context.Context, tenant uuid.UUID, list, value string) (Entry, error)
	UpdateEntry(ctx context.Context, tenant uuid.UUID, list, value string, p EntryPatch) (Entry, error)
	// MoveEntry puts an entry at position to (clamped), shifting the others.
	MoveEntry(ctx context.Context, tenant uuid.UUID, list, value string, to int) error
	DeleteEntry(ctx context.Context, tenant uuid.UUID, list, value string) error
	// Put stores the entries plan returns for the ones the list has: a value the
	// list lacks is added at its end, and one it has gets the names given. No
	// other change of the list's entries comes between. Nothing is stored when
	// plan fails.
	Put(ctx context.Context, tenant uuid.UUID, list string, plan func(have []Entry) ([]Entry, error)) error
}

// Service is the lists' rules on top of a Store.
type Service struct {
	Store Store
	// Usage answers what uses a list; nil: nothing does.
	Usage  Usage
	Logger *slog.Logger
}

func (s *Service) usage() Usage {
	if s.Usage == nil {
		return unused{s.Store}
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

// Update renames a list. The fields that use it follow a new technical name, so
// a field never points at a list that is not there (US-R252).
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
	}
	var l List
	var err error
	if p.Name == nil || *p.Name == name {
		l, err = s.Store.Update(ctx, tenant, name, p)
	} else {
		err = s.usage().Change(ctx, tenant, func(m Model) error {
			var err error
			if l, err = m.Lists().Update(ctx, tenant, name, p); err != nil {
				return err
			}
			return m.Follow(name, *p.Name)
		})
	}
	if err != nil {
		return List{}, err
	}
	s.event(ctx, "list.renamed", tenant)
	return l, nil
}

// Delete removes a list no field uses, and its entries.
func (s *Service) Delete(ctx context.Context, tenant uuid.UUID, name string) error {
	err := s.usage().Change(ctx, tenant, func(m Model) error {
		if _, err := m.Lists().Get(ctx, tenant, name); err != nil {
			return err
		}
		fields, err := m.FieldsUsing(name)
		if err != nil {
			return err
		}
		if len(fields) > 0 {
			return &InUseError{Fields: fields}
		}
		return m.Lists().Delete(ctx, tenant, name)
	})
	if err == nil {
		s.event(ctx, "list.deleted", tenant)
	}
	return err
}

// Used returns the fields that take their choices from a list (US-R258).
func (s *Service) Used(ctx context.Context, tenant uuid.UUID, name string) ([]FieldRef, error) {
	fields := []FieldRef{}
	err := s.usage().Read(ctx, tenant, func(m Model) error {
		if _, err := m.Lists().Get(ctx, tenant, name); err != nil {
			return err
		}
		used, err := m.FieldsUsing(name)
		fields = append(fields, used...)
		return err
	})
	return fields, err
}

// EntryUse says who holds a value of a list (US-R255).
func (s *Service) EntryUse(ctx context.Context, tenant uuid.UUID, list, value string) (Use, error) {
	var u Use
	err := s.usage().Read(ctx, tenant, func(m Model) error {
		var err error
		u, err = entryUse(ctx, m, tenant, list, value)
		return err
	})
	return u, err
}

func entryUse(ctx context.Context, m Model, tenant uuid.UUID, list, value string) (Use, error) {
	if _, err := m.Lists().Entry(ctx, tenant, list, value); err != nil {
		return Use{}, err
	}
	u, err := m.Use(list, value)
	u.Fields = append([]FieldRef{}, u.Fields...)
	u.Defaults = append([]FieldRef{}, u.Defaults...)
	return u, err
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

// UpdateEntry changes an entry's names, and its value while nothing holds it: a
// value documents hold is what they store, so changing it would leave them
// holding a value the list no longer has.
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
	}
	var e Entry
	var err error
	if p.Value == nil || *p.Value == value {
		e, err = s.Store.UpdateEntry(ctx, tenant, list, value, p)
	} else {
		err = s.usage().Change(ctx, tenant, func(m Model) error {
			u, err := entryUse(ctx, m, tenant, list, value)
			if err != nil {
				return err
			}
			if u.used() {
				return &InUseError{Use: &u}
			}
			e, err = m.Lists().UpdateEntry(ctx, tenant, list, value, p)
			return err
		})
	}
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

// DeleteEntry removes an entry (US-R255). While documents hold it, or a field
// has it as its default value, it is refused with who does until confirm names
// exactly that; the value then stays in the documents, and they cannot be
// published again before another is chosen.
func (s *Service) DeleteEntry(ctx context.Context, tenant uuid.UUID, list, value, confirm string) error {
	var u Use
	err := s.usage().Change(ctx, tenant, func(m Model) error {
		var err error
		if u, err = entryUse(ctx, m, tenant, list, value); err != nil {
			return err
		}
		if u.used() && confirm != u.Confirm {
			return &InUseError{Use: &u}
		}
		return m.Lists().DeleteEntry(ctx, tenant, list, value)
	})
	switch {
	case err == nil:
		s.event(ctx, "list.entry_deleted", tenant, "documents", u.Documents, "live", u.Live)
	case errors.Is(err, ErrInUse):
		s.event(ctx, "list.entry_delete_refused", tenant, "documents", u.Documents, "live", u.Live)
	}
	return err
}

// CheckImport says what a file does to a list, and stores nothing.
func (s *Service) CheckImport(ctx context.Context, tenant uuid.UUID, list string, f File) (ImportCheck, error) {
	have, err := s.Store.AllEntries(ctx, tenant, list)
	if err != nil {
		return ImportCheck{}, err
	}
	c, err := check(f, have)
	if err == nil {
		s.event(ctx, "list.import_checked", tenant, "added", c.Added, "updated", c.Updated, "unchanged", c.Unchanged, "refused", c.Refused)
	}
	return c, err
}

// Import stores a file in a list: new values are added at the end, and a known
// value gets the names in the file; a cell that is empty keeps the name it has.
// Nothing is deleted. A file with a refused row changes nothing. confirm is that
// of the check the file was seen with; "" takes the list as it is.
func (s *Service) Import(ctx context.Context, tenant uuid.UUID, list string, f File, confirm string) (ImportResult, error) {
	var c ImportCheck
	err := s.Store.Put(ctx, tenant, list, func(have []Entry) ([]Entry, error) {
		var err error
		if c, err = check(f, have); err != nil {
			return nil, err
		}
		if err := c.refusal(); err != nil {
			return nil, err
		}
		if confirm != "" && confirm != c.Confirm {
			return nil, &CheckChangedError{Check: c}
		}
		return c.puts(have), nil
	})
	if err != nil {
		return ImportResult{}, err
	}
	s.event(ctx, "list.imported", tenant, "added", c.Added, "updated", c.Updated, "unchanged", c.Unchanged)
	return c.ImportResult, nil
}

// Export returns every entry of a list.
func (s *Service) Export(ctx context.Context, tenant uuid.UUID, list string) ([]Entry, error) {
	out, err := s.Store.AllEntries(ctx, tenant, list)
	if err == nil {
		s.event(ctx, "list.exported", tenant, "count", len(out))
	}
	return out, err
}
