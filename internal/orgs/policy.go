// Package orgs is organisations, projects, people and their memberships: who may
// do what where (redesign PR 1).
//
// A project is what the rest of the code calls a tenant: its id is the tenant id.
// An organisation holds projects and people. A person is one record per identity
// for the whole installation. Roles live in memberships and are read on every
// request; nothing here trusts a role a token claims, except where the operator
// turned claim grants on, and then only for the token's own project.
//
// This file is the policy: pure functions over roles, names and addresses, with
// no database. The store (postgres.go) and the HTTP handlers (http.go) apply it.
package orgs

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/30blackbirds/resotone/internal/auth"
)

// OrgRole is a person's role in an organisation. Ordered: each includes the one
// below it. A member holds no project by being a member; an admin is admin of
// every project in the organisation; an owner may also delete and move.
type OrgRole int

// The organisation roles, least to most.
const (
	OrgNone OrgRole = iota
	OrgMember
	OrgAdmin
	OrgOwner
)

var orgRoleNames = map[OrgRole]string{OrgNone: "none", OrgMember: "member", OrgAdmin: "admin", OrgOwner: "owner"}

func (r OrgRole) String() string {
	if s, ok := orgRoleNames[r]; ok {
		return s
	}
	return "none"
}

// AtLeast reports whether r includes min.
func (r OrgRole) AtLeast(min OrgRole) bool { return r >= min }

// ParseOrgRole maps a name to its role. Only member, admin and owner are roles
// one can hold.
func ParseOrgRole(s string) (OrgRole, bool) {
	switch s {
	case "member":
		return OrgMember, true
	case "admin":
		return OrgAdmin, true
	case "owner":
		return OrgOwner, true
	}
	return OrgNone, false
}

// NeedsSecondStep is auth.Role.NeedsSecondStep for an organisation role: the
// ones an installation can require a second sign-in step for.
func (r OrgRole) NeedsSecondStep() bool { return r == OrgAdmin || r == OrgOwner }

// secondStep refuses the caller of ctx a role that needs a second sign-in step
// this sign-in did not use. A context without a person (the operator's command
// line, the server itself) is refused nothing.
func secondStep(ctx context.Context, role interface{ NeedsSecondStep() bool }) error {
	a, _ := auth.ActorFromContext(ctx)
	if a.LacksSecondStep() && role.NeedsSecondStep() {
		return coded(auth.SecondStepCode, forbidden("%s", auth.SecondStepRefusal))
	}
	return nil
}

// ImplicitProjectRole is what an organisation role gives in each of its
// projects without a project membership: owners and admins administer every
// project, a member gets nothing.
func ImplicitProjectRole(r OrgRole) auth.Role {
	if r >= OrgAdmin {
		return auth.RoleAdmin
	}
	return auth.RoleNone
}

// EffectiveProjectRole is the role a person holds in a project: the higher of
// the explicit project membership and what their organisation role implies.
func EffectiveProjectRole(explicit auth.Role, org OrgRole) auth.Role {
	if implicit := ImplicitProjectRole(org); implicit > explicit {
		return implicit
	}
	return explicit
}

// How a person holds their effective role in a project (Project.Via,
// ProjectMember.Via).
const (
	ViaDirect       = "direct"       // their own project membership
	ViaOrganisation = "organisation" // owner or admin of the organisation, above any membership
)

// Standing is EffectiveProjectRole with how it is held.
func Standing(explicit auth.Role, org OrgRole) (auth.Role, string) {
	eff := EffectiveProjectRole(explicit, org)
	if eff > explicit {
		return eff, ViaOrganisation
	}
	return eff, ViaDirect
}

// ParseProjectRole is auth.ParseRole without "none": the five roles one can hold
// in a project.
func ParseProjectRole(s string) (auth.Role, bool) {
	r, ok := auth.ParseRole(s)
	return r, ok && r != auth.RoleNone
}

// CanGrantProjectRole reports whether someone whose effective role in a project
// is caller may give role to somebody there. Granting needs admin, and nobody
// gives a role above their own. A developer manages the site, not people.
func CanGrantProjectRole(caller, role auth.Role) bool {
	return caller.AtLeast(auth.RoleAdmin) && role <= caller && role != auth.RoleNone
}

// CanSetOrgRole reports whether caller may move a member from role from to role
// to. An owner changes any role; an admin moves people between member and admin
// only, so an admin can neither make an owner nor demote one.
func CanSetOrgRole(caller, from, to OrgRole) bool {
	switch {
	case caller >= OrgOwner:
		return to != OrgNone
	case caller == OrgAdmin:
		return from <= OrgAdmin && to <= OrgAdmin && to != OrgNone
	}
	return false
}

// CanRemoveOrgMember reports whether caller may remove a member whose role is
// target. Removing an owner takes an owner.
func CanRemoveOrgMember(caller, target OrgRole) bool {
	if caller < OrgAdmin {
		return false
	}
	return target < OrgOwner || caller >= OrgOwner
}

// Caps are the installation's limits on how much can be created (US-R038).
// Past one, the request is refused 409 and the message names it.
type Caps struct {
	OrgsPerPerson         int
	ProjectsPerOrg        int
	OpenInvitationsPerOrg int
}

// DefaultCaps hold where the operator sets nothing else (RESONANS_MAX_*).
var DefaultCaps = Caps{OrgsPerPerson: 20, ProjectsPerOrg: 200, OpenInvitationsPerOrg: 200}

const (
	MaxNameLen = 100
	// MaxMeProjects is how many projects GET /api/v1/me carries.
	MaxMeProjects = 200
)

// Errors the store returns and the handlers map to a status.
var (
	ErrNotFound      = errors.New("not found")
	ErrForbidden     = errors.New("forbidden")
	ErrInvalid       = errors.New("invalid")
	ErrConflict      = errors.New("conflict")
	ErrPrecondition  = errors.New("precondition failed")
	ErrNotConfigured = errors.New("not configured")
)

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

func conflict(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrConflict, fmt.Sprintf(format, a...))
}

func forbidden(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrForbidden, fmt.Sprintf(format, a...))
}

// codedError is a refusal a client can tell from others with the same status.
type codedError struct {
	error
	code string
}

func (e *codedError) Unwrap() error { return e.error }

// coded gives a refusal a stable code. The message may change; the code may not.
func coded(code string, err error) error { return &codedError{error: err, code: code} }

// Code is a refusal's stable code, or "" for one without.
func Code(err error) string {
	var e *codedError
	if errors.As(err, &e) {
		return e.code
	}
	return ""
}

// Message is the part of an error a caller is shown: the text after the
// sentinel, or the sentinel's text.
func Message(err error) string {
	for _, s := range []error{ErrInvalid, ErrConflict, ErrForbidden, ErrPrecondition, ErrNotFound, ErrNotConfigured} {
		if errors.Is(err, s) {
			msg := err.Error()
			if i := strings.Index(msg, s.Error()+": "); i >= 0 {
				return msg[i+len(s.Error())+2:]
			}
			return s.Error()
		}
	}
	return err.Error()
}

// NormalizeName trims a display name and checks its length (1-100 characters).
func NormalizeName(s string) (string, error) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	if n < 1 || n > MaxNameLen {
		return "", invalid("name must be 1-%d characters", MaxNameLen)
	}
	return s, nil
}

var slugRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])$`)

// reservedSlugs are addresses an organisation can never have: they are, or may
// become, words in Resotone's own paths.
var reservedSlugs = map[string]bool{
	"api": true, "admin": true, "new": true, "me": true, "login": true, "logout": true,
	"auth": true, "settings": true, "organisations": true, "organizations": true,
	"projects": true, "docs": true, "static": true, "assets": true, "health": true,
	"healthz": true, "metrics": true, "studio": true, "www": true, "system": true,
	"operator": true, "resotone": true, "invitations": true, "members": true,
}

// ValidSlug reports whether s is a well-formed address: 2-40 of a-z, 0-9 and
// dashes, not starting or ending with a dash.
func ValidSlug(s string) bool { return slugRe.MatchString(s) }

// CheckOrgSlug validates an organisation address the caller chose.
func CheckOrgSlug(s string) error {
	if !ValidSlug(s) {
		return invalid("slug must be 2-40 characters of a-z, 0-9 and -, not starting or ending with -")
	}
	if reservedSlugs[s] {
		return invalid("slug %q is reserved", s)
	}
	return nil
}

// CheckProjectSlug validates a project address. Project addresses live inside an
// organisation, so only the shape is checked.
func CheckProjectSlug(s string) error {
	if !ValidSlug(s) {
		return invalid("slug must be 2-40 characters of a-z, 0-9 and -, not starting or ending with -")
	}
	return nil
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// SlugFromName derives an address from a name: lower-cased, every run of other
// characters a dash, cut to 40. Empty when nothing usable is left; the caller
// then falls back to a generated one.
func SlugFromName(name string) string {
	s := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(s) > 40 {
		s = strings.TrimRight(s[:40], "-")
	}
	if len(s) < 2 {
		return ""
	}
	return s
}

// SlugCandidate is the n-th address to try for base: base itself, then base-2,
// base-3 and so on, kept within 40 characters.
func SlugCandidate(base string, n int) string {
	if n <= 1 {
		return base
	}
	suffix := fmt.Sprintf("-%d", n)
	if len(base)+len(suffix) > 40 {
		base = strings.TrimRight(base[:40-len(suffix)], "-")
	}
	return base + suffix
}
