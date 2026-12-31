package activity

import (
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
)

// The one list: every name is domain.action and is there once, and every action
// says what it is about. An organisation's entries are for its owners and
// admins only, and a project's never are.
func TestTheListOfActions(t *testing.T) {
	dotted := regexp.MustCompile(`^[a-z]+\.[a-z]+(_[a-z]+)*$`)
	seen := map[string]bool{}
	for _, d := range Actions() {
		if !dotted.MatchString(d.Name) || seen[d.Name] || d.TargetType == "" {
			t.Errorf("%+v: want a dotted name that is there once, and a type of target", d)
		}
		seen[d.Name] = true
		if !slices.Contains(Kinds(d.Scope), d.Kind) || (d.Scope == InOrganisation) != (d.See == OrgAdmins) {
			t.Errorf("%s: kind %s and audience %d do not fit its scope", d.Name, d.Kind, d.See)
		}
		for _, detail := range d.Details {
			if detail.Name == "" || detail.See < d.See {
				t.Errorf("%s: detail %+v needs a name, and no wider audience than its action", d.Name, detail)
			}
		}
	}
	if len(seen) == 0 {
		t.Fatal("the list is empty")
	}
}

// What an entry may hold is decided here, by type: a new kind of detail is a
// decision, not an accident. Webhooks' failures keep the status and no text.
func TestDetailsAreCountsIDsAndWords(t *testing.T) {
	allowed := []reflect.Type{
		reflect.TypeFor[int](), reflect.TypeFor[bool](), reflect.TypeFor[string](), reflect.TypeFor[[]string](), reflect.TypeFor[uuid.UUID](), reflect.TypeFor[[]uuid.UUID](),
	}
	names := []string{"comment", "count", "direction", "field", "fields", "from", "pages", "required", "role", "status", "to", "type"}
	var got []string
	for _, d := range []any{None{}, Count{}, Changed{}, Role{}, Comment{}, Field{}, FieldRenamed{}, File{}, Required{}, CallFailed{}, Moved{}} {
		typ := reflect.TypeOf(d)
		for i := range typ.NumField() {
			if !slices.Contains(allowed, typ.Field(i).Type) {
				t.Errorf("%s.%s is a %s", typ.Name(), typ.Field(i).Name, typ.Field(i).Type)
			}
		}
	}
	for _, d := range Actions() {
		for _, detail := range d.Details {
			got = append(got, detail.Name)
		}
	}
	slices.Sort(got)
	if got = slices.Compact(got); !slices.Equal(got, names) {
		t.Errorf("details = %v, want %v", got, names)
	}
}

// A row follows its page: who may open the page may see the row.
func TestAudiences(t *testing.T) {
	roles := []auth.Role{auth.RoleNone, auth.RoleViewer, auth.RoleReviewer, auth.RoleEditor, auth.RolePublisher, auth.RoleDeveloper, auth.RoleAdmin}
	for a, least := range map[Audience]auth.Role{Everyone: auth.RoleViewer, Publishers: auth.RolePublisher, Developers: auth.RoleDeveloper, Admins: auth.RoleAdmin} {
		for _, r := range roles {
			if a.Includes(r) != (r >= least) {
				t.Errorf("audience %d includes %s = %v", a, r, a.Includes(r))
			}
		}
	}
	if OrgAdmins.Includes(auth.RoleAdmin) {
		t.Error("an Admin of a project sees the organisation's entries")
	}
}

// Who gets each entry, decided one by one: a new action fails here until
// somebody has decided about it.
func TestEveryActionHasAnAudience(t *testing.T) {
	want := map[Audience]string{
		Everyone: `document.created document.draft_saved document.published document.unpublished document.scheduled
			` + DocumentScheduleCancelled.Name() + ` document.changes_discarded document.version_restored document.slug_changed
			document.renamed document.moved document.tags_changed document.duplicated document.deleted
			document.restored document.purged review.sent review.approved review.sent_back
			folder.created folder.renamed folder.deleted
			comment.created comment.replied comment.edited comment.deleted comment.resolved comment.reopened
			media.uploaded media.updated media.moved media.replaced media.deleted media.restored media.purged
			media.folder_created media.folder_renamed media.folder_deleted
			component.created component.updated component.renamed component.deleted
			field.added field.renamed field.type_changed field.deleted field.restored
			list.created list.renamed list.deleted list.entries_added list.entry_updated list.entry_moved
			list.entry_deleted list.imported tag.created tag.renamed tag.deleted
			global.draft_saved global.published global.changes_discarded global.version_restored global.renamed
			global.navigation_created global.navigation_renamed global.navigation_removed
			project.updated project.languages_changed project.media_rules_changed project.preview_addresses_set
			project.approval_required_set`,
		Publishers: `webhook.run webhook.failed`,
		Developers: `apikey.created apikey.revoked webhook.created webhook.updated webhook.deleted
			webhook.secret_renewed webhook.retried`,
		Admins: `project.exported activity.exported project.duplicated member.invited member.added member.role_changed
			member.disabled member.enabled member.removed member.left`,
		OrgAdmins: `organisation.created organisation.renamed organisation.slug_changed organisation.deleted
			organisation.restored organisation.member_added organisation.member_role_changed
			organisation.member_disabled organisation.member_enabled organisation.member_removed
			organisation.member_left invitation.created invitation.renewed invitation.revoked invitation.accepted
			invitation.declined project.created project.renamed project.deleted project.restored project.purged
			project.moved`,
	}
	decided := map[string]Audience{}
	for see, names := range want {
		for _, name := range strings.Fields(names) {
			decided[name] = see
		}
	}
	for _, d := range Actions() {
		if see, ok := decided[d.Name]; !ok || see != d.See {
			t.Errorf("%s is for audience %d; decided: %t, for %d", d.Name, d.See, ok, see)
		}
		delete(decided, d.Name)
		for _, detail := range d.Details {
			if detail.See != d.See && (d.Name != "webhook.failed" || detail != Detail{Name: "status", See: Developers}) {
				t.Errorf("%s: %s is for audience %d, which nobody decided", d.Name, detail.Name, detail.See)
			}
		}
	}
	if len(decided) > 0 {
		t.Errorf("not in the list: %v", decided)
	}
	if !slices.ContainsFunc(Actions(), func(d Definition) bool { return slices.Contains(d.Details, Detail{Name: "status", See: Developers}) }) {
		t.Error("the status of a failed call is not kept for Developers")
	}
}
