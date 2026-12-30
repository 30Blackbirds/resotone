// Package settings holds per-tenant configuration — first up: the content
// profile (which doc-types a tenant has enabled). An empty enabled-set means
// ALL types are enabled (backwards compatible: tenants without a settings row
// see the full registry). Tenant-scoped like content: the caller passes the
// verified tenant, and the Postgres store enforces RLS via the GUC.
package settings

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
)

// Store persists per-tenant settings.
type Store interface {
	// EnabledTypes returns the tenant's enabled doc-type names. Empty slice =
	// all types enabled (no row / explicit "everything").
	EnabledTypes(ctx context.Context, tenantID uuid.UUID) ([]string, error)
	// SetEnabledTypes replaces the tenant's enabled doc-type set. An empty
	// slice re-enables everything.
	SetEnabledTypes(ctx context.Context, tenantID uuid.UUID, types []string) error
	// PreviewAddresses returns the addresses the editor can show the project's
	// site from, in their order (empty = no visual editing).
	PreviewAddresses(ctx context.Context, tenantID uuid.UUID) ([]PreviewAddress, error)
	// SetPreviewAddresses replaces them. Callers check them first
	// (CheckPreviewAddresses).
	SetPreviewAddresses(ctx context.Context, tenantID uuid.UUID, all []PreviewAddress) error
	// Locales returns the languages the project is written in (empty = not
	// said), in its order.
	Locales(ctx context.Context, tenantID uuid.UUID) ([]string, error)
	// SetLocales replaces them. Callers check them first (CheckLocales).
	SetLocales(ctx context.Context, tenantID uuid.UUID, locales []string) error
	// HomePage returns the id of the document chosen as the project's home
	// page (uuid.Nil = none). The document may be in the bin, or gone.
	HomePage(ctx context.Context, tenantID uuid.UUID) (uuid.UUID, error)
	// SetHomePage replaces it; uuid.Nil clears it.
	SetHomePage(ctx context.Context, tenantID, document uuid.UUID) error
	// ApprovalRequired reports whether a page must be approved by someone else
	// before it is published (US-R166). Off unless it was turned on.
	ApprovalRequired(ctx context.Context, tenantID uuid.UUID) (bool, error)
	// SetApprovalRequired turns it on or off.
	SetApprovalRequired(ctx context.Context, tenantID uuid.UUID, on bool) error
	// TimeZone returns the IANA name of the project's time zone ("" = none).
	TimeZone(ctx context.Context, tenantID uuid.UUID) (string, error)
	// SetTimeZone replaces it. Callers check it first (CheckTimeZone); ""
	// clears it.
	SetTimeZone(ctx context.Context, tenantID uuid.UUID, name string) error
}

// languageTag is the form of a language tag (BCP 47), like "da" or "pt-BR".
var languageTag = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8}){0,3}$`)

// ValidLocale reports whether s is a language tag.
func ValidLocale(s string) bool { return languageTag.MatchString(s) }

// MaxLocales is more languages than a site is written in.
const MaxLocales = 50

// ErrInvalidLocales is returned by CheckLocales.
var ErrInvalidLocales = fmt.Errorf("locales must be at most %d language tags like da or en-GB", MaxLocales)

// CheckLocales trims a project's languages and leaves out repeats.
func CheckLocales(in []string) ([]string, error) {
	out := []string{}
	for _, l := range in {
		l = strings.TrimSpace(l)
		if !ValidLocale(l) {
			return nil, ErrInvalidLocales
		}
		if !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	if len(out) > MaxLocales {
		return nil, ErrInvalidLocales
	}
	return out, nil
}

// Languages are a project's languages, its main one first: the installation's,
// unless the project has languages of its own without it.
func Languages(ctx context.Context, s Store, project uuid.UUID, installation string) ([]string, error) {
	own, err := s.Locales(ctx, project)
	if err != nil {
		return nil, err
	}
	if i := slices.Index(own, installation); i > 0 {
		own = slices.Insert(slices.Delete(slices.Clone(own), i, i+1), 0, installation)
	}
	if len(own) == 0 {
		return []string{installation}, nil
	}
	return own, nil
}

// Enabled reports whether typ is enabled given an enabled-set (empty = all).
func Enabled(enabledTypes []string, typ string) bool {
	if len(enabledTypes) == 0 {
		return true
	}
	for _, t := range enabledTypes {
		if t == typ {
			return true
		}
	}
	return false
}
