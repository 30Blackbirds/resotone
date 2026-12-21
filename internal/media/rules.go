package media

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
)

// Rules are a project's rules for files (UC-R106): the largest file, the
// allowed types and whether images need alt text. Studio checks them before an
// upload; the server checks them again.
type Rules struct {
	MaxBytes int64 `json:"maxBytes"`
	// AllowedTypes are MIME types, a subset of what the server accepts at all
	// (AllowedTypes()).
	AllowedTypes []string `json:"allowedTypes"`
	RequireAlt   bool     `json:"requireAlt"`
}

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

// RulesSource gives a project's rules. Project settings (redesign PR 10) are
// one source; until then every project has the installation's defaults.
type RulesSource interface {
	Rules(ctx context.Context, tenantID uuid.UUID) (Rules, error)
}

// StaticRules gives every project the same rules.
type StaticRules Rules

// Rules implements RulesSource.
func (s StaticRules) Rules(context.Context, uuid.UUID) (Rules, error) {
	r := Rules(s)
	r.AllowedTypes = slices.Clone(r.AllowedTypes)
	return r, nil
}

// DefaultRules allows every type the server accepts, up to maxBytes, with alt
// text optional.
func DefaultRules(maxBytes int64) StaticRules {
	return StaticRules{MaxBytes: maxBytes, AllowedTypes: AllowedTypes()}
}
