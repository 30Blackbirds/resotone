package activitytest

import (
	"slices"
	"testing"

	"github.com/30blackbirds/resotone/internal/activity"
)

// Writes is what a route writes in Activity (US-R341).
type Writes struct {
	Actions []string
	// Why is why it writes nothing.
	Why string
	// OnPostgres is set for a route that needs Postgres: its case is in the
	// integration tests of internal/orgs, and every other one's in internal/app.
	OnPostgres bool
}

func actions(list ...interface{ Name() string }) Writes {
	var w Writes
	for _, a := range list {
		w.Actions = append(w.Actions, a.Name())
	}
	return w
}

func onPostgres(list ...interface{ Name() string }) Writes {
	w := actions(list...)
	w.OnPostgres = true
	return w
}

const (
	storesNothing = "stores nothing"
	aboutOneself  = "a person's own account, which belongs to no project and no organisation"
)

// Routes is every route that can change something, with the actions it may
// write, or why it writes none. A route with several writes what it changed.
var Routes = map[string]Writes{
	// Pages.
	"POST /api/v1/documents":                                 actions(activity.DocumentCreated),
	"PUT /api/v1/documents/{id}":                             actions(activity.DocumentDraftSaved, activity.DocumentPublished, activity.DocumentTagsChanged),
	"PATCH /api/v1/documents/{id}":                           actions(activity.DocumentDraftSaved, activity.DocumentPublished, activity.DocumentTagsChanged),
	"PUT /api/v1/documents/{id}/draft":                       actions(activity.DocumentDraftSaved, activity.DocumentSlugChanged, activity.DocumentMoved),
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
	"POST /api/v1/problems":                                  {Why: storesNothing},
	"POST /api/v1/preview-token":                             {Why: storesNothing},
	"POST /api/v1/preview/envelope":                          {Why: storesNothing},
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
	"PUT /api/v1/components/{id}":                              actions(activity.ComponentUpdated, activity.FieldAdded, activity.FieldRenamedTo, activity.FieldTypeChanged),
	"PATCH /api/v1/components/{id}":                            actions(activity.ComponentRenamed),
	"DELETE /api/v1/components/{id}":                           actions(activity.ComponentDeleted),
	"POST /api/v1/components/{id}/fields":                      actions(activity.FieldAdded),
	"DELETE /api/v1/components/{id}/fields/{field}":            actions(activity.FieldDeleted),
	"POST /api/v1/components/{id}/fields/{field}/restore":      actions(activity.FieldRestored),
	"POST /api/v1/components/{id}/fields/{field}/type-preview": {Why: storesNothing},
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
	"GET /api/v1/activity.csv":                                    actions(activity.ActivityExported),
	"POST /api/v1/exports":                                        onPostgres(activity.ProjectExported),
	"POST /api/v1/api-keys":                                       actions(activity.APIKeyCreated),
	"DELETE /api/v1/api-keys/{id}":                                actions(activity.APIKeyRevoked),
	"PATCH /api/v1/getting-started":                               {Why: "a mark in the guide, not a change to the project"},
	"PUT /api/v1/getting-started/dismissed":                       {Why: "hides the guide for one person"},
	// Webhooks.
	"POST /api/v1/webhooks":             actions(activity.WebhookCreated),
	"PUT /api/v1/webhooks/{id}":         actions(activity.WebhookUpdated, activity.WebhookSecretRenewed),
	"DELETE /api/v1/webhooks/{id}":      actions(activity.WebhookDeleted),
	"POST /api/v1/webhooks/{id}/secret": actions(activity.WebhookSecretRenewed),
	"POST /api/v1/webhooks/{id}/run":    actions(activity.WebhookRun),
	"POST /api/v1/webhooks/{id}/retry":  actions(activity.WebhookRetried),
	"POST /api/v1/webhooks/{id}/test":   {Why: "a test call, which changes nothing and starts no build"},
	// People in a project.
	"PUT /api/v1/users/{id}/role":                            onPostgres(activity.MemberAdded, activity.MemberRoleChanged),
	"POST /api/v1/users/{id}/disable":                        onPostgres(activity.MemberDisabled),
	"POST /api/v1/users/{id}/enable":                         onPostgres(activity.MemberEnabled),
	"DELETE /api/v1/users/{id}":                              onPostgres(activity.MemberRemoved, activity.MemberLeft),
	"POST /api/v1/invitations":                               onPostgres(activity.MemberInvited, activity.InvitationCreated),
	"DELETE /api/v1/invitations/{id}":                        onPostgres(activity.InvitationRevoked),
	"PUT /api/v1/projects/{projectId}/members/{personId}":    onPostgres(activity.MemberAdded, activity.MemberRoleChanged),
	"DELETE /api/v1/projects/{projectId}/members/{personId}": onPostgres(activity.MemberRemoved),
	"DELETE /api/v1/projects/{projectId}/members/me":         onPostgres(activity.MemberLeft),
	// Organisations.
	"POST /api/v1/organisations":                                    onPostgres(activity.OrganisationCreated),
	"PATCH /api/v1/organisations/{orgId}":                           onPostgres(activity.OrganisationRenamed, activity.OrganisationSlugChanged),
	"DELETE /api/v1/organisations/{orgId}":                          onPostgres(activity.OrganisationDeleted),
	"POST /api/v1/organisations/{orgId}/restore":                    onPostgres(activity.OrganisationRestored),
	"POST /api/v1/organisations/{orgId}/members":                    onPostgres(activity.OrgMemberAdded),
	"PUT /api/v1/organisations/{orgId}/members/{personId}":          onPostgres(activity.OrgMemberRoleChanged),
	"DELETE /api/v1/organisations/{orgId}/members/{personId}":       onPostgres(activity.OrgMemberRemoved, activity.OrgMemberLeft, activity.MemberRemoved, activity.MemberLeft),
	"POST /api/v1/organisations/{orgId}/members/{personId}/disable": onPostgres(activity.OrgMemberDisabled),
	"POST /api/v1/organisations/{orgId}/members/{personId}/enable":  onPostgres(activity.OrgMemberEnabled),
	"POST /api/v1/organisations/{orgId}/invitations":                onPostgres(activity.InvitationCreated, activity.InvitationRenewed, activity.MemberInvited),
	"DELETE /api/v1/organisations/{orgId}/invitations/{invId}":      onPostgres(activity.InvitationRevoked),
	"POST /api/v1/invitation-links/{token}/accept":                  onPostgres(activity.InvitationAccepted, activity.OrgMemberAdded, activity.MemberAdded, activity.OrgMemberRoleChanged, activity.MemberRoleChanged),
	"POST /api/v1/me/invitations/{id}/accept":                       onPostgres(activity.InvitationAccepted, activity.OrgMemberAdded, activity.MemberAdded, activity.OrgMemberRoleChanged, activity.MemberRoleChanged),
	"POST /api/v1/me/invitations/{id}/decline":                      onPostgres(activity.InvitationDeclined),
	"POST /api/v1/invitation-links/{token}/decline":                 onPostgres(activity.InvitationDeclined),
	"GET /api/v1/me": onPostgres(activity.InvitationAccepted, activity.OrgMemberAdded, activity.MemberAdded),
	"POST /api/v1/organisations/{orgId}/projects":  onPostgres(activity.ProjectCreated),
	"PATCH /api/v1/projects/{projectId}":           onPostgres(activity.ProjectUpdated, activity.ProjectRenamed),
	"DELETE /api/v1/projects/{projectId}":          onPostgres(activity.ProjectDeleted),
	"POST /api/v1/projects/{projectId}/restore":    onPostgres(activity.ProjectRestored),
	"POST /api/v1/projects/{projectId}/move":       onPostgres(activity.ProjectMoved),
	"POST /api/v1/projects/{projectId}/duplicates": onPostgres(activity.ProjectDuplicated, activity.ProjectCreated),
	// The person.
	"PATCH /api/v1/me":                       {Why: aboutOneself},
	"PATCH /api/v1/me/account":               {Why: aboutOneself},
	"POST /api/v1/me/account/app":            {Why: aboutOneself},
	"POST /api/v1/me/account/app/confirm":    {Why: aboutOneself},
	"POST /api/v1/me/account/app/remove":     {Why: aboutOneself},
	"POST /api/v1/me/account/recovery-codes": {Why: aboutOneself},
	"POST /api/v1/me/account/second-step":    {Why: aboutOneself},
	"POST /api/v1/auth/sign-out":             {Why: aboutOneself},
	"POST /api/v1/auth/accounts":             {Why: aboutOneself},
	"POST /api/v1/auth/confirm":              {Why: aboutOneself},
	"POST /api/v1/auth/confirm/resend":       {Why: aboutOneself},
	"POST /api/v1/auth/email/confirm":        {Why: aboutOneself},
	"POST /api/v1/auth/sign-in":              {Why: aboutOneself},
	"POST /api/v1/auth/second-step":          {Why: aboutOneself},
	"POST /api/v1/auth/email-link":           {Why: aboutOneself},
	"POST /api/v1/auth/email-link/redeem":    {Why: aboutOneself},
	"POST /api/v1/auth/password/forgot":      {Why: aboutOneself},
	"POST /api/v1/auth/password/reset":       {Why: aboutOneself},
}

// NotFromARoute are the actions that only the server itself writes, and what
// makes it. The planned publish and the operator's commands write actions a
// route writes too.
var NotFromARoute = map[string]string{
	activity.WebhookFailed.Name(): "the last try of a webhook",
	activity.ProjectPurged.Name(): "the retention of the bin, and the operator's command",
}

// Covered fails the test unless every route that writes, on Postgres or not, has
// cases that together wrote each of its actions and no other. written has the
// actions the cases of each route wrote.
func Covered(t *testing.T, onPostgres bool, written map[string][]string) {
	t.Helper()
	for route, w := range Routes {
		got, tested := written[route]
		if want := len(w.Actions) > 0 && w.OnPostgres == onPostgres; tested != want {
			t.Errorf("%s: has a case here = %v, want %v", route, tested, want)
			continue
		}
		for _, a := range w.Actions {
			if tested && !slices.Contains(got, a) {
				t.Errorf("%s: no case writes %s", route, a)
			}
		}
		for _, a := range got {
			if !slices.Contains(w.Actions, a) {
				t.Errorf("%s wrote %s, which is not among its actions in Routes", route, a)
			}
		}
	}
	for route := range written {
		if _, ok := Routes[route]; !ok {
			t.Errorf("%s has a case and is not in Routes", route)
		}
	}
}
