package settings

import (
	"errors"
	"testing"
)

func TestCheckTimeZone(t *testing.T) {
	for in, want := range map[string]string{
		"":                               "",
		"  ":                             "",
		" Europe/Copenhagen ":            "Europe/Copenhagen",
		"UTC":                            "UTC",
		"Etc/GMT+1":                      "Etc/GMT+1",
		"Asia/Calcutta":                  "Asia/Calcutta", // the older name browsers still give
		"America/Argentina/Buenos_Aires": "America/Argentina/Buenos_Aires",
		"America/Port-au-Prince":         "America/Port-au-Prince",
		// Go reads this as the machine's own zone.
		"Local":                   "!",
		"localtime":               "!",
		"posix/Europe/Copenhagen": "!",
		"Europe/Atlantis":         "!",
		"Copenhagen":              "!",
		"+01:00":                  "!",
		"../../etc/passwd":        "!",
		"Europe/../Europe/Berlin": "!",
		"Europe/Copenhagen\x00":   "!",
		"Europe/Copenhagen; x=1":  "!",
	} {
		got, err := CheckTimeZone(in)
		if want == "!" {
			if !errors.Is(err, ErrInvalidTimeZone) || got != "" {
				t.Errorf("CheckTimeZone(%q) = %q, %v; want refused", in, got, err)
			}
		} else if err != nil || got != want {
			t.Errorf("CheckTimeZone(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}
