package settings

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

// PreviewAddress is one of the addresses the editor can show the project's site
// from (US-R311): a name to pick it by and a URL template (ValidatePreviewURL).
type PreviewAddress struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Limits of a project's preview addresses. The list is read each time a page is
// opened, and picked from in a menu.
const (
	MaxPreviewAddresses   = 20
	MaxPreviewNameLength  = 60
	MaxPreviewURLLength   = 2000
	DefaultPreviewAddress = "Production"
)

// ErrInvalidPreviewURL is returned by ValidatePreviewURL.
var ErrInvalidPreviewURL = errors.New("invalid preview url")

// ErrTooManyPreviewAddresses is returned by CheckPreviewAddresses.
var ErrTooManyPreviewAddresses = fmt.Errorf("a project has at most %d preview addresses", MaxPreviewAddresses)

// Why one address of a list is refused.
const (
	PreviewNameRequired = "name_required"
	PreviewNameTooLong  = "name_too_long"
	PreviewNameTaken    = "name_taken"
	PreviewURLInvalid   = "invalid_url"
)

// PreviewAddressError says which address of a list is refused, and why.
type PreviewAddressError struct {
	Index int
	Code  string
}

func (e *PreviewAddressError) Error() string {
	switch e.Code {
	case PreviewNameRequired:
		return "a preview address needs a name"
	case PreviewNameTooLong:
		return fmt.Sprintf("the name of a preview address is at most %d characters", MaxPreviewNameLength)
	case PreviewNameTaken:
		return "two preview addresses have the same name"
	}
	return "a preview address must be an absolute https URL (http only for localhost) with a fixed host and a {token} placeholder"
}

// CheckPreviewAddresses trims a project's preview addresses and refuses the
// first that cannot be used. Names differ in more than case: they are picked
// from by eye.
func CheckPreviewAddresses(in []PreviewAddress) ([]PreviewAddress, error) {
	if len(in) > MaxPreviewAddresses {
		return nil, ErrTooManyPreviewAddresses
	}
	out := make([]PreviewAddress, 0, len(in))
	for i, a := range in {
		a = PreviewAddress{Name: strings.TrimSpace(a.Name), URL: strings.TrimSpace(a.URL)}
		refuse := func(code string) ([]PreviewAddress, error) { return nil, &PreviewAddressError{Index: i, Code: code} }
		switch {
		case a.Name == "":
			return refuse(PreviewNameRequired)
		case utf8.RuneCountInString(a.Name) > MaxPreviewNameLength:
			return refuse(PreviewNameTooLong)
		case slices.ContainsFunc(out, func(o PreviewAddress) bool { return strings.EqualFold(o.Name, a.Name) }):
			return refuse(PreviewNameTaken)
		}
		if _, err := ValidatePreviewURL(a.URL); err != nil || len(a.URL) > MaxPreviewURLLength {
			return refuse(PreviewURLInvalid)
		}
		out = append(out, a)
	}
	return out, nil
}

// FirstPreviewURL is the address the editor shows until someone picks another,
// and the only one a client from before there were several knows of; "" with
// none.
func FirstPreviewURL(all []PreviewAddress) string {
	if len(all) == 0 {
		return ""
	}
	return all[0].URL
}

// WithFirstPreviewURL is the list after such a client set its one address: the
// first gets it and keeps its name, and "" takes the first away.
func WithFirstPreviewURL(all []PreviewAddress, template string) []PreviewAddress {
	switch {
	case template == "" && len(all) == 0:
		return nil
	case template == "":
		return slices.Clone(all[1:])
	case len(all) == 0:
		return []PreviewAddress{{Name: DefaultPreviewAddress, URL: template}}
	}
	out := slices.Clone(all)
	out[0].URL = template
	return out
}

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
	filled := strings.NewReplacer("{path}", "p", "{type}", "t", "{slug}", "s", "{token}", "x", "{locale}", "da").Replace(template)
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
