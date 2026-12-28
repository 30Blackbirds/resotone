package orgs

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
)

func TestOrgRoles(t *testing.T) {
	for _, s := range []string{"member", "admin", "owner"} {
		r, ok := ParseOrgRole(s)
		if !ok || r.String() != s {
			t.Errorf("ParseOrgRole(%q) = %v %v", s, r, ok)
		}
	}
	for _, s := range []string{"", "none", "Owner", "viewer"} {
		if _, ok := ParseOrgRole(s); ok {
			t.Errorf("ParseOrgRole(%q) accepted", s)
		}
	}
	if OrgNone.String() != "none" || OrgRole(9).String() == "owner" {
		t.Error("String of none or an unknown role")
	}
	if !OrgOwner.AtLeast(OrgAdmin) || OrgMember.AtLeast(OrgAdmin) {
		t.Error("AtLeast")
	}
}

func TestEffectiveProjectRole(t *testing.T) {
	for _, c := range []struct {
		explicit auth.Role
		org      OrgRole
		want     auth.Role
	}{
		{auth.RoleNone, OrgMember, auth.RoleNone},
		{auth.RoleEditor, OrgMember, auth.RoleEditor},
		{auth.RoleViewer, OrgAdmin, auth.RoleAdmin},
		{auth.RoleNone, OrgOwner, auth.RoleAdmin},
		{auth.RoleAdmin, OrgNone, auth.RoleAdmin},
	} {
		if got := EffectiveProjectRole(c.explicit, c.org); got != c.want {
			t.Errorf("EffectiveProjectRole(%v, %v) = %v, want %v", c.explicit, c.org, got, c.want)
		}
	}
	if r, ok := ParseProjectRole("reviewer"); !ok || r != auth.RoleReviewer {
		t.Errorf("reviewer = %v %v", r, ok)
	}
	if r, ok := ParseProjectRole("developer"); !ok || r != auth.RoleDeveloper {
		t.Error("developer is a project role")
	}
	for _, s := range []string{"", "none", "owner", "member"} {
		if _, ok := ParseProjectRole(s); ok {
			t.Errorf("ParseProjectRole(%q) accepted", s)
		}
	}
}

func TestWhoMayGiveWhat(t *testing.T) {
	if !CanGrantProjectRole(auth.RoleAdmin, auth.RoleAdmin) || CanGrantProjectRole(auth.RoleDeveloper, auth.RoleViewer) ||
		CanGrantProjectRole(auth.RoleAdmin, auth.RoleNone) {
		t.Error("CanGrantProjectRole")
	}
	for _, c := range []struct {
		caller, from, to OrgRole
		want             bool
	}{
		{OrgOwner, OrgMember, OrgOwner, true},
		{OrgOwner, OrgOwner, OrgMember, true},
		{OrgOwner, OrgMember, OrgNone, false},
		{OrgAdmin, OrgMember, OrgAdmin, true},
		{OrgAdmin, OrgMember, OrgOwner, false},
		{OrgAdmin, OrgOwner, OrgMember, false},
		{OrgMember, OrgMember, OrgMember, false},
	} {
		if got := CanSetOrgRole(c.caller, c.from, c.to); got != c.want {
			t.Errorf("CanSetOrgRole(%v, %v→%v) = %v", c.caller, c.from, c.to, got)
		}
	}
	for _, c := range []struct {
		caller, target OrgRole
		want           bool
	}{
		{OrgMember, OrgMember, false},
		{OrgAdmin, OrgMember, true},
		{OrgAdmin, OrgOwner, false},
		{OrgOwner, OrgOwner, true},
	} {
		if got := CanRemoveOrgMember(c.caller, c.target); got != c.want {
			t.Errorf("CanRemoveOrgMember(%v, %v) = %v", c.caller, c.target, got)
		}
	}
}

func TestNamesAndSlugs(t *testing.T) {
	if n, err := NormalizeName("  Acme  "); err != nil || n != "Acme" {
		t.Errorf("NormalizeName = %q %v", n, err)
	}
	for _, bad := range []string{"", "   ", strings.Repeat("å", MaxNameLen+1)} {
		if _, err := NormalizeName(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("NormalizeName(%q) = %v", bad, err)
		}
	}
	for _, c := range []struct {
		slug      string
		org, proj bool
	}{
		{"acme", true, true},
		{"a1-b2", true, true},
		{"api", false, true},
		{"a", false, false},
		{"-a", false, false},
		{"a-", false, false},
		{"Acme", false, false},
		{strings.Repeat("a", 41), false, false},
	} {
		if got := CheckOrgSlug(c.slug) == nil; got != c.org {
			t.Errorf("CheckOrgSlug(%q) ok = %v", c.slug, got)
		}
		if got := CheckProjectSlug(c.slug) == nil; got != c.proj {
			t.Errorf("CheckProjectSlug(%q) ok = %v", c.slug, got)
		}
	}
	for in, want := range map[string]string{
		"Acme Studio!":           "acme-studio",
		"X":                      "",
		"  --Hello__World--  ":   "hello-world",
		strings.Repeat("ab", 30): strings.Repeat("ab", 20),
	} {
		if got := SlugFromName(in); got != want {
			t.Errorf("SlugFromName(%q) = %q, want %q", in, got, want)
		}
	}
	if SlugCandidate("acme", 1) != "acme" || SlugCandidate("acme", 3) != "acme-3" {
		t.Error("SlugCandidate")
	}
	if got := SlugCandidate(strings.Repeat("a", 40), 12); len(got) != 40 || !strings.HasSuffix(got, "-12") {
		t.Errorf("long SlugCandidate = %q", got)
	}
}

func TestMessage(t *testing.T) {
	for err, want := range map[error]string{
		invalid("bad %s", "x"):                  "bad x",
		conflict("last owner"):                  "last owner",
		forbidden("nope"):                       "nope",
		ErrNotFound:                             ErrNotFound.Error(),
		fmt.Errorf("wrap: %w", ErrPrecondition): ErrPrecondition.Error(),
		errors.New("other"):                     "other",
	} {
		if got := Message(err); got != want {
			t.Errorf("Message(%v) = %q, want %q", err, got, want)
		}
	}
}

// Without a database the routes say so.
func TestNilAPIAnswers501(t *testing.T) {
	var a *API
	for name, h := range map[string]http.HandlerFunc{
		"me": a.Me, "orgs": a.ListOrganisations, "create": a.CreateOrganisation, "projects": a.ListProjects,
	} {
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
		if rec.Code != http.StatusNotImplemented {
			t.Errorf("%s = %d, want 501", name, rec.Code)
		}
	}
}

func TestMovePlan(t *testing.T) {
	id := func(n byte) uuid.UUID { return uuid.UUID{15: n} }
	ann, bea, cid, dov, eli := id(1), id(2), id(3), id(4), id(5)
	var mv Move
	// ann and bea hold project roles; ann is not in the target organisation.
	// cid administers the source only, dov the target only, eli both, and bea
	// is also an admin in the target, which her explicit role makes moot.
	member := func(id uuid.UUID, role string) Member { return Member{PersonID: id, Role: role, Status: "active"} }
	away := member(ann, "member")
	away.Status = "disabled"
	mv.plan([]uuid.UUID{ann, bea},
		[]Member{away, member(bea, "member"), member(cid, "admin"), member(eli, "owner")},
		[]Member{member(bea, "admin"), member(dov, "owner"), member(eli, "admin")})
	if fmt.Sprint(mv.Missing) != fmt.Sprint([]uuid.UUID{ann}) {
		t.Errorf("missing = %v", mv.Missing)
	}
	if fmt.Sprint(mv.Gains) != fmt.Sprint([]uuid.UUID{dov}) {
		t.Errorf("gains = %v", mv.Gains)
	}
	if fmt.Sprint(mv.Loses) != fmt.Sprint([]uuid.UUID{cid}) {
		t.Errorf("loses = %v", mv.Loses)
	}
	for _, p := range mv.People {
		if p.Disabled != (p.PersonID == ann) {
			t.Errorf("%s: disabled = %t", p.PersonID, p.Disabled)
		}
	}
	if len(mv.People) != 3 {
		t.Errorf("people = %+v, want ann, cid and dov", mv.People)
	}
	var none Move
	none.plan(nil, nil, nil)
	if none.Missing != nil || none.Gains != nil || none.Loses != nil {
		t.Errorf("a move of nobody = %+v", none)
	}
}

func TestStanding(t *testing.T) {
	for _, c := range []struct {
		explicit auth.Role
		org      OrgRole
		want     auth.Role
		via      string
	}{
		{auth.RoleNone, OrgMember, auth.RoleNone, ViaDirect},
		{auth.RoleEditor, OrgMember, auth.RoleEditor, ViaDirect},
		{auth.RoleNone, OrgAdmin, auth.RoleAdmin, ViaOrganisation},
		{auth.RoleEditor, OrgOwner, auth.RoleAdmin, ViaOrganisation},
		{auth.RoleAdmin, OrgAdmin, auth.RoleAdmin, ViaDirect},
	} {
		if got, via := Standing(c.explicit, c.org); got != c.want || via != c.via {
			t.Errorf("Standing(%s, %s) = %s, %s; want %s, %s", c.explicit, c.org, got, via, c.want, c.via)
		}
	}
}

func TestProjectSlugInput(t *testing.T) {
	if s, derived, err := projectSlugInput("Marketing site", ""); s != "marketing-site" || !derived || err != nil {
		t.Errorf("derived = %q, %v, %v", s, derived, err)
	}
	if s, derived, err := projectSlugInput("!!!", ""); s != "project" || !derived || err != nil {
		t.Errorf("nameless = %q, %v, %v", s, derived, err)
	}
	if s, derived, err := projectSlugInput("X", "blog"); s != "blog" || derived || err != nil {
		t.Errorf("given = %q, %v, %v", s, derived, err)
	}
	if _, _, err := projectSlugInput("X", "Not A Slug"); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad slug = %v", err)
	}
}

func TestPickSlug(t *testing.T) {
	free := map[string]bool{"a-3": true}
	claim := func(c string) (bool, error) { return free[c], nil }
	if s, err := pickSlug("a", true, "", claim); s != "a-3" || err != nil {
		t.Errorf("derived = %q, %v", s, err)
	}
	if _, err := pickSlug("a", false, " here", claim); err == nil || Message(err) != `slug "a" is taken here` {
		t.Errorf("asked for = %v", err)
	}
	if _, err := pickSlug("b", true, "", claim); !errors.Is(err, ErrConflict) {
		t.Errorf("none free = %v", err)
	}
	boom := errors.New("boom")
	if _, err := pickSlug("a", true, "", func(string) (bool, error) { return false, boom }); !errors.Is(err, boom) {
		t.Errorf("claim error = %v", err)
	}
}

func TestChildrenFirst(t *testing.T) {
	got := childrenFirst(
		[]string{"assets", "asset_folders", "documents", "document_versions", "user_roles", "users"},
		map[string][]string{
			"assets":            {"asset_folders"},
			"document_versions": {"documents", "elsewhere"},
			"user_roles":        {"users"},
		})
	pos := map[string]int{}
	for i, n := range got {
		pos[n] = i
	}
	if len(got) != 6 || pos["assets"] > pos["asset_folders"] || pos["document_versions"] > pos["documents"] || pos["user_roles"] > pos["users"] {
		t.Errorf("order = %v", got)
	}
	if got := childrenFirst([]string{"a", "b"}, map[string][]string{"a": {"b"}, "b": {"a"}}); len(got) != 2 {
		t.Errorf("a cycle lost names: %v", got)
	}
}
