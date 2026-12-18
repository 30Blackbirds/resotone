package orgs

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
)

// Org creation modes (RESONANS_ORG_CREATION).
const (
	CreationOpen     = "open"
	CreationOperator = "operator"
)

// API is the HTTP side of the store: the routes about the signed-in person,
// organisations, projects and memberships. Every handler expects
// auth.RequirePerson in front of it. A nil *API answers every route 501.
type API struct {
	Store *Store
	// Creation is who may create organisations: CreationOpen lets any
	// signed-in person, CreationOperator only the operator command line.
	Creation string
	// UserInfo asks the provider for a verified address when the token
	// carries none; nil uses the token's address only.
	UserInfo auth.EmailLookup
	Logger   *slog.Logger
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func errBody(msg string) map[string]string { return map[string]string{"error": msg} }

// fail answers an error from the store with its status.
func (a *API) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		writeJSON(w, http.StatusNotFound, errBody("not found"))
	case errors.Is(err, ErrForbidden):
		writeJSON(w, http.StatusForbidden, errBody(Message(err)))
	case errors.Is(err, ErrInvalid):
		writeJSON(w, http.StatusBadRequest, errBody(Message(err)))
	case errors.Is(err, ErrConflict):
		writeJSON(w, http.StatusConflict, errBody(Message(err)))
	case errors.Is(err, ErrPrecondition):
		writeJSON(w, http.StatusPreconditionFailed, errBody("the resource changed; reload and try again"))
	default:
		if a.Logger != nil {
			a.Logger.Error("orgs_store_failed", "path", r.URL.Path, "err", err)
		}
		writeJSON(w, http.StatusInternalServerError, errBody("internal error"))
	}
}

// begin checks the API is configured and returns the caller's person id.
func (a *API) begin(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	if a == nil || a.Store == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("organisations are not configured"))
		return uuid.Nil, false
	}
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok || actor.UserID == uuid.Nil {
		writeJSON(w, http.StatusForbidden, errBody("requires a signed-in person"))
		return uuid.Nil, false
	}
	return actor.UserID, true
}

func pathID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		writeJSON(w, http.StatusNotFound, errBody("not found"))
		return uuid.Nil, false
	}
	return id, true
}

const maxBody = 64 << 10

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid JSON body"))
		return false
	}
	return true
}

var etagRe = regexp.MustCompile(`^(?:W/)?"?(\d+)"?$`)

// ifMatch reads an If-Match header holding a version. Absent is nil; anything
// else that is not a version is 412, as a tag that matches nothing.
func ifMatch(w http.ResponseWriter, r *http.Request) (*int, bool) {
	h := strings.TrimSpace(r.Header.Get("If-Match"))
	if h == "" {
		return nil, true
	}
	m := etagRe.FindStringSubmatch(h)
	if m == nil {
		writeJSON(w, http.StatusPreconditionFailed, errBody("the resource changed; reload and try again"))
		return nil, false
	}
	v, _ := strconv.Atoi(m[1])
	return &v, true
}

func etag(w http.ResponseWriter, version int) {
	w.Header().Set("ETag", `"`+strconv.Itoa(version)+`"`)
}

func noStore(w http.ResponseWriter) { w.Header().Set("Cache-Control", "no-store") }

// verifiedEmail is the caller's address as the provider verified it: from the
// token when it says so, otherwise from the provider's UserInfo, asked only
// while any invitation is open at all.
func (a *API) verifiedEmail(ctx context.Context, r *http.Request) string {
	actor, _ := auth.ActorFromContext(ctx)
	if actor.EmailVerified && actor.Email != "" {
		return actor.Email
	}
	if a.UserInfo == nil {
		return ""
	}
	open, err := a.Store.HasOpen(ctx, uuid.Nil)
	if err != nil || !open {
		return ""
	}
	token := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(token) > 7 && strings.EqualFold(token[:7], "bearer ") {
		token = strings.TrimSpace(token[7:])
	}
	email, err := a.UserInfo.VerifiedEmail(ctx, token, actor.Sub)
	if err != nil {
		if a.Logger != nil {
			a.Logger.Warn("userinfo_failed", "err", err)
		}
		return ""
	}
	return email
}

func (a *API) audit(r *http.Request, event string, attrs ...any) {
	if a.Logger == nil {
		return
	}
	actor, _ := auth.ActorFromContext(r.Context())
	a.Logger.Info(event, append([]any{"person", actor.UserID.String()}, attrs...)...)
}

// Me answers GET /api/v1/me.
func (a *API) Me(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	me, err := a.Store.Me(r.Context(), caller, a.verifiedEmail(r.Context(), r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	noStore(w)
	writeJSON(w, http.StatusOK, me)
}

// AcceptInvitation answers POST /api/v1/me/invitations/{id}/accept.
func (a *API) AcceptInvitation(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	acc, err := a.Store.AcceptInvitation(r.Context(), caller, a.verifiedEmail(r.Context(), r), id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "invitation_accepted", "invitation", id.String(), "org", acc.OrgID.String())
	writeJSON(w, http.StatusOK, acc)
}

// DeclineInvitation answers POST /api/v1/me/invitations/{id}/decline.
func (a *API) DeclineInvitation(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.begin(w, r); !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := a.Store.DeclineInvitation(r.Context(), a.verifiedEmail(r.Context(), r), id); err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "invitation_declined", "invitation", id.String())
	w.WriteHeader(http.StatusNoContent)
}

// ListOrganisations answers GET /api/v1/organisations[?deleted=only].
func (a *API) ListOrganisations(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	out, err := a.Store.ListOrganisations(r.Context(), caller, r.URL.Query().Get("deleted") == "only")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"organisations": out})
}

// CreateOrganisation answers POST /api/v1/organisations.
func (a *API) CreateOrganisation(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	if a.Creation == CreationOperator {
		writeJSON(w, http.StatusForbidden, errBody("organisations are created by the operator on this installation"))
		return
	}
	var in struct {
		Name string `json:"name"`
		Slug string `json:"slug"`
	}
	if !decode(w, r, &in) {
		return
	}
	o, err := a.Store.CreateOrganisation(r.Context(), caller, in.Name, in.Slug)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "organisation_created", "org", o.ID.String())
	etag(w, o.Version)
	writeJSON(w, http.StatusCreated, o)
}

// GetOrganisation answers GET /api/v1/organisations/{orgId}.
func (a *API) GetOrganisation(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	org, ok := pathID(w, r, "orgId")
	if !ok {
		return
	}
	o, err := a.Store.GetOrganisation(r.Context(), caller, org)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	etag(w, o.Version)
	writeJSON(w, http.StatusOK, o)
}

// UpdateOrganisation answers PATCH /api/v1/organisations/{orgId}.
func (a *API) UpdateOrganisation(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	org, ok := pathID(w, r, "orgId")
	if !ok {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	var p OrgPatch
	if !decode(w, r, &p) {
		return
	}
	p.Version = version
	o, err := a.Store.UpdateOrganisation(r.Context(), caller, org, p)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "organisation_updated", "org", org.String())
	etag(w, o.Version)
	writeJSON(w, http.StatusOK, o)
}

// DeleteOrganisation answers DELETE /api/v1/organisations/{orgId}?confirm=<slug>.
func (a *API) DeleteOrganisation(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	org, ok := pathID(w, r, "orgId")
	if !ok {
		return
	}
	if err := a.Store.DeleteOrganisation(r.Context(), caller, org, r.URL.Query().Get("confirm")); err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "organisation_deleted", "org", org.String())
	w.WriteHeader(http.StatusNoContent)
}

// RestoreOrganisation answers POST /api/v1/organisations/{orgId}/restore.
func (a *API) RestoreOrganisation(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	org, ok := pathID(w, r, "orgId")
	if !ok {
		return
	}
	o, err := a.Store.RestoreOrganisation(r.Context(), caller, org)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "organisation_restored", "org", org.String())
	writeJSON(w, http.StatusOK, o)
}

// ListMembers answers GET /api/v1/organisations/{orgId}/members.
func (a *API) ListMembers(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	org, ok := pathID(w, r, "orgId")
	if !ok {
		return
	}
	out, err := a.Store.ListMembers(r.Context(), caller, org)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	noStore(w)
	writeJSON(w, http.StatusOK, out)
}

// Contacts answers GET /api/v1/organisations/{orgId}/contacts.
func (a *API) Contacts(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	org, ok := pathID(w, r, "orgId")
	if !ok {
		return
	}
	out, err := a.Store.Contacts(r.Context(), caller, org)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"contacts": out})
}

// AddMember answers POST /api/v1/organisations/{orgId}/members.
func (a *API) AddMember(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	org, ok := pathID(w, r, "orgId")
	if !ok {
		return
	}
	var in struct {
		PersonID uuid.UUID `json:"personId"`
		Role     string    `json:"role"`
	}
	if !decode(w, r, &in) {
		return
	}
	m, created, err := a.Store.AddMember(r.Context(), caller, org, in.PersonID, in.Role)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
		a.audit(r, "org_member_added", "org", org.String(), "target", in.PersonID.String(), "role", in.Role)
	}
	writeJSON(w, status, m)
}

// SetMemberRole answers PUT /api/v1/organisations/{orgId}/members/{personId}.
func (a *API) SetMemberRole(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	org, ok := pathID(w, r, "orgId")
	if !ok {
		return
	}
	person, ok := pathID(w, r, "personId")
	if !ok {
		return
	}
	var in struct {
		Role string `json:"role"`
	}
	if !decode(w, r, &in) {
		return
	}
	m, err := a.Store.SetMemberRole(r.Context(), caller, org, person, in.Role)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "org_member_role_set", "org", org.String(), "target", person.String(), "role", in.Role)
	writeJSON(w, http.StatusOK, m)
}

// RemoveMember answers DELETE /api/v1/organisations/{orgId}/members/{personId}[?erase=true].
func (a *API) RemoveMember(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	org, ok := pathID(w, r, "orgId")
	if !ok {
		return
	}
	person, ok := pathID(w, r, "personId")
	if !ok {
		return
	}
	out, err := a.Store.RemoveMember(r.Context(), caller, org, person, r.URL.Query().Get("erase") == "true")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "org_member_removed", "org", org.String(), "target", person.String(), "erased", out.PersonalDataErased)
	writeJSON(w, http.StatusOK, out)
}

// DisableMember answers POST /api/v1/organisations/{orgId}/members/{personId}/disable.
func (a *API) DisableMember(w http.ResponseWriter, r *http.Request) { a.setDisabled(w, r, true) }

// EnableMember answers POST /api/v1/organisations/{orgId}/members/{personId}/enable.
func (a *API) EnableMember(w http.ResponseWriter, r *http.Request) { a.setDisabled(w, r, false) }

func (a *API) setDisabled(w http.ResponseWriter, r *http.Request, disabled bool) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	org, ok := pathID(w, r, "orgId")
	if !ok {
		return
	}
	person, ok := pathID(w, r, "personId")
	if !ok {
		return
	}
	m, err := a.Store.SetMemberDisabled(r.Context(), caller, org, person, disabled)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "org_member_status_set", "org", org.String(), "target", person.String(), "disabled", disabled)
	writeJSON(w, http.StatusOK, m)
}

// ListInvitations answers GET /api/v1/organisations/{orgId}/invitations.
func (a *API) ListInvitations(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	org, ok := pathID(w, r, "orgId")
	if !ok {
		return
	}
	out, err := a.Store.ListInvitations(r.Context(), caller, org)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	noStore(w)
	writeJSON(w, http.StatusOK, map[string]any{"invitations": out})
}

// CreateInvitation answers POST /api/v1/organisations/{orgId}/invitations.
func (a *API) CreateInvitation(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	org, ok := pathID(w, r, "orgId")
	if !ok {
		return
	}
	var in NewInvitation
	if !decode(w, r, &in) {
		return
	}
	out, err := a.Store.CreateInvitation(r.Context(), caller, org, in)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "invitation_created", "org", org.String(), "invitation", out.ID.String(), "grants", len(out.Grants))
	writeJSON(w, http.StatusCreated, out)
}

// RevokeInvitation answers DELETE /api/v1/organisations/{orgId}/invitations/{invId}.
func (a *API) RevokeInvitation(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	org, ok := pathID(w, r, "orgId")
	if !ok {
		return
	}
	id, ok := pathID(w, r, "invId")
	if !ok {
		return
	}
	out, err := a.Store.RevokeInvitation(r.Context(), caller, org, id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "invitation_revoked", "org", org.String(), "invitation", id.String())
	writeJSON(w, http.StatusOK, out)
}

// ListOrgProjects answers GET /api/v1/organisations/{orgId}/projects[?deleted=only].
func (a *API) ListOrgProjects(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	org, ok := pathID(w, r, "orgId")
	if !ok {
		return
	}
	out, err := a.Store.ListOrgProjects(r.Context(), caller, org, r.URL.Query().Get("deleted") == "only")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": out})
}

// CreateProject answers POST /api/v1/organisations/{orgId}/projects.
func (a *API) CreateProject(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	org, ok := pathID(w, r, "orgId")
	if !ok {
		return
	}
	var in NewProject
	if !decode(w, r, &in) {
		return
	}
	p, err := a.Store.CreateProject(r.Context(), caller, org, in)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "project_created", "org", org.String(), "project", p.ID.String())
	etag(w, p.Version)
	writeJSON(w, http.StatusCreated, p)
}

// ListProjects answers GET /api/v1/projects.
func (a *API) ListProjects(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	out, err := a.Store.ListProjects(r.Context(), caller)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": out})
}

// GetProject answers GET /api/v1/projects/{projectId}[?counts=1].
func (a *API) GetProject(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	project, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	p, err := a.Store.GetProject(r.Context(), caller, project, r.URL.Query().Get("counts") == "1")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	etag(w, p.Version)
	writeJSON(w, http.StatusOK, p)
}

// UpdateProject answers PATCH /api/v1/projects/{projectId}.
func (a *API) UpdateProject(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	project, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	var p ProjectPatch
	if !decode(w, r, &p) {
		return
	}
	p.Version = version
	out, err := a.Store.UpdateProject(r.Context(), caller, project, p)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "project_updated", "project", project.String())
	etag(w, out.Version)
	writeJSON(w, http.StatusOK, out)
}

// DeleteProject answers DELETE /api/v1/projects/{projectId}?confirm=<slug>.
func (a *API) DeleteProject(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	project, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	if err := a.Store.DeleteProject(r.Context(), caller, project, r.URL.Query().Get("confirm")); err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "project_deleted", "project", project.String())
	w.WriteHeader(http.StatusNoContent)
}

// RestoreProject answers POST /api/v1/projects/{projectId}/restore.
func (a *API) RestoreProject(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	project, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	p, err := a.Store.RestoreProject(r.Context(), caller, project)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "project_restored", "project", project.String())
	writeJSON(w, http.StatusOK, p)
}

// MoveProject answers POST /api/v1/projects/{projectId}/move[?dryRun=true].
func (a *API) MoveProject(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	project, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	var in struct {
		OrgID             uuid.UUID `json:"orgId"`
		AddMissingMembers bool      `json:"addMissingMembers"`
	}
	if !decode(w, r, &in) {
		return
	}
	dry := r.URL.Query().Get("dryRun") == "true"
	mv, err := a.Store.MoveProject(r.Context(), caller, project, in.OrgID, in.AddMissingMembers, dry)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if !dry {
		a.audit(r, "project_moved", "project", project.String(), "from", mv.From.String(), "to", mv.To.String())
	}
	writeJSON(w, http.StatusOK, mv)
}

// ListProjectMembers answers GET /api/v1/projects/{projectId}/members.
func (a *API) ListProjectMembers(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	project, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	out, err := a.Store.ListProjectMembers(r.Context(), caller, project)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	noStore(w)
	writeJSON(w, http.StatusOK, map[string]any{"members": out})
}

// SetProjectMember answers PUT /api/v1/projects/{projectId}/members/{personId}.
func (a *API) SetProjectMember(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	project, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	person, ok := pathID(w, r, "personId")
	if !ok {
		return
	}
	var in struct {
		Role string `json:"role"`
	}
	if !decode(w, r, &in) {
		return
	}
	m, err := a.Store.SetProjectMember(r.Context(), caller, project, person, in.Role)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "project_member_role_set", "project", project.String(), "target", person.String(), "role", in.Role)
	writeJSON(w, http.StatusOK, m)
}

// RemoveProjectMember answers DELETE /api/v1/projects/{projectId}/members/{personId}.
func (a *API) RemoveProjectMember(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	project, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	person, ok := pathID(w, r, "personId")
	if !ok {
		return
	}
	a.removeProjectMember(w, r, caller, project, person)
}

// LeaveProject answers DELETE /api/v1/projects/{projectId}/members/me.
func (a *API) LeaveProject(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	project, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	a.removeProjectMember(w, r, caller, project, caller)
}

func (a *API) removeProjectMember(w http.ResponseWriter, r *http.Request, caller, project, person uuid.UUID) {
	if err := a.Store.RemoveProjectMember(r.Context(), caller, project, person); err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "project_member_removed", "project", project.String(), "target", person.String())
	w.WriteHeader(http.StatusNoContent)
}
