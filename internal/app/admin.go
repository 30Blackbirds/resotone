package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/config"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/persistence"
)

// AdminOptions are the flags of `resotone admin <command>`. Each command reads
// the ones it needs.
type AdminOptions struct {
	Issuer, Sub        string // a person, by identity
	Project            string // a project id (grant also reads RESONANS_TENANT_ID)
	Org, To            string // an organisation, by id or slug
	Name, Slug, ID     string
	DryRun, AddMissing bool
}

// AdminCommands are the operator's commands, for usage text and dispatch.
var AdminCommands = []string{
	"grant", "org-create", "org-rename", "org-owner", "org-restore", "org-remove-member",
	"project-create", "project-move", "project-restore", "person-erase",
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
	if err := runAdmin(ctx, orgs.NewStore(pool), cmd, o, cfg, logger); err != nil {
		return fmt.Errorf("admin %s: %w", cmd, err)
	}
	return nil
}

// checkAdmin validates the flags before anything connects.
func checkAdmin(cmd string, o *AdminOptions, cfg *config.Config) error {
	needPerson := func() error {
		if o.Issuer == "" {
			return errors.New("--issuer is required (or set RESONANS_JWT_ISSUER)")
		}
		if strings.TrimSpace(o.Sub) == "" {
			return errors.New("--sub is required: the `sub` claim the provider puts in this person's token")
		}
		return nil
	}
	needOrg := func() error {
		if strings.TrimSpace(o.Org) == "" {
			return errors.New("--org is required: the organisation's id or slug")
		}
		return nil
	}
	needProject := func() error {
		if _, err := uuid.Parse(strings.TrimSpace(o.Project)); err != nil {
			return fmt.Errorf("--project must be a project uuid: %w", err)
		}
		return nil
	}
	switch cmd {
	case "grant":
		if o.Project == "" {
			o.Project = cfg.TenantID
		}
		if err := needPerson(); err != nil {
			return err
		}
		if _, err := uuid.Parse(strings.TrimSpace(o.Project)); err != nil {
			return fmt.Errorf("--project must be a project uuid (or set RESONANS_TENANT_ID in single-tenant mode): %w", err)
		}
	case "org-create":
		if strings.TrimSpace(o.Name) == "" {
			return errors.New("--name is required")
		}
		if o.Sub != "" && o.Issuer == "" {
			return errors.New("--issuer is required with --sub (or set RESONANS_JWT_ISSUER)")
		}
	case "org-rename":
		if err := needOrg(); err != nil {
			return err
		}
		if o.Name == "" && o.Slug == "" {
			return errors.New("--name or --slug is required")
		}
	case "org-owner", "org-remove-member":
		if err := needOrg(); err != nil {
			return err
		}
		return needPerson()
	case "org-restore":
		return needOrg()
	case "project-create":
		if err := needOrg(); err != nil {
			return err
		}
		if strings.TrimSpace(o.Name) == "" {
			return errors.New("--name is required")
		}
		if o.ID != "" {
			if _, err := uuid.Parse(o.ID); err != nil {
				return fmt.Errorf("--id must be a uuid: %w", err)
			}
		}
	case "project-move":
		if err := needProject(); err != nil {
			return err
		}
		if strings.TrimSpace(o.To) == "" {
			return errors.New("--to is required: the target organisation's id or slug")
		}
	case "project-restore":
		return needProject()
	case "person-erase":
		return needPerson()
	default:
		return fmt.Errorf("unknown admin command %q (one of %s)", cmd, strings.Join(AdminCommands, ", "))
	}
	return nil
}

// operator is the part of orgs.Store the operator's commands use.
type operator interface {
	OrgRef(ctx context.Context, ref string) (uuid.UUID, error)
	EnsureProject(ctx context.Context, id uuid.UUID) (bool, error)
	OperatorGrant(ctx context.Context, project uuid.UUID, id auth.Identity) (orgs.GrantResult, error)
	OperatorCreateOrg(ctx context.Context, name, slug string, owner *auth.Identity) (uuid.UUID, bool, error)
	OperatorRenameOrg(ctx context.Context, org uuid.UUID, name, slug string) error
	OperatorSetOwner(ctx context.Context, org uuid.UUID, id auth.Identity) error
	OperatorRestoreOrg(ctx context.Context, org uuid.UUID) error
	OperatorRemoveMember(ctx context.Context, org uuid.UUID, issuer, sub string) error
	OperatorCreateProject(ctx context.Context, org, id uuid.UUID, name, slug string) (uuid.UUID, bool, error)
	OperatorMoveProject(ctx context.Context, project, to uuid.UUID, addMissing, dryRun bool) (orgs.Move, error)
	OperatorRestoreProject(ctx context.Context, project uuid.UUID) error
	OperatorErasePerson(ctx context.Context, issuer, sub string) (bool, error)
}

var _ operator = (*orgs.Store)(nil)

func runAdmin(ctx context.Context, s operator, cmd string, o AdminOptions, cfg *config.Config, logger *slog.Logger) error {
	person := auth.Identity{Issuer: o.Issuer, Sub: strings.TrimSpace(o.Sub)}
	switch cmd {
	case "grant":
		project := uuid.MustParse(strings.TrimSpace(o.Project))
		if cfg.TenantID != "" && project.String() == cfg.TenantID {
			if _, err := s.EnsureProject(ctx, project); err != nil {
				return err
			}
		}
		res, err := s.OperatorGrant(ctx, project, person)
		if err != nil {
			return err
		}
		// The subject is personal data and stays out of the log.
		logger.Info("admin_granted", "project", project, "person", res.PersonID, "personCreated", res.PersonCreated)
		if res.Disabled {
			logger.Warn("admin_grant_person_disabled", "person", res.PersonID,
				"detail", "the role is recorded, but this person is blocked in the project or its organisation and cannot use it until unblocked")
		}
	case "org-create":
		var owner *auth.Identity
		if person.Sub != "" {
			owner = &person
		}
		id, created, err := s.OperatorCreateOrg(ctx, o.Name, o.Slug, owner)
		if err != nil {
			return err
		}
		logger.Info("organisation_created", "org", id, "created", created, "owner", owner != nil)
		fmt.Println(id)
	case "org-rename":
		org, err := s.OrgRef(ctx, o.Org)
		if err != nil {
			return err
		}
		if err := s.OperatorRenameOrg(ctx, org, o.Name, o.Slug); err != nil {
			return err
		}
		logger.Info("organisation_renamed", "org", org)
	case "org-owner":
		org, err := s.OrgRef(ctx, o.Org)
		if err != nil {
			return err
		}
		if err := s.OperatorSetOwner(ctx, org, person); err != nil {
			return err
		}
		logger.Info("organisation_owner_set", "org", org)
	case "org-restore":
		org, err := s.OrgRef(ctx, o.Org)
		if err != nil {
			return err
		}
		if err := s.OperatorRestoreOrg(ctx, org); err != nil {
			return err
		}
		logger.Info("organisation_restored", "org", org)
	case "org-remove-member":
		org, err := s.OrgRef(ctx, o.Org)
		if err != nil {
			return err
		}
		if err := s.OperatorRemoveMember(ctx, org, person.Issuer, person.Sub); err != nil {
			return err
		}
		logger.Warn("organisation_member_removed_by_operator", "org", org,
			"detail", "an owner removed this way may leave the organisation without one; name one with `resotone admin org-owner`")
	case "project-create":
		org, err := s.OrgRef(ctx, o.Org)
		if err != nil {
			return err
		}
		var id uuid.UUID
		if o.ID != "" {
			id = uuid.MustParse(o.ID)
		}
		pid, created, err := s.OperatorCreateProject(ctx, org, id, o.Name, o.Slug)
		if err != nil {
			return err
		}
		logger.Info("project_created", "org", org, "project", pid, "created", created)
		fmt.Println(pid)
	case "project-move":
		to, err := s.OrgRef(ctx, o.To)
		if err != nil {
			return err
		}
		mv, err := s.OperatorMoveProject(ctx, uuid.MustParse(strings.TrimSpace(o.Project)), to, o.AddMissing, o.DryRun)
		if err != nil {
			return err
		}
		logger.Info("project_moved", "project", mv.ProjectID, "from", mv.From, "to", mv.To, "slug", mv.Slug,
			"dryRun", mv.DryRun, "missingMembers", len(mv.Missing), "addedMembers", len(mv.AddedMembers))
	case "project-restore":
		project := uuid.MustParse(strings.TrimSpace(o.Project))
		if err := s.OperatorRestoreProject(ctx, project); err != nil {
			return err
		}
		logger.Info("project_restored", "project", project)
	case "person-erase":
		found, err := s.OperatorErasePerson(ctx, person.Issuer, person.Sub)
		if err != nil {
			return err
		}
		logger.Info("person_erased", "found", found)
	}
	return nil
}
