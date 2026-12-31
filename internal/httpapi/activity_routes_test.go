package httpapi

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/tags"
)

// writes is what a route writes in Activity (US-R341).
type writes struct {
	actions []string
	// why is why it writes nothing.
	why string
}

func actions(list ...interface{ Name() string }) writes {
	var w writes
	for _, a := range list {
		w.actions = append(w.actions, a.Name())
	}
	return w
}

const (
	storesNothing = "stores nothing"
	aboutOneself  = "a person's own account, which belongs to no project and no organisation"
)

// writingRoutes is every route that can change something, with the actions it may
// write, or why it writes none. A route with several writes what it changed.
var writingRoutes = map[string]writes{
	// Pages.
	"POST /api/v1/documents":                                 actions(activity.DocumentCreated),
	"PUT /api/v1/documents/{id}":                             actions(activity.DocumentDraftSaved, activity.DocumentPublished, activity.DocumentSlugChanged, activity.DocumentTagsChanged, activity.DocumentMoved),
	"PATCH /api/v1/documents/{id}":                           actions(activity.DocumentDraftSaved, activity.DocumentPublished, activity.DocumentSlugChanged, activity.DocumentTagsChanged, activity.DocumentMoved),
	"PUT /api/v1/documents/{id}/draft":                       actions(activity.DocumentDraftSaved),
	"POST /api/v1/documents/{id}/rename":                     actions(activity.DocumentRenamed),
	"POST /api/v1/documents/{id}/publish":                    actions(activity.DocumentPublished),
	"POST /api/v1/documents/{id}/unpublish":                  actions(activity.DocumentUnpublished),
	"POST /api/v1/documents/{id}/discard":                    actions(activity.DocumentChangesDiscarded),
	"POST /api/v1/documents/{id}/duplicate":                  actions(activity.DocumentDuplicated),
	"POST /api/v1/documents/{id}/versions/{version}/restore": actions(activity.DocumentVersionRestored),
	"POST /api/v1/documents/{id}/schedule":                   actions(activity.DocumentScheduled),
	"DELETE /api/v1/documents/{id}/schedule":                 actions(activity.DocumentScheduleCancelled),
	"DELETE /api/v1/documents/{id}":                          actions(activity.DocumentDeleted),
	"POST /api/v1/documents/{id}/restore":                    actions(activity.DocumentRestored),
	"DELETE /api/v1/documents/{id}/permanent":                actions(activity.DocumentPurged),
	"POST /api/v1/documents/{id}/review":                     actions(activity.ReviewSent),
	"POST /api/v1/documents/{id}/review/approve":             actions(activity.ReviewApproved),
	"POST /api/v1/documents/{id}/review/send-back":           actions(activity.ReviewSentBack),
	"POST /api/v1/document-folders":                          actions(activity.FolderCreated),
	"PATCH /api/v1/document-folders/{id}":                    actions(activity.FolderRenamed),
	"DELETE /api/v1/document-folders/{id}":                   actions(activity.FolderDeleted),
	"POST /api/v1/problems":                                  {why: storesNothing},
	"POST /api/v1/preview-token":                             {why: storesNothing},
	"POST /api/v1/preview/envelope":                          {why: storesNothing},
	// Comments.
	"POST /api/v1/documents/{id}/comments":      actions(activity.CommentCreated),
	"POST /api/v1/comments/{commentId}/replies": actions(activity.CommentReplied),
	"PATCH /api/v1/comments/{commentId}":        actions(activity.CommentEdited),
	"DELETE /api/v1/comments/{commentId}":       actions(activity.CommentDeleted),
	"POST /api/v1/comments/{commentId}/resolve": actions(activity.CommentResolved),
	"POST /api/v1/comments/{commentId}/reopen":  actions(activity.CommentReopened),
	// Media.
	"POST /api/v1/assets":                  actions(activity.MediaUploaded),
	"PATCH /api/v1/assets/{id}":            actions(activity.MediaUpdated, activity.MediaMoved),
	"PUT /api/v1/assets/{id}/content":      actions(activity.MediaReplaced),
	"DELETE /api/v1/assets/{id}":           actions(activity.MediaDeleted),
	"POST /api/v1/assets/{id}/restore":     actions(activity.MediaRestored),
	"DELETE /api/v1/assets/{id}/permanent": actions(activity.MediaPurged),
	"POST /api/v1/asset-folders":           actions(activity.MediaFolderCreated),
	"PATCH /api/v1/asset-folders/{id}":     actions(activity.MediaFolderRenamed),
	"DELETE /api/v1/asset-folders/{id}":    actions(activity.MediaFolderDeleted),
	// Components, lists and tags.
	"POST /api/v1/components":                                  actions(activity.ComponentCreated),
	"PUT /api/v1/components/{id}":                              actions(activity.ComponentUpdated, activity.FieldAdded, activity.FieldUpdated, activity.FieldRenamedTo, activity.FieldTypeChanged, activity.FieldReordered, activity.FieldDeleted),
	"PATCH /api/v1/components/{id}":                            actions(activity.ComponentRenamed, activity.ComponentKindChanged),
	"DELETE /api/v1/components/{id}":                           actions(activity.ComponentDeleted),
	"POST /api/v1/components/{id}/fields":                      actions(activity.FieldAdded),
	"DELETE /api/v1/components/{id}/fields/{field}":            actions(activity.FieldDeleted),
	"POST /api/v1/components/{id}/fields/{field}/restore":      actions(activity.FieldRestored),
	"POST /api/v1/components/{id}/fields/{field}/type-preview": {why: storesNothing},
	"POST /api/v1/lists":                                       actions(activity.ListCreated),
	"PATCH /api/v1/lists/{list}":                               actions(activity.ListRenamed),
	"DELETE /api/v1/lists/{list}":                              actions(activity.ListDeleted),
	"POST /api/v1/lists/{list}/entries":                        actions(activity.ListEntriesAdded),
	"PATCH /api/v1/lists/{list}/entries/{value}":               actions(activity.ListEntryUpdated),
	"POST /api/v1/lists/{list}/entries/{value}/move":           actions(activity.ListEntryMoved),
	"DELETE /api/v1/lists/{list}/entries/{value}":              actions(activity.ListEntryDeleted),
	"POST /api/v1/lists/{list}/import":                         actions(activity.ListImported),
	"POST /api/v1/tags":                                        actions(activity.TagCreated),
	"PATCH /api/v1/tags/{tag}":                                 actions(activity.TagRenamed),
	"DELETE /api/v1/tags/{tag}":                                actions(activity.TagDeleted),
	// Settings, global settings and keys.
	"POST /api/v1/globals":                                        actions(activity.GlobalNavigationCreated),
	"PATCH /api/v1/globals/{component}":                           actions(activity.GlobalRenamed, activity.GlobalNavigationRenamed),
	"DELETE /api/v1/globals/{component}":                          actions(activity.GlobalNavigationRemoved),
	"PUT /api/v1/globals/{component}/draft":                       actions(activity.GlobalDraftSaved),
	"POST /api/v1/globals/{component}/publish":                    actions(activity.GlobalPublished),
	"POST /api/v1/globals/{component}/discard":                    actions(activity.GlobalChangesDiscarded),
	"POST /api/v1/globals/{component}/versions/{version}/restore": actions(activity.GlobalVersionRestored),
	"PUT /api/v1/settings":                                        actions(activity.ProjectUpdated),
	"PUT /api/v1/settings/home":                                   actions(activity.ProjectUpdated),
	"PUT /api/v1/settings/documents":                              actions(activity.ProjectUpdated),
	"PUT /api/v1/settings/time-zone":                              actions(activity.ProjectUpdated),
	"PUT /api/v1/settings/locales":                                actions(activity.ProjectLanguagesChanged),
	"PUT /api/v1/settings/languages":                              actions(activity.ProjectLanguagesChanged),
	"PUT /api/v1/settings/media":                                  actions(activity.ProjectMediaRulesChanged),
	"PUT /api/v1/settings/preview":                                actions(activity.ProjectPreviewAddressesSet),
	"PUT /api/v1/settings/preview-addresses":                      actions(activity.ProjectPreviewAddressesSet),
	"PUT /api/v1/settings/approval":                               actions(activity.ProjectApprovalRequiredSet),
	"POST /api/v1/exports":                                        actions(activity.ProjectExported),
	"POST /api/v1/api-keys":                                       actions(activity.APIKeyCreated),
	"DELETE /api/v1/api-keys/{id}":                                actions(activity.APIKeyRevoked),
	"PATCH /api/v1/getting-started":                               {why: "a mark in the guide, not a change to the project"},
	"PUT /api/v1/getting-started/dismissed":                       {why: "hides the guide for one person"},
	// Webhooks.
	"POST /api/v1/webhooks":             actions(activity.WebhookCreated),
	"PUT /api/v1/webhooks/{id}":         actions(activity.WebhookUpdated),
	"DELETE /api/v1/webhooks/{id}":      actions(activity.WebhookDeleted),
	"POST /api/v1/webhooks/{id}/secret": actions(activity.WebhookSecretRenewed),
	"POST /api/v1/webhooks/{id}/run":    actions(activity.WebhookRun),
	"POST /api/v1/webhooks/{id}/retry":  actions(activity.WebhookRetried),
	"POST /api/v1/webhooks/{id}/test":   {why: "a test call, which changes nothing and starts no build"},
	// People in a project.
	"PUT /api/v1/users/{id}/role":                            actions(activity.MemberAdded, activity.MemberRoleChanged),
	"POST /api/v1/users/{id}/disable":                        actions(activity.MemberDisabled),
	"POST /api/v1/users/{id}/enable":                         actions(activity.MemberEnabled),
	"DELETE /api/v1/users/{id}":                              actions(activity.MemberRemoved),
	"POST /api/v1/invitations":                               actions(activity.MemberInvited, activity.InvitationCreated),
	"DELETE /api/v1/invitations/{id}":                        actions(activity.InvitationRevoked),
	"PUT /api/v1/projects/{projectId}/members/{personId}":    actions(activity.MemberAdded, activity.MemberRoleChanged),
	"DELETE /api/v1/projects/{projectId}/members/{personId}": actions(activity.MemberRemoved),
	"DELETE /api/v1/projects/{projectId}/members/me":         actions(activity.MemberLeft),
	// Organisations.
	"POST /api/v1/organisations":                                    actions(activity.OrganisationCreated),
	"PATCH /api/v1/organisations/{orgId}":                           actions(activity.OrganisationRenamed, activity.OrganisationSlugChanged),
	"DELETE /api/v1/organisations/{orgId}":                          actions(activity.OrganisationDeleted),
	"POST /api/v1/organisations/{orgId}/restore":                    actions(activity.OrganisationRestored),
	"POST /api/v1/organisations/{orgId}/members":                    actions(activity.OrgMemberAdded),
	"PUT /api/v1/organisations/{orgId}/members/{personId}":          actions(activity.OrgMemberRoleChanged),
	"DELETE /api/v1/organisations/{orgId}/members/{personId}":       actions(activity.OrgMemberRemoved, activity.OrgMemberLeft, activity.MemberRemoved),
	"POST /api/v1/organisations/{orgId}/members/{personId}/disable": actions(activity.OrgMemberDisabled),
	"POST /api/v1/organisations/{orgId}/members/{personId}/enable":  actions(activity.OrgMemberEnabled),
	"POST /api/v1/organisations/{orgId}/invitations":                actions(activity.InvitationCreated, activity.InvitationRenewed, activity.MemberInvited),
	"DELETE /api/v1/organisations/{orgId}/invitations/{invId}":      actions(activity.InvitationRevoked),
	"POST /api/v1/invitation-links/{token}/accept":                  actions(activity.InvitationAccepted, activity.OrgMemberAdded, activity.MemberAdded),
	"POST /api/v1/me/invitations/{id}/accept":                       actions(activity.InvitationAccepted, activity.OrgMemberAdded, activity.MemberAdded),
	"POST /api/v1/me/invitations/{id}/decline":                      actions(activity.InvitationDeclined),
	"POST /api/v1/invitation-links/{token}/decline":                 actions(activity.InvitationDeclined),
	"GET /api/v1/me": actions(activity.InvitationAccepted, activity.OrgMemberAdded, activity.MemberAdded),
	"POST /api/v1/organisations/{orgId}/projects":  actions(activity.ProjectCreated),
	"PATCH /api/v1/projects/{projectId}":           actions(activity.ProjectUpdated, activity.ProjectRenamed),
	"DELETE /api/v1/projects/{projectId}":          actions(activity.ProjectDeleted),
	"POST /api/v1/projects/{projectId}/restore":    actions(activity.ProjectRestored),
	"POST /api/v1/projects/{projectId}/move":       actions(activity.ProjectMoved),
	"POST /api/v1/projects/{projectId}/duplicates": actions(activity.ProjectDuplicated, activity.ProjectCreated),
	// The person.
	"PATCH /api/v1/me":                       {why: aboutOneself},
	"PATCH /api/v1/me/account":               {why: aboutOneself},
	"POST /api/v1/me/account/app":            {why: aboutOneself},
	"POST /api/v1/me/account/app/confirm":    {why: aboutOneself},
	"POST /api/v1/me/account/app/remove":     {why: aboutOneself},
	"POST /api/v1/me/account/recovery-codes": {why: aboutOneself},
	"POST /api/v1/me/account/second-step":    {why: aboutOneself},
	"POST /api/v1/auth/sign-out":             {why: aboutOneself},
	"POST /api/v1/auth/accounts":             {why: aboutOneself},
	"POST /api/v1/auth/confirm":              {why: aboutOneself},
	"POST /api/v1/auth/confirm/resend":       {why: aboutOneself},
	"POST /api/v1/auth/email/confirm":        {why: aboutOneself},
	"POST /api/v1/auth/sign-in":              {why: aboutOneself},
	"POST /api/v1/auth/second-step":          {why: aboutOneself},
	"POST /api/v1/auth/email-link":           {why: aboutOneself},
	"POST /api/v1/auth/email-link/redeem":    {why: aboutOneself},
	"POST /api/v1/auth/password/forgot":      {why: aboutOneself},
	"POST /api/v1/auth/password/reset":       {why: aboutOneself},
}

// notWired are the routes whose change writes no entry yet. A route leaves this
// list when its change does, and then needs a case in wiredRoutes.
var notWired = []string{
	"POST /api/v1/documents",
	"PUT /api/v1/documents/{id}",
	"PATCH /api/v1/documents/{id}",
	"PUT /api/v1/documents/{id}/draft",
	"POST /api/v1/documents/{id}/rename",
	"POST /api/v1/documents/{id}/publish",
	"POST /api/v1/documents/{id}/unpublish",
	"POST /api/v1/documents/{id}/discard",
	"POST /api/v1/documents/{id}/duplicate",
	"POST /api/v1/documents/{id}/versions/{version}/restore",
	"POST /api/v1/documents/{id}/schedule",
	"DELETE /api/v1/documents/{id}/schedule",
	"DELETE /api/v1/documents/{id}",
	"POST /api/v1/documents/{id}/restore",
	"DELETE /api/v1/documents/{id}/permanent",
	"POST /api/v1/documents/{id}/review",
	"POST /api/v1/documents/{id}/review/approve",
	"POST /api/v1/documents/{id}/review/send-back",
	"POST /api/v1/document-folders",
	"PATCH /api/v1/document-folders/{id}",
	"DELETE /api/v1/document-folders/{id}",
	"POST /api/v1/documents/{id}/comments",
	"POST /api/v1/comments/{commentId}/replies",
	"PATCH /api/v1/comments/{commentId}",
	"DELETE /api/v1/comments/{commentId}",
	"POST /api/v1/comments/{commentId}/resolve",
	"POST /api/v1/comments/{commentId}/reopen",
	"POST /api/v1/assets",
	"PATCH /api/v1/assets/{id}",
	"PUT /api/v1/assets/{id}/content",
	"DELETE /api/v1/assets/{id}",
	"POST /api/v1/assets/{id}/restore",
	"DELETE /api/v1/assets/{id}/permanent",
	"POST /api/v1/asset-folders",
	"PATCH /api/v1/asset-folders/{id}",
	"DELETE /api/v1/asset-folders/{id}",
	"POST /api/v1/components",
	"PUT /api/v1/components/{id}",
	"PATCH /api/v1/components/{id}",
	"DELETE /api/v1/components/{id}",
	"POST /api/v1/components/{id}/fields",
	"DELETE /api/v1/components/{id}/fields/{field}",
	"POST /api/v1/components/{id}/fields/{field}/restore",
	"POST /api/v1/lists",
	"PATCH /api/v1/lists/{list}",
	"DELETE /api/v1/lists/{list}",
	"POST /api/v1/lists/{list}/entries",
	"PATCH /api/v1/lists/{list}/entries/{value}",
	"POST /api/v1/lists/{list}/entries/{value}/move",
	"DELETE /api/v1/lists/{list}/entries/{value}",
	"POST /api/v1/lists/{list}/import",
	"POST /api/v1/globals",
	"PATCH /api/v1/globals/{component}",
	"DELETE /api/v1/globals/{component}",
	"PUT /api/v1/globals/{component}/draft",
	"POST /api/v1/globals/{component}/publish",
	"POST /api/v1/globals/{component}/discard",
	"POST /api/v1/globals/{component}/versions/{version}/restore",
	"PUT /api/v1/settings",
	"PUT /api/v1/settings/home",
	"PUT /api/v1/settings/documents",
	"PUT /api/v1/settings/time-zone",
	"PUT /api/v1/settings/locales",
	"PUT /api/v1/settings/languages",
	"PUT /api/v1/settings/media",
	"PUT /api/v1/settings/preview",
	"PUT /api/v1/settings/preview-addresses",
	"PUT /api/v1/settings/approval",
	"POST /api/v1/exports",
	"POST /api/v1/api-keys",
	"DELETE /api/v1/api-keys/{id}",
	"POST /api/v1/webhooks",
	"PUT /api/v1/webhooks/{id}",
	"DELETE /api/v1/webhooks/{id}",
	"POST /api/v1/webhooks/{id}/secret",
	"POST /api/v1/webhooks/{id}/run",
	"POST /api/v1/webhooks/{id}/retry",
	"PUT /api/v1/users/{id}/role",
	"POST /api/v1/users/{id}/disable",
	"POST /api/v1/users/{id}/enable",
	"DELETE /api/v1/users/{id}",
	"POST /api/v1/invitations",
	"DELETE /api/v1/invitations/{id}",
	"PUT /api/v1/projects/{projectId}/members/{personId}",
	"DELETE /api/v1/projects/{projectId}/members/{personId}",
	"DELETE /api/v1/projects/{projectId}/members/me",
	"POST /api/v1/organisations",
	"PATCH /api/v1/organisations/{orgId}",
	"DELETE /api/v1/organisations/{orgId}",
	"POST /api/v1/organisations/{orgId}/restore",
	"POST /api/v1/organisations/{orgId}/members",
	"PUT /api/v1/organisations/{orgId}/members/{personId}",
	"DELETE /api/v1/organisations/{orgId}/members/{personId}",
	"POST /api/v1/organisations/{orgId}/members/{personId}/disable",
	"POST /api/v1/organisations/{orgId}/members/{personId}/enable",
	"POST /api/v1/organisations/{orgId}/invitations",
	"DELETE /api/v1/organisations/{orgId}/invitations/{invId}",
	"POST /api/v1/invitation-links/{token}/accept",
	"POST /api/v1/me/invitations/{id}/accept",
	"POST /api/v1/me/invitations/{id}/decline",
	"POST /api/v1/invitation-links/{token}/decline",
	"GET /api/v1/me",
	"POST /api/v1/organisations/{orgId}/projects",
	"PATCH /api/v1/projects/{projectId}",
	"DELETE /api/v1/projects/{projectId}",
	"POST /api/v1/projects/{projectId}/restore",
	"POST /api/v1/projects/{projectId}/move",
	"POST /api/v1/projects/{projectId}/duplicates",
}

// notFromARoute are the actions that only the server itself writes, and what
// makes it. The planned publish and the operator's commands write actions a
// route writes too.
var notFromARoute = map[string]string{
	activity.WebhookFailed.Name(): "the last try of a webhook",
	activity.ProjectPurged.Name(): "the retention of the bin, and the operator's command",
}

// wiredRoutes makes the change of each route that writes its entry, once.
var wiredRoutes = map[string]struct {
	path string
	body any
	want string
}{
	"POST /api/v1/tags":         {"/api/v1/tags", tags.NewTag{Name: "new"}, activity.TagCreated.Name()},
	"PATCH /api/v1/tags/{tag}":  {"/api/v1/tags/press", map[string]string{"name": "other"}, activity.TagRenamed.Name()},
	"DELETE /api/v1/tags/{tag}": {"/api/v1/tags/press", nil, activity.TagDeleted.Name()},
}

// allRoutes is every route of the API, by pattern.
func allRoutes() []string {
	h := &Handlers{}
	var out []string
	for _, rt := range slices.Concat(h.Routes(), h.PersonRoutes(), h.SignedInRoutes(), h.PublicRoutes()) {
		out = append(out, rt.Pattern)
	}
	return out
}

// Every route that can change something says what it writes in Activity, or why
// it writes nothing: a route nobody thought about fails here, and so does one
// that is listed and gone.
func TestEveryWritingRouteSaysWhatItWritesInActivity(t *testing.T) {
	all := allRoutes()
	for _, pattern := range all {
		w, listed := writingRoutes[pattern]
		if !listed {
			if !strings.HasPrefix(pattern, "GET ") {
				t.Errorf("%s can change something: name its actions in writingRoutes, or why it writes none", pattern)
			}
			continue
		}
		if (len(w.actions) == 0) == (w.why == "") {
			t.Errorf("%s: want actions, or why there are none, and not both", pattern)
		}
		_, wired := wiredRoutes[pattern]
		if len(w.actions) == 0 && (wired || slices.Contains(notWired, pattern)) {
			t.Errorf("%s writes nothing, so there is nothing to wire", pattern)
		}
		if len(w.actions) > 0 && wired == slices.Contains(notWired, pattern) {
			t.Errorf("%s: want a case in wiredRoutes or a line in notWired, and not both", pattern)
		}
	}
	for pattern := range writingRoutes {
		if !slices.Contains(all, pattern) {
			t.Errorf("%s is in writingRoutes and is no route", pattern)
		}
	}
	for _, pattern := range notWired {
		if _, ok := writingRoutes[pattern]; !ok {
			t.Errorf("%s is in notWired and not in writingRoutes", pattern)
		}
	}
	for pattern := range wiredRoutes {
		if _, ok := writingRoutes[pattern]; !ok {
			t.Errorf("%s is in wiredRoutes and not in writingRoutes", pattern)
		}
	}
}

// Every action in the list is written by something.
func TestEveryActionHasSomethingThatWritesIt(t *testing.T) {
	written := map[string]bool{}
	for _, w := range writingRoutes {
		for _, a := range w.actions {
			written[a] = true
		}
	}
	for _, d := range activity.Actions() {
		if _, server := notFromARoute[d.Name]; written[d.Name] == server {
			t.Errorf("%s: want a route in writingRoutes or a reason in notFromARoute, and not both", d.Name)
		}
	}
}

// A wired route writes exactly one entry, by the person or the API key that
// asked, and a refused attempt writes none.
func TestWiredRoutesWriteOneEntry(t *testing.T) {
	person := uuid.New()
	project := uuid.MustParse(tenantA)
	for pattern, c := range wiredRoutes {
		for name, sender := range map[string]struct {
			actor auth.Actor
			want  activity.Actor
			n     int
		}{
			"a person":   {auth.Actor{Sub: "s", UserID: person, Role: auth.RoleAdmin}, activity.Actor{Kind: activity.ByPerson, Person: person}, 1},
			"an API key": {auth.Actor{Sub: auth.APIKeySub(uuid.New()), KeyOwner: person, Role: auth.RoleAdmin}, activity.Actor{Kind: activity.ByAPIKey, Person: person}, 1},
			"a Viewer":   {auth.Actor{Sub: "v", UserID: person, Role: auth.RoleViewer}, activity.Actor{}, 0},
		} {
			t.Run(pattern+" by "+name, func(t *testing.T) {
				sender.actor.Tenant = tenantA
				_, d := taxonomyDeps(t, auth.RoleAdmin)
				if _, err := d.Tags.Create(t.Context(), project, tags.NewTag{Name: "press"}); err != nil {
					t.Fatal(err)
				}
				log := activity.NewMemoryStore()
				d.Tags.Store.(*tags.MemoryStore).SetActivity(log)
				d.Verifier = fixedVerifier{sender.actor}
				method, _, _ := strings.Cut(pattern, " ")
				w := call(t, NewRouter(d), method, c.path, c.body)
				if ok := w.Code/100 == 2; ok != (sender.n == 1) || (!ok && w.Code != http.StatusForbidden) {
					t.Fatalf("status = %d %s", w.Code, w.Body)
				}
				got := log.Rows(project)
				if len(got) != sender.n {
					t.Fatalf("entries = %+v, want %d", got, sender.n)
				}
				if sender.n == 1 && (got[0].Action != c.want || got[0].Actor != sender.want.Kind || got[0].Person != sender.want.Person) {
					t.Errorf("entry = %+v, want %s by %+v", got[0], c.want, sender.want)
				}
			})
		}
	}
}
