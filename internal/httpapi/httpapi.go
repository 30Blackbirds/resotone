// Package httpapi adapts the content domain to a REST API (Beslutning W:
// content-API to our own Nuxt sites = REST). It owns request decoding, response
// encoding and status-code mapping — no business logic.
//
// Every route is tenant-scoped: the tenant is taken from the verified JWT actor
// (auth middleware), never from request input, so a consumer cannot access
// another tenant's content. The Postgres store additionally enforces this via
// RLS.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/30blackbirds/resotone/internal/accounts"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/comments"
	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/delivery"
	"github.com/30blackbirds/resotone/internal/gettingstarted"
	"github.com/30blackbirds/resotone/internal/installation"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/preview"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/tags"
	"github.com/30blackbirds/resotone/internal/users"
	"github.com/30blackbirds/resotone/internal/webhooks"

	"github.com/30blackbirds/resotone/internal/observability"
)

// uploadFormSlack is how much larger than the largest file an upload's request
// body may be, so that a file of exactly that size fits with its multipart
// headers and boundaries around it.
const uploadFormSlack = 64 << 10

// Deps are the collaborators the API needs.
type Deps struct {
	Store content.Store
	// Comments stores comments on documents; nil answers the comment routes 501.
	Comments comments.Store
	// Activity reads what happened in a project; nil answers its routes 501.
	// ActivityDays is how many days the installation keeps, 0 for all.
	Activity     activity.Store
	ActivityDays int
	// Usage is what each project uses, by day.
	Usage activity.UsageStore
	// GettingStarted stores how far a project is with Getting started; nil
	// answers its routes 501.
	GettingStarted gettingstarted.Store
	// Schemas yields each project's content model (its components).
	Schemas schema.Source
	// Components backs the component routes; nil answers them 501.
	Components *components.Service
	Media      *media.Service
	Video      media.VideoProvider // nil when no video plugin is configured
	Verifier   auth.Verifier       // nil in dev/test (X-Dev-Tenant header path)
	// Users is Resotone's own user store; the role comes from it, not from the
	// token. ClaimGrants is the operator's opt-in (RESONANS_ROLE_CLAIM_GRANTS=1).
	Users       auth.UserStore
	ClaimGrants bool
	// UserAdmin backs the admin-only user routes; nil answers them 501.
	UserAdmin users.Admin
	// Keys stores and verifies API keys; nil turns them off: the key routes
	// answer 501 and a request presenting a key is not accepted as one.
	Keys users.KeyAdmin
	// Invitations backs the admin-only invitation routes and lets a new user
	// redeem one at login; nil answers the routes 501.
	Invitations users.InvitationAdmin
	// UserInfo asks the provider for a verified address when the token has
	// none (ADR 0002); nil matches invitations on the token's address only.
	UserInfo auth.EmailLookup
	// Orgs backs the routes about organisations, projects and the signed-in
	// person; nil answers them 501.
	Orgs *orgs.API
	// Accounts backs Resotone's own sign-in: the public auth routes, the
	// account routes, and session tokens. nil answers the routes 501 and
	// accepts no session token.
	Accounts *accounts.API
	// Installation answers what Studio is told about the installation; nil
	// serves the defaults.
	Installation *installation.API
	// DevHeader is the dev opt-in: X-Dev-Tenant is read when there is no
	// verifier. Without it and with Accounts, only sessions and keys sign in.
	DevHeader bool
	// DevProject makes the tenant of a dev request, or of a token in
	// development, a project (auth.Options).
	DevProject func(ctx context.Context, tenant uuid.UUID) error
	// FixedProject is single-tenant mode: the project header is ignored.
	FixedProject bool
	// SecondStepRequired is the operator's requirement of a second sign-in step
	// for the powerful roles (auth.Options).
	SecondStepRequired bool
	// Webhooks backs the admin-only webhook target routes; nil answers them 501.
	Webhooks *webhooks.Service
	Settings settings.Store // per-tenant content profile
	// Exports backs the export of a project; nil answers its routes 501.
	Exports *Exports
	// Lists and Tags back the project's lists and tags; nil answers their
	// routes 501 (and a document's tags are then checked by the store alone).
	Lists         *lists.Service
	Tags          *tags.Service
	PreviewSecret string // signs preview tokens; empty disables preview
	// Assets resolves asset ids in live-preview envelopes, exactly as delivery
	// does, so the frontend renders the draft with the same shape it gets in
	// production. nil = asset fields are left unresolved.
	Assets delivery.AssetResolver
	// DefaultLocale is the live preview's fallback, the same as delivery's so a
	// preview matches what is published. "" means delivery.DefaultLocale.
	DefaultLocale string
	Logger        *slog.Logger
}

// Handlers holds the wired dependencies for the route handlers.
type Handlers struct {
	defaultLocale string
	store         content.Store
	schemas       schema.Source
	components    *components.Service
	media         *media.Service
	video         media.VideoProvider
	settings      settings.Store
	userAdmin     users.Admin
	keys          users.KeyAdmin
	invitations   users.InvitationAdmin
	webhooks      *webhooks.Service
	exports       *Exports
	lists         *lists.Service
	tags          *tags.Service
	orgs          *orgs.API
	accounts      *accounts.API
	installation  *installation.API
	previewSecret []byte
	assets        delivery.AssetResolver
	// editorial is the store's editor side (drafts, history, schedules); nil
	// when the store has none, and the editor routes answer 501.
	editorial      content.Editorial
	comments       comments.Store
	activity       activity.Store
	activityDays   int
	usage          activity.UsageStore
	gettingStarted gettingstarted.Store
	log            *slog.Logger
}

// authRole is auth.Role, named short for the route tables.
type authRole = auth.Role

// Route is one editor API route and the least role that may call it
// (ADR 0001 §3). The table is the single place a route is registered, so a
// route cannot exist without a role: there is no other way onto the mux.
type Route struct {
	Pattern string
	MinRole auth.Role
	handler http.HandlerFunc
}

// Routes returns the editor API's route table.
func (h *Handlers) Routes() []Route {
	const (
		viewer    = auth.RoleViewer
		editor    = auth.RoleEditor
		publisher = auth.RolePublisher
		developer = auth.RoleDeveloper
		admin     = auth.RoleAdmin
	)
	return slices.Concat([]Route{
		// Schema (editor form/palette source) — filtered to the tenant's enabled
		// doc-types (content profile).
		{"GET /api/v1/schema", viewer, h.schemaAll},
		{"GET /api/v1/schema/{type}", viewer, h.schemaOne},
		// The project's components: its content model. Everyone in the project
		// reads them; changing them is an admin's decision (US-R200, US-R201).
		{"GET /api/v1/components", viewer, h.listComponents},
		{"POST /api/v1/components", admin, h.createComponent},
		{"GET /api/v1/components/{id}", viewer, h.getComponent},
		{"PUT /api/v1/components/{id}", admin, h.saveComponent},
		{"PATCH /api/v1/components/{id}", admin, h.patchComponent},
		{"DELETE /api/v1/components/{id}", admin, h.deleteComponent},
		{"GET /api/v1/components/{id}/usage", viewer, h.componentUsage},
		{"POST /api/v1/components/{id}/fields", admin, h.addComponentField},
		{"DELETE /api/v1/components/{id}/fields/{field}", admin, h.removeComponentField},
		{"POST /api/v1/components/{id}/fields/{field}/restore", admin, h.restoreComponentField},
		{"POST /api/v1/components/{id}/fields/{field}/type-preview", admin, h.previewFieldType},
		{"GET /api/v1/components/{id}/fields/{field}/choices", viewer, h.fieldChoices},
		{"GET /api/v1/field-types", viewer, h.fieldTypes},
		// Per-project settings (content profile: enabled doc-types). Changing
		// them shapes the site: developer and up.
		{"GET /api/v1/settings", viewer, h.getSettings},
		{"PUT /api/v1/settings", developer, h.putSettings},
		// Users and roles. Admin only, including the reads: the list holds personal
		// data. Every query is scoped to the caller's own tenant.
		{"GET /api/v1/users", admin, h.listUsers},
		{"GET /api/v1/users/{id}", admin, h.getUser},
		{"GET /api/v1/users/{id}/export", admin, h.exportUser},
		{"PUT /api/v1/users/{id}/role", admin, h.putUserRole},
		{"POST /api/v1/users/{id}/disable", admin, h.disableUser},
		{"POST /api/v1/users/{id}/enable", admin, h.enableUser},
		{"DELETE /api/v1/users/{id}", admin, h.eraseUser},
		// API keys for non-interactive clients. Developer and up, and a key is
		// at most publisher, so these are reachable by people alone.
		{"GET /api/v1/api-keys", developer, h.listAPIKeys},
		{"POST /api/v1/api-keys", developer, h.createAPIKey},
		{"DELETE /api/v1/api-keys/{id}", developer, h.revokeAPIKey},
		// Invitations: a role waiting for a person's first login. Admin only,
		// including the reads: the list holds email addresses.
		{"GET /api/v1/invitations", admin, h.listInvitations},
		{"POST /api/v1/invitations", admin, h.createInvitation},
		{"DELETE /api/v1/invitations/{id}", admin, h.revokeInvitation},
		// Webhook targets. Developer and up, including the reads: a target's URL
		// can carry a deploy hook's token.
		{"GET /api/v1/webhooks", developer, h.listWebhooks},
		{"POST /api/v1/webhooks", developer, h.createWebhook},
		{"GET /api/v1/webhooks/{id}", developer, h.getWebhook},
		{"PUT /api/v1/webhooks/{id}", developer, h.updateWebhook},
		{"DELETE /api/v1/webhooks/{id}", developer, h.deleteWebhook},
		{"GET /api/v1/webhooks/{id}/deliveries", developer, h.listWebhookDeliveries},
		{"POST /api/v1/webhooks/{id}/test", developer, h.testWebhook},
		{"POST /api/v1/webhooks/{id}/run", publisher, h.runWebhook},
		{"POST /api/v1/webhooks/{id}/retry", developer, h.retryWebhook},
		{"POST /api/v1/webhooks/{id}/secret", developer, h.renewWebhookSecret},
		// Whether a publish starts a build of the site, for whoever publishes.
		// A Publisher may start a build, and sees no address.
		{"GET /api/v1/webhook-status", publisher, h.webhookStatus},
		{"GET /api/v1/site-builds", viewer, h.siteBuilds},
		// Documents — tenant-scoped authoring.
		{"GET /api/v1/documents", viewer, h.listDocuments},
		{"GET /api/v1/documents/{id}", viewer, h.getDocument},
		{"GET /api/v1/content/{type}/{slug...}", viewer, h.getPublished},
		// The one document of a singleton type, draft or published, without an
		// id or slug.
		{"GET /api/v1/singleton/{type}", viewer, h.getSingleton},
		{"POST /api/v1/documents", editor, h.createDocument},
		{"PUT /api/v1/documents/{id}", editor, h.updateDocument},
		// A partial change: one field, one key inside it, one array item by _key.
		{"PATCH /api/v1/documents/{id}", editor, h.patchDocument},
		// What keeps a draft from being published (US-R209). Publishing itself
		// is an editor route (editor.go), which runs the same check.
		{"GET /api/v1/documents/{id}/problems", viewer, h.documentProblems},
		// The rules an unsaved body breaks, asked for while an Editor types. It
		// stores nothing.
		{"POST /api/v1/problems", editor, h.bodyProblems},
		// Soft delete (decided 2026-09-20): the bin, not an erasure. DELETE puts the
		// document away; restore takes it back, always as a draft, so an Editor
		// may. An Editor may bin a draft; a published document takes a Publisher
		// (US-R125, checked in the handler), and so does deleting for good.
		{"DELETE /api/v1/documents/{id}", editor, h.deleteDocument},
		{"POST /api/v1/documents/{id}/restore", editor, h.restoreDocument},
		{"DELETE /api/v1/documents/{id}/permanent", publisher, h.purgeDocument},
		// The media library (redesign PR 9). A Viewer browses, searches and
		// downloads; an Editor changes anything, a delete included: a file that
		// a document uses is refused, and a delete is the bin, never an erasure.
		{"POST /api/v1/assets", editor, h.uploadAsset},
		{"GET /api/v1/assets", viewer, h.listAssets},
		{"GET /api/v1/assets/{id}", viewer, h.getAsset},
		{"PATCH /api/v1/assets/{id}", editor, h.patchAsset},
		{"PUT /api/v1/assets/{id}/content", editor, h.replaceAsset},
		{"GET /api/v1/assets/{id}/usage", viewer, h.assetUsage},
		{"GET /api/v1/assets/{id}/original", viewer, h.downloadAsset},
		// The small picture, for a file in the bin too: its public address
		// answers 404 until it is restored.
		{"GET /api/v1/assets/{id}/preview", viewer, h.previewAsset},
		{"DELETE /api/v1/assets/{id}", editor, h.deleteAsset},
		{"POST /api/v1/assets/{id}/restore", editor, h.restoreAsset},
		// Removing a file in the bin for good, bytes included, cannot be undone:
		// an Admin.
		{"DELETE /api/v1/assets/{id}/permanent", admin, h.purgeAsset},
		{"GET /api/v1/asset-folders", viewer, h.listAssetFolders},
		{"POST /api/v1/asset-folders", editor, h.createAssetFolder},
		{"PATCH /api/v1/asset-folders/{id}", editor, h.renameAssetFolder},
		{"DELETE /api/v1/asset-folders/{id}", editor, h.deleteAssetFolder},
		// Video plugin (opt-in).
		{"GET /api/v1/video/embed", viewer, h.videoEmbed},
		{"GET /api/v1/video/resolve", viewer, h.videoResolve},
		// Preview token issuance (Fase 5 preview) and live preview of an UNSAVED
		// body, pushed by the editor into the preview iframe on every edit.
		// A Viewer may see drafts in the editor, so may ask for the token that
		// shows them on the site (US-R375). It writes nothing.
		{"POST /api/v1/preview-token", viewer, h.previewToken},
		// The envelope is what a Viewer reads of a draft already, at
		// /documents/{id}/json, for a body the caller sends.
		{"POST /api/v1/preview/envelope", viewer, h.previewEnvelope},
	}, h.listRoutes(viewer, admin), h.tagRoutes(viewer, admin), h.editorRoutes(), h.commentRoutes(), h.activityRoutes(), h.globalRoutes(), h.projectSettingRoutes(), h.reviewRoutes(), h.exportRoutes(), h.gettingStartedRoutes())
}

// PersonRoutes are the routes about the signed-in person, organisations,
// projects and memberships. They need a person, not a project role: each
// handler checks the caller's role in the organisation or project it names,
// inside the same transaction as the change. An API key and the dev header are
// refused (auth.RequirePerson).
func (h *Handlers) PersonRoutes() []Route {
	const none = auth.RoleNone
	o, ac := h.orgs, h.accounts
	return []Route{
		{"GET /api/v1/me", none, o.Me},
		{"PATCH /api/v1/me", none, o.UpdateMe},
		{"GET /api/v1/me/account", none, ac.Account},
		{"PATCH /api/v1/me/account", none, ac.UpdateAccount},
		{"POST /api/v1/me/account/app", none, ac.StartAppSetup},
		{"POST /api/v1/me/account/app/confirm", none, ac.FinishAppSetup},
		{"POST /api/v1/me/account/app/remove", none, ac.RemoveApp},
		{"POST /api/v1/me/account/recovery-codes", none, ac.NewRecoveryCodes},
		{"POST /api/v1/me/account/second-step", none, ac.ConfirmStep},
		{"POST /api/v1/auth/sign-out", none, ac.SignOut},
		{"POST /api/v1/invitation-links/{token}/accept", none, o.AcceptLink},
		{"POST /api/v1/me/invitations/{id}/accept", none, o.AcceptInvitation},
		{"POST /api/v1/me/invitations/{id}/decline", none, o.DeclineInvitation},
		{"GET /api/v1/organisations", none, o.ListOrganisations},
		{"POST /api/v1/organisations", none, o.CreateOrganisation},
		{"GET /api/v1/organisations/{orgId}", none, o.GetOrganisation},
		{"PATCH /api/v1/organisations/{orgId}", none, o.UpdateOrganisation},
		{"DELETE /api/v1/organisations/{orgId}", none, o.DeleteOrganisation},
		{"POST /api/v1/organisations/{orgId}/restore", none, o.RestoreOrganisation},
		{"GET /api/v1/organisations/{orgId}/members", none, o.ListMembers},
		{"GET /api/v1/organisations/{orgId}/activity", none, o.ListActivity},
		{"POST /api/v1/organisations/{orgId}/members", none, o.AddMember},
		{"PUT /api/v1/organisations/{orgId}/members/{personId}", none, o.SetMemberRole},
		{"DELETE /api/v1/organisations/{orgId}/members/{personId}", none, o.RemoveMember},
		{"POST /api/v1/organisations/{orgId}/members/{personId}/disable", none, o.DisableMember},
		{"POST /api/v1/organisations/{orgId}/members/{personId}/enable", none, o.EnableMember},
		{"GET /api/v1/organisations/{orgId}/contacts", none, o.Contacts},
		{"GET /api/v1/organisations/{orgId}/invitations", none, o.ListInvitations},
		{"POST /api/v1/organisations/{orgId}/invitations", none, o.CreateInvitation},
		{"DELETE /api/v1/organisations/{orgId}/invitations/{invId}", none, o.RevokeInvitation},
		{"GET /api/v1/organisations/{orgId}/projects", none, o.ListOrgProjects},
		{"POST /api/v1/organisations/{orgId}/projects", none, o.CreateProject},
		{"GET /api/v1/projects", none, o.ListProjects},
		{"GET /api/v1/projects/{projectId}", none, o.GetProject},
		{"PATCH /api/v1/projects/{projectId}", none, o.UpdateProject},
		{"DELETE /api/v1/projects/{projectId}", none, o.DeleteProject},
		{"POST /api/v1/projects/{projectId}/restore", none, o.RestoreProject},
		{"POST /api/v1/projects/{projectId}/move", none, o.MoveProject},
		{"GET /api/v1/projects/{projectId}/duplicates", none, o.ProjectDuplicates},
		{"POST /api/v1/projects/{projectId}/duplicates", none, o.DuplicateProject},
		{"GET /api/v1/projects/{projectId}/members", none, o.ListProjectMembers},
		{"PUT /api/v1/projects/{projectId}/members/{personId}", none, o.SetProjectMember},
		{"DELETE /api/v1/projects/{projectId}/members/{personId}", none, o.RemoveProjectMember},
		{"DELETE /api/v1/projects/{projectId}/members/me", none, o.LeaveProject},
	}
}

// SignedInRoutes are the routes any signed-in caller may read, whatever
// their role or project: a person, an API key or the dev header. They hold
// nothing about a project.
func (h *Handlers) SignedInRoutes() []Route {
	const none = auth.RoleNone
	return []Route{
		{"GET /api/v1/installation", none, h.installation.Info},
	}
}

// PublicRoutes are the routes outside the auth middleware, which anyone may
// call, signed in or not: signing in, creating an account, the links mailed
// for both, and what an invitation link invites to. Their role is none; each
// handler limits its own rate (US-R004).
func (h *Handlers) PublicRoutes() []Route {
	const none = auth.RoleNone
	ac, o := h.accounts, h.orgs
	return []Route{
		{"GET /api/v1/auth/config", none, ac.Config},
		{"POST /api/v1/auth/accounts", none, ac.CreateAccount},
		{"POST /api/v1/auth/confirm", none, ac.Confirm},
		{"POST /api/v1/auth/confirm/resend", none, ac.ResendConfirmation},
		{"POST /api/v1/auth/email/confirm", none, ac.ConfirmEmail},
		{"POST /api/v1/auth/sign-in", none, ac.SignIn},
		{"POST /api/v1/auth/second-step", none, ac.SecondStep},
		{"POST /api/v1/auth/email-link", none, ac.EmailLink},
		{"POST /api/v1/auth/email-link/redeem", none, ac.RedeemEmailLink},
		{"POST /api/v1/auth/password/forgot", none, ac.ForgotPassword},
		{"POST /api/v1/auth/password/reset", none, ac.ResetPassword},
		{"GET /api/v1/invitation-links/{token}", none, o.LinkInvitation},
		{"POST /api/v1/invitation-links/{token}/decline", none, o.DeclineLink},
		// The colors of the sign-in screens, before anyone is signed in.
		{"GET /api/v1/installation/theme", none, h.installation.PublicTheme},
	}
}

// NewRouter builds the API handler: every route from the table, gated on its
// role, inside the JWT-auth middleware (which resolves the actor onto the
// request context).
func NewRouter(d Deps) http.Handler {
	h := &Handlers{store: d.Store, schemas: d.Schemas, components: d.Components, media: d.Media, video: d.Video, settings: d.Settings, userAdmin: d.UserAdmin, keys: d.Keys, invitations: d.Invitations, webhooks: d.Webhooks, exports: d.Exports, lists: d.Lists, tags: d.Tags, orgs: d.Orgs, accounts: d.Accounts, previewSecret: []byte(d.PreviewSecret), assets: d.Assets, log: d.Logger}
	h.editorial, _ = d.Store.(content.Editorial)
	h.comments = d.Comments
	h.activity, h.activityDays, h.usage = d.Activity, d.ActivityDays, d.Usage
	h.gettingStarted = d.GettingStarted
	h.defaultLocale = d.DefaultLocale
	h.installation = d.Installation
	if h.installation == nil {
		h.installation = &installation.API{}
	}
	if h.defaultLocale == "" {
		h.defaultLocale = delivery.DefaultLocale
	}

	mux := http.NewServeMux()
	for _, rt := range h.Routes() {
		mux.HandleFunc(rt.Pattern, auth.RequireRole(rt.MinRole, h.withRegistry(h.withChange(rt.handler))))
	}
	for _, rt := range h.PersonRoutes() {
		mux.HandleFunc(rt.Pattern, auth.RequirePerson(rt.handler))
	}
	for _, rt := range h.SignedInRoutes() {
		mux.HandleFunc(rt.Pattern, auth.RequireSignedIn(rt.handler))
	}
	opts := auth.Options{Logger: d.Logger, Users: d.Users, ClaimGrants: d.ClaimGrants, FixedProject: d.FixedProject, DevHeader: d.DevHeader, DevProject: d.DevProject, SecondStepRequired: d.SecondStepRequired}
	if d.Accounts != nil && d.Accounts.Service != nil { // likewise a nil interface without accounts
		opts.Sessions = d.Accounts
	}
	if d.Keys != nil { // a nil KeyAdmin must stay a nil interface in Options
		opts.Keys = d.Keys
	}
	if d.Invitations != nil { // likewise
		opts.Invitations = d.Invitations
		opts.AnswersInvitations = answersInvitations
		opts.UserInfo = d.UserInfo
	}
	outer := http.NewServeMux()
	for _, rt := range h.PublicRoutes() {
		outer.HandleFunc(rt.Pattern, rt.handler)
	}
	outer.Handle("/", auth.NewMiddleware(d.Verifier, opts)(observability.Routes(mux)))
	return observability.Routes(outer)
}

// answersInvitations reports whether a request is to a route where a person's
// invitations are accepted or declined (auth.Options.AnswersInvitations).
func answersInvitations(r *http.Request) bool {
	p := r.URL.Path
	return p == "/api/v1/me" || strings.HasPrefix(p, "/api/v1/me/invitations/") || strings.HasPrefix(p, "/api/v1/invitation-links/")
}

// previewToken issues a short-lived signed token granting draft-read for one
// (type, slug) in the caller's tenant — used by the editor to render drafts in
// the frontend preview mode.
func (h *Handlers) previewToken(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	if len(h.previewSecret) == 0 {
		writeJSON(w, http.StatusNotFound, errBody("preview not enabled"))
		return
	}
	var in struct {
		Type string `json:"type"`
		Slug string `json:"slug"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Type == "" || in.Slug == "" {
		writeJSON(w, http.StatusBadRequest, errBody("type and slug required"))
		return
	}
	exp := time.Now().Add(15 * time.Minute)
	tok := preview.Sign(h.previewSecret, preview.Claims{
		Tenant: tid.String(), Type: in.Type, Slug: in.Slug, Exp: exp.Unix(),
	})
	// 🔴 Never the token in a log line or a cache (US-R375).
	if h.log != nil {
		h.log.Info("preview.token.issued", "tenant", tid.String(), "type", in.Type)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"token": tok, "expiresInSeconds": 900})
}

// previewEnvelope builds the delivery envelope for a body the editor has not
// saved yet. The body is capped by decodeJSON (1 MiB), as for a saved document. Nothing is persisted and nothing is read from the store: the body
// comes from the request and the tenant from the verified actor, so the only
// tenant data it can touch is asset resolution, which is tenant-scoped.
// The doc-type must exist AND be enabled for the tenant, like createDocument.
func (h *Handlers) previewEnvelope(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	var in struct {
		Type   string          `json:"type"`
		Slug   string          `json:"slug"`
		Title  string          `json:"title"`
		Locale string          `json:"locale"`
		Body   json.RawMessage `json:"body"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Type == "" {
		writeJSON(w, http.StatusBadRequest, errBody("type required"))
		return
	}
	if _, ok := schema.FromContext(r.Context()).DocType(in.Type); !ok {
		writeJSON(w, http.StatusBadRequest, errBody("unknown doc-type: "+in.Type))
		return
	}
	enabled, err := h.enabledTypes(r, tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	if !settings.Enabled(enabled, in.Type) {
		writeJSON(w, http.StatusBadRequest, errBody("doc-type not enabled: "+in.Type))
		return
	}
	body := in.Body
	if len(body) == 0 {
		body = json.RawMessage("{}")
	}
	var probe map[string]any
	if err := json.Unmarshal(body, &probe); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("body must be a JSON object"))
		return
	}
	// Checked and normalized as a save would be: the tenant's frontend renders
	// this inside the editor, so it gets nothing here that it could not get
	// from a stored document.
	clean, ok := h.normalizeBody(w, r, in.Type, body)
	if !ok {
		return
	}
	body = clean
	languages, err := h.projectLanguages(r.Context(), tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	doc := content.Document{TenantID: tid, Type: in.Type, Slug: in.Slug, Title: in.Title, Body: body, Status: content.StatusDraft}
	env := delivery.BuildEnvelope(r.Context(), tid, doc, schema.FromContext(r.Context()), delivery.In(in.Locale, languages), delivery.NewResolver(h.store, h.assets))
	if err := env.Err(); err != nil {
		h.writeErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, env)
}

func (h *Handlers) videoEmbed(w http.ResponseWriter, r *http.Request) {
	if h.video == nil {
		writeJSON(w, http.StatusNotFound, errBody("video plugin not enabled"))
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errBody("missing id"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"provider": h.video.Name(),
		"embedUrl": h.video.EmbedURL(id),
	})
}

// videoResolve returns the embed URL plus best-effort public metadata (title,
// thumbnail, duration) for the video-heavy authoring experience. If metadata
// resolution fails (private video / provider down) it still returns the embed
// URL so the editor degrades gracefully.
func (h *Handlers) videoResolve(w http.ResponseWriter, r *http.Request) {
	if h.video == nil {
		writeJSON(w, http.StatusNotFound, errBody("video plugin not enabled"))
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errBody("missing id"))
		return
	}
	resp := map[string]any{"provider": h.video.Name(), "embedUrl": h.video.EmbedURL(id)}
	if meta, err := h.video.Metadata(r.Context(), id); err == nil {
		resp["meta"] = meta
	} else {
		resp["metaAvailable"] = false
		if h.log != nil {
			h.log.Warn("video_metadata_unavailable", "id", id, "err", err)
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// schemaAll serves the full registry (doc-types + block library) so the editor
// can render nav, forms and the block palette.
func (h *Handlers) schemaAll(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	enabled, err := h.enabledTypes(r, tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	all := schema.FromContext(r.Context()).DocTypes()
	docTypes := make([]schema.DocType, 0, len(all))
	for _, dt := range all {
		if settings.Enabled(enabled, dt.Type) {
			docTypes = append(docTypes, dt)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"docTypes": docTypes,
		"blocks":   schema.FromContext(r.Context()).Blocks(),
	})
}

// enabledTypes reads the tenant's content profile (nil settings store = all).
func (h *Handlers) enabledTypes(r *http.Request, tid uuid.UUID) ([]string, error) {
	if h.settings == nil {
		return nil, nil
	}
	return h.settings.EnabledTypes(r.Context(), tid)
}

// getSettings returns the tenant's content profile plus the full type list so
// the editor can render enable/disable toggles (disabled types are absent from
// /schema, so the settings surface needs the registry's complete set).
func (h *Handlers) getSettings(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	enabled, err := h.enabledTypes(r, tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	if enabled == nil {
		enabled = []string{} // JSON contract: always an array, never null
	}
	all := schema.FromContext(r.Context()).DocTypes()
	allTypes := make([]string, 0, len(all))
	for _, dt := range all {
		allTypes = append(allTypes, dt.Type)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabledTypes": enabled,  // empty = all enabled
		"allTypes":     allTypes, // full registry, for the toggle UI
	})
}

// putSettings replaces the tenant's enabled doc-type set. Empty list = enable
// everything. Unknown type names are rejected (registry is the source of truth).
func (h *Handlers) putSettings(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	if h.settings == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("settings store not configured"))
		return
	}
	var in struct {
		EnabledTypes []string `json:"enabledTypes"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	for _, t := range in.EnabledTypes {
		if _, ok := schema.FromContext(r.Context()).DocType(t); !ok {
			writeJSON(w, http.StatusBadRequest, errBody("unknown doc-type: "+t))
			return
		}
	}
	if err := h.settings.SetEnabledTypes(r.Context(), tid, in.EnabledTypes); err != nil {
		h.writeErr(w, err)
		return
	}
	h.getSettings(w, r)
}

func (h *Handlers) schemaOne(w http.ResponseWriter, r *http.Request) {
	dt, ok := schema.FromContext(r.Context()).DocType(r.PathValue("type"))
	if !ok {
		writeJSON(w, http.StatusNotFound, errBody("unknown doc-type"))
		return
	}
	writeJSON(w, http.StatusOK, dt)
}

// normalizeBody is a body as it is stored (schema.NormalizeDocument).
func (h *Handlers) normalizeBody(w http.ResponseWriter, r *http.Request, docType string, body json.RawMessage) (json.RawMessage, bool) {
	out, err := schema.NormalizeDocument(schema.FromContext(r.Context()), docType, body)
	if err != nil {
		writeBodyErr(w, err)
		return nil, false
	}
	return out, true
}

// validateBody checks a document body against its doc-type schema.
func (h *Handlers) validateBody(w http.ResponseWriter, r *http.Request, docType string, body []byte) bool {
	if err := schema.ValidateDocument(schema.FromContext(r.Context()), docType, body); err != nil {
		writeBodyErr(w, err)
		return false
	}
	return true
}

// writeBodyErr answers for a body that does not fit its type: 400, or 422 when
// a rich text is not Portable Text, which a client from before 5.0 sends.
func writeBodyErr(w http.ResponseWriter, err error) {
	if schema.IsRichText(err) {
		writeInvalidValue(w, err)
		return
	}
	writeJSON(w, http.StatusBadRequest, errBody(err.Error()))
}

func writeInvalidValue(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"code": "invalid_value", "error": err.Error()})
}

// tenant resolves the authoritative tenant from the verified actor. Missing or
// malformed tenant → 403 (the actor is set by the auth middleware; a request
// without a tenant claim may not touch tenant-scoped content).
func (h *Handlers) tenant(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok || !actor.HasTenant() {
		writeJSON(w, http.StatusForbidden, errBody("no tenant in context"))
		return uuid.Nil, false
	}
	tid, err := uuid.Parse(actor.Tenant)
	if err != nil {
		writeJSON(w, http.StatusForbidden, errBody("invalid tenant"))
		return uuid.Nil, false
	}
	return tid, true
}

func (h *Handlers) listDocuments(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	f := content.ListFilter{
		Type:   r.URL.Query().Get("type"),
		Status: r.URL.Query().Get("status"),
		Tags:   r.URL.Query()["tag"],
	}
	// ?deleted=only lists the bin, ?deleted=include lists both. Anything else
	// — including a typo — lists only live documents, because the failure
	// direction that matters is never showing deleted content by accident.
	switch r.URL.Query().Get("deleted") {
	case "only":
		f.Deleted = content.DeletedOnly
	case "include":
		f.Deleted = content.DeletedInclude
	}
	docs, err := h.store.List(r.Context(), tid, f)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"documents": docs})
}

func (h *Handlers) getDocument(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid id"))
		return
	}
	d, err := h.store.Get(r.Context(), tid, id)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (h *Handlers) getPublished(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	d, err := h.store.GetPublished(r.Context(), tid, r.PathValue("type"), r.PathValue("slug"))
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (h *Handlers) createDocument(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	var in content.CreateInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Type == "" {
		d, err := h.documentSettings(r, tid)
		if err != nil {
			h.writeErr(w, err)
			return
		}
		in.Type = d.DefaultType
	}
	// Content profile: creating a disabled doc-type is rejected (existing docs
	// of a later-disabled type stay readable/editable — no data loss).
	enabled, err := h.enabledTypes(r, tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	if !settings.Enabled(enabled, in.Type) {
		writeJSON(w, http.StatusForbidden, errBody("doc-type disabled for this tenant: "+in.Type))
		return
	}
	// A singleton type has one document at a fixed slug. The slug is set here,
	// so the store's unique (tenant, dataset, type, slug) rule is what refuses a
	// second document, also when two creates race.
	dt, known := schema.FromContext(r.Context()).DocType(in.Type)
	singleton := known && dt.Singleton
	if singleton {
		if in.Slug != "" && in.Slug != dt.Slug {
			writeJSON(w, http.StatusBadRequest, errBody("singleton type "+in.Type+" has the fixed slug "+dt.Slug))
			return
		}
		if in.FolderID != nil {
			writeNotInFolder(w)
			return
		}
		in.Slug = dt.Slug
		if in.Title == "" {
			in.Title = in.Type
		}
	}
	if !singleton && h.slugRefused(w, r, tid, in.Slug, "") {
		return
	}
	body := in.Body
	if len(body) == 0 {
		body = []byte("{}")
	}
	body = schema.ApplyDefaults(schema.FromContext(r.Context()), in.Type, body)
	if !h.validateBody(w, r, in.Type, body) {
		return
	}
	if body, ok = h.normalizeBody(w, r, in.Type, body); !ok {
		return
	}
	if h.altRefused(w, r, tid, in.Type, json.RawMessage(`{}`), body) {
		return
	}
	in.Body = body
	var d content.Document
	if in.Slug == "" && !singleton {
		// The editor's "New document" asks for a title only: the slug comes
		// from it and is made unique (US-R111).
		d, err = h.createUnique(r, tid, in, content.Slugify(in.Title))
	} else {
		d, err = h.store.Create(r.Context(), tid, in)
	}
	if singleton && errors.Is(err, content.ErrSlugConflict) {
		writeJSON(w, http.StatusConflict, errBody("singleton type "+in.Type+" already has its document; update that one"))
		return
	}
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

// getSingleton returns the one document of a singleton type whatever its
// status. 404 when the type is not a singleton or its document does not exist
// yet (or is in the bin).
func (h *Handlers) getSingleton(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	dt, known := schema.FromContext(r.Context()).DocType(r.PathValue("type"))
	if !known || !dt.Singleton {
		writeJSON(w, http.StatusNotFound, errBody("not a singleton type"))
		return
	}
	d, err := h.store.GetBySlug(r.Context(), tid, dt.Type, dt.Slug)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (h *Handlers) updateDocument(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid id"))
		return
	}
	var in content.UpdateInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := in.Validate(); err != nil {
		h.writeErr(w, err)
		return
	}
	if !h.checkDocumentTags(w, r, tid, in.Tags) {
		return
	}
	h.applyUpdate(w, r, tid, id, in.IfVersion, func(existing content.Document) (content.UpdateInput, bool) {
		next := in
		// A document cannot be moved INTO a singleton type: its slug would not be
		// the fixed one, and the type could end up with two documents.
		if in.Type != nil && *in.Type != existing.Type {
			if dt, known := schema.FromContext(r.Context()).DocType(*in.Type); known && dt.Singleton {
				writeJSON(w, http.StatusBadRequest, errBody("cannot change a document's type to the singleton type "+*in.Type))
				return next, false
			}
		}
		if in.Body == nil {
			return next, true
		}
		// A replaced body must satisfy the document's doc-type schema.
		kept := schema.KeepRemoved(schema.FromContext(r.Context()), existing.Type, existing.Body, *in.Body)
		var ok bool
		next.Body, ok = h.checkedBody(w, r, tid, existing, kept)
		return next, ok
	})
}

func (h *Handlers) deleteDocument(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid id"))
		return
	}
	// An Editor may bin a draft; a document visitors see takes a Publisher.
	del := h.store.SoftDelete
	if !isPublisher(r) {
		del = h.store.SoftDeleteDraft
	}
	// The deleted document is returned, not an empty 204: the editor needs
	// `deletedAt` to show "in the bin since …" and to offer the undo without a
	// second round trip.
	d, err := del(r.Context(), tid, id)
	if errors.Is(err, content.ErrPublished) {
		writeJSON(w, http.StatusForbidden, errBody("requires role publisher to delete a published document"))
		return
	}
	if err != nil {
		h.writeErr(w, err)
		return
	}
	h.auditEvent(r, "document.deleted", d.ID)
	writeJSON(w, http.StatusOK, d)
}

// purgeDocument deletes a document in the bin for good (US-R125). Visitors
// were told when it left the site, so no webhook event is sent.
func (h *Handlers) purgeDocument(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	id, ok := docID(w, r)
	if !ok {
		return
	}
	if err := h.store.Purge(r.Context(), tid, id); err != nil {
		h.writeErr(w, err)
		return
	}
	h.auditEvent(r, "document.purged", id)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) restoreDocument(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	id, ok := docID(w, r)
	if !ok {
		return
	}
	var in struct {
		// Slug is the slug to come back with, when its own is taken.
		Slug string `json:"slug"`
	}
	if !decodeOptional(w, r, &in) {
		return
	}
	d, err := h.store.Get(r.Context(), tid, id)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	dt, _ := schema.FromContext(r.Context()).DocType(d.Type)
	if dt.Singleton && in.Slug != "" && in.Slug != dt.Slug {
		writeJSON(w, http.StatusBadRequest, errBody("singleton type "+d.Type+" has the fixed slug "+dt.Slug))
		return
	}
	if h.slugRefused(w, r, tid, in.Slug, d.Slug) {
		return
	}
	d, err = h.store.Restore(r.Context(), tid, id, in.Slug)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	h.auditEvent(r, "document.restored", d.ID)
	writeJSON(w, http.StatusOK, d)
}

// writeErr maps domain errors to HTTP status codes.
func (h *Handlers) writeErr(w http.ResponseWriter, err error) {
	if writeReviewErr(w, err) {
		return
	}
	switch {
	case errors.Is(err, content.ErrNotFound):
		writeJSON(w, http.StatusNotFound, errBody("not found"))
	case errors.Is(err, content.ErrSlugConflict):
		writeJSON(w, http.StatusConflict, errBody("slug already exists"))
	// 🔴 409, NOT 404. "Deleted" and "never existed" are different worlds for
	// the person reading the message: one of them means "press undo".
	case errors.Is(err, content.ErrDeleted):
		writeJSON(w, http.StatusConflict, errBody("document is deleted; restore it first"))
	case errors.Is(err, content.ErrNotDeleted):
		writeJSON(w, http.StatusConflict, errBody("document is not deleted"))
	case errors.Is(err, content.ErrPublished):
		writeJSON(w, http.StatusForbidden, errBody("requires role publisher to change a published document; save a draft with PUT /api/v1/documents/{id}/draft"))
	case errors.Is(err, content.ErrVersionConflict):
		writeJSON(w, http.StatusConflict, errBody("document changed since that version; read it again"))
	case errors.Is(err, content.ErrModelChanged):
		writeJSON(w, http.StatusConflict, map[string]any{"code": "model_changed", "error": "the fields of this document were just changed; read them again and save again"})
	case errors.Is(err, content.ErrUnknownTag):
		writeJSON(w, http.StatusUnprocessableEntity, errBody(err.Error()))
	case errors.Is(err, content.ErrInvalidTag):
		writeJSON(w, http.StatusUnprocessableEntity, errBody("invalid tag: lowercase a-z, 0-9, '-' and '_' (1-63 chars)"))
	case errors.Is(err, content.ErrInvalidSlug):
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "invalid_slug", "error": "A slug can only have lowercase letters, digits, underscores and single hyphens, and folders with a slash after each, at most 200 characters"})
	case errors.Is(err, content.ErrInvalid):
		writeJSON(w, http.StatusBadRequest, errBody("invalid input"))
	default:
		if h.log != nil {
			h.log.Error("content_store_error", "err", err)
		}
		writeJSON(w, http.StatusInternalServerError, errBody("internal error"))
	}
}

// maxJSONBytes caps a JSON request, and with it a document's body.
const maxJSONBytes = 1 << 20

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBytes))
	dec.DisallowUnknownFields()
	err := dec.Decode(dst)
	if tooLarge := new(http.MaxBytesError); errors.As(err, &tooLarge) {
		writeJSON(w, http.StatusRequestEntityTooLarge, errBody("the request is larger than 1 MiB"))
		return false
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid JSON body"))
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func errBody(msg string) map[string]string { return map[string]string{"error": msg} }

// codedErr is an error a client tells from others by its code.
func codedErr(code, msg string) map[string]string {
	return map[string]string{"code": code, "error": msg}
}
