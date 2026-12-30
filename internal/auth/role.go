package auth

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

// Role is what a verified actor may do in a project (ADR 0001 §3). The six
// roles are ordered: each one includes everything the one below it can do.
// Approving a page is the one thing outside that order (MayReview).
// Developer sits between publisher and admin: it shapes the site (settings,
// preview URL, webhooks, API keys) but does not manage people.
//
// RoleNone is the zero value on purpose. An Actor built without a role — a
// token whose role claim is missing or unrecognized, or a code path that forgot
// to set one — can do nothing, rather than inheriting a default.
type Role int

const (
	RoleNone Role = iota
	RoleViewer
	RoleReviewer
	RoleEditor
	RolePublisher
	RoleDeveloper
	RoleAdmin
)

var roleNames = map[Role]string{
	RoleNone:      "none",
	RoleViewer:    "viewer",
	RoleReviewer:  "reviewer",
	RoleEditor:    "editor",
	RolePublisher: "publisher",
	RoleDeveloper: "developer",
	RoleAdmin:     "admin",
}

func (r Role) String() string {
	if n, ok := roleNames[r]; ok {
		return n
	}
	return fmt.Sprintf("Role(%d)", int(r))
}

// AtLeast reports whether r includes min. RoleNone includes nothing, not even
// RoleNone: a route that asks for RoleNone is a route nobody can reach.
func (r Role) AtLeast(minRole Role) bool {
	return r != RoleNone && minRole != RoleNone && r >= minRole
}

// MayReview reports whether r may approve a page or send it back. It is a list
// and not a rank: an Editor is above a Reviewer in everything else, and must
// not get this from it.
func (r Role) MayReview() bool {
	switch r {
	case RoleReviewer, RolePublisher, RoleDeveloper, RoleAdmin:
		return true
	default:
		return false
	}
}

// ParseRole maps a role name to its Role. Only the six names are accepted;
// "none" is not a role a token can claim.
func ParseRole(s string) (Role, bool) {
	switch strings.TrimSpace(s) {
	case "viewer":
		return RoleViewer, true
	case "reviewer":
		return RoleReviewer, true
	case "editor":
		return RoleEditor, true
	case "publisher":
		return RolePublisher, true
	case "developer":
		return RoleDeveloper, true
	case "admin":
		return RoleAdmin, true
	}
	return RoleNone, false
}

// ParseRoleMap reads RESONANS_ROLE_MAP: comma-separated `provider-value=role`
// pairs, e.g. "cms-admins=admin,owner=admin,member=editor". It lets a
// self-hoster use the groups or organization roles their provider already
// issues. An unknown role name, an empty side or a duplicate key is an error —
// a typo here would otherwise quietly leave every editor locked out, or worse,
// map a group to a role nobody intended.
func ParseRoleMap(s string) (map[string]Role, error) {
	m := map[string]Role{}
	if strings.TrimSpace(s) == "" {
		return m, nil
	}
	for _, pair := range strings.Split(s, ",") {
		k, v, ok := strings.Cut(pair, "=")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if !ok || k == "" || v == "" {
			return nil, fmt.Errorf("role map: %q is not provider-value=role", strings.TrimSpace(pair))
		}
		role, known := ParseRole(v)
		if !known {
			return nil, fmt.Errorf("role map: %q maps to unknown role %q (want viewer|reviewer|editor|publisher|developer|admin)", k, v)
		}
		if _, dup := m[k]; dup {
			return nil, fmt.Errorf("role map: %q is mapped twice", k)
		}
		m[k] = role
	}
	return m, nil
}

// RequireRole wraps h so it runs only for an actor with at least minRole.
// No actor, or too low a role, is 403: the request was authenticated (or the
// auth middleware would already have said 401), it is just not allowed. A role
// that needs a second sign-in step is refused whole while the step is missing,
// for what a lower role may do too: it is refused, never lowered.
func RequireRole(minRole Role, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := ActorFromContext(r.Context())
		if ok && actor.ProjectUnknown {
			writeJSONError(w, http.StatusNotFound, "unknown project")
			return
		}
		if ok && actor.ProjectCopying {
			writeJSONRefusal(w, http.StatusConflict, "the project is being copied; wait until it is ready", "project_copying")
			return
		}
		if actor.LacksSecondStep() && actor.Role.NeedsSecondStep() {
			LogSecondStepRefused(refusalLogger(r.Context()), r, actor)
			writeJSONRefusal(w, http.StatusForbidden, SecondStepRefusal, SecondStepCode)
			return
		}
		if !ok || !actor.Role.AtLeast(minRole) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"requires role ` + minRole.String() + `"}`))
			return
		}
		h(w, r)
	}
}

// RequirePerson lets a request through only for a signed-in person: an actor
// with a person record. An API key and the dev header have none, so the routes
// that manage organisations, projects and people are refused to them.
func RequirePerson(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := ActorFromContext(r.Context())
		if !ok || actor.UserID == uuid.Nil {
			writeJSONError(w, http.StatusForbidden, "requires a signed-in person")
			return
		}
		h(w, r)
	}
}

// RequireSignedIn lets a request through for any caller the middleware
// signed in: a person, an API key or the dev header. It is for what every
// signed-in caller may read whatever their role, such as the installation's
// name and version; anything else answers 401.
func RequireSignedIn(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := ActorFromContext(r.Context()); !ok {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeJSONError(w, http.StatusUnauthorized, "sign in first")
			return
		}
		h(w, r)
	}
}
