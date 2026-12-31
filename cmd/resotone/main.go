// Command resotone is the server of Resotone, a headless CMS.
//
// Subcommands:
//
//	resotone              run the server (default)
//	resotone healthcheck  probe /healthz on PORT and exit 0/1 (distroless
//	                      HEALTHCHECK — no curl/wget in the image)
//	resotone admin ...    the operator's commands for people, organisations and projects
//	resotone mcp          serve the MCP tools on stdin/stdout (see docs/mcp.md)
//	resotone version      print the build version
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/30blackbirds/resotone/internal/app"
	"github.com/30blackbirds/resotone/internal/config"
	"github.com/30blackbirds/resotone/internal/mcpserver"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "healthcheck":
			os.Exit(healthcheck())
		case "migrate":
			os.Exit(runMigrate())
		case "admin":
			os.Exit(runAdmin(os.Args[2:]))
		case "seed":
			os.Exit(runSeed())
		case "richtext-backfill":
			os.Exit(runRichTextBackfill(os.Args[2:]))
		case "mcp":
			os.Exit(runMCP())
		case "slug-audit":
			os.Exit(runSlugAudit())
		case "help", "-h", "--help":
			usage(os.Stdout)
			return
		case "version", "--version":
			_, _ = fmt.Fprintln(os.Stdout, app.Version())
			return
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := app.Run(ctx); err != nil {
		slog.Error("resotone exited with error", "error", err)
		os.Exit(1)
	}
}

// healthcheck probes the local /healthz endpoint and exits accordingly.
// Distroless ships no shell/curl, so the container HEALTHCHECK invokes the
// binary itself in this mode.
func healthcheck() int {
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	if _, err := strconv.Atoi(port); err != nil {
		fmt.Fprintf(os.Stderr, "healthcheck: invalid PORT=%q\n", port)
		return 1
	}
	host := os.Getenv("HEALTHCHECK_HOST")
	if host == "" {
		host = "localhost"
	}

	timeout := 3 * time.Second
	if v := os.Getenv("HEALTHCHECK_TIMEOUT_MS"); v != "" {
		if ms, err := strconv.Atoi(v); err == nil && ms > 0 {
			timeout = time.Duration(ms) * time.Millisecond
		}
	}

	url := fmt.Sprintf("http://%s:%s/healthz", host, port)
	c := &http.Client{Timeout: timeout}
	// #nosec G704 -- localhost /healthz probe; host/port stammer fra betroet
	// container-env (HEALTHCHECK_HOST/PORT), ikke bruger-input. Standard
	// distroless-healthcheck-mønster.
	resp, err := c.Get(url) //nolint:noctx // kortlivet probe med client-timeout
	if err != nil {
		fmt.Fprintf(os.Stderr, "healthcheck: %v\n", err)
		return 1
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "healthcheck: status %d\n", resp.StatusCode)
		return 1
	}
	return 0
}

// runMigrate runs pending DB migrations and exits. The deploy runs this as a
// one-shot as the migrator-role before starting the server (CTO Option A).
func runMigrate() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.Migrate(ctx); err != nil {
		slog.Error("migrate failed", "error", err)
		return 1
	}
	return 0
}

// runSeed inserts the demo dataset (RESONANS_SEED_TENANT) and exits.
func runSeed() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.Seed(ctx); err != nil {
		slog.Error("seed failed", "error", err)
		return 1
	}
	return 0
}

// runAdmin handles `resotone admin <command>`: the operator's commands for
// people, organisations and projects. They need the database, so whoever can run
// them already controls the install.
func runAdmin(args []string) int {
	if len(args) == 0 || !slices.Contains(app.AdminCommands, args[0]) {
		fmt.Fprintf(os.Stderr, "admin: one of %s (see `resotone help`)\n", strings.Join(app.AdminCommands, ", "))
		return 2
	}
	cmd := args[0]
	var o app.AdminOptions
	fs := flag.NewFlagSet("admin "+cmd, flag.ContinueOnError)
	fs.StringVar(&o.Issuer, "issuer", "", "the identity provider's issuer URL (default RESONANS_JWT_ISSUER)")
	fs.StringVar(&o.Sub, "sub", "", "the `sub` claim in the person's token")
	fs.StringVar(&o.Project, "project", "", "project uuid (grant: default RESONANS_TENANT_ID in single-tenant mode)")
	fs.StringVar(&o.Project, "tenant", "", "the same as --project (the name before organisations)")
	fs.StringVar(&o.Org, "org", "", "organisation id or slug")
	fs.StringVar(&o.To, "to", "", "project-move: target organisation id or slug; mail-check: the address")
	fs.StringVar(&o.Name, "name", "", "display name")
	fs.StringVar(&o.Slug, "slug", "", "address (slug)")
	fs.StringVar(&o.ID, "id", "", "project-create: adopt this id (an existing tenant id)")
	fs.StringVar(&o.Email, "email", "", "invite, password-link, person-remove-app: the address the person signs in with")
	fs.StringVar(&o.Role, "role", "", "invite: owner, admin or member")
	fs.BoolVar(&o.Replace, "replace", false, "invite: take the place of an open invitation to the address")
	fs.BoolVar(&o.DryRun, "dry-run", false, "project-move: describe the move only")
	fs.BoolVar(&o.AddMissing, "add-missing-members", false, "project-move: make project members who are not in the target organisation members there")
	fs.BoolVar(&o.LastOwner, "last-owner", false, "org-remove-member, person-erase: remove the person even if they are the last owner")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(os.Stderr, "admin %s: unexpected argument %q\n", cmd, fs.Arg(0))
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.Admin(ctx, cmd, o); err != nil {
		slog.Error("admin failed", "command", cmd, "error", err)
		return 1
	}
	return 0
}

// runRichTextBackfill rewrites the rich text stored before 5.0 as Portable Text.
// Values it cannot read are reported and left alone. Dry-run unless --apply.
func runRichTextBackfill(args []string) int {
	apply := false
	for _, a := range args {
		switch a {
		case "--apply":
			apply = true
		default:
			fmt.Fprintf(os.Stderr, "richtext-backfill: unknown argument %q (only --apply)\n", a)
			return 2
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.RichTextBackfill(ctx, apply); err != nil {
		slog.Error("richtext-backfill failed", "error", err)
		return 1
	}
	return 0
}

// runSlugAudit lists stored slugs that create now rejects. Read-only.
func runSlugAudit() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.SlugAudit(ctx); err != nil {
		slog.Error("slug-audit failed", "error", err)
		return 1
	}
	return 0
}

func usage(w io.Writer) {
	_, _ = fmt.Fprintln(w, `resotone — headless CMS server

Usage:
  resotone              run the server
  resotone migrate      run pending DB migrations and exit (as migrator role)
  resotone admin grant [--issuer URL] --sub SUB [--project UUID]
                        make a person an admin of a project and a member of its
                        organisation: the first admin. Idempotent; creates the
                        person if they have not signed in yet
  resotone admin org-create --name NAME [--slug SLUG] [--sub SUB [--issuer URL]]
                        create an organisation (idempotent by slug), with an owner
  resotone admin org-rename --org ID|SLUG [--name NAME] [--slug SLUG]
  resotone admin org-owner --org ID|SLUG --sub SUB [--issuer URL]
                        make a person an owner (an organisation without one)
  resotone admin invite --org ID|SLUG --email ADDRESS --role owner|admin|member [--replace]
                        print a link, for you to send, that makes the person an
                        account and a member: the first owner where there is no
                        mail. Sends no mail. --replace makes a new link when the
                        address has an open invitation, and ends the earlier one
  resotone admin org-deleted
                        list the deleted organisations
  resotone admin org-restore --org ID|SLUG
  resotone admin org-purge --org ID|SLUG
                        remove a deleted organisation for good, its projects
                        included; their files are deleted by the running server
  resotone admin org-remove-member --org ID|SLUG --sub SUB [--issuer URL] [--last-owner]
                        remove a member; --last-owner also removes the last
                        owner (recovery: name a new one with org-owner)
  resotone admin project-create --org ID|SLUG --name NAME [--slug SLUG] [--id UUID]
                        create a project; --id adopts an existing tenant id
                        (refused for an organisation's id)
  resotone admin project-move --project UUID --to ID|SLUG [--slug SLUG] [--add-missing-members] [--dry-run]
                        move a project; --slug gives it another address there
                        and prints who gains and who loses access; --dry-run
                        only prints. Nothing changes when it is there already
  resotone admin project-deleted [--org ID|SLUG]
                        list the deleted projects
  resotone admin project-restore --project UUID
  resotone admin project-purge --project UUID
                        remove a deleted project for good; its files are
                        deleted by the running server
  resotone admin access-compare
                        after an upgrade from before organisations: print every
                        role that is not what it was, and who has access through
                        an organisation. Reads only; fails on a difference
  resotone admin person-erase --sub SUB [--issuer URL] [--last-owner]
                        remove a person everywhere and erase their personal
                        data; refused while they are the last owner of an
                        organisation, unless --last-owner is given
  resotone admin password-link --email ADDRESS
                        print a link, for you to send, to choose a new password
                        for a Resotone account; works once, for an hour. Sends
                        no mail
  resotone admin person-remove-app --email ADDRESS
                        remove the app and the recovery codes of a person who
                        signs in with Resotone's own account and lost both;
                        ends their sessions
  resotone admin mail-check --to ADDRESS
                        send one test mail through the configured mail server
                        now, and say what went wrong if it is not taken
  resotone seed         insert the demo dataset (RESONANS_SEED_TENANT) and exit
  resotone richtext-backfill [--apply]
                        store the rich text of documents and drafts from before
                        5.0 as Portable Text (dry-run unless --apply; as migrator role)
  resotone slug-audit   list stored slugs that create now rejects (read-only; as migrator role)
  resotone mcp          serve the MCP tools on stdin/stdout (env: RESOTONE_URL, RESOTONE_API_KEY; docs/mcp.md)
  resotone healthcheck  probe /healthz on $PORT and exit 0 (ok) / 1 (fail)
  resotone version      print the build version
  resotone help         show this message`)
}

// runMCP serves the MCP tools over stdio. stdout carries protocol messages
// only; the log goes to stderr and never holds a key, an argument or a result.
func runMCP() int {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	apiKey, keyErr := config.Secret("RESOTONE_API_KEY")
	deliveryToken, tokenErr := config.Secret("RESOTONE_DELIVERY_TOKEN")
	if err := errors.Join(keyErr, tokenErr); err != nil {
		fmt.Fprintln(os.Stderr, "mcp:", err)
		return 2
	}
	client, err := mcpserver.NewClient(mcpserver.Config{
		BaseURL:       os.Getenv("RESOTONE_URL"),
		APIKey:        apiKey,
		Tenant:        os.Getenv("RESOTONE_TENANT_ID"),
		DeliveryToken: deliveryToken,
		UploadDir:     os.Getenv("RESOTONE_UPLOAD_DIR"),
		Version:       app.Version(),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "mcp:", err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := mcpserver.New(client, log).Serve(ctx, os.Stdin, os.Stdout); err != nil && ctx.Err() == nil {
		log.Error("mcp stopped", "error", err)
		return 1
	}
	return 0
}
