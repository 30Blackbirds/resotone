// Package settings holds per-tenant configuration — first up: the content
// profile (which doc-types a tenant has enabled). An empty enabled-set means
// ALL types are enabled (backwards compatible: tenants without a settings row
// see the full registry). Tenant-scoped like content: the caller passes the
// verified tenant, and the Postgres store enforces RLS via the GUC.
package settings

import (
	"context"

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
	// LanguageChoice returns the languages the project chose (none chosen = the
	// zero value with Fallback on).
	LanguageChoice(ctx context.Context, tenantID uuid.UUID) (LanguageChoice, error)
	// SetLanguageChoice replaces it. Callers check it first (Check).
	SetLanguageChoice(ctx context.Context, tenantID uuid.UUID, c LanguageChoice) error
	// Documents returns how the project's documents are made.
	Documents(ctx context.Context, tenantID uuid.UUID) (Documents, error)
	// SetDocuments replaces it. Callers check the type first.
	SetDocuments(ctx context.Context, tenantID uuid.UUID, d Documents) error
	// MediaRules returns the rules for files the project chose; what it did not
	// choose is zero.
	MediaRules(ctx context.Context, tenantID uuid.UUID) (MediaRules, error)
	// SetMediaRules replaces them. Callers check them first.
	SetMediaRules(ctx context.Context, tenantID uuid.UUID, r MediaRules) error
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

// Documents is how a project's documents are made (US-R310).
type Documents struct {
	// DefaultType is the type of a document made without one, "" for none. It
	// may be a type the project no longer has.
	DefaultType string `json:"defaultType"`
	// SpecialSlugs lets a slug hold letters such as æ and é.
	SpecialSlugs bool `json:"specialSlugs"`
}

// MediaRules are the rules for files a project chose (US-R314); what it did not
// choose is zero. Package media says what they come to.
type MediaRules struct {
	MaxBytes int64 `json:"maxBytes"` // the largest file
	// AllowedTypes are MIME types, a subset of what the server accepts at all.
	AllowedTypes []string `json:"allowedTypes"`
	// RequireAlt says that an image needs alt text before it is used.
	RequireAlt bool `json:"requireAlt"`
}

// NewProjectMediaRules are the rules for files a new project starts with
// (US-R314).
func NewProjectMediaRules() MediaRules { return MediaRules{MaxBytes: 50 << 20, RequireAlt: true} }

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
