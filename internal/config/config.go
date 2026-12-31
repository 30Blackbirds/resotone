// Package config loads the Resotone CMS configuration from the process
// environment with a hand-rolled pattern: "empty string means unset" coercion,
// return-error-not-os.Exit so tests decide behavior.
//
// Deploy contract: DATABASE_URL + PUBLIC_URL come from the environment, a
// reverse proxy forwards to port 3000 — so PORT defaults to 3000. Resotone
// expects its own database, not a schema inside somebody else's.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/installation"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/ratelimit"
	"github.com/30blackbirds/resotone/internal/webhooks"
)

// localePattern is the shape of a language tag: en, da, pt-BR, zh-Hant.
var localePattern = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

// Config holds all runtime configuration.
type Config struct {
	NodeEnv string // development | test | production

	// NodeEnvDefaulted reports that NODE_ENV was not set, so NodeEnv above is
	// the fallback rather than a declaration.
	//
	// 🔴 This field exists because the fallback is ALSO a legitimate value:
	// staging deliberately runs NODE_ENV=development. So a deploy that forgets
	// the variable is indistinguishable, in the config and in every log line,
	// from one that chose it on purpose — measured 2026-10-06,
	// where the migrate container logged "env":"development" on a production
	// box because compose declares NODE_ENV on the api service alone and each
	// service's environment list is its own. A value that is wrong but
	// plausible does not announce itself; an empty string would have.
	//
	// This is observability, not a guard: nothing branches on it, because a
	// defaulted NODE_ENV is correct for local development and the code cannot
	// tell which machine it is on. IsProduction stays the only gate.
	NodeEnvDefaulted bool
	Host             string
	Port             int
	LogLevel         string

	// PublicURL is the canonical externally-reachable base URL of this CMS
	// (e.g. https://cms.example.com). Deploy contract: PUBLIC_URL.
	PublicURL string

	// DatabaseURL is the Postgres DSN for the content-DB (Beslutning K,
	// self-host). Empty => in-memory fallback (dev/test only). Deploy contract:
	// DATABASE_URL. The app connects as a non-BYPASSRLS role; migrations run as
	// a BYPASSRLS role.
	DatabaseURL string

	// JWT / JWKS (Beslutning D + K, ADR 0001). Editor requests carry a JWT
	// from any OpenID Connect provider, verified locally against the cached
	// JWKS. Issuer + JWKS URL enable auth; in production both MUST be set or
	// boot fails. With auth enabled the audience is required too.
	JWTIssuer   string
	JWKSURL     string
	JWTAudience string

	// DefaultLocale is delivered when a request names no locale, and is the
	// fallback for a field with no text in the requested one.
	// Deploy contract: RESONANS_DEFAULT_LOCALE.
	DefaultLocale string

	// SchemaPacks is RESONANS_SCHEMA_PACKS, which named embedded doc-type
	// packs before components moved to the database (M3). It is read only so
	// the server can say at boot that it is ignored: migration 0020 copied the
	// demo types into every project that had documents of them.
	SchemaPacks []string

	// TenantClaim and RoleClaim name the token claims that carry the tenant and
	// the role (RESONANS_TENANT_CLAIM, default "org"; RESONANS_ROLE_CLAIM,
	// default "resonans_role"). RoleMap maps provider values to roles
	// (RESONANS_ROLE_MAP, "group=admin,other=editor").
	TenantClaim string
	RoleClaim   string
	RoleMap     map[string]auth.Role
	// RoleClaimGrants (RESONANS_ROLE_CLAIM_GRANTS=1) lets the provider's role
	// claim raise a user's role above the one assigned inside Resotone. Off by
	// default; only the exact value 1 turns it on.
	RoleClaimGrants bool
	// OrgCreation (RESONANS_ORG_CREATION) is who may create organisations:
	// "open" (default) lets any signed-in person, "operator" only the
	// operator command line (`resotone admin org-create`).
	OrgCreation string
	// Caps and MaxKeysPerProject bound what can be created (RESONANS_MAX_*,
	// US-R038).
	Caps              orgs.Caps
	MaxKeysPerProject int
	// AllowUnverifiedEmail (RESONANS_REQUIRE_EMAIL_VERIFIED=0) stores the email
	// claim even when the token does not say the provider verified it. Default
	// false: an email is stored only with email_verified = true. Resotone sends
	// no email itself and never verifies one; it trusts the provider.
	AllowUnverifiedEmail bool
	// SecondStepRequired (RESONANS_SECOND_STEP_REQUIRED=1) refuses the powerful
	// roles to a person who did not use a second step in this sign-in, and
	// SecondStep names the claims that say they did
	// (RESONANS_SECOND_STEP_TIME_CLAIM, _METHOD_CLAIM and _METHODS).
	SecondStepRequired bool
	SecondStep         auth.SecondStepClaims

	// AppCodeKey (RESONANS_APP_CODE_KEY, or a file in RESONANS_APP_CODE_KEY_FILE)
	// seals the secrets of the apps that give Resotone's own accounts sign-in
	// codes (US-R016). Empty = nobody can set one up; a key shorter than
	// secret.MinKeyLen refuses to boot. After a change the apps set up before
	// it give no more codes that work: their owners use a recovery code.
	AppCodeKey string
	// UserInfoURL (RESONANS_USERINFO_URL) is the provider's OpenID Connect
	// UserInfo endpoint. It is asked for a user's verified email when an
	// invitation could match and the access token carries none (ADR 0002).
	// Empty, the endpoint is read from the issuer's discovery document.
	UserInfoURL string

	// TenantID is single-tenant mode (RESONANS_TENANT_MODE=single +
	// RESONANS_TENANT_ID): every editor works in this tenant and the tenant
	// claim is not read. Empty = multi-tenant, tenant from the claim.
	TenantID string
	// DevAuth is the POSITIVE opt-in for the unauthenticated dev paths:
	// X-Dev-Tenant on /api and X-Scope-OrgID without a delivery key on
	// /delivery. It used to be implied by NODE_ENV != "production" — and an
	// empty NODE_ENV defaults to "development", so a prod deploy that forgot one
	// variable opened both paths. A missing value must never open a gate.
	// RESONANS_DEV_AUTH=1.
	DevAuth bool

	// AllowInsecureJWKS is the positive opt-in for fetching the JWKS over plain
	// http in production. It exists because a self-hoster may legitimately reach
	// their identity provider by service name on a private network — and it is an
	// explicit variable rather than an inferred exception, because the thing being
	// waived is the integrity of the TRUST ANCHOR. RESONANS_ALLOW_INSECURE_JWKS=1.
	AllowInsecureJWKS bool

	// PreviewSecret signs short-lived preview tokens (editor draft-preview). Empty
	// disables the preview endpoints. In production it should be set (SOPS).
	PreviewSecret string

	// WebhookKey encrypts the secrets of webhook targets (signing secret, extra
	// header value) before they are stored. Empty = a target cannot hold either;
	// a set key shorter than webhooks.MinKeyLen refuses to boot. Changing it
	// makes the stored ones unreadable. RESONANS_WEBHOOK_KEY.
	WebhookKey string

	// WebhookAllowPrivate lets webhook targets point at private and loopback
	// addresses and use plain http. For local development only: it is the
	// difference between "the server can call a deploy hook" and "the server
	// can be pointed at its own network". Refused in production.
	// RESONANS_WEBHOOK_ALLOW_PRIVATE=1.
	WebhookAllowPrivate bool

	// DeliveryLimit is how many wrong delivery keys one source address may
	// send (RESONANS_LIMIT_DELIVERY_SOURCE), counted in each API process.
	DeliveryLimit ratelimit.Rule
	// oldDeliveryToken reports that RESONANS_DELIVERY_TOKEN, which is no longer
	// read, is still set. See DeliveryDevAuth.
	oldDeliveryToken bool

	// Media / object storage (Fase 3). Bunny Storage holds asset bytes; the CDN
	// base is the pull-zone URL used to build public asset URLs. No Bunny and no
	// StorageDir => in-memory backend, which is dev/test only and refused in
	// production (ErrNoStorage): it loses every upload on restart. VideoProvider opt-in-enables a
	// video plugin (e.g. "vimeo"); empty = disabled.
	StorageEndpoint string
	StorageZone     string
	StorageKey      string
	CDNBase         string
	VideoProvider   string

	// StorageDir is the root directory of the local-disk asset backend
	// (RESONANS_STORAGE_DIR). It is the self-host path: a mounted volume and
	// nothing else, with Resotone serving the bytes at /_assets itself. Bunny
	// wins when both are set — a CDN in front is strictly better than an
	// origin serving image bytes.
	StorageDir string

	// VariantCacheDir is where computed image variants are kept
	// (RESONANS_VARIANT_CACHE_DIR). Empty means <StorageDir>/.variants with the
	// disk backend, which survives a restart on the volume the operator
	// already provides, and memory with the in-memory backend. Unused with
	// Bunny, where the asset route is not mounted.
	VariantCacheDir string
	// VariantCacheMB caps the variant cache (RESONANS_VARIANT_CACHE_MB,
	// default 1024). 0 turns the cache off.
	VariantCacheMB int

	// MaxUploadMB is the largest file a project may choose to allow
	// (RESONANS_MAX_UPLOAD_MB, default 50). An upload is held in memory while
	// it is stored.
	MaxUploadMB int

	// BinRetentionDays is how long a document, file, project or organisation
	// stays in the bin before the server removes it for good
	// (RESONANS_BIN_RETENTION_DAYS, default 30). 0 keeps everything until it
	// is removed by hand.
	BinRetentionDays int

	// ActivityRetentionDays is how long an entry of Activity is kept
	// (RESONANS_ACTIVITY_RETENTION_DAYS, default 90). 0 keeps every entry.
	ActivityRetentionDays int

	// SourceURL is where this build's Corresponding Source can be obtained.
	// AGPL-3.0 §13 obliges whoever OFFERS Resotone to users over a network to
	// give those users its source — so a self-hoster who modified the code has
	// to be able to point at THEIR repository, not ours. Defaulting to upstream
	// and leaving it overridable is what makes the obligation satisfiable by
	// someone other than us; hardcoding our URL would quietly make every
	// modified deployment misdescribe itself.
	SourceURL string

	// OTelServiceName names the process in its log lines. OpenTelemetry
	// itself reads only the standard OTEL_* variables (internal/observability).
	OTelServiceName string

	// Accounts are Resotone's own sign-in and mail settings.
	Accounts Accounts
	// Installation is what Studio is told about this installation: its name,
	// the Help links, the support address and the color theme.
	Installation installation.Settings
	// Warnings are settings that were wrong but optional: the default was used.
	// app.Run logs each one at start-up (US-R387).
	Warnings []string

	// Optional error capture (Sentry). Empty SentryDSN = off. Environment
	// defaults to NodeEnv; an empty release lets the server fill in its version.
	SentryDSN         string
	SentryEnvironment string
	SentryRelease     string
}

// StorageConfigured reports whether Bunny Storage is fully configured.
func (c *Config) StorageConfigured() bool {
	return c.StorageEndpoint != "" && c.StorageZone != "" && c.StorageKey != ""
}

// defaultVariantCacheMB bounds the variant cache when nothing else is set.
// At 10-60 KB per web-sized variant it holds tens of thousands of them.
const defaultVariantCacheMB = 1024

// defaultMaxUploadMB is the largest file when nothing else is set; no setting
// takes it past mostUploadMB, more than a server should hold in memory at once.
const (
	defaultMaxUploadMB = 50
	mostUploadMB       = 1024
)

// defaultBinRetentionDays is how long the bin keeps what was deleted.
const defaultBinRetentionDays = 30

// defaultActivityRetentionDays is how long an entry of Activity is kept.
const defaultActivityRetentionDays = 90

// defaultDeliveryLimit leaves room for a site that was given a wrong key and
// keeps asking, and is the same as the limit for sign-in.
var defaultDeliveryLimit = ratelimit.Rule{Limit: 100, Window: 15 * time.Minute}

func getenv(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func getenvOptional(key string) string {
	return strings.TrimSpace(os.Getenv(key))
}

func getint(key string, def int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

// Load reads and validates configuration from the environment, once: what
// changes in the environment later takes a restart (US-R387).
func Load() (*Config, error) {
	var secrets problems
	cfg := &Config{
		NodeEnv: getenv("NODE_ENV", "development"),
		// Measured against the same helper the value came from, so a whitespace-only
		// NODE_ENV counts as absent here exactly as getenv treats it as absent above.
		NodeEnvDefaulted: getenvOptional("NODE_ENV") == "",
		Host:             getenv("HOST", "0.0.0.0"),
		Port:             getint("PORT", 3000),
		LogLevel:         getenv("LOG_LEVEL", "info"),

		PublicURL:   getenv("PUBLIC_URL", "http://localhost:3000"),
		DatabaseURL: secretSetting(&secrets, "DATABASE_URL"),

		JWTIssuer:   getenvOptional("RESONANS_JWT_ISSUER"),
		JWKSURL:     getenvOptional("RESONANS_JWKS_URL"),
		JWTAudience: getenvOptional("RESONANS_JWT_AUDIENCE"),
		TenantClaim: getenv("RESONANS_TENANT_CLAIM", auth.DefaultTenantClaim),
		RoleClaim:   getenv("RESONANS_ROLE_CLAIM", auth.DefaultRoleClaim),
		// Exactly "1" opens it: "true", "yes" and "" stay closed, so
		// only one positively declared value can open an auth gate.
		DevAuth:          strings.TrimSpace(os.Getenv("RESONANS_DEV_AUTH")) == "1",
		DeliveryLimit:    defaultDeliveryLimit,
		oldDeliveryToken: getenvOptional("RESONANS_DELIVERY_TOKEN") != "",
		// Exactly "1", like DevAuth: "true", "yes" and "" all stay closed, so only
		// one positively declared value can waive a security property.
		AllowInsecureJWKS: strings.TrimSpace(os.Getenv("RESONANS_ALLOW_INSECURE_JWKS")) == "1",
		PreviewSecret:     secretSetting(&secrets, "RESONANS_PREVIEW_SECRET"),
		WebhookKey:        secretSetting(&secrets, "RESONANS_WEBHOOK_KEY"),
		// The single value "1", like the other waivers: nothing else turns a
		// guard off.
		WebhookAllowPrivate: strings.TrimSpace(os.Getenv("RESONANS_WEBHOOK_ALLOW_PRIVATE")) == "1",

		StorageEndpoint: getenvOptional("BUNNY_STORAGE_ENDPOINT"),
		StorageZone:     getenvOptional("BUNNY_STORAGE_ZONE"),
		StorageKey:      secretSetting(&secrets, "BUNNY_STORAGE_KEY"),
		CDNBase:         getenvOptional("BUNNY_CDN_BASE"),
		StorageDir:      getenvOptional("RESONANS_STORAGE_DIR"),
		VariantCacheDir: getenvOptional("RESONANS_VARIANT_CACHE_DIR"),
		VideoProvider:   getenvOptional("RESONANS_VIDEO_PROVIDER"),

		SourceURL: getenv("RESONANS_SOURCE_URL", "https://github.com/30blackbirds/resotone"),

		DefaultLocale: getenv("RESONANS_DEFAULT_LOCALE", "da"),
		SchemaPacks:   splitList(os.Getenv("RESONANS_SCHEMA_PACKS")),

		OTelServiceName: getenv("OTEL_SERVICE_NAME", "resotone"),

		SentryDSN:         getenvOptional("SENTRY_DSN"),
		SentryEnvironment: getenvOptional("SENTRY_ENVIRONMENT"),
		SentryRelease:     getenvOptional("SENTRY_RELEASE"),
	}
	if len(secrets.errs) > 0 {
		return nil, errors.Join(secrets.errs...)
	}
	if cfg.SentryEnvironment == "" {
		cfg.SentryEnvironment = cfg.NodeEnv
	}

	if cfg.oldDeliveryToken {
		cfg.Warnings = append(cfg.Warnings, "RESONANS_DELIVERY_TOKEN: is no longer used and opens nothing. "+
			"Give each site a delivery key of its own project (Studio, Project settings > API keys) and remove this variable")
	}

	if err := cfg.validateBasics(); err != nil {
		return nil, err
	}

	roleMap, err := auth.ParseRoleMap(getenvOptional("RESONANS_ROLE_MAP"))
	if err != nil {
		return nil, fmt.Errorf("RESONANS_ROLE_MAP: %w", err)
	}
	cfg.RoleMap = roleMap
	cfg.RoleClaimGrants = strings.TrimSpace(os.Getenv("RESONANS_ROLE_CLAIM_GRANTS")) == "1"
	cfg.OrgCreation = getenv("RESONANS_ORG_CREATION", "open")
	if cfg.OrgCreation != "open" && cfg.OrgCreation != "operator" {
		return nil, fmt.Errorf("RESONANS_ORG_CREATION must be open or operator, got %q", cfg.OrgCreation)
	}
	if err := cfg.loadCaps(); err != nil {
		return nil, err
	}
	cfg.AllowUnverifiedEmail = strings.TrimSpace(os.Getenv("RESONANS_REQUIRE_EMAIL_VERIFIED")) == "0"
	cfg.UserInfoURL = getenvOptional("RESONANS_USERINFO_URL")

	// Parsed strictly: a cap that silently fell back to its default on a typo
	// would fill a volume the operator meant to bound.
	cfg.VariantCacheMB = defaultVariantCacheMB
	if v := getenvOptional("RESONANS_VARIANT_CACHE_MB"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("RESONANS_VARIANT_CACHE_MB: must be a whole number of megabytes, 0 or more, got %q", v)
		}
		cfg.VariantCacheMB = n
	}
	cfg.MaxUploadMB = defaultMaxUploadMB
	if v := getenvOptional("RESONANS_MAX_UPLOAD_MB"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > mostUploadMB {
			return nil, fmt.Errorf("RESONANS_MAX_UPLOAD_MB: must be a whole number of megabytes from 1 to %d, got %q", mostUploadMB, v)
		}
		cfg.MaxUploadMB = n
	}
	// Strict too: a typo that fell back to the default would remove content,
	// or the record of who changed it, sooner or later than the operator meant.
	for _, r := range []struct {
		name string
		days *int
		def  int
	}{
		{"RESONANS_BIN_RETENTION_DAYS", &cfg.BinRetentionDays, defaultBinRetentionDays},
		{"RESONANS_ACTIVITY_RETENTION_DAYS", &cfg.ActivityRetentionDays, defaultActivityRetentionDays},
	} {
		*r.days = r.def
		if v := getenvOptional(r.name); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return nil, fmt.Errorf("%s: must be a whole number of days, 0 or more, got %q", r.name, v)
			}
			*r.days = n
		}
	}

	if !localePattern.MatchString(cfg.DefaultLocale) {
		return nil, fmt.Errorf("RESONANS_DEFAULT_LOCALE: %q is not a language tag like en or pt-BR", cfg.DefaultLocale)
	}

	// A short key is refused, not stretched: it is the only thing between a
	// copy of the database and every deploy hook token stored in it. The
	// message names the length and never the value.
	if n := len(cfg.WebhookKey); n > 0 && n < webhooks.MinKeyLen {
		return nil, fmt.Errorf("RESONANS_WEBHOOK_KEY: must be at least %d characters, got %d", webhooks.MinKeyLen, n)
	}

	if cfg.WebhookAllowPrivate && cfg.IsProduction() {
		return nil, errors.New("RESONANS_WEBHOOK_ALLOW_PRIVATE: not allowed in production — it lets any tenant administrator make this server send requests into its own network")
	}

	if err := cfg.loadTenantMode(); err != nil {
		return nil, err
	}

	if err := cfg.validateLoginTrust(); err != nil {
		return nil, err
	}

	if p := cfg.loadSecondStep(); len(p.errs) > 0 {
		return nil, errors.Join(p.errs...)
	} else {
		cfg.Warnings = append(cfg.Warnings, p.warnings...)
	}

	// The source offer is published on /healthz. Today it is a JSON string read
	// by people, so a scheme other than http(s) is merely useless — but the day
	// anyone renders it as a link, `javascript:` or `data:` becomes a real XSS
	// path. Validating the scheme here makes that question impossible to ask
	// later, which is cheaper than remembering the constraint at the sink.
	if u, err := url.Parse(cfg.SourceURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("RESONANS_SOURCE_URL: must be an http(s) URL, got %q", cfg.SourceURL)
	}

	// An unset CDN base follows PUBLIC_URL to Resotone's own /_assets route
	// (media.AssetPath). It used to default to a hardcoded localhost:3000,
	// which a deploy inherits whenever it passes BUNNY_CDN_BASE through as an
	// empty string: every public asset URL then pointed at the VISITOR's own
	// machine, and the page just showed a broken image.
	if cfg.CDNBase == "" {
		cfg.CDNBase = strings.TrimRight(cfg.PublicURL, "/") + "/_assets"
	}

	if p := cfg.loadAccounts(); len(p.errs) > 0 {
		return nil, errors.Join(p.errs...)
	} else {
		cfg.Warnings = append(cfg.Warnings, p.warnings...)
	}
	cfg.loadInstallation()

	return cfg, nil
}

// loadInstallation reads what Studio is told about the installation. Every
// part is optional: a wrong value is reported and the default used.
func (c *Config) loadInstallation() {
	links, lw := installation.LoadLinks(getenvOptional, c.SourceURL)
	theme, tw := installation.LoadTheme(getenvOptional)
	c.Installation = installation.Settings{
		Name:             c.Accounts.Installation,
		PublicURL:        c.PublicURL,
		DefaultLocale:    c.DefaultLocale,
		SupportAddress:   c.Accounts.SupportAddress,
		Email:            c.Accounts.MailEnabled(),
		SingleSignOn:     c.AuthEnabled(),
		BinRetentionDays: c.BinRetentionDays,
		Links:            links,
		Theme:            theme,
	}
	c.Warnings = append(c.Warnings, lw...)
	c.Warnings = append(c.Warnings, tw...)
}

// validateBasics checks the settings every deployment has, in the order Load
// reports them.
func (c *Config) validateBasics() error {
	switch c.NodeEnv {
	case "development", "test", "production":
	default:
		return fmt.Errorf("NODE_ENV: must be one of development|test|production, got %q", c.NodeEnv)
	}

	if c.Port <= 0 {
		return fmt.Errorf("PORT: must be a positive integer, got %d", c.Port)
	}

	if _, err := url.ParseRequestURI(c.PublicURL); err != nil {
		return fmt.Errorf("PUBLIC_URL: must be a valid URL: %w", err)
	}

	if c.JWTIssuer != "" {
		if _, err := url.ParseRequestURI(c.JWTIssuer); err != nil {
			return fmt.Errorf("RESONANS_JWT_ISSUER: must be a valid URL: %w", err)
		}
	}
	if c.JWKSURL != "" {
		if _, err := url.ParseRequestURI(c.JWKSURL); err != nil {
			return fmt.Errorf("RESONANS_JWKS_URL: must be a valid URL: %w", err)
		}
	}

	return nil
}

// validateLoginTrust checks what makes a token trustworthy.
func (c *Config) validateLoginTrust() error {
	// The JWKS is the TRUST ANCHOR for every editor request. Fetched over plain
	// http, anyone on the path can substitute the signing keys and mint tokens
	// this server would accept — which is an authentication bypass, not a hygiene
	// warning. The issuer is checked with it because a token is only as trustworthy
	// as the pair.
	//
	// Production must therefore be https, or say out loud that it is not. Staging
	// runs NODE_ENV=development and keeps its named http accept untouched; this
	// only ever fires for production.
	if c.IsProduction() && !c.AllowInsecureJWKS {
		for _, f := range []struct{ name, raw string }{
			{"RESONANS_JWKS_URL", c.JWKSURL},
			{"RESONANS_JWT_ISSUER", c.JWTIssuer},
			{"RESONANS_USERINFO_URL", c.UserInfoURL},
		} {
			if f.raw == "" {
				continue
			}
			u, err := url.Parse(f.raw)
			if err != nil || u.Scheme != "https" {
				return fmt.Errorf(
					"%s: must be https in production, got %q — the JWKS is the trust anchor, so plain http lets anyone on the path substitute the signing keys. Set RESONANS_ALLOW_INSECURE_JWKS=1 to waive this deliberately",
					f.name, f.raw)
			}
		}
	}

	// Without an audience, any valid token from the issuer is accepted —
	// including one the provider minted for a different service. Measured on
	// f2114a9: Audience existed in the verifier and nothing ever set it.
	if c.AuthEnabled() && c.JWTAudience == "" {
		return ErrNoAudience
	}

	return nil
}

// loadTenantMode reads RESONANS_TENANT_MODE and RESONANS_TENANT_ID. The two
// must agree: single needs a tenant id, and an id without single would be a
// setting that looks like it does something and does not.
func (c *Config) loadTenantMode() error {
	mode := getenv("RESONANS_TENANT_MODE", "multi")
	id := getenvOptional("RESONANS_TENANT_ID")
	switch mode {
	case "multi":
		if id != "" {
			return errors.New("RESONANS_TENANT_ID is set but RESONANS_TENANT_MODE is not single — set RESONANS_TENANT_MODE=single, or remove the id")
		}
		return nil
	case "single":
		if _, err := uuid.Parse(id); err != nil {
			return fmt.Errorf("RESONANS_TENANT_MODE=single needs RESONANS_TENANT_ID to be a UUID, got %q", id)
		}
		c.TenantID = id
		return nil
	default:
		return fmt.Errorf("RESONANS_TENANT_MODE: must be single or multi, got %q", mode)
	}
}

// IsProduction reports whether NODE_ENV == "production".
func (c *Config) IsProduction() bool { return c.NodeEnv == "production" }

// AuthEnabled reports whether the JWT middleware should be wired (both issuer
// and JWKS URL present).
func (c *Config) AuthEnabled() bool { return c.JWTIssuer != "" && c.JWKSURL != "" }

// AccountsEnabled reports whether Resotone's own accounts sign people in: they
// need the database, and are on whenever there is one.
func (c *Config) AccountsEnabled() bool { return c.DatabaseURL != "" }

// The refusals to start. ErrNoEditorAuth is an unauthenticated surface that
// nobody opted into.
var (
	ErrNoAudience    = errors.New("RESONANS_JWT_AUDIENCE not set while JWT auth is configured — refusing to start: without an audience the editor API accepts any token the issuer minted, for any service")
	ErrNoEditorAuth  = errors.New("no DATABASE_URL (for Resotone's own accounts), no RESONANS_JWT_ISSUER + RESONANS_JWKS_URL, and RESONANS_DEV_AUTH is not 1 — refusing to start with unauthenticated editor endpoints (X-Dev-Tenant)")
	ErrDevAuthInProd = errors.New("RESONANS_DEV_AUTH=1 with NODE_ENV=production — refusing to start: dev auth is never allowed in production")
	ErrNoStorage     = errors.New("neither BUNNY_STORAGE_* nor RESONANS_STORAGE_DIR set with NODE_ENV=production — refusing to start: the in-memory asset backend loses every upload on restart")
)

// StorageBackendName picks the asset backend and names it. Production must
// choose one positively: the old behavior logged a warning and ran on the
// in-memory backend, so a forgotten variable produced a CMS that accepted
// uploads, showed them to the editor, and dropped them at the next restart —
// a failure that only surfaces long after the deploy anyone could connect it to.
func (c *Config) StorageBackendName() (string, error) {
	switch {
	case c.StorageConfigured():
		return "bunny", nil
	case c.StorageDir != "":
		return "disk", nil
	case c.IsProduction():
		return "", ErrNoStorage
	default:
		return "memory", nil
	}
}

// EditorDevAuth decides whether the editor API may run WITHOUT JWT (tenant via
// X-Dev-Tenant). JWT configured → false: the header is never read, whatever
// DevAuth says. Otherwise only an explicit RESONANS_DEV_AUTH=1 outside
// production opens it; anything else is an error, so the server does not start.
func (c *Config) EditorDevAuth() (bool, error) {
	if c.DevAuth && c.IsProduction() {
		return false, ErrDevAuthInProd
	}
	if c.AuthEnabled() {
		return false, nil
	}
	if !c.DevAuth {
		if c.AccountsEnabled() {
			return false, nil // sessions and keys only
		}
		return false, ErrNoEditorAuth
	}
	return true, nil
}

// DevProjects decides whether a tenant that is no project becomes one when a
// request names it: only by the explicit RESONANS_DEV_AUTH=1 and never in
// production. NODE_ENV alone is not enough, since a deploy that forgot it reads
// as development.
func (c *Config) DevProjects() bool { return c.DevAuth && !c.IsProduction() }

// DeliveryDevAuth decides whether /delivery trusts X-Scope-OrgID from a caller
// without a key: only by the same explicit opt-in and never in production.
// While RESONANS_DELIVERY_TOKEN is still set the header stays closed, as it
// was when the variable was read: an upgrade opens nothing by itself.
func (c *Config) DeliveryDevAuth() (bool, error) {
	if c.DevAuth && c.IsProduction() {
		return false, ErrDevAuthInProd
	}
	return c.DevAuth && !c.oldDeliveryToken, nil
}

// ListenAddr returns the host:port the HTTP server binds to.
func (c *Config) ListenAddr() string {
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}

// splitList splits a comma-separated value, trimming blanks and dropping empty
// items.
func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
