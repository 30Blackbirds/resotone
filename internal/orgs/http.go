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

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/jobs"
	"github.com/30blackbirds/resotone/internal/observability"
	"github.com/30blackbirds/resotone/internal/secret"
	"github.com/30blackbirds/resotone/internal/settings"
)

// Org creation modes (RESONANS_ORG_CREATION).
const (
	CreationOpen     = "open"
	CreationOperator = "operator"
)

// Management is what the routes need of a store. *Store is the one; the tests
// of the handlers have one in memory, held to the same contract (US-R056).
type Management interface {
	// the signed-in person
	Me(ctx context.Context, caller uuid.UUID, email string) (Me, error)
	SetLanguage(ctx context.Context, person uuid.UUID, language string) error
	AcceptOpen(ctx context.Context, person uuid.UUID, email string) ([]Acceptance, error)
	HasOpen(ctx context.Context, _ uuid.UUID) (bool, error)

	// organisations
	CreateOrganisation(ctx context.Context, caller uuid.UUID, name, slug string) (Organisation, error)
	ListOrganisations(ctx context.Context, caller uuid.UUID, deleted bool, page Page) ([]Organisation, int, error)
	GetOrganisation(ctx context.Context, caller, org uuid.UUID) (Organisation, error)
	UpdateOrganisation(ctx context.Context, caller, org uuid.UUID, p OrgPatch) (Organisation, error)
	DeleteOrganisation(ctx context.Context, caller, org uuid.UUID, confirm string, version *int) error
	RestoreOrganisation(ctx context.Context, caller, org uuid.UUID) (Organisation, error)

	// members
	ListMembers(ctx context.Context, caller, org uuid.UUID) (MemberList, error)
	Contacts(ctx context.Context, caller, org uuid.UUID) ([]Contact, error)
	Activity(ctx context.Context, caller, org uuid.UUID, q activity.Query) (activity.Answer, error)
	AddMember(ctx context.Context, caller, org, person uuid.UUID, role string) (Member, bool, error)
	SetMemberRole(ctx context.Context, caller, org, person uuid.UUID, role string) (Member, error)
	SetMemberDisabled(ctx context.Context, caller, org, person uuid.UUID, disabled bool) (Member, error)
	RemoveMember(ctx context.Context, caller, org, person uuid.UUID, erase bool) (Removal, error)

	// projects
	ListProjects(ctx context.Context, caller uuid.UUID, page Page) ([]Project, int, error)
	ListOrgProjects(ctx context.Context, caller, org uuid.UUID, l ProjectList) ([]Project, error)
	GetProject(ctx context.Context, caller, project uuid.UUID, counts bool) (Project, error)
	CreateProject(ctx context.Context, caller, org uuid.UUID, in NewProject) (Project, error)
	DuplicateProject(ctx context.Context, caller, source uuid.UUID, in jobs.CopyInput) (Project, error)
	ProjectDuplicates(ctx context.Context, caller, source uuid.UUID) (Duplicates, error)
	UpdateProject(ctx context.Context, caller, project uuid.UUID, p ProjectPatch) (Project, error)
	DeleteProject(ctx context.Context, caller, project uuid.UUID, confirm string, version *int) error
	RestoreProject(ctx context.Context, caller, project uuid.UUID) (Project, error)
	MoveProject(ctx context.Context, caller, project, to uuid.UUID, o MoveOptions) (Move, error)
	ListProjectMembers(ctx context.Context, caller, project uuid.UUID, everyone bool) ([]ProjectMember, error)
	SetProjectMember(ctx context.Context, caller, project, person uuid.UUID, role string) (ProjectMember, error)
	RemoveProjectMember(ctx context.Context, caller, project, person uuid.UUID) error

	// invitations
	ListInvitations(ctx context.Context, caller, org uuid.UUID) ([]Invitation, error)
	CreateInvitation(ctx context.Context, caller, org uuid.UUID, in NewInvitation) (Invitation, error)
	RevokeInvitation(ctx context.Context, caller, org, id uuid.UUID) (Invitation, error)
	AcceptInvitation(ctx context.Context, person uuid.UUID, email string, id uuid.UUID) (Acceptance, error)
	DeclineInvitation(ctx context.Context, email string, id uuid.UUID) error
	LinkInvitation(ctx context.Context, hash []byte) (Invitation, error)
	AcceptLink(ctx context.Context, person uuid.UUID, email string, hash []byte) (Acceptance, error)
	DeclineLink(ctx context.Context, hash []byte) error
}

var _ Management = (*Store)(nil)

// API is the HTTP side of the store: the routes about the signed-in person,
// organisations, projects and memberships. Every handler expects
// auth.RequirePerson in front of it. A nil *API answers every route 501.
type API struct {
	Store Management
	// Creation is who may create organisations: CreationOpen lets any
	// signed-in person, CreationOperator only the operator command line.
	Creation string
	// UserInfo asks the provider for a verified address when the token
	// carries none; nil uses the token's address only.
	UserInfo auth.EmailLookup
	// Links delivers a new invitation's link; nil delivers none and returns
	// none, as before accounts existed.
	Links InvitationLinks
	// ActivityDays is how many days of what happened the installation keeps, 0
	// for all.
	ActivityDays int
	Logger       *slog.Logger
}

// InvitationLinks delivers an invitation's link: by mail when the
// installation can send mail. It returns the link's address, which the inviter
// is shown to pass on when no mail was sent (decision on C-13).
type InvitationLinks interface {
	MailInvitation(ctx context.Context, in Invitation, token, inviter string) (link string, mailed bool, err error)
	// UndeliveredInvitations is those of ids whose mail was given up.
	UndeliveredInvitations(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error)
}

// createdInvitation is a new invitation and how its link was delivered.
type createdInvitation struct {
	Invitation
	Mailed bool `json:"mailed"`
	// Link is set only when no mail was sent: the inviter passes it on.
	Link string `json:"link,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func errBody(msg string) map[string]string { return map[string]string{"error": msg} }

// Status is the HTTP status of one of the store's refusals, or 0 for an
// error that is not one.
func Status(err error) int {
	switch {
	case errors.Is(err, ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, ErrInvalid):
		return http.StatusBadRequest
	case errors.Is(err, ErrConflict):
		return http.StatusConflict
	case errors.Is(err, ErrPrecondition):
		return http.StatusPreconditionFailed
	case errors.Is(err, ErrNotConfigured):
		return http.StatusNotImplemented
	}
	return 0
}

// fail answers an error from the store with its status.
func (a *API) fail(w http.ResponseWriter, r *http.Request, err error) {
	if Code(err) == auth.SecondStepCode {
		actor, _ := auth.ActorFromContext(r.Context())
		auth.LogSecondStepRefused(a.Logger, r, actor)
	}
	if Refuse(w, err) {
		return
	}
	if a.Logger != nil {
		// The route, not the path: an invitation link's path holds its token.
		a.Logger.Error("orgs_store_failed", "route", observability.RouteOf(r.Pattern), "err", err)
	}
	writeJSON(w, http.StatusInternalServerError, errBody("internal error"))
}

// Refuse answers one of the store's refusals with its status, message and
// code. It reports false, and answers nothing, for any other error.
func Refuse(w http.ResponseWriter, err error) bool {
	switch status := Status(err); status {
	case 0:
		return false
	case http.StatusNotFound:
		writeJSON(w, status, errBody("not found"))
	case http.StatusPreconditionFailed:
		writeJSON(w, status, errBody("the resource changed; reload and try again"))
	default:
		body := errBody(Message(err))
		if code := Code(err); code != "" {
			body["code"] = code
		}
		writeJSON(w, status, body)
	}
	return true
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

// withID is begin and the path's id called name: a handler's opening for a
// route about one resource.
func (a *API) withID(w http.ResponseWriter, r *http.Request, name string) (caller, id uuid.UUID, ok bool) {
	if caller, ok = a.begin(w, r); !ok {
		return uuid.Nil, uuid.Nil, false
	}
	id, ok = pathID(w, r, name)
	return caller, id, ok
}

// withIDs is withID for a route about a resource inside another.
func (a *API) withIDs(w http.ResponseWriter, r *http.Request, outer, inner string) (caller, outerID, innerID uuid.UUID, ok bool) {
	if caller, outerID, ok = a.withID(w, r, outer); !ok {
		return uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	innerID, ok = pathID(w, r, inner)
	return caller, outerID, innerID, ok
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

// acceptOpen accepts the open invitations of a caller who belongs to nothing
// yet. A failure leaves them as they were: they see the page of somebody
// without an organisation, not an error.
func (a *API) acceptOpen(r *http.Request, caller uuid.UUID, email string) []Acceptance {
	if email == "" {
		return nil
	}
	accepted, err := a.Store.AcceptOpen(r.Context(), caller, email)
	if err != nil && a.Logger != nil {
		a.Logger.Warn("invitation_redeem_failed", "person", caller.String(), "err", err)
	}
	for _, acc := range accepted {
		a.audit(r, "invitation_accepted", "org", acc.OrgID.String(), "granted", len(acc.Granted), "skipped", len(acc.Skipped))
	}
	return accepted
}

// Me answers GET /api/v1/me. A person who belongs to nothing yet first gets
// the open invitations to their verified address accepted (US-R037).
func (a *API) Me(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	email := a.verifiedEmail(r.Context(), r)
	accepted := a.acceptOpen(r, caller, email)
	me, err := a.Store.Me(r.Context(), caller, email)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	me.Accepted = accepted
	actor, _ := auth.ActorFromContext(r.Context())
	me.markSecondStep(actor)
	noStore(w)
	writeJSON(w, http.StatusOK, me)
}

// UpdateMe answers PATCH /api/v1/me: the interface language, which every
// person chooses for themselves, however they sign in (US-R011). null or ""
// goes back to the installation's.
func (a *API) UpdateMe(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	var in struct {
		Language *string `json:"language"`
	}
	if !decode(w, r, &in) {
		return
	}
	language := ""
	if in.Language != nil {
		language = *in.Language
	}
	if err := a.Store.SetLanguage(r.Context(), caller, language); err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "person_language_changed")
	w.WriteHeader(http.StatusNoContent)
}

// AcceptInvitation answers POST /api/v1/me/invitations/{id}/accept.
func (a *API) AcceptInvitation(w http.ResponseWriter, r *http.Request) {
	caller, id, ok := a.withID(w, r, "id")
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

// ListOrganisations answers GET /api/v1/organisations[?deleted=only&limit=&offset=].
func (a *API) ListOrganisations(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	page, ok := queryPage(w, r)
	if !ok {
		return
	}
	out, total, err := a.Store.ListOrganisations(r.Context(), caller, r.URL.Query().Get("deleted") == "only", page)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"organisations": out, "total": total})
}

// CreateOrganisation answers POST /api/v1/organisations.
func (a *API) CreateOrganisation(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	if a.Creation == CreationOperator {
		writeJSON(w, http.StatusForbidden, errBody("only the administrator of this installation can create organisations"))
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
	caller, org, ok := a.withID(w, r, "orgId")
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
	caller, org, ok := a.withID(w, r, "orgId")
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
	caller, org, ok := a.withID(w, r, "orgId")
	if !ok {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	if err := a.Store.DeleteOrganisation(r.Context(), caller, org, r.URL.Query().Get("confirm"), version); err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "organisation_deleted", "org", org.String())
	w.WriteHeader(http.StatusNoContent)
}

// RestoreOrganisation answers POST /api/v1/organisations/{orgId}/restore.
func (a *API) RestoreOrganisation(w http.ResponseWriter, r *http.Request) {
	caller, org, ok := a.withID(w, r, "orgId")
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
	caller, org, ok := a.withID(w, r, "orgId")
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
	caller, org, ok := a.withID(w, r, "orgId")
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

// ListActivity answers GET /api/v1/organisations/{orgId}/activity: a week of
// what happened in the organisation itself (US-R348), for its owners and
// admins. Its filters, pages and rows are the ones of a project's feed. An
// organisation has no time zone, so the request names the reader's.
func (a *API) ListActivity(w http.ResponseWriter, r *http.Request) {
	caller, org, ok := a.withID(w, r, "orgId")
	if !ok {
		return
	}
	v := r.URL.Query()
	q, err := activity.ParseQuery(v, activity.OfOrganisation(org))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody(err.Error()))
		return
	}
	if q.Zone, err = settings.LoadZone(v.Get("timeZone")); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("timeZone is not a known time zone"))
		return
	}
	answer, err := a.Store.Activity(r.Context(), caller, org, q)
	if errors.Is(err, activity.ErrUnknownMember) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"code": "unknown_member", "error": err.Error()})
		return
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	answer.DaysKept = a.ActivityDays
	noStore(w)
	writeJSON(w, http.StatusOK, answer)
}

// AddMember answers POST /api/v1/organisations/{orgId}/members.
func (a *API) AddMember(w http.ResponseWriter, r *http.Request) {
	caller, org, ok := a.withID(w, r, "orgId")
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
	caller, org, person, ok := a.withIDs(w, r, "orgId", "personId")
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
	caller, org, person, ok := a.withIDs(w, r, "orgId", "personId")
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
	caller, org, person, ok := a.withIDs(w, r, "orgId", "personId")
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
	caller, org, ok := a.withID(w, r, "orgId")
	if !ok {
		return
	}
	out, err := a.Store.ListInvitations(r.Context(), caller, org)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if a.Links != nil {
		ids := make([]uuid.UUID, len(out))
		for i := range out {
			ids[i] = out[i].ID
		}
		failed, err := a.Links.UndeliveredInvitations(r.Context(), ids)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		for i := range out {
			out[i].MailFailed = failed[out[i].ID]
		}
	}
	noStore(w)
	writeJSON(w, http.StatusOK, map[string]any{"invitations": out})
}

// CreateInvitation answers POST /api/v1/organisations/{orgId}/invitations.
func (a *API) CreateInvitation(w http.ResponseWriter, r *http.Request) {
	caller, org, ok := a.withID(w, r, "orgId")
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
	attrs := []any{"org", org.String(), "invitation", out.ID.String(), "grants", len(out.Grants)}
	if in.Replaces != nil {
		attrs = append(attrs, "replaces", in.Replaces.String())
	}
	a.audit(r, "invitation_created", attrs...)
	res := createdInvitation{Invitation: out}
	if a.Links != nil {
		actor, _ := auth.ActorFromContext(r.Context())
		link, mailed, err := a.Links.MailInvitation(r.Context(), out, out.Link, actor.DisplayName)
		if err != nil && a.Logger != nil {
			// The invitation stands; the inviter gets the link to pass on.
			a.Logger.Error("invitation_mail_failed", "invitation", out.ID.String(), "err", err)
		}
		res.Mailed = mailed
		if !mailed {
			res.Link = link
		}
	}
	writeJSON(w, http.StatusCreated, res)
}

// linkToken reads the {token} of an invitation link route and checks the API
// is configured. It answers 404 for a token that cannot be one.
func (a *API) linkToken(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	if a == nil || a.Store == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("organisations are not configured"))
		return nil, false
	}
	raw := r.PathValue("token")
	if !secret.WellFormed(raw) {
		writeJSON(w, http.StatusNotFound, errBody("not found"))
		return nil, false
	}
	return secret.Hash(raw), true
}

// linkStatus answers a link route whose invitation is not open: an invitation that is no longer
// open is 410 when it expired and 409 otherwise (US-R008).
func (a *API) linkStatus(w http.ResponseWriter, in Invitation) bool {
	switch in.Status {
	case "pending":
		return true
	case "expired":
		writeJSON(w, http.StatusGone, map[string]string{"error": "the invitation has expired", "status": in.Status})
	default:
		writeJSON(w, http.StatusConflict, map[string]string{"error": "the invitation was " + in.Status, "status": in.Status})
	}
	return false
}

// LinkInvitation answers GET /api/v1/invitation-links/{token}: what the link
// invites to. No sign-in: the link is the right to read it.
func (a *API) LinkInvitation(w http.ResponseWriter, r *http.Request) {
	hash, ok := a.linkToken(w, r)
	if !ok {
		return
	}
	in, err := a.Store.LinkInvitation(r.Context(), hash)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if a.Logger != nil {
		a.Logger.InfoContext(r.Context(), "invitation.viewed", "status", in.Status)
	}
	writeJSON(w, http.StatusOK, in)
}

// AcceptLink answers POST /api/v1/invitation-links/{token}/accept for a signed-in
// person whose verified address is the invited one.
func (a *API) AcceptLink(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	hash, ok := a.linkToken(w, r)
	if !ok {
		return
	}
	in, err := a.Store.LinkInvitation(r.Context(), hash)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if !a.linkStatus(w, in) {
		return
	}
	acc, err := a.Store.AcceptLink(r.Context(), caller, a.verifiedEmail(r.Context(), r), hash)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "invitation_accepted", "invitation", in.ID.String(), "org", acc.OrgID.String())
	writeJSON(w, http.StatusOK, acc)
}

// DeclineLink answers POST /api/v1/invitation-links/{token}/decline. No sign-in:
// holding the link is the right to decline it (US-R009).
func (a *API) DeclineLink(w http.ResponseWriter, r *http.Request) {
	hash, ok := a.linkToken(w, r)
	if !ok {
		return
	}
	in, err := a.Store.LinkInvitation(r.Context(), hash)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if !a.linkStatus(w, in) {
		return
	}
	if err := a.Store.DeclineLink(r.Context(), hash); err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "invitation_declined", "invitation", in.ID.String())
	w.WriteHeader(http.StatusNoContent)
}

// RevokeInvitation answers DELETE /api/v1/organisations/{orgId}/invitations/{invId}.
func (a *API) RevokeInvitation(w http.ResponseWriter, r *http.Request) {
	caller, org, id, ok := a.withIDs(w, r, "orgId", "invId")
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

// ListOrgProjects answers GET /api/v1/organisations/{orgId}/projects[?deleted=only|&summary=1].
func (a *API) ListOrgProjects(w http.ResponseWriter, r *http.Request) {
	caller, org, ok := a.withID(w, r, "orgId")
	if !ok {
		return
	}
	out, err := a.Store.ListOrgProjects(r.Context(), caller, org, ProjectList{
		Deleted: r.URL.Query().Get("deleted") == "only", Summary: r.URL.Query().Get("summary") == "1",
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": out})
}

// CreateProject answers POST /api/v1/organisations/{orgId}/projects.
func (a *API) CreateProject(w http.ResponseWriter, r *http.Request) {
	caller, org, ok := a.withID(w, r, "orgId")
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

// DuplicateProject answers POST /api/v1/projects/{projectId}/duplicates with
// the new project, which is being copied from then on (US-R319).
func (a *API) DuplicateProject(w http.ResponseWriter, r *http.Request) {
	caller, source, ok := a.withID(w, r, "projectId")
	if !ok {
		return
	}
	var in jobs.CopyInput
	if !decode(w, r, &in) {
		return
	}
	p, err := a.Store.DuplicateProject(r.Context(), caller, source, in)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "project_duplicated", "org", p.OrgID.String(), "project", source.String(), "copy", p.ID.String(), "content", in.Content)
	writeJSON(w, http.StatusAccepted, p)
}

// ProjectDuplicates answers GET /api/v1/projects/{projectId}/duplicates.
func (a *API) ProjectDuplicates(w http.ResponseWriter, r *http.Request) {
	caller, source, ok := a.withID(w, r, "projectId")
	if !ok {
		return
	}
	out, err := a.Store.ProjectDuplicates(r.Context(), caller, source)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	noStore(w)
	writeJSON(w, http.StatusOK, out)
}

// ListProjects answers GET /api/v1/projects.
func (a *API) ListProjects(w http.ResponseWriter, r *http.Request) {
	caller, ok := a.begin(w, r)
	if !ok {
		return
	}
	page, ok := queryPage(w, r)
	if !ok {
		return
	}
	out, total, err := a.Store.ListProjects(r.Context(), caller, page)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": out, "total": total})
}

// GetProject answers GET /api/v1/projects/{projectId}[?counts=1].
func (a *API) GetProject(w http.ResponseWriter, r *http.Request) {
	caller, project, ok := a.withID(w, r, "projectId")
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
	caller, project, ok := a.withID(w, r, "projectId")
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
	caller, project, ok := a.withID(w, r, "projectId")
	if !ok {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	if err := a.Store.DeleteProject(r.Context(), caller, project, r.URL.Query().Get("confirm"), version); err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "project_deleted", "project", project.String())
	w.WriteHeader(http.StatusNoContent)
}

// RestoreProject answers POST /api/v1/projects/{projectId}/restore.
func (a *API) RestoreProject(w http.ResponseWriter, r *http.Request) {
	caller, project, ok := a.withID(w, r, "projectId")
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
	caller, project, ok := a.withID(w, r, "projectId")
	if !ok {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	var in struct {
		OrgID             uuid.UUID `json:"orgId"`
		AddMissingMembers bool      `json:"addMissingMembers"`
		Slug              string    `json:"slug"`
	}
	if !decode(w, r, &in) {
		return
	}
	dry := r.URL.Query().Get("dryRun") == "true"
	mv, err := a.Store.MoveProject(r.Context(), caller, project, in.OrgID,
		MoveOptions{AddMissing: in.AddMissingMembers, DryRun: dry, Slug: in.Slug, Version: version})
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
	caller, project, ok := a.withID(w, r, "projectId")
	if !ok {
		return
	}
	out, err := a.Store.ListProjectMembers(r.Context(), caller, project, r.URL.Query().Get("everyone") == "1")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	noStore(w)
	writeJSON(w, http.StatusOK, map[string]any{"members": out})
}

// SetProjectMember answers PUT /api/v1/projects/{projectId}/members/{personId}.
func (a *API) SetProjectMember(w http.ResponseWriter, r *http.Request) {
	caller, project, person, ok := a.withIDs(w, r, "projectId", "personId")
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
	caller, project, person, ok := a.withIDs(w, r, "projectId", "personId")
	if !ok {
		return
	}
	a.removeProjectMember(w, r, caller, project, person)
}

// LeaveProject answers DELETE /api/v1/projects/{projectId}/members/me.
func (a *API) LeaveProject(w http.ResponseWriter, r *http.Request) {
	caller, project, ok := a.withID(w, r, "projectId")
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
