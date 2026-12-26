package testfake

import (
	"regexp"
	"strings"
)

var (
	// maker matches the company behind Resotone, its people and its other products.
	maker = regexp.MustCompile(`(?i)klanghaus|black\s*birds|asp productions|asp christensen|explainers|\ballan\b`)
	mail  = regexp.MustCompile(`[\w.+-]+@([\w-]+(?:\.[\w-]+)+)`)
)

// NotNeutral returns what in text an installation of Resotone must not show: names of the
// company or the people that made it, and mail addresses outside example.com. Nil means the
// text is neutral.
func NotNeutral(text string) []string {
	found := maker.FindAllString(text, -1)
	for _, m := range mail.FindAllStringSubmatch(text, -1) {
		if d := strings.ToLower(m[1]); d != "example.com" && !strings.HasSuffix(d, ".example.com") {
			found = append(found, m[0])
		}
	}
	return found
}
