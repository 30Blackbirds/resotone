package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/accounts"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/config"
	"github.com/30blackbirds/resotone/internal/mail"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// Every operator command checks its flags before it connects anywhere.
func TestAdminCommandsRefuseBadFlagsBeforeConnecting(t *testing.T) {
	t.Setenv("NODE_ENV", "development")
	t.Setenv("DATABASE_URL", "postgres://nobody@127.0.0.1:1/none?sslmode=disable")
	t.Setenv("RESONANS_JWT_ISSUER", "")
	t.Setenv("RESONANS_JWKS_URL", "")
	t.Setenv("RESONANS_TENANT_ID", "")
	t.Setenv("RESONANS_TENANT_MODE", "")
	t.Setenv("RESONANS_SMTP_HOST", "")
	t.Setenv("RESONANS_EDITOR_URL", "https://studio.example.test")
	ctx := context.Background()
	p := uuid.NewString()
	const iss = "https://idp.example"
	for _, c := range []struct {
		cmd  string
		o    AdminOptions
		want string
	}{
		{"nope", AdminOptions{}, "unknown admin command"},
		{"org-create", AdminOptions{}, "--name is required"},
		{"org-create", AdminOptions{Name: "A", Sub: "x"}, "--issuer is required with --sub"},
		{"org-create", AdminOptions{Name: "A"}, "connect db"},
		{"org-rename", AdminOptions{}, "--org is required"},
		{"org-rename", AdminOptions{Org: "a"}, "--name or --slug is required"},
		{"org-rename", AdminOptions{Org: "a", Name: "B"}, "connect db"},
		{"org-owner", AdminOptions{Org: "a"}, "--issuer is required"},
		{"org-owner", AdminOptions{Org: "a", Issuer: iss}, "--sub is required"},
		{"org-owner", AdminOptions{}, "--org is required"},
		{"org-remove-member", AdminOptions{Org: "a", Issuer: iss, Sub: "s"}, "connect db"},
		{"invite", AdminOptions{}, "--org is required"},
		{"invite", AdminOptions{Org: "a"}, "--email is required"},
		{"invite", AdminOptions{Org: "a", Email: "no address"}, "--email is required"},
		{"invite", AdminOptions{Org: "a", Email: testfake.Person(0).Email}, "--role is required"},
		{"invite", AdminOptions{Org: "a", Email: testfake.Person(0).Email, Role: "editor"}, "--role is required"},
		{"invite", AdminOptions{Org: "a", Email: testfake.Person(0).Email, Role: "owner"}, "connect db"},
		{"org-deleted", AdminOptions{}, "connect db"},
		{"org-restore", AdminOptions{}, "--org is required"},
		{"org-restore", AdminOptions{Org: "a"}, "connect db"},
		{"org-purge", AdminOptions{}, "--org is required"},
		{"org-purge", AdminOptions{Org: "a"}, "connect db"},
		{"project-create", AdminOptions{}, "--org is required"},
		{"project-create", AdminOptions{Org: "a"}, "--name is required"},
		{"project-create", AdminOptions{Org: "a", Name: "P", ID: "x"}, "--id must be a uuid"},
		{"project-create", AdminOptions{Org: "a", Name: "P", ID: p}, "connect db"},
		{"project-move", AdminOptions{}, "--project must be a project uuid"},
		{"project-move", AdminOptions{Project: p}, "--to is required"},
		{"project-move", AdminOptions{Project: p, To: "b"}, "connect db"},
		{"project-deleted", AdminOptions{}, "connect db"},
		{"access-compare", AdminOptions{}, "connect db"},
		{"project-restore", AdminOptions{Project: "x"}, "--project must be a project uuid"},
		{"project-restore", AdminOptions{Project: p}, "connect db"},
		{"project-purge", AdminOptions{Project: "x"}, "--project must be a project uuid"},
		{"project-purge", AdminOptions{Project: p}, "connect db"},
		{"person-erase", AdminOptions{Issuer: iss}, "--sub is required"},
		{"person-erase", AdminOptions{Issuer: iss, Sub: "s"}, "connect db"},
		{"password-link", AdminOptions{}, "--email is required"},
		{"password-link", AdminOptions{Email: testfake.Person(0).Email}, "connect db"},
		{"person-remove-app", AdminOptions{Email: " "}, "--email is required"},
		{"person-remove-app", AdminOptions{Email: testfake.Person(0).Email}, "connect db"},
		{"mail-check", AdminOptions{}, "--to is required"},
		{"mail-check", AdminOptions{To: testfake.Person(0).Email + ", " + testfake.Person(1).Email}, "--to is required"},
		{"mail-check", AdminOptions{To: testfake.Person(0).Email}, "RESONANS_SMTP_HOST"},
	} {
		if err := Admin(ctx, c.cmd, c.o); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s %+v = %v, want %q", c.cmd, c.o, err, c.want)
		}
	}
}

// US-R073 AC-10: no link is made when nobody has set where Studio is.
func TestAdminLinksNeedStudiosAddress(t *testing.T) {
	cfg := &config.Config{Accounts: config.Accounts{EditorURL: "http://localhost:3000", EditorURLDefaulted: true}}
	for _, cmd := range []string{"invite", "password-link"} {
		o := AdminOptions{Org: "a", Email: testfake.Person(0).Email, Role: "owner"}
		if err := checkAdmin(cmd, &o, cfg); err == nil || !strings.Contains(err.Error(), "RESONANS_EDITOR_URL") {
			t.Errorf("%s = %v", cmd, err)
		}
	}
}

// In single-tenant mode, grant defaults to the configured project.
func TestAdminGrantDefaultsToTheSingleProject(t *testing.T) {
	single := uuid.NewString()
	o := AdminOptions{Issuer: "https://idp.example", Sub: "s"}
	if err := checkAdmin("grant", &o, &config.Config{TenantID: single}); err != nil || o.Project != single {
		t.Errorf("grant defaults: %v, project %q", err, o.Project)
	}
}

func TestAdminCommandsAreListed(t *testing.T) {
	for _, c := range AdminCommands {
		if err := checkAdmin(c, &AdminOptions{}, &config.Config{}); err != nil && strings.Contains(err.Error(), "unknown admin command") {
			t.Errorf("%s is listed but not handled", c)
		}
	}
}

func TestProjectGateKeepsANilStoreNil(t *testing.T) {
	if projectGate(nil) != nil {
		t.Error("a nil store became a non-nil gate")
	}
}

// linkEnds is when the links of fakeOperator end.
var linkEnds = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

// fakeOperator records the calls and fails the ones named in fail.
type fakeOperator struct {
	calls     []string
	fail      string
	lastOwner bool
	move      orgs.MoveOptions
	deleted   []orgs.DeletedProject
	gone      []orgs.Organisation
	org       uuid.UUID
	email     string
	moved     orgs.Move
	compared  orgs.AccessComparison
	role      string
	replace   bool
}

func (f *fakeOperator) do(name string) error {
	f.calls = append(f.calls, name)
	if f.fail == name {
		return errors.New(name + " failed")
	}
	return nil
}

func (f *fakeOperator) OrgRef(context.Context, string) (uuid.UUID, error) {
	return uuid.New(), f.do("OrgRef")
}

func (f *fakeOperator) EnsureProject(context.Context, uuid.UUID) (bool, error) {
	return true, f.do("EnsureProject")
}

func (f *fakeOperator) OperatorGrant(context.Context, uuid.UUID, auth.Identity) (orgs.GrantResult, error) {
	return orgs.GrantResult{PersonID: uuid.New(), Disabled: true}, f.do("Grant")
}

func (f *fakeOperator) OperatorCreateOrg(context.Context, string, string, *auth.Identity) (uuid.UUID, bool, error) {
	return uuid.New(), true, f.do("CreateOrg")
}

func (f *fakeOperator) OperatorRenameOrg(context.Context, uuid.UUID, string, string) (bool, error) {
	return true, f.do("RenameOrg")
}

func (f *fakeOperator) OperatorSetOwner(context.Context, uuid.UUID, auth.Identity) error {
	return f.do("SetOwner")
}

func (f *fakeOperator) OperatorInvite(_ context.Context, _ uuid.UUID, email, role string, replace bool) (orgs.Invitation, error) {
	f.email, f.role, f.replace = email, role, replace
	return orgs.Invitation{ID: uuid.New(), OrgRole: role, Link: "tok", ExpiresAt: linkEnds}, f.do("Invite")
}

func (f *fakeOperator) InvitationURL(token string) string {
	return "https://studio.example.test/invite#" + token
}

func (f *fakeOperator) OperatorPasswordLink(_ context.Context, email string) (accounts.OperatorLink, error) {
	f.email = email
	return accounts.OperatorLink{Person: uuid.New(), URL: "https://studio.example.test/reset-password#tok", Expires: linkEnds}, f.do("PasswordLink")
}

func (f *fakeOperator) OperatorDeletedOrganisations(context.Context) ([]orgs.Organisation, error) {
	return f.gone, f.do("DeletedOrganisations")
}

func (f *fakeOperator) OperatorRestoreOrg(context.Context, uuid.UUID) (bool, error) {
	return true, f.do("RestoreOrg")
}

func (f *fakeOperator) OperatorRemoveMember(_ context.Context, _ uuid.UUID, _, _ string, lastOwner bool) error {
	f.lastOwner = lastOwner
	return f.do("RemoveMember")
}

func (f *fakeOperator) OperatorCreateProject(context.Context, uuid.UUID, uuid.UUID, string, string) (uuid.UUID, bool, error) {
	return uuid.New(), true, f.do("CreateProject")
}

func (f *fakeOperator) OperatorMoveProject(_ context.Context, _, _ uuid.UUID, o orgs.MoveOptions) (orgs.Move, error) {
	f.move = o
	return f.moved, f.do("MoveProject")
}

func (f *fakeOperator) OperatorCompareAccess(context.Context) (orgs.AccessComparison, error) {
	return f.compared, f.do("CompareAccess")
}

func (f *fakeOperator) OperatorDeletedProjects(_ context.Context, org uuid.UUID) ([]orgs.DeletedProject, error) {
	f.org = org
	return f.deleted, f.do("DeletedProjects")
}

func (f *fakeOperator) OperatorRestoreProject(context.Context, uuid.UUID) (bool, error) {
	return true, f.do("RestoreProject")
}

func (f *fakeOperator) OperatorPurgeProject(context.Context, uuid.UUID) (orgs.Purged, error) {
	return orgs.Purged{}, f.do("PurgeProject")
}

func (f *fakeOperator) OperatorPurgeOrganisation(context.Context, uuid.UUID) (orgs.OrgPurged, error) {
	return orgs.OrgPurged{}, f.do("PurgeOrg")
}

func (f *fakeOperator) OperatorErasePerson(_ context.Context, _, _ string, lastOwner bool) (orgs.Erasure, error) {
	f.lastOwner = lastOwner
	done := orgs.Erasure{Found: true}
	if lastOwner {
		done.Ownerless = []uuid.UUID{uuid.New(), uuid.New()}
	}
	return done, f.do("ErasePerson")
}

func (f *fakeOperator) OperatorRemoveApp(_ context.Context, email string) (uuid.UUID, error) {
	f.email = email
	return uuid.New(), f.do("RemoveApp")
}

func (f *fakeOperator) OperatorCheckMail(_ context.Context, _ mail.Sender, to string) error {
	f.email = to
	return f.do("CheckMail")
}

// Each command calls what it should, and stops at the first failure.
func TestAdminCommandDispatch(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	single := uuid.NewString()
	cfg := &config.Config{TenantID: single}
	full := AdminOptions{
		Issuer: "https://idp.example", Sub: "s", Project: single, Org: "acme", To: "other",
		Name: "N", Slug: "n", ID: uuid.NewString(),
	}
	for _, c := range []struct {
		cmd   string
		calls []string
	}{
		{"grant", []string{"EnsureProject", "Grant"}},
		{"org-create", []string{"CreateOrg"}},
		{"org-rename", []string{"OrgRef", "RenameOrg"}},
		{"org-owner", []string{"OrgRef", "SetOwner"}},
		{"invite", []string{"OrgRef", "Invite"}},
		{"org-deleted", []string{"DeletedOrganisations"}},
		{"org-restore", []string{"OrgRef", "RestoreOrg"}},
		{"org-purge", []string{"OrgRef", "PurgeOrg"}},
		{"org-remove-member", []string{"OrgRef", "RemoveMember"}},
		{"project-create", []string{"OrgRef", "CreateProject"}},
		{"project-move", []string{"OrgRef", "MoveProject"}},
		{"project-deleted", []string{"OrgRef", "DeletedProjects"}},
		{"access-compare", []string{"CompareAccess"}},
		{"project-restore", []string{"RestoreProject"}},
		{"project-purge", []string{"PurgeProject"}},
		{"person-erase", []string{"ErasePerson"}},
		{"password-link", []string{"PasswordLink"}},
		{"person-remove-app", []string{"RemoveApp"}},
		{"mail-check", []string{"CheckMail"}},
	} {
		f := &fakeOperator{}
		if err := runAdmin(context.Background(), f, c.cmd, full, cfg, logger); err != nil {
			t.Errorf("%s: %v", c.cmd, err)
		}
		if strings.Join(f.calls, ",") != strings.Join(c.calls, ",") {
			t.Errorf("%s called %v, want %v", c.cmd, f.calls, c.calls)
		}
		for _, step := range c.calls {
			f := &fakeOperator{fail: step}
			if err := runAdmin(context.Background(), f, c.cmd, full, cfg, logger); err == nil {
				t.Errorf("%s: a failing %s was not reported", c.cmd, step)
			}
		}
	}
}

// The recovery flag and the move's flags reach the store; the last owner is
// removed only when asked for, and that is logged as forced, once for each
// organisation.
func TestAdminFlagsReachTheStore(t *testing.T) {
	var log strings.Builder
	logger := slog.New(slog.NewTextHandler(&log, nil))
	f := &fakeOperator{}
	run := func(cmd string, o AdminOptions) {
		t.Helper()
		if err := runAdmin(context.Background(), f, cmd, o, &config.Config{}, logger); err != nil {
			t.Fatal(err)
		}
	}
	for cmd, forced := range map[string]int{"org-remove-member": 1, "person-erase": 2} {
		for _, lastOwner := range []bool{false, true} {
			log.Reset()
			run(cmd, AdminOptions{Org: "acme", Sub: "s", LastOwner: lastOwner})
			want := 0
			if lastOwner {
				want = forced
			}
			if n := strings.Count(log.String(), "organisation_owner_forced"); f.lastOwner != lastOwner || n != want {
				t.Errorf("%s: last owner %t, want %t; logged as forced %d times, want %d", cmd, f.lastOwner, lastOwner, n, want)
			}
		}
	}
	who := testfake.Person(0).Email
	log.Reset()
	if run("person-remove-app", AdminOptions{Email: who}); f.email != who || !strings.Contains(log.String(), "person_app_removed_by_operator") || strings.Contains(log.String(), who) {
		t.Errorf("removed the app of %q, logged %s", f.email, log.String())
	}
	run("project-move", AdminOptions{Project: uuid.NewString(), To: "other", Slug: "site-2", DryRun: true, AddMissing: true})
	if want := (orgs.MoveOptions{Slug: "site-2", DryRun: true, AddMissing: true}); f.move != want {
		t.Errorf("move options = %+v, want %+v", f.move, want)
	}
}

// US-R046: the operator sees the deleted projects of all organisations, or of
// one, with what project-restore needs.
func TestAdminListsDeletedProjects(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	p := orgs.DeletedProject{Project: orgs.Project{ID: uuid.New(), Name: testfake.Band(0).Name, Slug: "site", DeletedAt: &at}, Org: "acme"}
	f := &fakeOperator{deleted: []orgs.DeletedProject{p}}
	list := func(o AdminOptions) string {
		t.Helper()
		var out strings.Builder
		r := adminRun{s: f, o: o, cfg: &config.Config{}, log: slog.New(slog.NewTextHandler(io.Discard, nil)), out: &out}
		if err := listDeletedProjects(context.Background(), r); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	out := list(AdminOptions{})
	for _, want := range []string{p.ID.String(), "acme", "site", p.Name, "2026-01-02T03:04:05Z"} {
		if !strings.Contains(out, want) {
			t.Errorf("the list lacks %q:\n%s", want, out)
		}
	}
	if f.org != uuid.Nil {
		t.Errorf("asked for organisation %s, want all", f.org)
	}
	if list(AdminOptions{Org: "acme"}); f.org == uuid.Nil {
		t.Error("--org was not used")
	}
}

// printed runs a command and returns what it printed, what it logged and its error.
func printed(f *fakeOperator, cmd string, o AdminOptions) (out, log string, err error) {
	var o1, o2 strings.Builder
	c, err := adminCommandNamed(cmd)
	if err != nil {
		return "", "", err
	}
	err = c.run(context.Background(), adminRun{s: f, o: o, cfg: &config.Config{}, log: slog.New(slog.NewTextHandler(&o2, nil)), out: &o1})
	return o1.String(), o2.String(), err
}

// lines are the cells of a printed table, one row a line, without the padding.
func lines(out string) []string {
	var got []string
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		got = append(got, strings.Join(strings.Fields(l), " "))
	}
	return got
}

// US-R024 AC-3: the operator sees the deleted organisations, with what
// org-restore needs; the names are in the terminal and not in the log.
func TestAdminListsDeletedOrganisations(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	named := testfake.Organisation(0)
	o := orgs.Organisation{ID: uuid.New(), Name: named.Name, Slug: named.Slug, DeletedAt: &at}
	out, log, err := printed(&fakeOperator{gone: []orgs.Organisation{o}}, "org-deleted", AdminOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"ORGANISATION SLUG NAME DELETED", o.ID.String() + " " + o.Slug + " " + strconv.Quote(o.Name) + " 2026-01-02T03:04:05Z"}
	if got := lines(out); !slices.Equal(got, want) {
		t.Errorf("printed %q, want %q", got, want)
	}
	if strings.Contains(log, o.Name) {
		t.Errorf("the log has the name: %s", log)
	}
}

// US-R073 AC-10: a link is printed for the operator with how long it
// lasts, and neither it nor the address is in the log.
func TestAdminPrintsLinksAndDoesNotLogThem(t *testing.T) {
	who := testfake.Person(0).Email
	for cmd, want := range map[string][]string{
		"invite":        {"https://studio.example.test/invite#tok", "for 14 days: until 2026-01-02T03:04:05Z"},
		"password-link": {"https://studio.example.test/reset-password#tok", "for 1 hour: until 2026-01-02T03:04:05Z"},
	} {
		f := &fakeOperator{}
		out, log, err := printed(f, cmd, AdminOptions{Org: "acme", Email: who, Role: "owner", Replace: true})
		if err != nil {
			t.Fatal(err)
		}
		first, rest, _ := strings.Cut(out, "\n")
		if first != want[0] || !strings.Contains(rest, want[1]) || !strings.Contains(rest, "Whoever holds the link can use it") {
			t.Errorf("%s printed %q", cmd, out)
		}
		if !strings.Contains(log, "created_by_operator") || strings.Contains(log, "tok") || strings.Contains(log, who) {
			t.Errorf("%s logged %s", cmd, log)
		}
		if f.email != who || (cmd == "invite" && (f.role != "owner" || !f.replace)) {
			t.Errorf("%s got %q, %q, %t", cmd, f.email, f.role, f.replace)
		}
	}
}

// US-R074 AC-3: a move prints who gains access, who loses it and who the
// target lacks, by name, in the terminal and not in the log.
func TestAdminMovePrintsWhoseAccessChanges(t *testing.T) {
	ids := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	mv := orgs.Move{ProjectID: uuid.New(), DryRun: true, Gains: ids[:1], Loses: ids[1:2], Missing: ids[2:]}
	for i, id := range ids {
		mv.People = append(mv.People, orgs.MovePerson{PersonID: id, DisplayName: testfake.Person(i).Name})
	}
	out, log, err := printed(&fakeOperator{moved: mv}, "project-move", AdminOptions{Project: mv.ProjectID.String(), To: "other", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"PERSON NAME ACCESS"}
	for i, what := range []string{"gains admin", "loses admin", "is not in the target organisation"} {
		want = append(want, fmt.Sprintf("%s %q %s", ids[i], testfake.Person(i).Name, what))
	}
	if got := lines(out); !slices.Equal(got, want) {
		t.Errorf("printed %q\nwant %q", got, want)
	}
	for i := range ids {
		if strings.Contains(log, testfake.Person(i).Name) {
			t.Errorf("the log names a person: %s", log)
		}
	}
}

// US-R071 AC-2 and AC-3: the comparison prints each difference and, by itself,
// the access through an organisation; only a difference makes it fail.
func TestAdminCompareAccess(t *testing.T) {
	implicit := orgs.ImplicitAccess{Project: uuid.New(), Person: uuid.New(), Name: testfake.Person(0).Name, OrgRole: "owner", Before: "none"}
	f := &fakeOperator{compared: orgs.AccessComparison{Projects: 1, Implicit: []orgs.ImplicitAccess{implicit}}}
	out, log, err := printed(f, "access-compare", AdminOptions{})
	if err != nil {
		t.Errorf("only explained access = %v, want success", err)
	}
	row := fmt.Sprintf("%s %s %q none admin, as organisation owner", implicit.Project, implicit.Person, implicit.Name)
	if got := lines(out); got[0] != "Roles that are not what they were before the upgrade: 0" || got[len(got)-1] != row {
		t.Errorf("printed %q", got)
	}
	change := orgs.AccessChange{Project: uuid.New(), Person: uuid.New(), Name: testfake.Person(1).Name, Before: "editor", After: "admin"}
	f.compared.Changes = []orgs.AccessChange{change}
	out, log2, err := printed(f, "access-compare", AdminOptions{})
	if err == nil {
		t.Error("a difference was not an error")
	}
	if got := lines(out); got[2] != fmt.Sprintf("%s %s %q editor admin", change.Project, change.Person, change.Name) {
		t.Errorf("printed %q", got)
	}
	if strings.Contains(log+log2, change.Name) || strings.Contains(log+log2, implicit.Name) {
		t.Error("the log names a person")
	}
}

// A command run without its check refuses a bad id instead of panicking, and
// an unknown command is refused by both phases.
func TestAdminRunRefusesUncheckedFlags(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{}
	for _, cmd := range []string{"grant", "project-move", "project-restore", "project-purge"} {
		if err := runAdmin(context.Background(), &fakeOperator{}, cmd, AdminOptions{Project: "nope"}, cfg, logger); err == nil {
			t.Errorf("%s ran with a bad project", cmd)
		}
	}
	if err := runAdmin(context.Background(), &fakeOperator{}, "project-create", AdminOptions{Org: "o", ID: "nope"}, cfg, logger); err == nil {
		t.Error("project-create ran with a bad id")
	}
	if err := runAdmin(context.Background(), &fakeOperator{}, "nope", AdminOptions{}, cfg, logger); err == nil {
		t.Error("an unknown command ran")
	}
}
