package installation

import (
	"encoding/json"
	"net/http"
)

// API answers the installation routes. Its zero value serves the defaults.
type API struct {
	Settings Settings
	// Version is the running server's version, never Studio's (US-R163).
	Version string
}

// Info answers GET /api/v1/installation for any signed-in caller.
func (a *API) Info(w http.ResponseWriter, _ *http.Request) {
	s := a.settings()
	writeJSON(w, Info{
		Name:             s.Name,
		Version:          a.Version,
		PublicURL:        s.PublicURL,
		DefaultLocale:    s.DefaultLocale,
		SupportAddress:   s.SupportAddress,
		BinRetentionDays: s.BinRetentionDays,
		Features:         Features{Email: s.Email, SingleSignOn: s.SingleSignOn, SupportAddress: s.SupportAddress != ""},
		Links:            s.Links,
		Theme:            s.Theme,
	})
}

// PublicTheme answers GET /api/v1/installation/theme for anyone, so the
// sign-in screens wear the installation's colors too (US-R384).
func (a *API) PublicTheme(w http.ResponseWriter, _ *http.Request) {
	s := a.settings()
	writeJSON(w, PublicInfo{Name: s.Name, Theme: s.Theme})
}

// settings fills what an operator left unset, so a partly wired API still
// answers with a usable theme and name.
func (a *API) settings() Settings {
	var s Settings
	if a != nil {
		s = a.Settings
	}
	if s.Name == "" {
		s.Name = "Resotone"
	}
	if s.Theme == (Theme{}) {
		s.Theme = DefaultTheme
	}
	return s
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	// The settings change only with a restart; a short cache spares a call on
	// every page load without hiding a new theme for long.
	w.Header().Set("Cache-Control", "private, max-age=60")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(v)
}
