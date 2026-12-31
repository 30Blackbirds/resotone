package installation

import (
	"fmt"
	"net/url"
	"strings"
)

// Links are the addresses of the Help menu and of Getting started (US-R160,
// US-R162, US-R306). An empty one hides its item.
type Links struct {
	Documentation string `json:"documentation,omitempty"`
	Changelog     string `json:"changelog,omitempty"`
	ReportProblem string `json:"reportProblem,omitempty"`
	// SourceCode is where the source of the running version is
	// (RESONANS_SOURCE_URL), a resource of Getting started.
	SourceCode string `json:"sourceCode,omitempty"`
}

// Settings are the operator's settings this package serves.
type Settings struct {
	// Name is the installation's name (RESONANS_INSTALLATION_NAME).
	Name string
	// PublicURL is where the API is reached, for the example call in the API
	// reference (PUBLIC_URL).
	PublicURL string
	// DefaultLocale is the content language an example call asks for.
	DefaultLocale string
	// SupportAddress is where Contact support writes to; empty hides it.
	SupportAddress string
	// Email and SingleSignOn say whether the installation can send mail and
	// offers single sign-on.
	Email, SingleSignOn bool
	// BinRetentionDays is how long what is deleted can be restored
	// (RESONANS_BIN_RETENTION_DAYS); 0 is until the operator removes it.
	BinRetentionDays int
	Links            Links
	Theme            Theme
}

// linkSetting is one Help link: its environment variable and its default,
// built from the address of the source code.
type linkSetting struct {
	env   string
	field func(*Links) *string
	// suffix is added to a GitHub source address for the default. A source
	// elsewhere has no default: its layout is not known.
	suffix string
}

var linkSettings = []linkSetting{
	{"RESONANS_DOCS_URL", func(l *Links) *string { return &l.Documentation }, "#readme"},
	{"RESONANS_CHANGELOG_URL", func(l *Links) *string { return &l.Changelog }, "/blob/main/CHANGELOG.md"},
	{"RESONANS_ISSUES_URL", func(l *Links) *string { return &l.ReportProblem }, "/issues/new"},
}

// Off is the value that hides a Help link the operator does not want.
const Off = "off"

// LoadLinks reads the Help links through get. Each defaults to the matching
// page of sourceURL when that is a GitHub repository, so an installation that
// points RESONANS_SOURCE_URL at its own fork moves every link with it. "off"
// hides an item; a value that is not an http(s) address is reported and
// hides it too. The source code itself is always linked.
func LoadLinks(get func(string) string, sourceURL string) (Links, []string) {
	var l Links
	var warnings []string
	github := isGitHub(sourceURL)
	for _, s := range linkSettings {
		v := strings.TrimSpace(get(s.env))
		switch {
		case v == "" && github:
			*s.field(&l) = strings.TrimRight(sourceURL, "/") + s.suffix
		case v == "", v == Off:
		case !httpURL(v):
			warnings = append(warnings, fmt.Sprintf("%s: must be an http(s) address or %q; the item is hidden", s.env, Off))
		default:
			*s.field(&l) = v
		}
	}
	if httpURL(sourceURL) {
		l.SourceCode = strings.TrimRight(sourceURL, "/")
	}
	return l, warnings
}

func isGitHub(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host == "github.com" && strings.Count(strings.Trim(u.Path, "/"), "/") == 1
}

func httpURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// Features says which optional parts of the installation are on (US-R387):
// on or off, never how they are set up.
type Features struct {
	Email          bool `json:"email"`
	SingleSignOn   bool `json:"singleSignOn"`
	SupportAddress bool `json:"supportAddress"`
}

// Info is GET /api/v1/installation: what any signed-in person may know about
// the installation. It holds no secret.
type Info struct {
	Name             string   `json:"name"`
	Version          string   `json:"version"`
	PublicURL        string   `json:"publicUrl"`
	DefaultLocale    string   `json:"defaultLocale"`
	SupportAddress   string   `json:"supportAddress,omitempty"`
	BinRetentionDays int      `json:"binRetentionDays"`
	Features         Features `json:"features"`
	Links            Links    `json:"links"`
	Theme            Theme    `json:"theme"`
}

// PublicInfo is GET /api/v1/installation/theme: the part the sign-in screens
// need before anyone is signed in.
type PublicInfo struct {
	Name  string `json:"name"`
	Theme Theme  `json:"theme"`
}
