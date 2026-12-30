package settings

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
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

// The time zone a stored value is converted with.
func TestWhatAValueIsConvertedWith(t *testing.T) {
	ctx, project := t.Context(), uuid.New()
	s := NewMemoryStore()
	if zone, err := OwnZone(ctx, s, project); zone != nil || err != nil {
		t.Errorf("own zone = %v, %v; want none", zone, err)
	}
	if err := s.SetTimeZone(ctx, project, "Europe/Copenhagen"); err != nil {
		t.Fatal(err)
	}
	if zone, err := OwnZone(ctx, s, project); err != nil || zone.String() != "Europe/Copenhagen" {
		t.Errorf("own zone = %v, %v", zone, err)
	}

	down := errors.New("down")
	if _, err := OwnZone(ctx, unreadable{s, down}, project); !errors.Is(err, down) {
		t.Errorf("own zone: %v", err)
	}
}

type unreadable struct {
	Store
	err error
}

func (u unreadable) TimeZone(context.Context, uuid.UUID) (string, error) { return "", u.err }
func (u unreadable) LanguageChoice(context.Context, uuid.UUID) (LanguageChoice, error) {
	return LanguageChoice{}, u.err
}
