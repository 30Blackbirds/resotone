// Package app wires the Resotone CMS: config -> otel -> jwt -> db/migrate ->
// content store -> REST router -> graceful shutdown. It mirrors the boot
// structure of the permissions/notifications Go services.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/apiref"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/backfill"
	"github.com/30blackbirds/resotone/internal/bridge"
	"github.com/30blackbirds/resotone/internal/comments"
	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/config"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/delivery"
	"github.com/30blackbirds/resotone/internal/duplicate"
	"github.com/30blackbirds/resotone/internal/gettingstarted"
	"github.com/30blackbirds/resotone/internal/httpapi"
	"github.com/30blackbirds/resotone/internal/installation"
	"github.com/30blackbirds/resotone/internal/jobs"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/observability"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/ratelimit"
	"github.com/30blackbirds/resotone/internal/retention"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/schema/fixture"
	"github.com/30blackbirds/resotone/internal/seed"
	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/users"
	"github.com/30blackbirds/resotone/internal/webhooks"
)

// version and revision are stamped via -ldflags at build time. revision is the
// full git sha the image was built from. /healthz exposes both so the RUNNING
// process can be asked what it is, without trusting compose, the deploy agent
// or a mutable tag — "does prod run the reviewed code?" must be answerable from
// outside the deploy system (Beslutning AJ).
var (
	version  = "0.0.0"
	revision = "unknown"
)

const shutdownTimeout = 10 * time.Second

// Run boots the service and blocks until ctx is canceled (SIGINT/SIGTERM) or
// the HTTP server fails fatally.
func Run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	stdout := newStdoutLogger(cfg.LogLevel, cfg.OTelServiceName, cfg.NodeEnv)

	logNodeEnv(stdout, cfg.NodeEnv, cfg.NodeEnvDefaulted)

	providers, err := observability.Setup(ctx, observability.Options{
		ServiceName: cfg.OTelServiceName,
		Version:     version,
		Environment: cfg.NodeEnv,
	}, stdout)
	if err != nil {
		return fmt.Errorf("observability setup: %w", err)
	}
	logger := providers.Logger
	defer func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := providers.Shutdown(shutCtx); err != nil {
			logger.Warn("observability_shutdown_error", "err", err)
		}
	}()
	logger.Info("observability_initialized", "otel", observability.Enabled())

	release := cfg.SentryRelease
	if release == "" {
		release = "resotone@" + version
	}
	errorCapture, err := observability.InitSentry(observability.SentryOptions{
		DSN:         cfg.SentryDSN,
		Environment: cfg.SentryEnvironment,
		Release:     release,
	})
	if err != nil {
		return fmt.Errorf("error capture setup: %w", err)
	}
	defer errorCapture.Flush(2 * time.Second)
	logger.Info("error_capture_initialized", "sentry", errorCapture.Enabled())
	// Optional settings that were wrong and fell back to their default, one
	// line each (US-R387). A wrong required setting never gets here.
	for _, w := range cfg.Warnings {
		logger.Warn("config_setting_ignored", "detail", w)
	}

	// --- JWT verifier (Beslutning D + K) ---
	// Dev auth is a positive opt-in (RESONANS_DEV_AUTH=1), never the absence of
	// NODE_ENV=production: the check runs before anything is served.
	editorDevAuth, err := cfg.EditorDevAuth()
	if err != nil {
		return err
	}
	deliveryDevAuth, err := cfg.DeliveryDevAuth()
	if err != nil {
		return err
	}
	var verifier auth.Verifier
	if editorDevAuth {
		// Named event, so an environment can be MEASURED for dev auth in its logs.
		logger.Warn("dev_auth_active", "surface", "editor", "header", "X-Dev-Tenant",
			"detail", "RESONANS_DEV_AUTH=1 and no JWT config — JWT auth DISABLED (dev/test only)")
	} else if cfg.AuthEnabled() {
		if cfg.DevAuth {
			logger.Warn("RESONANS_DEV_AUTH=1 ignored for the editor API: JWT is configured, X-Dev-Tenant is not read")
		}
		verifier, err = auth.NewVerifier(ctx, auth.VerifierConfig{
			Issuer:               cfg.JWTIssuer,
			JWKSURL:              cfg.JWKSURL,
			Audience:             cfg.JWTAudience,
			TenantClaim:          cfg.TenantClaim,
			RoleClaim:            cfg.RoleClaim,
			RoleMap:              cfg.RoleMap,
			FixedTenant:          cfg.TenantID,
			AllowUnverifiedEmail: cfg.AllowUnverifiedEmail,
			SecondStep:           cfg.SecondStep,
		})
		if err != nil {
			return fmt.Errorf("jwt verifier: %w", err)
		}
		tenantFrom := "claim " + cfg.TenantClaim
		if cfg.TenantID != "" {
			tenantFrom = "single-tenant " + cfg.TenantID
		}
		logger.Info("jwt_verifier_active", "issuer", cfg.JWTIssuer, "audience", cfg.JWTAudience,
			"tenant", tenantFrom, "roleClaim", cfg.RoleClaim, "roleMapEntries", len(cfg.RoleMap))
		// A waiver nobody can see is worse than no waiver: it looks like the
		// default. Config refuses plain http for the trust anchor in production,
		// so reaching this line means someone declared the opt-in on purpose —
		// and the log has to say so every boot, naming the URL.
		if cfg.IsProduction() && cfg.AllowInsecureJWKS {
			logger.Warn("insecure_jwks_waived",
				"jwksUrl", cfg.JWKSURL,
				"why", "RESONANS_ALLOW_INSECURE_JWKS=1 — the signing keys are fetched without transport integrity, so anyone on the path can substitute them")
		}
	}

	// --- Content store (Beslutning K — own content-DB, multi-tenant + RLS) ---
	var (
		store        content.Store
		commentStore comments.Store
		guideStore   gettingstarted.Store
		pool         *pgxpool.Pool
		// The entries of Activity, and the log the memory stores write them to,
		// which is nil with a database.
		entries   activity.Store
		memoryLog *activity.MemoryStore
	)
	switch {
	case cfg.DatabaseURL != "":
		pool, err = persistence.NewPool(ctx, cfg.DatabaseURL)
		if err != nil {
			return fmt.Errorf("connect db: %w", err)
		}
		defer pool.Close()

		role, bypassesRLS, roleErr := persistence.ConnectedRole(ctx, pool)
		if err := checkDBRole(logger, cfg.IsProduction(), role, bypassesRLS, roleErr); err != nil {
			return err
		}

		// In production the server connects as the NOBYPASSRLS app-role, which
		// has no DDL privileges — migrations run via the `resotone migrate`
		// one-shot as the BYPASSRLS migrator-role (CTO deploy-wiring, Option A).
		// In dev the single role owns the schema, so auto-migrate for convenience.
		if cfg.IsProduction() {
			logger.Info("boot migrations skipped in production — run `resotone migrate` (migrator role) before deploy")
		} else {
			applied, err := persistence.Migrate(ctx, pool)
			if err != nil {
				return fmt.Errorf("migrate: %w", err)
			}
			if len(applied) > 0 {
				logger.Info("migrations_applied", "migrations", applied)
			}
		}
		entries = activity.NewPostgresStore(pool)
		store = content.NewPostgresStore(pool)
		commentStore = comments.NewPostgresStore(pool)
		guideStore = gettingstarted.NewPostgresStore(pool)
	case cfg.IsProduction():
		// The in-memory store loses all content on restart AND does not enforce
		// RLS — refuse to boot rather than degrade tenant isolation silently.
		return errors.New(
			"DATABASE_URL not set in production — refusing to start with a non-persistent in-memory content store",
		)
	default:
		logger.Warn("DATABASE_URL not set — using in-memory content store (dev/test only)")
		memoryLog = activity.NewMemoryStore()
		entries = memoryLog
		memory := content.NewMemoryStore()
		memory.SetActivity(memoryLog)
		store = memory
		memoryComments := comments.NewMemoryStore(memory.Binned)
		memoryComments.SetActivity(memoryLog, memory.Title)
		commentStore = memoryComments
		guideStore = gettingstarted.NewMemoryStore()
	}

	// --- Delivery without a key, in development ---
	// Decided above with the editor gate (DeliveryDevAuth), before any I/O.
	if deliveryDevAuth {
		logger.Warn("dev_auth_active", "surface", "delivery", "header", "X-Scope-OrgID",
			"detail", "RESONANS_DEV_AUTH=1 — /delivery trusts the header of a request without a key (dev/test only)")
	}

	// --- Content model: each project's components, from the database (M3) ---
	var componentStore components.Store
	if pool != nil {
		componentStore = components.NewPostgresStore(pool)
	} else {
		mem, _ := store.(*content.MemoryStore)
		componentStore = components.NewMemoryStore(mem)
	}
	registries := &components.Registries{Store: componentStore}
	componentSvc := &components.Service{Store: componentStore, Changed: registries.Invalidate}
	if len(cfg.SchemaPacks) > 0 {
		logger.Warn("schema_packs_ignored", "packs", strings.Join(cfg.SchemaPacks, ","),
			"detail", "RESONANS_SCHEMA_PACKS is no longer read: components are stored per project, and migration 0020 copied the demo types into every project that had documents of them")
	}

	// --- Media (Fase 3): asset store + storage backend + optional video plugin ---
	var mediaStore media.Store
	if pool != nil {
		mediaStore = media.NewPostgresStore(pool)
	} else {
		memoryMedia := media.NewMemoryStore()
		memoryMedia.SetActivity(memoryLog)
		mediaStore = memoryMedia
	}
	backendName, err := cfg.StorageBackendName()
	if err != nil {
		return err
	}
	var backend media.StorageBackend
	switch backendName {
	case "bunny":
		backend = media.NewBunnyBackend(cfg.StorageEndpoint, cfg.StorageZone, cfg.StorageKey)
	case "disk":
		disk, err := media.NewDiskBackend(cfg.StorageDir)
		if err != nil {
			return err
		}
		backend = disk
	default:
		logger.Warn("no asset storage configured — using the in-memory backend (dev/test); uploads are lost on restart")
		backend = media.NewMemoryBackend()
	}
	logger.Info("storage_backend", "backend", backend.Name(), "cdnBase", cfg.CDNBase)
	// Serve asset bytes ourselves when no CDN holds them. Bunny is a ByteServer
	// on purpose NOT: with a pull-zone configured the CDN answers these URLs and
	// mounting an origin route would only invite traffic past it. The same
	// server makes each new image's WebP and AVIF versions ahead of the first
	// request (US-R277).
	var assetServer *media.AssetServer
	if server, ok := backend.(media.ByteServer); ok {
		cache, err := newVariantCache(cfg, backendName, logger)
		if err != nil {
			return err
		}
		assetServer = media.NewAssetServer(server, mediaStore, []media.AssetOption{media.WithVariantCache(cache)}, media.WithWarmLogger(logger), media.WithWarmFailed(flagFailedVariants(mediaStore, logger)))
	}
	// --- Per-tenant settings (content profile) ---
	var settingsStore settings.Store
	if pool != nil {
		settingsStore = settings.NewPostgresStore(pool)
	} else {
		memorySettings := settings.NewMemoryStore()
		memorySettings.SetActivity(memoryLog)
		settingsStore = memorySettings
		if mem, ok := store.(*content.MemoryStore); ok {
			mem.SetApprovalRequired(func(ctx context.Context, tenant uuid.UUID) bool {
				on, _ := settingsStore.ApprovalRequired(ctx, tenant)
				return on
			})
		}
	}

	mediaSvc := media.NewService(mediaStore, backend, newURLBuilder(cfg.CDNBase, backend), mediaOptions(mediaStore, store, settingsStore, cfg, assetServer, logger)...)

	var videoProvider media.VideoProvider
	if cfg.VideoProvider != "" {
		vp, ok := media.ProviderByName(cfg.VideoProvider)
		if !ok {
			return fmt.Errorf("unknown video provider %q", cfg.VideoProvider)
		}
		videoProvider = vp
		logger.Info("video_plugin_enabled", "provider", vp.Name())
	}

	componentSvc.Zone = func(ctx context.Context, project uuid.UUID) (*time.Location, error) {
		return settings.OwnZone(ctx, settingsStore, project)
	}
	languages := func(ctx context.Context, project uuid.UUID) (settings.Languages, error) {
		return settings.ProjectLanguages(ctx, settingsStore, project, cfg.DefaultLocale)
	}
	componentSvc.Languages = func(ctx context.Context, project uuid.UUID) ([]string, error) {
		l, err := languages(ctx, project)
		return l.All, err
	}

	// --- Users: Resotone's own record of who may do what ---
	var userStore auth.UserStore
	var userAdmin users.Admin // nil without a database: the user routes answer 501
	var keyAdmin users.KeyAdmin
	var invitations users.InvitationAdmin // nil without a database: the routes answer 501
	// Organisations, projects and people (redesign PR 1). Roles come from the
	// memberships; the per-tenant user tables of earlier releases are kept,
	// read-only, for one release. API keys stay where they are, but verify only
	// while their project is live.
	var orgStore *orgs.Store
	if pool != nil {
		orgStore = newOrgStore(pool, componentStore, cfg)
		if cfg.TenantID != "" {
			single := uuid.MustParse(cfg.TenantID)
			orgStore.Single = single
			created, err := orgStore.EnsureProject(ctx, single)
			if err != nil {
				return fmt.Errorf("single-tenant project: %w", err)
			}
			if created {
				logger.Info("single_tenant_project_created", "project", cfg.TenantID)
			}
		}
		legacy := orgStore.Legacy()
		keyStore := users.NewPostgresStore(pool)
		keyStore.MaxKeys = cfg.MaxKeysPerProject
		keys := orgs.LiveKeys{KeyAdmin: keyStore, Projects: orgStore}
		userStore, userAdmin, keyAdmin, invitations = orgStore, legacy, keys, legacy
	} else {
		mem := users.NewMemoryStore()
		mem.SetActivity(memoryLog)
		mem.MaxKeys = cfg.MaxKeysPerProject
		userStore, keyAdmin = mem, mem
	}
	if cfg.RoleClaimGrants {
		logger.Warn("role_claim_grants_enabled",
			"detail", "RESONANS_ROLE_CLAIM_GRANTS=1 — a role claim from the identity provider can raise a user's role above the one assigned in Resotone")
	}

	if cfg.SecondStepRequired {
		logger.Info("second_step_required", "timeClaim", cfg.SecondStep.Time, "methodClaim", cfg.SecondStep.Method,
			"methods", cfg.SecondStep.Methods)
	}

	// The provider's UserInfo endpoint, asked for a verified email when an
	// invitation could match and the access token carries none (ADR 0002).
	var userInfo auth.EmailLookup
	if verifier != nil {
		userInfo = auth.NewUserInfo(auth.UserInfoConfig{
			Issuer:    cfg.JWTIssuer,
			Endpoint:  cfg.UserInfoURL,
			AllowHTTP: !cfg.IsProduction() || cfg.AllowInsecureJWKS,
		})
	}

	var orgAPI *orgs.API // nil without a database: the routes answer 501
	if orgStore != nil {
		orgAPI = &orgs.API{Store: orgStore, Creation: cfg.OrgCreation, UserInfo: userInfo, ActivityDays: cfg.ActivityRetentionDays, Logger: logger}
	}

	// --- Resotone's own accounts and mail (redesign PR 2) ---
	accountsAPI, stopMail, err := newAccounts(ctx, cfg, pool, orgStore, verifier != nil, logger)
	if err != nil {
		return err
	}
	defer stopMail()
	if orgAPI != nil && accountsAPI != nil {
		orgAPI.Links = accountsAPI.Service
	}

	// --- Webhook targets ---
	listSvc, tagSvc := taxonomy(pool, store, mediaStore, componentSvc, memoryLog, logger)
	registries.Lists = listSvc.Store

	webhookSvc, webhookQueue, err := newWebhookService(cfg.WebhookKey, pool, store, componentStore, registries, memoryLog, logger)
	if err != nil {
		return err
	}
	webhookGuard := webhooks.Guard{AllowPrivate: cfg.WebhookAllowPrivate}
	webhookSvc.Guard = webhookGuard
	if cfg.WebhookAllowPrivate {
		logger.Warn("webhook_private_targets_allowed",
			"detail", "RESONANS_WEBHOOK_ALLOW_PRIVATE=1 — webhook targets may point at private and loopback addresses and use plain http (development only)")
	}
	// The dispatcher runs in this process and stops with it: a request in
	// flight at shutdown finishes or times out, and whatever it could not
	// record is sent again by the next process when its lease runs out.
	dispatcher := webhooks.NewDispatcher(webhookQueue, webhookSvc,
		webhooks.NewGuardedSender(webhookGuard, webhooks.DefaultTimeout), webhooks.DefaultPolicy(), logger)
	dispatchCtx, stopDispatcher := context.WithCancel(ctx)
	dispatcherDone := make(chan struct{})
	go func() {
		defer close(dispatcherDone)
		dispatcher.Run(dispatchCtx)
	}()
	defer func() {
		stopDispatcher()
		<-dispatcherDone
	}()

	// Stored files whose record is gone (a file removed for good, the old bytes
	// of a replace, a purged project) are deleted here, and tried again while
	// the storage backend fails.
	deletionsCtx, stopDeletions := context.WithCancel(ctx)
	deletionsDone := make(chan struct{})
	go func() {
		defer close(deletionsDone)
		mediaSvc.RunDeletions(deletionsCtx, media.DeletionInterval)
	}()
	defer func() {
		stopDeletions()
		<-deletionsDone
	}()

	// What has been in the bin longer than the retention period is removed
	// for good here; its stored files go through the deletion queue above.
	if sweeper := binSweeper(cfg, orgStore, store, mediaStore, logger); sweeper != nil {
		binCtx, stopBin := context.WithCancel(httpapi.ServerContext(ctx, registries, cfg.DefaultLocale))
		binDone := make(chan struct{})
		go func() {
			defer close(binDone)
			sweeper.Run(binCtx, retention.Interval)
		}()
		defer func() {
			stopBin()
			<-binDone
		}()
	}

	// Old entries of Activity are removed here, whatever the bin keeps.
	if cleaner := activityCleaner(cfg, entries, logger); cleaner != nil {
		activityCtx, stopActivity := context.WithCancel(ctx)
		activityDone := make(chan struct{})
		go func() {
			defer close(activityDone)
			cleaner.Run(activityCtx, retention.Interval)
		}()
		defer func() {
			stopActivity()
			<-activityDone
		}()
	}

	// What each project uses is counted in memory and written now and then. The
	// last write is after the server has answered every call.
	usage := newUsage(pool, orgStore, settingsStore, mediaSvc, logger)
	defer usage.run(ctx)()

	// Scheduled publishes (US-R133) run in this process like the dispatcher;
	// the store makes each one run once across processes.
	if ed, ok := store.(content.Editorial); ok {
		// Read anew for each publish: one that fails a rule is not tried again,
		// so the rule must not come from a model another process just changed.
		fresh := &components.Registries{Store: componentStore, Lists: listSvc.Store, TTL: -1}
		scheduleCtx, stopSchedules := context.WithCancel(httpapi.ServerContext(ctx, registries, cfg.DefaultLocale))
		schedulesDone := make(chan struct{})
		go func() {
			defer close(schedulesDone)
			content.RunSchedules(scheduleCtx, ed, httpapi.ScheduleCheck(httpapi.Deps{Store: store, Schemas: fresh, Media: mediaSvc, Lists: listSvc, Settings: settingsStore, DefaultLocale: cfg.DefaultLocale}), content.ScheduleInterval, logger)
		}()
		defer func() {
			stopSchedules()
			<-schedulesDone
		}()
	}

	// Exports and copies of projects are made in this process too; the store
	// lets one work on each. At shutdown the one in hand is given back.
	exports, jobRunner := newJobs(pool, orgStore, duplicate.Model{Components: componentStore, Lists: listSvc.Store}, backend, errorCapture.CaptureError, logger)
	if jobRunner != nil {
		jobCtx, stopJobs := context.WithCancel(ctx)
		jobsDone := make(chan struct{})
		go func() {
			defer close(jobsDone)
			jobRunner.Run(jobCtx, jobs.Interval)
		}()
		defer func() {
			stopJobs()
			<-jobsDone
		}()
	}

	// --- Editor REST router (tenant-scoped, JWT-gated) ---
	apiRouter := httpapi.NewRouter(httpapi.Deps{
		DefaultLocale:      cfg.DefaultLocale,
		Store:              store,
		Comments:           commentStore,
		Activity:           entries,
		ActivityDays:       cfg.ActivityRetentionDays,
		Usage:              usage.store,
		GettingStarted:     guideStore,
		Schemas:            registries,
		Components:         componentSvc,
		Media:              mediaSvc,
		Video:              videoProvider,
		Verifier:           verifier,
		Users:              userStore,
		UserAdmin:          userAdmin,
		Keys:               keyAdmin,
		Invitations:        invitations,
		UserInfo:           userInfo,
		Orgs:               orgAPI,
		Accounts:           accountsAPI,
		Installation:       &installation.API{Settings: cfg.Installation, Version: version},
		DevHeader:          editorDevAuth,
		DevProject:         devProjects(orgStore, orgStore != nil && cfg.DevProjects()),
		FixedProject:       cfg.TenantID != "",
		Webhooks:           webhookSvc,
		Exports:            exports,
		ClaimGrants:        cfg.RoleClaimGrants,
		SecondStepRequired: cfg.SecondStepRequired,
		Settings:           settingsStore,
		Lists:              listSvc,
		Tags:               tagSvc,
		PreviewSecret:      cfg.PreviewSecret,
		Assets:             &mediaAssetResolver{media: mediaSvc},
		Logger:             logger,
	})

	// --- Delivery read router (published-only, service-auth'd) ---
	deliveryRouter := delivery.NewRouter(delivery.Deps{
		Store:     store,
		Schemas:   registries,
		Assets:    &mediaAssetResolver{media: mediaSvc},
		Keys:      keyAdmin,
		WrongKeys: ratelimit.PerSource(cfg.DeliveryLimit, cfg.Accounts.TrustedProxies, time.Now),
		// Only the dev opt-in, decided before any I/O above, opens the header.
		TrustHeaderWithoutToken: deliveryDevAuth,
		PreviewSecret:           cfg.PreviewSecret,
		DefaultLocale:           cfg.DefaultLocale,
		Languages:               languages,
		Projects:                projectGate(orgStore),
		Used:                    usage.delivered,
		Logger:                  logger,
	})

	mux := http.NewServeMux()
	mux.Handle("/api/", apiRouter)
	mux.Handle("/delivery/", deliveryRouter)

	if assetServer != nil {
		mux.Handle("GET "+media.AssetPath+"{key...}", usage.files(assetServer))
		logger.Info("asset_route_mounted", "path", media.AssetPath)
	}
	// Visual-editing bridge script (public, no tenant data).
	mux.Handle(bridge.Path, bridge.Handler())
	mux.Handle(bridge.PathV2, bridge.HandlerV2())

	// API reference: the OpenAPI document and a page that renders it. Public
	// and no tenant data, like the bridge above -- an API description that
	// needs a JWT is not one anyone outside can read, and /api/ has no auth
	// exemptions (measured). Mounted on the OUTER mux for that reason.
	mux.HandleFunc("GET "+apiref.PagePath+"{$}", apiref.Page)
	mux.HandleFunc("GET "+apiref.SpecPath, apiref.Spec)
	// The renderer bundle is read ONCE here rather than per request, so
	// whether it is installed is answered in this log line instead of by the
	// first reader who loads the page. An absent renderer is not fatal: the
	// specification is served either way, and the page says what is missing.
	apiAsset := apiref.Load()
	mux.HandleFunc("GET "+apiref.RendererPath, apiAsset.Renderer)
	if ok, detail := apiAsset.Describe(); ok {
		logger.Info("api_reference_renderer", "state", "present", "detail", detail)
	} else {
		logger.Warn("api_reference_renderer", "state", "absent", "detail", detail,
			"effect", "the page links the specification instead of rendering it")
	}

	// HTTP probes used by the Docker HEALTHCHECK + Caddy (unauthenticated).
	// Build identity is marshaled once at boot: it never changes, and a probe
	// must not be able to fail on serialization.
	healthBody, err := healthPayload(cfg.SourceURL)
	if err != nil {
		return fmt.Errorf("marshal health body: %w", err)
	}
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(healthBody)
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ready"}`))
	})

	root := observability.Server(errorCapture.Middleware(observability.Routes(mux)), logger)
	srv := &http.Server{
		Addr:              cfg.ListenAddr(),
		Handler:           root,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("resotone listening", "host", cfg.Host, "port", cfg.Port, "publicURL", cfg.PublicURL)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("http server: %w", err)
		}
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutdown_signal_received")
	case err := <-errCh:
		logger.Error("fatal_error", "err", err)
		errorCapture.CaptureError(err)
		return err
	}

	shutCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		logger.Error("http_shutdown_error", "err", err)
	}
	logger.Info("stopped")
	return nil
}

// Seed inserts the demo dataset for the tenant in RESONANS_SEED_TENANT.
// Run as a one-shot (`resotone seed`) against a staging instance so consumers can
// render real content. Connects as the app role; the stores set the tenant GUC.
func Seed(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	// Before the DSN check on purpose: a one-shot that dies on a missing
	// DATABASE_URL should still have said which environment it thought it was in.
	logNodeEnv(newStdoutLogger(cfg.LogLevel, cfg.OTelServiceName, cfg.NodeEnv), cfg.NodeEnv, cfg.NodeEnvDefaulted)
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL is required for seed")
	}
	tenantID, err := uuid.Parse(strings.TrimSpace(os.Getenv("RESONANS_SEED_TENANT")))
	if err != nil {
		return fmt.Errorf("RESONANS_SEED_TENANT must be a tenant uuid: %w", err)
	}
	pool, err := persistence.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect db: %w", err)
	}
	defer pool.Close()
	// The demo content needs the example model; the project gets the
	// components it lacks, nothing it has is changed.
	reg, err := fixture.Registry()
	if err != nil {
		return fmt.Errorf("load example model: %w", err)
	}
	if _, err := components.Ensure(ctx, components.NewPostgresStore(pool), tenantID, fixture.Components(reg)); err != nil {
		return fmt.Errorf("seed components: %w", err)
	}
	if err := seed.Run(ctx, content.NewPostgresStore(pool), media.NewPostgresStore(pool), reg, tenantID); err != nil {
		return fmt.Errorf("seed: %w", err)
	}
	// The demo content belongs to a project, so people can be given roles in it.
	if _, err := newOrgStore(pool, components.NewPostgresStore(pool), cfg).EnsureProject(ctx, tenantID); err != nil {
		return fmt.Errorf("seed project: %w", err)
	}
	newStdoutLogger(cfg.LogLevel, cfg.OTelServiceName, cfg.NodeEnv).Info("seed_complete", "tenant", tenantID)
	return nil
}

// Migrate runs pending migrations and returns. Used by the `resotone migrate`
// one-shot deploy service, which connects as the BYPASSRLS migrator-role (via
// DATABASE_URL) so the long-running server (NOBYPASSRLS app-role) never needs
// DDL privileges (CTO deploy-wiring, Option A).
func Migrate(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	// Before the DSN check on purpose: a one-shot that dies on a missing
	// DATABASE_URL should still have said which environment it thought it was in.
	logNodeEnv(newStdoutLogger(cfg.LogLevel, cfg.OTelServiceName, cfg.NodeEnv), cfg.NodeEnv, cfg.NodeEnvDefaulted)
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL is required for migrate")
	}
	pool, err := persistence.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect db: %w", err)
	}
	defer pool.Close()

	applied, err := persistence.Migrate(ctx, pool)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	newStdoutLogger(cfg.LogLevel, cfg.OTelServiceName, cfg.NodeEnv).
		Info("migrations_complete", "applied", applied)
	return nil
}

// RichTextBackfill rewrites the rich text of documents and drafts that was
// stored before 5.0 as Portable Text (internal/backfill). Dry-run unless apply;
// writes a report with counts and ids/paths only. Must run as the migrator role
// (BYPASSRLS).
func RichTextBackfill(ctx context.Context, apply bool) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	// Before the DSN check on purpose: a one-shot that dies on a missing
	// DATABASE_URL should still have said which environment it thought it was in.
	logNodeEnv(newStdoutLogger(cfg.LogLevel, cfg.OTelServiceName, cfg.NodeEnv), cfg.NodeEnv, cfg.NodeEnvDefaulted)
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL is required for richtext-backfill")
	}
	pool, err := persistence.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect db: %w", err)
	}
	defer pool.Close()

	logger := newStdoutLogger(cfg.LogLevel, cfg.OTelServiceName, cfg.NodeEnv)
	mode := "dry-run"
	if apply {
		mode = "apply"
	}
	reports, err := backfill.Run(ctx, backfill.PostgresStore{Pool: pool}, &components.Registries{Store: components.NewPostgresStore(pool)}, apply)
	for _, r := range reports {
		logger.Info("richtext_backfill", "mode", mode, "table", r.Table, "scanned", r.Scanned,
			"unchanged", r.Unchanged, "changed", r.Changed, "unreadable", r.Unreadable,
			"skipped_concurrent", r.SkippedConcurrent,
			"unknown_type", r.UnknownType, "invalid", r.Invalid, "findings", r.Findings)
	}
	return err
}

// SlugAudit reports stored slugs that create now rejects (read-only). Runs as
// the migrator role, like richtext-backfill.
func SlugAudit(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	// Before the DSN check on purpose: a one-shot that dies on a missing
	// DATABASE_URL should still have said which environment it thought it was in.
	logNodeEnv(newStdoutLogger(cfg.LogLevel, cfg.OTelServiceName, cfg.NodeEnv), cfg.NodeEnv, cfg.NodeEnvDefaulted)
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL is required for slug-audit")
	}
	pool, err := persistence.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect db: %w", err)
	}
	defer pool.Close()
	rep, err := backfill.AuditSlugs(ctx, backfill.PostgresStore{Pool: pool}, content.ValidSlug)
	newStdoutLogger(cfg.LogLevel, cfg.OTelServiceName, cfg.NodeEnv).
		Info("slug_audit", "scanned", rep.Scanned, "invalid", rep.Invalid, "findings", rep.Findings)
	return err
}

// checkDBRole decides whether Run may serve as the database role it connected
// as (ClickUp 1amk32fkxc5). Tenant isolation is RLS alone, and RLS does not
// apply to a SUPERUSER or BYPASSRLS role. Production refuses to serve as one,
// and refuses too when the role could not be read: a check that could not
// measure is not a pass. Elsewhere it warns, by a name an environment can be
// searched for, because a local database is usually a single owner role.
func checkDBRole(logger *slog.Logger, production bool, role string, bypassesRLS bool, readErr error) error {
	switch {
	case readErr != nil && production:
		return fmt.Errorf("check the database role: %w", readErr)
	case readErr != nil:
		logger.Warn("db_role_unchecked", "err", readErr)
	case bypassesRLS && production:
		return fmt.Errorf("refusing to start as database role %q: %w", role, persistence.ErrRoleBypassesRLS)
	case bypassesRLS:
		logger.Warn("db_role_bypasses_rls", "role", role,
			"detail", "every tenant can read every other tenant's rows; dev only — production refuses to start")
	default:
		logger.Info("db_role", "role", role, "bypassesRLS", false)
	}
	return nil
}

// projectGate keeps a nil store a nil interface in delivery.Deps.
func projectGate(s *orgs.Store) delivery.ProjectGate {
	if s == nil {
		return nil
	}
	return s
}

// flagFailedVariants marks a file whose image versions could not be made, so
// Studio can say so (US-R277).
func flagFailedVariants(store media.Store, logger *slog.Logger) func(context.Context, media.Asset) {
	return func(ctx context.Context, a media.Asset) {
		failed := true
		// Not found: the file was replaced or deleted meanwhile.
		if err := store.SetFacts(ctx, a, media.Facts{VariantsFailed: &failed}); err != nil && !errors.Is(err, media.ErrNotFound) {
			logger.Warn("media_variant_flag_failed", "tenant", a.TenantID.String(), "asset", a.ID.String(), "err", err)
		}
	}
}

// mediaOptions wires the projects' rules for files, where files are used and the
// image warmer. Postgres finds
// the documents that may use a file with a query; the in-memory store reads
// every document of the in-memory content store.
func mediaOptions(store media.Store, docs content.Store, conf settings.Store, cfg *config.Config, warm *media.AssetServer, logger *slog.Logger) []media.ServiceOption {
	opts := []media.ServiceOption{
		media.WithLogger(logger), media.WithRules(media.ChosenRules{Store: conf}), media.WithMaxBytes(int64(cfg.MaxUploadMB) << 20),
	}
	src, ok := store.(media.DocumentSource)
	if !ok {
		src = documentLister(docs)
	}
	usage := media.DocumentUsage{Docs: src}
	if mem, ok := store.(*media.MemoryStore); ok {
		mem.SetUsage(usage)
	}
	opts = append(opts, media.WithUsage(usage))
	if warm != nil {
		opts = append(opts, media.WithStoredHook(warm.Warm), media.WithDeletedHook(warm.ForgetVariants), media.WithPreview(warm.ServePreview))
	}
	return opts
}

// binSweeper empties the bin after cfg.BinRetentionDays, or returns nil when
// the retention is off or there is no database to sweep.
func binSweeper(cfg *config.Config, catalog *orgs.Store, docs content.Store, files media.Store, logger *slog.Logger) *retention.Sweeper {
	docBin, okDocs := docs.(retention.Bin)
	fileBin, okFiles := files.(retention.Bin)
	if cfg.BinRetentionDays == 0 || catalog == nil || !okDocs || !okFiles {
		logger.Info("bin_retention", "mode", "off")
		return nil
	}
	logger.Info("bin_retention", "days", cfg.BinRetentionDays)
	return &retention.Sweeper{Catalog: catalog, Documents: docBin, Files: fileBin, Period: retention.Days(cfg.BinRetentionDays), Log: logger}
}

// activityCleaner removes the entries of Activity after
// cfg.ActivityRetentionDays, or returns nil when they are kept.
func activityCleaner(cfg *config.Config, entries activity.Store, logger *slog.Logger) *retention.Activity {
	if cfg.ActivityRetentionDays == 0 {
		logger.Info("activity_retention", "mode", "off")
		return nil
	}
	logger.Info("activity_retention", "days", cfg.ActivityRetentionDays)
	return &retention.Activity{Entries: entries, Period: retention.Days(cfg.ActivityRetentionDays), Log: logger}
}

// documentLister reads every document of a project, the bin and unpublished
// changes included, for the in-memory usage finder.
func documentLister(docs content.Store) media.DocumentLister {
	return func(ctx context.Context, tenantID uuid.UUID) ([]media.DocumentRef, error) {
		list, err := docs.List(ctx, tenantID, content.ListFilter{Deleted: content.DeletedInclude})
		if err != nil {
			return nil, err
		}
		var pending map[uuid.UUID]json.RawMessage
		if mem, ok := docs.(*content.MemoryStore); ok {
			pending = mem.PendingBodies(tenantID)
		}
		out := make([]media.DocumentRef, len(list))
		for i, d := range list {
			out[i] = media.DocumentRef{
				ID: d.ID, Type: d.Type, Title: d.Title, Slug: d.Slug,
				Status: d.Status, Deleted: d.IsDeleted(), Bodies: []json.RawMessage{d.Body},
			}
			if b, ok := pending[d.ID]; ok {
				out[i].Bodies = append(out[i].Bodies, b)
			}
		}
		return out, nil
	}
}

// mediaAssetResolver adapts the media service to delivery.AssetResolver: it
// expands a stored asset id to `{url, width?, height?}` (Bunny CDN URL) so the
// delivery envelope carries ready-to-render assets.
type mediaAssetResolver struct{ media *media.Service }

func (m *mediaAssetResolver) ResolveAsset(ctx context.Context, tenantID uuid.UUID, assetID, locale string) (map[string]any, bool) {
	id, err := uuid.Parse(assetID)
	if err != nil {
		return nil, false
	}
	a, err := m.media.Get(ctx, tenantID, id)
	if err != nil {
		return nil, false
	}
	// The file's own details travel with it (US-R282): alt is always present,
	// "" when the file has none, so a site can write alt="" without a check.
	// A field's own alt text, where one is stored, wins (delivery.resolveAsset).
	out := map[string]any{
		"url":       m.media.URL(a, media.Transform{}),
		"kind":      string(media.KindOf(a.Mime)),
		"mime":      a.Mime,
		"title":     a.Filename,
		"alt":       a.AltFor(locale),
		"copyright": a.Copyright,
	}
	if a.Kind == media.KindImage {
		out["decorative"] = a.Decorative
	}
	if a.Focus != nil {
		out["focus"] = map[string]any{"x": a.Focus.X, "y": a.Focus.Y}
	}
	if a.Width != nil {
		out["width"] = *a.Width
	}
	if a.Height != nil {
		out["height"] = *a.Height
	}
	if a.SizeBytes > 0 {
		out["sizeBytes"] = a.SizeBytes
	}
	if set, ok := m.media.SrcSet(a); ok {
		out["srcset"] = set
	}
	return out, true
}

// healthPayload is the /healthz body. Split out so a test can assert the probe
// reports the STAMPED identity: the constant `{"status":"ok"}` it replaces would
// have satisfied any test that only checked the status field.
func healthPayload(sourceURL string) ([]byte, error) {
	return json.Marshal(map[string]string{
		"status":  "ok",
		"service": "resotone",
		"version": version,
		// AGPL-3.0 §13: a user interacting with this instance over a network is
		// entitled to its Corresponding Source. An unauthenticated probe is the
		// one surface every such user can reach, so the offer lives here rather
		// than only in a README nobody deploying a container will read.
		"source":   sourceURL,
		"revision": revision,
	})
}

// Version returns the build-stamped version (exposed for the healthcheck cmd).
func Version() string { return version }

// Revision returns the build-stamped git sha, or "unknown" when the binary was
// not built through the release pipeline.
func Revision() string { return revision }

// newWebhookService wires the webhook targets and the outbox: the Postgres
// store and queue with a database, the in-memory ones without, and a sealer
// only when the operator set a key. Without a key a target cannot hold a
// secret; the service refuses one rather than storing it readable.
//
// The content store is told to record its changes in the queue, which is
// returned for the dispatcher. Nothing is sent from here.
func newWebhookService(key string, pool *pgxpool.Pool, docs content.Store, comps components.Store, schemas schema.Source, log *activity.MemoryStore, logger *slog.Logger) (*webhooks.Service, webhooks.Queue, error) {
	var sealer *webhooks.Sealer
	if key == "" {
		logger.Info("webhook_secrets_unavailable",
			"detail", "RESONANS_WEBHOOK_KEY is not set: a webhook target cannot hold a signing secret or a header value")
	} else {
		var err error
		if sealer, err = webhooks.NewSealer(key); err != nil {
			return nil, nil, fmt.Errorf("RESONANS_WEBHOOK_KEY: %w", err)
		}
	}
	var (
		store webhooks.Store
		queue webhooks.Queue
	)
	if pool != nil {
		pgQueue := webhooks.NewPostgresQueue(pool)
		store, queue = webhooks.NewPostgresStore(pool), pgQueue
		for _, st := range []any{docs, comps} {
			if pg, ok := st.(interface{ SetOutbox(content.Outbox) }); ok {
				pg.SetOutbox(pgQueue)
			}
		}
	} else {
		memStore := webhooks.NewMemoryStore()
		memStore.SetActivity(log)
		memQueue := webhooks.NewMemoryQueue(memStore)
		store, queue = memStore, memQueue
		if mem, ok := docs.(*content.MemoryStore); ok {
			mem.SetOutbox(memQueue.Record)
		}
	}
	svc := webhooks.NewService(store, sealer)
	svc.SetQueue(queue)
	svc.KnownType = func(ctx context.Context, project uuid.UUID, name string) bool {
		reg, err := schemas.Registry(ctx, project)
		if err != nil {
			return false
		}
		_, ok := reg.DocType(name)
		return ok
	}
	return svc, queue, nil
}
