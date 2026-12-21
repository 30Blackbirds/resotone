// Package installation holds what Studio needs to know about the installation
// it runs on: its name and version, where help lives, the support address and
// the color theme (US-R160-R163, US-R384, US-R385). Every value is a setting
// of the operator; nothing here names a particular organisation.
package installation

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Theme is Studio's color theme. Each token has one meaning, which stays
// the same whatever value an installation gives it (US-R384):
//
//   - Ink: outlines, text and the primary action.
//   - Selection: what is selected in menus, lists and tabs.
//   - SelectionSoft: a quiet selection background, such as an active icon.
//   - Accent: the selected component, the "changed" lamp, focus and danger.
//   - Success: the "published" lamp.
type Theme struct {
	Ink           string `json:"ink"`
	Selection     string `json:"selection"`
	SelectionSoft string `json:"selectionSoft"`
	Accent        string `json:"accent"`
	Success       string `json:"success"`
}

// DefaultTheme is Grundtone's brand palette, the theme an installation gets
// when it sets none.
var DefaultTheme = Theme{
	Ink:           "#1b1a2e",
	Selection:     "#c4a359",
	SelectionSoft: "#f3ead6",
	Accent:        "#e94560",
	Success:       "#2f9e44",
}

// themeSetting is one token and the environment variable that sets it.
type themeSetting struct {
	env   string
	field func(*Theme) *string
}

var themeSettings = []themeSetting{
	{"RESONANS_THEME_INK", func(t *Theme) *string { return &t.Ink }},
	{"RESONANS_THEME_SELECTION", func(t *Theme) *string { return &t.Selection }},
	{"RESONANS_THEME_SELECTION_SOFT", func(t *Theme) *string { return &t.SelectionSoft }},
	{"RESONANS_THEME_ACCENT", func(t *Theme) *string { return &t.Accent }},
	{"RESONANS_THEME_SUCCESS", func(t *Theme) *string { return &t.Success }},
}

var hexColor = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// LoadTheme reads the theme from the environment through get. A token that
// is not set keeps its default; one that is not a color is reported and
// keeps its default too. Pairs that read badly together are reported as
// well, but kept: the operator chose them.
func LoadTheme(get func(string) string) (Theme, []string) {
	t := DefaultTheme
	var warnings []string
	for _, s := range themeSettings {
		v := strings.TrimSpace(get(s.env))
		if v == "" {
			continue
		}
		if !hexColor.MatchString(v) {
			warnings = append(warnings, fmt.Sprintf("%s: %q is not a color like #1b1a2e; using %s", s.env, v, *s.field(&DefaultTheme)))
			continue
		}
		*s.field(&t) = strings.ToLower(v)
	}
	return t, append(warnings, t.contrastWarnings()...)
}

// contrastPair is two colors that are read on top of each other, and the
// least contrast they need: 4.5 for text, 3 for a line or a focus ring.
type contrastPair struct {
	what     string
	fg, bg   string
	minRatio float64
}

const white = "#ffffff"

func (t Theme) pairs() []contrastPair {
	return []contrastPair{
		{"ink text on white", t.Ink, white, 4.5},
		{"white text on the ink button", white, t.Ink, 4.5},
		{"ink text on the selection", t.Ink, t.Selection, 4.5},
		{"ink text on the soft selection", t.Ink, t.SelectionSoft, 4.5},
		{"the accent focus ring on white", t.Accent, white, 3},
	}
}

// contrastWarnings names every pair below WCAG 2.2 AA.
func (t Theme) contrastWarnings() []string {
	var out []string
	for _, p := range t.pairs() {
		if r := ContrastRatio(p.fg, p.bg); r < p.minRatio {
			out = append(out, fmt.Sprintf("RESONANS_THEME: %s has a contrast of %.2f:1, below %.1f:1", p.what, r, p.minRatio))
		}
	}
	return out
}

// ContrastRatio is the WCAG contrast ratio of two #rgb or #rrggbb colors,
// from 1 to 21. A value that is not a color counts as black.
func ContrastRatio(a, b string) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func luminance(hex string) float64 {
	h := strings.TrimPrefix(hex, "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		return 0
	}
	var c [3]float64
	for i := range c {
		n, err := strconv.ParseUint(h[2*i:2*i+2], 16, 8)
		if err != nil {
			return 0
		}
		v := float64(n) / 255
		if v <= 0.03928 {
			c[i] = v / 12.92
		} else {
			c[i] = math.Pow((v+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
}
