// Package settings holds per-tenant configuration — first up: the content
// profile (which doc-types a tenant has enabled). An empty enabled-set means
// ALL types are enabled (backwards compatible: tenants without a settings row
// see the full registry). Tenant-scoped like content: the caller passes the
// verified tenant, and the Postgres store enforces RLS via the GUC.
package settings

import (
	"context"
	"errors"
	"fmt"
	"net/url"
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
	// PreviewURL returns the tenant's preview URL template ("" = not set).
	PreviewURL(ctx context.Context, tenantID uuid.UUID) (string, error)
	// SetPreviewURL replaces the template. Callers validate it first
	// (ValidatePreviewURL); "" turns visual editing off.
	SetPreviewURL(ctx context.Context, tenantID uuid.UUID, template string) error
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

// ErrInvalidPreviewURL is returned by ValidatePreviewURL.
var ErrInvalidPreviewURL = errors.New("invalid preview url")

// ValidatePreviewURL checks a preview URL template and returns its origin — the
// ONLY origin the Studio will exchange postMessages with. The template must be
// an absolute https URL (plain http only for localhost, for local development)
// and must carry the {token} placeholder: without the token the frontend cannot
// read the draft, and a template that silently renders published content would
// look like a working preview while showing the wrong revision.
func ValidatePreviewURL(template string) (string, error) {
	if !strings.Contains(template, "{token}") {
		return "", ErrInvalidPreviewURL
	}
	// The origin must be fixed: no placeholder before the path. Checked on the
	// RAW template — after filling, "{slug}.example" is an ordinary host.
	if _, rest, ok := strings.Cut(template, "://"); ok {
		authority := rest
		if i := strings.IndexAny(rest, "/?#"); i >= 0 {
			authority = rest[:i]
		}
		if strings.ContainsAny(authority, "{}") {
			return "", ErrInvalidPreviewURL
		}
	}
	// Placeholders are not valid URL characters everywhere; parse a filled copy.
	filled := strings.NewReplacer("{type}", "t", "{slug}", "s", "{token}", "x", "{locale}", "da").Replace(template)
	u, err := url.Parse(filled)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return "", ErrInvalidPreviewURL
	}
	switch u.Scheme {
	case "https":
	case "http":
		if h := u.Hostname(); h != "localhost" && h != "127.0.0.1" {
			return "", ErrInvalidPreviewURL
		}
	default:
		return "", ErrInvalidPreviewURL
	}
	return u.Scheme + "://" + u.Host, nil
}

// sitePreviewPath is where a site shows drafts unless the project says
// otherwise: the page the examples and the guide make.
const sitePreviewPath = "/preview/{type}/{slug}?token={token}&locale={locale}"

// PreviewURLForSite is the preview URL template for the address of a site, as a
// person types it: "www.example.com" or "https://www.example.com/". An address
// that already is a template is kept. "" is no template.
func PreviewURLForSite(site string) (string, error) {
	site = strings.TrimSpace(site)
	if site == "" {
		return "", nil
	}
	if !strings.Contains(site, "://") {
		site = "https://" + site
	}
	if !strings.Contains(site, "{token}") {
		if strings.ContainsAny(site, "?#{}") {
			return "", ErrInvalidPreviewURL
		}
		site = strings.TrimRight(site, "/") + sitePreviewPath
	}
	_, err := ValidatePreviewURL(site)
	return site, err
}

// Domain is the host of a preview URL template, which is the site's; "" when
// there is none.
func Domain(template string) string {
	origin, err := ValidatePreviewURL(template)
	if err != nil {
		return ""
	}
	_, host, _ := strings.Cut(origin, "://")
	return host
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
