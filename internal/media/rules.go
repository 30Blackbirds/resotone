package media

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/settings"
)

// Rules are a project's rules for files (UC-R106): the largest file, the
// allowed types and whether images need alt text. Studio checks them before an
// upload; the server checks them again.
type Rules settings.MediaRules

// TooLargeError refuses a file over the project's largest file.
type TooLargeError struct{ Max int64 }

func (e *TooLargeError) Error() string {
	return fmt.Sprintf("media: the file is larger than %d bytes", e.Max)
}

// Check refuses a file whose (sniffed) type or size the rules do not allow.
func (r Rules) Check(size int64, mime string) error {
	if r.MaxBytes > 0 && size > r.MaxBytes {
		return &TooLargeError{Max: r.MaxBytes}
	}
	if !slices.Contains(r.AllowedTypes, mime) {
		return ErrUnsupportedType
	}
	return nil
}

// MaxBytesUnchosen is the largest file of a project that never chose one.
const MaxBytesUnchosen = 25 << 20

// within is r, a project's choice, filled in where it chose nothing and never
// past the installation's own limit, which may have changed since.
func (r Rules) within(limit Rules) Rules {
	if r.MaxBytes <= 0 {
		r.MaxBytes = MaxBytesUnchosen
	}
	r.MaxBytes = min(r.MaxBytes, limit.MaxBytes)
	if len(r.AllowedTypes) == 0 {
		r.AllowedTypes = slices.Clone(limit.AllowedTypes)
	}
	r.AllowedTypes = slices.DeleteFunc(slices.Clone(r.AllowedTypes), func(t string) bool { return !slices.Contains(limit.AllowedTypes, t) })
	return r
}

// CheckRules returns a project's new choice of rules as it is stored, or an
// ErrInvalid that says what the installation does not allow.
func (s *Service) CheckRules(r Rules) (Rules, error) {
	limit := s.Limit()
	if r.MaxBytes < 1 || r.MaxBytes > limit.MaxBytes {
		return r, fmt.Errorf("%w: maxBytes must be from 1 to %d", ErrInvalid, limit.MaxBytes)
	}
	if len(r.AllowedTypes) == 0 {
		return r, fmt.Errorf("%w: allow at least one type of file", ErrInvalid)
	}
	for _, t := range r.AllowedTypes {
		if !slices.Contains(limit.AllowedTypes, t) {
			return r, fmt.Errorf("%w: files of type %q cannot be uploaded here", ErrInvalid, t)
		}
	}
	slices.Sort(r.AllowedTypes)
	r.AllowedTypes = slices.Compact(r.AllowedTypes)
	return r, nil
}

// RulesSource gives the rules a project chose; what it did not choose is zero.
type RulesSource interface {
	Rules(ctx context.Context, tenantID uuid.UUID) (Rules, error)
}

// ChosenRules is the RulesSource of a settings store.
type ChosenRules struct{ settings.Store }

// Rules implements RulesSource.
func (c ChosenRules) Rules(ctx context.Context, tenantID uuid.UUID) (Rules, error) {
	r, err := c.MediaRules(ctx, tenantID)
	return Rules(r), err
}

// StaticRules gives every project the same rules.
type StaticRules Rules

// Rules implements RulesSource.
func (s StaticRules) Rules(context.Context, uuid.UUID) (Rules, error) { return Rules(s), nil }
