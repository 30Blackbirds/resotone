package settings

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata" // the zones are in the binary, so the machine needs no files

	"github.com/google/uuid"
)

// ErrInvalidTimeZone is returned by CheckTimeZone.
var ErrInvalidTimeZone = errors.New("timeZone must be the name of a time zone like Europe/Copenhagen, or empty for none")

// zoneName is the form of an IANA time zone name. A machine's zone files can
// answer to other names too, such as posix/Europe/Copenhagen or localtime.
var zoneName = regexp.MustCompile(`^[A-Z][A-Za-z0-9_+-]*(/[A-Z][A-Za-z0-9_+-]*){0,2}$`)

// CheckTimeZone trims the name of a time zone and refuses one that is not
// known. "" is no time zone, and allowed.
func CheckTimeZone(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", nil
	}
	// Go reads "Local" as the machine's own zone, whatever that is.
	if name == "Local" || !zoneName.MatchString(name) {
		return "", ErrInvalidTimeZone
	}
	if _, err := time.LoadLocation(name); err != nil {
		return "", ErrInvalidTimeZone
	}
	return name, nil
}

// LoadZone is the time zone called name, or UTC for "".
func LoadZone(name string) (*time.Location, error) {
	name, err := CheckTimeZone(name)
	if err != nil {
		return nil, err
	}
	return time.LoadLocation(name)
}

// Zone is the time zone a project's days are counted in: its own, or UTC when
// it has none.
func Zone(ctx context.Context, s Store, project uuid.UUID) (*time.Location, error) {
	name, err := s.TimeZone(ctx, project)
	if err != nil {
		return nil, err
	}
	return time.LoadLocation(name) // "" is UTC
}

// OwnZone is a project's own time zone, or nil when it has none.
func OwnZone(ctx context.Context, s Store, project uuid.UUID) (*time.Location, error) {
	name, err := s.TimeZone(ctx, project)
	if err != nil || name == "" {
		return nil, err
	}
	return time.LoadLocation(name)
}
