package activity

import (
	"reflect"
	"regexp"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
)

// The one list: every name is domain.action and is there once, and every action
// says what it is about. An organisation's entries are for its owners and
// admins only, and a project's never are.
func TestTheListOfActions(t *testing.T) {
	dotted := regexp.MustCompile(`^[a-z]+\.[a-z]+(_[a-z]+)*$`)
	inProject := []Kind{Pages, Comments, Media, Components, Webhooks, People, Settings}
	inOrganisation := []Kind{Organisation, Projects, People}
	seen := map[string]bool{}
	for _, d := range Actions() {
		if !dotted.MatchString(d.Name) || seen[d.Name] || d.TargetType == "" {
			t.Errorf("%+v: want a dotted name that is there once, and a type of target", d)
		}
		seen[d.Name] = true
		kinds := inProject
		if d.Scope == InOrganisation {
			kinds = inOrganisation
		}
		if !slices.Contains(kinds, d.Kind) || (d.Scope == InOrganisation) != (d.See == OrgAdmins) {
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
		reflect.TypeFor[int](), reflect.TypeFor[bool](), reflect.TypeFor[string](), reflect.TypeFor[[]string](), reflect.TypeFor[uuid.UUID](),
	}
	names := []string{"comment", "count", "direction", "field", "fields", "from", "required", "role", "status", "to", "type"}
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

// A row follows its page: who may open the page may see the row. A Publisher
// learns that a webhook failed, and not the status.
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
	want := map[string]Audience{
		"document.published": Everyone, "project.languages_changed": Everyone, "webhook.failed": Publishers, "webhook.run": Publishers,
		"webhook.created": Developers, "apikey.created": Developers, "member.role_changed": Admins, "project.exported": Admins,
		"project.duplicated": Admins, "project.deleted": OrgAdmins, "invitation.declined": OrgAdmins,
	}
	for _, d := range Actions() {
		if see, ok := want[d.Name]; ok {
			if d.See != see {
				t.Errorf("%s is for audience %d, want %d", d.Name, d.See, see)
			}
			delete(want, d.Name)
		}
		if d.Name == "webhook.failed" && (len(d.Details) != 1 || d.Details[0] != Detail{Name: "status", See: Developers}) {
			t.Errorf("webhook.failed has the details %+v", d.Details)
		}
	}
	if len(want) > 0 {
		t.Errorf("not in the list: %v", want)
	}
}
