package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/accounts"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/config"
	"github.com/30blackbirds/resotone/internal/mail"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/users"
)

// AdminOptions are the flags of `resotone admin <command>`. Each command reads
// the ones it needs.
type AdminOptions struct {
	Issuer, Sub        string // a person, by identity
	Project            string // a project id (grant also reads RESONANS_TENANT_ID)
	Org                string // an organisation, by id or slug
	To                 string // project-move: the target organisation; mail-check: the address
	Name, Slug, ID     string
	Email              string // invite, password-link, person-remove-app: whose
	Role               string // invite: in the organisation
	Replace            bool   // invite: also when the address has an open invitation
	DryRun, AddMissing bool
	LastOwner          bool // org-remove-member, person-erase: also the last owner
}

// AdminCommands are the operator's commands, for usage text and dispatch.
var AdminCommands = adminNames()

func adminNames() []string {
	out := make([]string, len(adminCommands))
	for i, c := range adminCommands {
		out[i] = c.name
	}
	return out
}

// AdminGrant makes the person (issuer, sub) an admin of a project and a member
// of its organisation: the operator's way to a first admin, since no role is
// ever assigned by default and nobody else can assign one before an admin
// exists. Idempotent. Run it as `resotone admin grant`.
//
// issuer defaults to RESONANS_JWT_ISSUER and the project to RESONANS_TENANT_ID
// (single-tenant mode, where the project is created if it is not there yet), so
// a one-project install passes only --sub.
func AdminGrant(ctx context.Context, issuer, sub, project string) error {
	return Admin(ctx, "grant", AdminOptions{Issuer: issuer, Sub: sub, Project: project})
}

// Admin runs one operator command against DATABASE_URL.
func Admin(ctx context.Context, cmd string, o AdminOptions) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	logger := newStdoutLogger(cfg.LogLevel, cfg.OTelServiceName, cfg.NodeEnv)
	logNodeEnv(logger, cfg.NodeEnv, cfg.NodeEnvDefaulted)
	if o.Issuer == "" {
		o.Issuer = cfg.JWTIssuer
	}
	if err := checkAdmin(cmd, &o, cfg); err != nil {
		return err
	}
	if cfg.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required for admin %s", cmd)
	}
	pool, err := persistence.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect db: %w", err)
	}
	defer pool.Close()
	store := newOrgStore(pool, components.NewPostgresStore(pool), cfg)
	// Its mails wait in the outbox for the running server to send.
	own, _, err := newAccountService(cfg, pool, store, cfg.AuthEnabled(), logger)
	if err != nil {
		return err
	}
	if err := runAdmin(ctx, operators{store, own}, cmd, o, cfg, logger); err != nil {
		return fmt.Errorf("admin %s: %w", cmd, err)
	}
	return nil
}

// adminCommand is one operator command: check validates its flags before
// anything connects, run does it.
type adminCommand struct {
	name  string
	check func(o *AdminOptions, cfg *config.Config) error
	run   func(ctx context.Context, r adminRun) error
}

// adminRun is what a command runs with.
type adminRun struct {
	s      operator
	o      AdminOptions
	person auth.Identity
	cfg    *config.Config
	log    *slog.Logger
	out    io.Writer // what a command lists
}

// project is --project as a uuid.
func (r adminRun) project() (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(r.o.Project))
	if err != nil {
		return uuid.Nil, fmt.Errorf("--project must be a project uuid: %w", err)
	}
	return id, nil
}

// ownerForced logs that --last-owner may have left an organisation ownerless.
func (r adminRun) ownerForced(org uuid.UUID) {
	r.log.Warn("organisation_owner_forced", "org", org,
		"detail", "the organisation may be without an owner; name one with `resotone admin org-owner`")
}

// inOrg is a command about the organisation --org names.
func inOrg(run func(ctx context.Context, r adminRun, org uuid.UUID) error) func(context.Context, adminRun) error {
	return func(ctx context.Context, r adminRun) error {
		org, err := r.s.OrgRef(ctx, r.o.Org)
		if err != nil {
			return err
		}
		return run(ctx, r, org)
	}
}

func needPerson(o *AdminOptions) error {
	if o.Issuer == "" {
		return errors.New("--issuer is required (or set RESONANS_JWT_ISSUER)")
	}
	if strings.TrimSpace(o.Sub) == "" {
		return errors.New("--sub is required: the `sub` claim the provider puts in this person's token")
	}
	return nil
}

func needOrg(o *AdminOptions) error {
	if strings.TrimSpace(o.Org) == "" {
		return errors.New("--org is required: the organisation's id or slug")
	}
	return nil
}

func needProject(o *AdminOptions) error {
	_, err := adminRun{o: *o}.project()
	return err
}

func needEmail(o *AdminOptions) error {
	if _, ok := users.NormalizeEmail(o.Email); !ok {
		return errors.New("--email is required: the one address the person signs in with")
	}
	return nil
}

func needOrgRole(o *AdminOptions) error {
	if _, ok := orgs.ParseOrgRole(o.Role); !ok {
		return errors.New("--role is required: owner, admin or member")
	}
	return nil
}

// linking is all for a command that prints a link into Studio, which needs to
// know where Studio is.
func linking(checks ...func(o *AdminOptions) error) func(*AdminOptions, *config.Config) error {
	return func(o *AdminOptions, cfg *config.Config) error {
		if err := all(checks...)(o, cfg); err != nil {
			return err
		}
		if cfg.Accounts.EditorURLDefaulted {
			return errors.New("RESONANS_EDITOR_URL is not set: the link needs Studio's address, as browsers reach it")
		}
		return nil
	}
}

// printLink prints a link for the operator to pass on. It goes to the terminal
// only: whoever reads a log must not be able to use it.
func printLink(out io.Writer, link, lasts string, expires time.Time) error {
	_, err := fmt.Fprintf(out, "%s\nIt works once, for %s: until %s. Whoever holds the link can use it, so give it only to the person it is for.\n",
		link, lasts, expires.UTC().Format(time.RFC3339))
	return err
}

// invite prints the link of a new invitation, which makes its holder an
// account and a member of the organisation.
func invite(ctx context.Context, r adminRun, org uuid.UUID) error {
	in, err := r.s.OperatorInvite(ctx, org, r.o.Email, r.o.Role, r.o.Replace)
	if err != nil {
		return err
	}
	r.log.Info("invitation_created_by_operator", "org", org, "invitation", in.ID, "role", in.OrgRole)
	return printLink(r.out, r.s.InvitationURL(in.Link), fmt.Sprintf("%d days", orgs.DefaultInvitationDays), in.ExpiresAt)
}

// passwordLink prints a link to choose a new password.
func passwordLink(ctx context.Context, r adminRun) error {
	l, err := r.s.OperatorPasswordLink(ctx, r.o.Email)
	if err != nil {
		return err
	}
	r.log.Info("password_link_created_by_operator", "person", l.Person)
	return printLink(r.out, l.URL, "1 hour", l.Expires)
}

// all runs checks in order and stops at the first that fails.
func all(checks ...func(o *AdminOptions) error) func(*AdminOptions, *config.Config) error {
	return func(o *AdminOptions, _ *config.Config) error {
		for _, c := range checks {
			if err := c(o); err != nil {
				return err
			}
		}
		return nil
	}
}

func needName(o *AdminOptions) error {
	if strings.TrimSpace(o.Name) == "" {
		return errors.New("--name is required")
	}
	return nil
}

// listDeletedOrganisations prints the deleted organisations, for the
// operator's terminal and not for the log.
func listDeletedOrganisations(ctx context.Context, r adminRun) error {
	os, err := r.s.OperatorDeletedOrganisations(ctx)
	if err != nil {
		return err
	}
	rows := make([][]string, len(os))
	for i, o := range os {
		rows[i] = []string{o.ID.String(), o.Slug, strconv.Quote(o.Name), o.DeletedAt.UTC().Format(time.RFC3339)}
	}
	return table(r.out, "ORGANISATION\tSLUG\tNAME\tDELETED", rows)
}

// listDeletedProjects prints the deleted projects, of --org or of every
// organisation: names are for the operator's terminal, not for the log.
func listDeletedProjects(ctx context.Context, r adminRun) error {
	org := uuid.Nil
	if r.o.Org != "" {
		var err error
		if org, err = r.s.OrgRef(ctx, r.o.Org); err != nil {
			return err
		}
	}
	ps, err := r.s.OperatorDeletedProjects(ctx, org)
	if err != nil {
		return err
	}
	rows := make([][]string, len(ps))
	for i, p := range ps {
		rows[i] = []string{p.ID.String(), p.Org, p.Slug, strconv.Quote(p.Name), p.DeletedAt.UTC().Format(time.RFC3339)}
	}
	return table(r.out, "PROJECT\tORGANISATION\tSLUG\tNAME\tDELETED", rows)
}

// table prints rows of cells in columns under a heading.
func table(out io.Writer, heading string, rows [][]string) error {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, heading)
	for _, row := range rows {
		_, _ = fmt.Fprintln(w, strings.Join(row, "\t"))
	}
	return w.Flush()
}

// listMove prints who a move concerns: who gains and who loses access through
// their role in an organisation, and which project members the target lacks.
func listMove(out io.Writer, mv orgs.Move) error {
	people := map[uuid.UUID]orgs.MovePerson{}
	for _, p := range mv.People {
		people[p.PersonID] = p
	}
	var rows [][]string
	for _, l := range []struct {
		what string
		who  []uuid.UUID
	}{
		{"gains admin", mv.Gains}, {"loses admin", mv.Loses}, {"is not in the target organisation", mv.Missing},
	} {
		for _, id := range l.who {
			rows = append(rows, []string{id.String(), strconv.Quote(people[id].DisplayName), l.what})
		}
	}
	return table(out, "PERSON\tNAME\tACCESS", rows)
}

// compareAccess prints whose access the upgrade changed, and who has access
// through an organisation role. A change it cannot explain is an error, so a
// script stops there.
func compareAccess(ctx context.Context, r adminRun) error {
	c, err := r.s.OperatorCompareAccess(ctx)
	if err != nil {
		return err
	}
	var changes, implicit [][]string
	for _, d := range c.Changes {
		changes = append(changes, []string{d.Project.String(), d.Person.String(), strconv.Quote(d.Name), d.Before, d.After})
	}
	for _, i := range c.Implicit {
		implicit = append(implicit, []string{i.Project.String(), i.Person.String(), strconv.Quote(i.Name), i.Before, "admin, as organisation " + i.OrgRole})
	}
	_, _ = fmt.Fprintf(r.out, "Roles that are not what they were before the upgrade: %d\n", len(changes))
	if err := table(r.out, "PROJECT\tPERSON\tNAME\tBEFORE\tNOW", changes); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(r.out, "\nAccess through a role in the organisation: %d\n", len(implicit))
	if err := table(r.out, "PROJECT\tPERSON\tNAME\tBEFORE\tNOW", implicit); err != nil {
		return err
	}
	r.log.Info("access_compared", "projects", c.Projects, "changes", len(changes), "implicit", len(implicit))
	if len(changes) > 0 {
		return fmt.Errorf("%d role(s) differ from before the upgrade", len(changes))
	}
	return nil
}

var adminCommands = []adminCommand{
	{"grant", checkGrant, runGrant},
	{"org-create", all(needName, func(o *AdminOptions) error {
		if o.Sub != "" && o.Issuer == "" {
			return errors.New("--issuer is required with --sub (or set RESONANS_JWT_ISSUER)")
		}
		return nil
	}), func(ctx context.Context, r adminRun) error {
		var owner *auth.Identity
		if r.person.Sub != "" {
			owner = &r.person
		}
		id, created, err := r.s.OperatorCreateOrg(ctx, r.o.Name, r.o.Slug, owner)
		if err != nil {
			return err
		}
		r.log.Info("organisation_created", "org", id, "created", created, "owner", owner != nil)
		fmt.Println(id)
		return nil
	}},
	{"org-rename", all(needOrg, func(o *AdminOptions) error {
		if o.Name == "" && o.Slug == "" {
			return errors.New("--name or --slug is required")
		}
		return nil
	}), inOrg(func(ctx context.Context, r adminRun, org uuid.UUID) error {
		changed, err := r.s.OperatorRenameOrg(ctx, org, r.o.Name, r.o.Slug)
		if err != nil {
			return err
		}
		r.log.Info("organisation_renamed", "org", org, "changed", changed)
		return nil
	})},
	{"org-owner", all(needOrg, needPerson), inOrg(func(ctx context.Context, r adminRun, org uuid.UUID) error {
		if err := r.s.OperatorSetOwner(ctx, org, r.person); err != nil {
			return err
		}
		r.log.Info("organisation_owner_set", "org", org)
		return nil
	})},
	{"invite", linking(needOrg, needEmail, needOrgRole), inOrg(invite)},
	{"org-deleted", all(), listDeletedOrganisations},
	{"org-restore", all(needOrg), inOrg(func(ctx context.Context, r adminRun, org uuid.UUID) error {
		changed, err := r.s.OperatorRestoreOrg(ctx, org)
		if err != nil {
			return err
		}
		r.log.Info("organisation_restored", "org", org, "changed", changed)
		return nil
	})},
	{"org-purge", all(needOrg), inOrg(func(ctx context.Context, r adminRun, org uuid.UUID) error {
		p, err := r.s.OperatorPurgeOrganisation(ctx, org)
		if err != nil {
			return err
		}
		r.log.Info("organisation_purged", "org", p.OrgID, "projects", len(p.Projects), "rows", p.Rows, "filesQueued", p.Files())
		return nil
	})},
	{"org-remove-member", all(needOrg, needPerson), inOrg(func(ctx context.Context, r adminRun, org uuid.UUID) error {
		if err := r.s.OperatorRemoveMember(ctx, org, r.person.Issuer, r.person.Sub, r.o.LastOwner); err != nil {
			return err
		}
		r.log.Info("organisation_member_removed_by_operator", "org", org)
		if r.o.LastOwner {
			r.ownerForced(org)
		}
		return nil
	})},
	{"project-create", all(needOrg, needName, func(o *AdminOptions) error {
		if o.ID != "" {
			if _, err := uuid.Parse(o.ID); err != nil {
				return fmt.Errorf("--id must be a uuid: %w", err)
			}
		}
		return nil
	}), inOrg(func(ctx context.Context, r adminRun, org uuid.UUID) error {
		var id uuid.UUID
		if r.o.ID != "" {
			var err error
			if id, err = uuid.Parse(r.o.ID); err != nil {
				return fmt.Errorf("--id must be a uuid: %w", err)
			}
		}
		pid, created, err := r.s.OperatorCreateProject(ctx, org, id, r.o.Name, r.o.Slug)
		if err != nil {
			return err
		}
		r.log.Info("project_created", "org", org, "project", pid, "created", created)
		fmt.Println(pid)
		return nil
	})},
	{"project-move", all(needProject, func(o *AdminOptions) error {
		if strings.TrimSpace(o.To) == "" {
			return errors.New("--to is required: the target organisation's id or slug")
		}
		return nil
	}), func(ctx context.Context, r adminRun) error {
		project, err := r.project()
		if err != nil {
			return err
		}
		to, err := r.s.OrgRef(ctx, r.o.To)
		if err != nil {
			return err
		}
		mv, err := r.s.OperatorMoveProject(ctx, project, to, orgs.MoveOptions{AddMissing: r.o.AddMissing, DryRun: r.o.DryRun, Slug: r.o.Slug})
		if err != nil {
			return err
		}
		r.log.Info("project_moved", "project", mv.ProjectID, "from", mv.From, "to", mv.To, "slug", mv.Slug, "slugTaken", mv.SlugTaken,
			"dryRun", mv.DryRun, "changed", !mv.DryRun && mv.From != mv.To, "missingMembers", len(mv.Missing), "addedMembers", len(mv.AddedMembers))
		return listMove(r.out, mv)
	}},
	{"project-deleted", all(), listDeletedProjects},
	{"access-compare", all(), compareAccess},
	{"project-restore", all(needProject), func(ctx context.Context, r adminRun) error {
		project, err := r.project()
		if err != nil {
			return err
		}
		changed, err := r.s.OperatorRestoreProject(ctx, project)
		if err != nil {
			return err
		}
		r.log.Info("project_restored", "project", project, "changed", changed)
		return nil
	}},
	{"project-purge", all(needProject), func(ctx context.Context, r adminRun) error {
		project, err := r.project()
		if err != nil {
			return err
		}
		p, err := r.s.OperatorPurgeProject(ctx, project)
		if err != nil {
			return err
		}
		r.log.Info("project_purged", "project", p.ProjectID, "rows", p.Rows, "filesQueued", p.Files)
		return nil
	}},
	{"person-erase", all(needPerson), func(ctx context.Context, r adminRun) error {
		done, err := r.s.OperatorErasePerson(ctx, r.person.Issuer, r.person.Sub, r.o.LastOwner)
		if err != nil {
			return err
		}
		r.log.Info("person_erased", "found", done.Found)
		for _, org := range done.Ownerless {
			r.ownerForced(org)
		}
		return nil
	}},
	{"password-link", linking(needEmail), passwordLink},
	{"person-remove-app", all(needEmail), func(ctx context.Context, r adminRun) error {
		person, err := r.s.OperatorRemoveApp(ctx, r.o.Email)
		if err != nil {
			return err
		}
		r.log.Warn("person_app_removed_by_operator", "person", person,
			"detail", "the app and the recovery codes are gone and every session has ended; signing in no longer asks for a code")
		return nil
	}},
	{"mail-check", checkMailCheck, func(ctx context.Context, r adminRun) error {
		m := r.cfg.Accounts.SMTP
		attrs := []any{"host", m.Host, "port", m.Port, "security", string(m.Security)}
		if err := r.s.OperatorCheckMail(ctx, mail.NewSMTP(m), r.o.To); err != nil {
			return fmt.Errorf("%s:%d (%s): %w", m.Host, m.Port, m.Security, err)
		}
		r.log.Info("mail_check_sent", append(attrs, "detail", "the mail server took the mail; look for it in the inbox and in the spam folder")...)
		return nil
	}},
}

// checkMailCheck needs one address and a mail server.
func checkMailCheck(o *AdminOptions, cfg *config.Config) error {
	if _, ok := users.NormalizeEmail(o.To); !ok {
		return errors.New("--to is required: the one address to send a test mail to")
	}
	if !cfg.Accounts.MailEnabled() {
		return errors.New("this installation has no mail server: set RESONANS_SMTP_HOST and RESONANS_MAIL_FROM first")
	}
	return nil
}

// checkGrant defaults the project to RESONANS_TENANT_ID, for a one-project
// install.
func checkGrant(o *AdminOptions, cfg *config.Config) error {
	if o.Project == "" {
		o.Project = cfg.TenantID
	}
	if err := needPerson(o); err != nil {
		return err
	}
	if _, err := uuid.Parse(strings.TrimSpace(o.Project)); err != nil {
		return fmt.Errorf("--project must be a project uuid (or set RESONANS_TENANT_ID in single-tenant mode): %w", err)
	}
	return nil
}

func runGrant(ctx context.Context, r adminRun) error {
	project, err := r.project()
	if err != nil {
		return err
	}
	if r.cfg.TenantID != "" && project.String() == r.cfg.TenantID {
		if _, err := r.s.EnsureProject(ctx, project); err != nil {
			return err
		}
	}
	res, err := r.s.OperatorGrant(ctx, project, r.person)
	if err != nil {
		return err
	}
	// The subject is personal data and stays out of the log.
	r.log.Info("admin_granted", "project", project, "person", res.PersonID, "personCreated", res.PersonCreated)
	if res.Disabled {
		r.log.Warn("admin_grant_person_disabled", "person", res.PersonID,
			"detail", "the role is recorded, but this person is blocked in the project or its organisation and cannot use it until unblocked")
	}
	return nil
}

func adminCommandNamed(cmd string) (adminCommand, error) {
	for _, c := range adminCommands {
		if c.name == cmd {
			return c, nil
		}
	}
	return adminCommand{}, fmt.Errorf("unknown admin command %q (one of %s)", cmd, strings.Join(AdminCommands, ", "))
}

// checkAdmin validates the flags before anything connects.
func checkAdmin(cmd string, o *AdminOptions, cfg *config.Config) error {
	c, err := adminCommandNamed(cmd)
	if err != nil {
		return err
	}
	return c.check(o, cfg)
}

// operator is what the operator's commands use of the organisations and of
// Resotone's own accounts.
type operator interface {
	OrgRef(ctx context.Context, ref string) (uuid.UUID, error)
	EnsureProject(ctx context.Context, id uuid.UUID) (bool, error)
	OperatorGrant(ctx context.Context, project uuid.UUID, id auth.Identity) (orgs.GrantResult, error)
	OperatorCreateOrg(ctx context.Context, name, slug string, owner *auth.Identity) (uuid.UUID, bool, error)
	OperatorRenameOrg(ctx context.Context, org uuid.UUID, name, slug string) (bool, error)
	OperatorSetOwner(ctx context.Context, org uuid.UUID, id auth.Identity) error
	OperatorInvite(ctx context.Context, org uuid.UUID, email, role string, replace bool) (orgs.Invitation, error)
	InvitationURL(token string) string
	OperatorDeletedOrganisations(ctx context.Context) ([]orgs.Organisation, error)
	OperatorRestoreOrg(ctx context.Context, org uuid.UUID) (bool, error)
	OperatorRemoveMember(ctx context.Context, org uuid.UUID, issuer, sub string, lastOwner bool) error
	OperatorCreateProject(ctx context.Context, org, id uuid.UUID, name, slug string) (uuid.UUID, bool, error)
	OperatorMoveProject(ctx context.Context, project, to uuid.UUID, o orgs.MoveOptions) (orgs.Move, error)
	OperatorDeletedProjects(ctx context.Context, org uuid.UUID) ([]orgs.DeletedProject, error)
	OperatorRestoreProject(ctx context.Context, project uuid.UUID) (bool, error)
	OperatorPurgeProject(ctx context.Context, project uuid.UUID) (orgs.Purged, error)
	OperatorPurgeOrganisation(ctx context.Context, org uuid.UUID) (orgs.OrgPurged, error)
	OperatorCompareAccess(ctx context.Context) (orgs.AccessComparison, error)
	OperatorErasePerson(ctx context.Context, issuer, sub string, lastOwner bool) (orgs.Erasure, error)
	OperatorPasswordLink(ctx context.Context, email string) (accounts.OperatorLink, error)
	OperatorRemoveApp(ctx context.Context, email string) (uuid.UUID, error)
	OperatorCheckMail(ctx context.Context, via mail.Sender, to string) error
}

// operators is the operator on a database.
type operators struct {
	*orgs.Store
	*accounts.Service
}

var _ operator = operators{}

func runAdmin(ctx context.Context, s operator, cmd string, o AdminOptions, cfg *config.Config, logger *slog.Logger) error {
	c, err := adminCommandNamed(cmd)
	if err != nil {
		return err
	}
	return c.run(ctx, adminRun{
		s: s, o: o, cfg: cfg, log: logger, out: os.Stdout,
		person: auth.Identity{Issuer: o.Issuer, Sub: strings.TrimSpace(o.Sub)},
	})
}
