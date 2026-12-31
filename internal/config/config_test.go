package config

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("PUBLIC_URL", "")
	t.Setenv("PORT", "")
	t.Setenv("NODE_ENV", "")
	t.Setenv("RESONANS_JWT_ISSUER", "")
	t.Setenv("RESONANS_JWKS_URL", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Port != 3000 {
		t.Errorf("default Port = %d, want 3000 (deploy contract)", cfg.Port)
	}
	if cfg.IsProduction() {
		t.Error("default NodeEnv should not be production")
	}
	if cfg.AuthEnabled() {
		t.Error("auth should be disabled when issuer/jwks unset")
	}
	if cfg.ListenAddr() != "0.0.0.0:3000" {
		t.Errorf("ListenAddr = %q", cfg.ListenAddr())
	}
}

func TestAuthEnabled(t *testing.T) {
	t.Setenv("NODE_ENV", "development")
	t.Setenv("RESONANS_JWT_ISSUER", "https://auth.example.com")
	t.Setenv("RESONANS_JWKS_URL", "https://auth.example.com/.well-known/jwks.json")
	t.Setenv("RESONANS_JWT_AUDIENCE", "resotone")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.AuthEnabled() {
		t.Error("AuthEnabled should be true when both issuer and jwks set")
	}
}

func TestLoadInvalidNodeEnv(t *testing.T) {
	t.Setenv("NODE_ENV", "staging")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for invalid NODE_ENV")
	}
}

func TestLoadInvalidPublicURL(t *testing.T) {
	t.Setenv("NODE_ENV", "development")
	t.Setenv("PUBLIC_URL", "not-a-url")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for invalid PUBLIC_URL")
	}
}

func TestLoadInvalidIssuerURL(t *testing.T) {
	t.Setenv("NODE_ENV", "development")
	t.Setenv("RESONANS_JWT_ISSUER", "not-a-url")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for invalid RESONANS_JWT_ISSUER")
	}
}

func TestLoadProductionFlag(t *testing.T) {
	t.Setenv("NODE_ENV", "production")
	t.Setenv("PUBLIC_URL", "https://cms.example.com")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.IsProduction() {
		t.Error("IsProduction should be true")
	}
}

// The dev auth gate is opened ONLY by RESONANS_DEV_AUTH=1, never by the absence
// of NODE_ENV=production (riff KH-1012). An empty NODE_ENV loads as
// "development", which is exactly the deploy mistake this guards against.
func TestDevAuthRequiresPositiveOptIn(t *testing.T) {
	cases := []devAuthCase{
		{name: "(a) empty NODE_ENV, no JWT, no opt-in", nodeEnv: "", wantErr: ErrNoEditorAuth},
		{name: "(a) development, no JWT, no opt-in", nodeEnv: "development", wantErr: ErrNoEditorAuth},
		{name: "(a) opt-in 'yes' is not an opt-in", nodeEnv: "", devAuth: "yes", wantErr: ErrNoEditorAuth},
		{name: "(a) opt-in 'true' is not an opt-in", nodeEnv: "", devAuth: "true", wantErr: ErrNoEditorAuth},
		{name: "(a) opt-in ' 1 ' (whitespace) opens", nodeEnv: "", devAuth: " 1 ", wantEditor: true, wantDelivery: true},
		{name: "(b) opt-in, no JWT", nodeEnv: "", devAuth: "1", wantEditor: true, wantDelivery: true},
		// The variable is ignored, except that an upgrade does not open the header.
		{name: "opt-in, RESONANS_DELIVERY_TOKEN still set", nodeEnv: "", devAuth: "1", deliveryToken: true, wantEditor: true},
		{name: "(c) JWT set: header ignored even with opt-in", nodeEnv: "development", devAuth: "1", jwt: true, deliveryToken: true},
		{name: "JWT set, no delivery token, no opt-in", nodeEnv: "development", jwt: true},
		{name: "opt-in in production", nodeEnv: "production", devAuth: "1", jwt: true, deliveryToken: true, wantErr: ErrDevAuthInProd},
		{name: "production, no JWT", nodeEnv: "production", wantErr: ErrNoEditorAuth},
		{name: "production, fully configured", nodeEnv: "production", jwt: true, deliveryToken: true},
		{name: "production, JWT set, no delivery token", nodeEnv: "production", jwt: true},
		// A blank value is read as unset.
		{name: "delivery token of spaces is no token", nodeEnv: "production", jwt: true, rawDeliveryToken: "   "},
		{name: "delivery token of a tab is no token", nodeEnv: "development", jwt: true, rawDeliveryToken: "\t"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			setDevAuthEnv(t, c)
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			checkDevAuth(t, c, cfg)
		})
	}
}

type devAuthCase struct {
	name                     string
	nodeEnv, devAuth         string
	jwt, deliveryToken       bool
	rawDeliveryToken         string // set as is, when not ""
	wantEditor, wantDelivery bool
	wantErr                  error
}

func setDevAuthEnv(t *testing.T, c devAuthCase) {
	t.Helper()
	t.Setenv("NODE_ENV", c.nodeEnv)
	t.Setenv("RESONANS_DEV_AUTH", c.devAuth)
	t.Setenv("PUBLIC_URL", "")
	t.Setenv("RESONANS_JWT_ISSUER", "")
	t.Setenv("RESONANS_JWKS_URL", "")
	t.Setenv("RESONANS_DELIVERY_TOKEN", "")
	if c.jwt {
		t.Setenv("RESONANS_JWT_ISSUER", "https://auth.example")
		t.Setenv("RESONANS_JWKS_URL", "https://auth.example/jwks.json")
		t.Setenv("RESONANS_JWT_AUDIENCE", "resotone")
	}
	if c.deliveryToken {
		t.Setenv("RESONANS_DELIVERY_TOKEN", "svc")
	}
	if c.rawDeliveryToken != "" {
		t.Setenv("RESONANS_DELIVERY_TOKEN", c.rawDeliveryToken)
	}
}

func checkDevAuth(t *testing.T, c devAuthCase, cfg *Config) {
	t.Helper()
	editor, eErr := cfg.EditorDevAuth()
	delivery, dErr := cfg.DeliveryDevAuth()
	gotErr := eErr
	if gotErr == nil {
		gotErr = dErr
	}
	if !errors.Is(gotErr, c.wantErr) {
		t.Fatalf("err = %v, want %v", gotErr, c.wantErr)
	}
	if c.wantErr == nil && (editor != c.wantEditor || delivery != c.wantDelivery) {
		t.Errorf("editor=%v delivery=%v, want %v/%v", editor, delivery, c.wantEditor, c.wantDelivery)
	}
}

// RESONANS_DELIVERY_TOKEN does nothing any more: the start goes on, with one
// warning that says what to do and never the value.
func TestOldDeliveryTokenIsIgnoredWithOneWarning(t *testing.T) {
	const old = "old-token-not-a-secret"
	for value, want := range map[string]int{old: 1, "": 0, "  ": 0} {
		t.Setenv("RESONANS_DELIVERY_TOKEN", value)
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, w := range cfg.Warnings {
			if strings.Contains(w, old) {
				t.Errorf("the warning holds the value: %q", w)
			}
			if strings.HasPrefix(w, "RESONANS_DELIVERY_TOKEN: ") && strings.Contains(w, "Project settings > API keys") {
				n++
			}
		}
		if n != want {
			t.Errorf("%q: %d warnings, want %d: %q", value, n, want, cfg.Warnings)
		}
	}
}

func TestStorageBackendNameMakesProductionChooseOnPurpose(t *testing.T) {
	cases := []struct {
		name    string
		cfg     Config
		want    string
		wantErr error
	}{
		{"production without any storage refuses to start", Config{NodeEnv: "production"}, "", ErrNoStorage},
		{"production with a disk root picks disk", Config{NodeEnv: "production", StorageDir: "/var/lib/resotone/assets"}, "disk", nil},
		{"production with bunny picks bunny", Config{NodeEnv: "production", StorageEndpoint: "storage.bunnycdn.com", StorageZone: "z", StorageKey: "k"}, "bunny", nil},
		{"bunny wins over a disk root", Config{NodeEnv: "production", StorageDir: "/var/lib/resotone/assets", StorageEndpoint: "storage.bunnycdn.com", StorageZone: "z", StorageKey: "k"}, "bunny", nil},
		{"development without storage still gets memory", Config{NodeEnv: "development"}, "memory", nil},
		// A half-set Bunny config is the shape a deploy actually lands in when
		// one variable is forgotten. It must not count as configured.
		{"production with a partial bunny config refuses to start", Config{NodeEnv: "production", StorageEndpoint: "storage.bunnycdn.com", StorageZone: "z"}, "", ErrNoStorage},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.cfg.StorageBackendName()
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("backend = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCDNBaseFollowsPublicURLWhenUnset(t *testing.T) {
	t.Setenv("PUBLIC_URL", "https://cms.example.org/")
	t.Setenv("BUNNY_CDN_BASE", "") // the shape `${VAR:-}` in a compose file produces
	t.Setenv("RESONANS_DEV_AUTH", "1")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if want := "https://cms.example.org/_assets"; cfg.CDNBase != want {
		t.Fatalf("CDNBase = %q, want %q — an empty pass-through must not fall back to localhost", cfg.CDNBase, want)
	}

	t.Setenv("BUNNY_CDN_BASE", "https://cdn.example.org")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.CDNBase != "https://cdn.example.org" {
		t.Fatalf("an explicit CDN base was overwritten: %q", cfg.CDNBase)
	}
}

// The source offer is published on an unauthenticated endpoint. Today it is read
// by people, so a `javascript:` value is merely useless — the point of rejecting
// it at load is that the day somebody renders the field as a link, the question
// cannot arise. A guard placed at the sink has to be remembered; this one does not.
func TestSourceOfferMustBeAnHTTPURL(t *testing.T) {
	t.Setenv("RESONANS_DEV_AUTH", "1")

	for _, bad := range []string{
		"javascript:alert(1)",
		"data:text/html,<script>alert(1)</script>",
		"file:///etc/passwd",
		"ftp://example.org/src",
		"not a url",
		"example.org/src", // no scheme: url.Parse accepts it, so it needs the Host check
	} {
		t.Run(bad, func(t *testing.T) {
			t.Setenv("RESONANS_SOURCE_URL", bad)
			if _, err := Load(); err == nil {
				t.Fatalf("Load accepted RESONANS_SOURCE_URL=%q", bad)
			}
		})
	}

	// Positive control: without it, a Load that rejected EVERY value would pass
	// all of the above.
	for _, good := range []string{
		"https://git.example.org/our-fork",
		"http://git.internal.example/resotone",
	} {
		t.Setenv("RESONANS_SOURCE_URL", good)
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load rejected a valid source URL %q: %v", good, err)
		}
		if cfg.SourceURL != good {
			t.Fatalf("SourceURL = %q, want %q", cfg.SourceURL, good)
		}
	}
}

// The JWKS is the trust anchor for every editor request. Over plain http anyone
// on the path can substitute the signing keys and mint tokens this server would
// accept — an authentication bypass, not a hygiene warning. So production demands
// https, and the waiver has to be declared rather than inferred.
//
// The development cases are the blast-radius measurement, not filler: staging
// runs NODE_ENV=development with a named http accept, and this guard must leave
// it alone.
func TestProductionDemandsHTTPSForTheTrustAnchor(t *testing.T) {
	const (
		secureJWKS   = "https://auth.example.org/.well-known/jwks.json"
		secureIssuer = "https://auth.example.org"
		plainJWKS    = "http://auth.example.org/.well-known/jwks.json"
		plainIssuer  = "http://auth.example.org"
	)
	cases := []struct {
		name          string
		nodeEnv       string
		issuer, jwks  string
		waive         string
		wantErrSubstr string
	}{
		{"production with https is fine", "production", secureIssuer, secureJWKS, "", ""},
		{"production with a plain-http JWKS is refused", "production", secureIssuer, plainJWKS, "", "RESONANS_JWKS_URL: must be https in production"},
		{"production with a plain-http issuer is refused", "production", plainIssuer, secureJWKS, "", "RESONANS_JWT_ISSUER: must be https in production"},
		// Staging. If this ever starts failing, the guard has reached past
		// production and broken the named accept it was told not to touch.
		{"development keeps its named http accept", "development", plainIssuer, plainJWKS, "", ""},
		{"the waiver opens it, deliberately", "production", plainIssuer, plainJWKS, "1", ""},
		// Only one positively declared value waives a security property.
		{"true does not waive it", "production", secureIssuer, plainJWKS, "true", "must be https in production"},
		{"yes does not waive it", "production", secureIssuer, plainJWKS, "yes", "must be https in production"},
		{"empty does not waive it", "production", secureIssuer, plainJWKS, "", "must be https in production"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("NODE_ENV", tc.nodeEnv)
			t.Setenv("RESONANS_JWT_ISSUER", tc.issuer)
			t.Setenv("RESONANS_JWKS_URL", tc.jwks)
			t.Setenv("RESONANS_JWT_AUDIENCE", "resotone")
			t.Setenv("RESONANS_ALLOW_INSECURE_JWKS", tc.waive)
			t.Setenv("RESONANS_STORAGE_DIR", "/tmp/resotone-assets")
			t.Setenv("DATABASE_URL", "postgres://x@localhost:5432/x")

			cfg, err := Load()
			if tc.wantErrSubstr == "" {
				if err != nil {
					t.Fatalf("Load() = %v, want no error", err)
				}
				if cfg.JWKSURL != tc.jwks {
					t.Fatalf("JWKSURL = %q, want %q", cfg.JWKSURL, tc.jwks)
				}
				return
			}
			if err == nil {
				t.Fatalf("Load() accepted %s with NODE_ENV=%s and waiver %q", tc.jwks, tc.nodeEnv, tc.waive)
			}
			if !strings.Contains(err.Error(), tc.wantErrSubstr) {
				t.Fatalf("error = %v, want it to contain %q", err, tc.wantErrSubstr)
			}
		})
	}
}

// TestNodeEnvDefaultedDistinguishesSourceFromValue pins the one thing the value
// alone cannot say.
//
// 🔴 The discriminating pair is "declared development" vs "defaulted
// development": identical NodeEnv, opposite NodeEnvDefaulted. Without that pair
// this test would pass against a field hard-wired to `NodeEnv != "production"`,
// which is a different claim and a wrong one — staging declares development on
// purpose. Measured 2026-10-06: a migrate container logged
// "env":"development" on a production box, and nothing in the config or the log
// could tell a forgotten variable from a deliberate one.
func TestNodeEnvDefaultedDistinguishesSourceFromValue(t *testing.T) {
	cases := []struct {
		name, raw     string
		wantEnv       string
		wantDefaulted bool
	}{
		{name: "unset falls back and says so", raw: "", wantEnv: "development", wantDefaulted: true},
		{name: "declared development is NOT defaulted", raw: "development", wantEnv: "development", wantDefaulted: false},
		{name: "declared production", raw: "production", wantEnv: "production", wantDefaulted: false},
		{name: "declared test", raw: "test", wantEnv: "test", wantDefaulted: false},
		// getenv trims before it decides, so whitespace is absence for the value;
		// the source has to agree, or the two fields would describe different envs.
		{name: "whitespace only is absence, like getenv treats it", raw: "   ", wantEnv: "development", wantDefaulted: true},
		{name: "declared with padding is still declared", raw: "  production  ", wantEnv: "production", wantDefaulted: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("NODE_ENV", c.raw)
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.NodeEnv != c.wantEnv {
				t.Errorf("NodeEnv = %q, want %q", cfg.NodeEnv, c.wantEnv)
			}
			if cfg.NodeEnvDefaulted != c.wantDefaulted {
				t.Errorf("NodeEnvDefaulted = %v, want %v (NODE_ENV=%q)", cfg.NodeEnvDefaulted, c.wantDefaulted, c.raw)
			}
		})
	}
}

func TestDefaultLocale(t *testing.T) {
	t.Run("unset keeps the historic default", func(t *testing.T) {
		t.Setenv("RESONANS_DEFAULT_LOCALE", "")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.DefaultLocale != "da" {
			t.Errorf("DefaultLocale = %q, want da", cfg.DefaultLocale)
		}
	})
	for _, ok := range []string{"en", "da", "fil", "pt-BR", "zh-Hant"} {
		t.Run("accepts "+ok, func(t *testing.T) {
			t.Setenv("RESONANS_DEFAULT_LOCALE", ok)
			cfg, err := Load()
			if err != nil {
				t.Fatal(err)
			}
			if cfg.DefaultLocale != ok {
				t.Errorf("DefaultLocale = %q, want %q", cfg.DefaultLocale, ok)
			}
		})
	}
	for _, bad := range []string{"EN", "english", "e", "en_US", "en-", "en us", "../x"} {
		t.Run("refuses "+bad, func(t *testing.T) {
			t.Setenv("RESONANS_DEFAULT_LOCALE", bad)
			if _, err := Load(); err == nil {
				t.Errorf("Load accepted %q", bad)
			}
		})
	}
}

func TestWebhookKeyMustBeLongEnoughOrAbsent(t *testing.T) {
	t.Run("unset is allowed", func(t *testing.T) {
		t.Setenv("RESONANS_WEBHOOK_KEY", "")
		cfg, err := Load()
		if err != nil || cfg.WebhookKey != "" {
			t.Fatalf("cfg.WebhookKey = %q, err %v", cfg.WebhookKey, err)
		}
	})
	t.Run("32 characters is accepted", func(t *testing.T) {
		key := strings.Repeat("k", 32)
		t.Setenv("RESONANS_WEBHOOK_KEY", key)
		cfg, err := Load()
		if err != nil || cfg.WebhookKey != key {
			t.Fatalf("err %v", err)
		}
	})
	t.Run("31 characters refuses to boot and the error does not hold the key", func(t *testing.T) {
		key := strings.Repeat("s3cret", 5) + "x"
		t.Setenv("RESONANS_WEBHOOK_KEY", key)
		_, err := Load()
		if err == nil || !strings.Contains(err.Error(), "RESONANS_WEBHOOK_KEY") {
			t.Fatalf("err = %v; want a refusal naming the variable", err)
		}
		if strings.Contains(err.Error(), "s3cret") {
			t.Fatalf("the error holds the key: %v", err)
		}
	})
}

func TestWebhookAllowPrivateIsADevelopmentOptIn(t *testing.T) {
	for _, v := range []string{"", "0", "true", "yes", "on", " 2 "} {
		t.Run("off for "+strconv.Quote(v), func(t *testing.T) {
			t.Setenv("RESONANS_WEBHOOK_ALLOW_PRIVATE", v)
			cfg, err := Load()
			if err != nil || cfg.WebhookAllowPrivate {
				t.Fatalf("WebhookAllowPrivate = %v, err %v; only the value 1 turns it on", cfg != nil && cfg.WebhookAllowPrivate, err)
			}
		})
	}
	t.Run("1 turns it on outside production", func(t *testing.T) {
		t.Setenv("RESONANS_WEBHOOK_ALLOW_PRIVATE", "1")
		cfg, err := Load()
		if err != nil || !cfg.WebhookAllowPrivate {
			t.Fatalf("err %v", err)
		}
	})
	t.Run("production refuses to boot with it", func(t *testing.T) {
		t.Setenv("NODE_ENV", "production")
		t.Setenv("PUBLIC_URL", "https://cms.example.org")
		t.Setenv("RESONANS_WEBHOOK_ALLOW_PRIVATE", "")
		if _, err := Load(); err != nil {
			t.Fatalf("control: production does not boot without the setting either: %v", err)
		}
		t.Setenv("RESONANS_WEBHOOK_ALLOW_PRIVATE", "1")
		_, err := Load()
		if err == nil || !strings.Contains(err.Error(), "RESONANS_WEBHOOK_ALLOW_PRIVATE") {
			t.Fatalf("err = %v; want a refusal naming the variable", err)
		}
	})
}

func TestLargestUpload(t *testing.T) {
	for v, want := range map[string]int{"": 50, "1": 1, " 200 ": 200, "0": 0, "-5": 0, "50MB": 0, "1025": 0} {
		t.Setenv("RESONANS_MAX_UPLOAD_MB", v)
		cfg, err := Load()
		switch {
		case want == 0 && err == nil:
			t.Errorf("Load accepted %q", v)
		case want > 0 && (err != nil || cfg.MaxUploadMB != want):
			t.Errorf("%q: err %v, want %d", v, err, want)
		}
	}
}

func TestVariantCacheSize(t *testing.T) {
	t.Run("unset is a gigabyte", func(t *testing.T) {
		t.Setenv("RESONANS_VARIANT_CACHE_MB", "")
		cfg, err := Load()
		if err != nil || cfg.VariantCacheMB != 1024 {
			t.Fatalf("VariantCacheMB = %d, err %v", cfg.VariantCacheMB, err)
		}
	})
	for v, want := range map[string]int{"0": 0, "256": 256, " 64 ": 64} {
		t.Run("accepts "+v, func(t *testing.T) {
			t.Setenv("RESONANS_VARIANT_CACHE_MB", v)
			cfg, err := Load()
			if err != nil || cfg.VariantCacheMB != want {
				t.Fatalf("VariantCacheMB = %d, err %v; want %d", cfg.VariantCacheMB, err, want)
			}
		})
	}
	// A typo must not fall back to the default: the operator meant a bound.
	for _, bad := range []string{"-1", "1GB", "1.5", "lots"} {
		t.Run("refuses "+bad, func(t *testing.T) {
			t.Setenv("RESONANS_VARIANT_CACHE_MB", bad)
			if _, err := Load(); err == nil {
				t.Errorf("Load accepted %q", bad)
			}
		})
	}
}

// How long the bin and Activity keep things. A typo must not fall back to the
// default: things would go sooner or later than the operator meant.
func TestRetentionDays(t *testing.T) {
	for name, setting := range map[string]struct {
		def int
		of  func(*Config) int
	}{
		"RESONANS_BIN_RETENTION_DAYS":      {30, func(c *Config) int { return c.BinRetentionDays }},
		"RESONANS_ACTIVITY_RETENTION_DAYS": {90, func(c *Config) int { return c.ActivityRetentionDays }},
	} {
		for v, want := range map[string]int{"": setting.def, "0": 0, "7": 7, " 45 ": 45} {
			t.Run(name+" accepts "+v, func(t *testing.T) {
				t.Setenv(name, v)
				cfg, err := Load()
				if err != nil || setting.of(cfg) != want {
					t.Fatalf("Load(%q) = %+v, err %v; want %d days", v, cfg, err, want)
				}
			})
		}
		for _, bad := range []string{"-1", "30d", "1.5", "month"} {
			t.Run(name+" refuses "+bad, func(t *testing.T) {
				t.Setenv(name, bad)
				if _, err := Load(); err == nil || !strings.Contains(err.Error(), name) {
					t.Errorf("Load(%q) err = %v; want a refusal naming the variable", bad, err)
				}
			})
		}
	}
}

func TestSchemaPacks(t *testing.T) {
	t.Setenv("NODE_ENV", "development")
	t.Setenv("RESONANS_SCHEMA_PACKS", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.SchemaPacks) != 0 {
		t.Errorf("default SchemaPacks = %v, want none", cfg.SchemaPacks)
	}
	t.Setenv("RESONANS_SCHEMA_PACKS", " demo, ,other ")
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(cfg.SchemaPacks, "|"); got != "demo|other" {
		t.Errorf("SchemaPacks = %q, want demo|other", got)
	}
}

func TestSentryIsOffByDefaultAndFollowsNodeEnv(t *testing.T) {
	t.Setenv("NODE_ENV", "test")
	t.Setenv("SENTRY_DSN", "")
	t.Setenv("SENTRY_ENVIRONMENT", "")
	t.Setenv("SENTRY_RELEASE", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.SentryDSN != "" {
		t.Errorf("SentryDSN = %q, want empty (off)", cfg.SentryDSN)
	}
	if cfg.SentryEnvironment != "test" {
		t.Errorf("SentryEnvironment = %q, want the NODE_ENV value", cfg.SentryEnvironment)
	}
	if cfg.SentryRelease != "" {
		t.Errorf("SentryRelease = %q, want empty", cfg.SentryRelease)
	}
}

func TestSentryEnvironmentOverride(t *testing.T) {
	t.Setenv("NODE_ENV", "development")
	t.Setenv("SENTRY_ENVIRONMENT", "preview")
	t.Setenv("SENTRY_RELEASE", "resotone-1.2.3")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.SentryEnvironment != "preview" || cfg.SentryRelease != "resotone-1.2.3" {
		t.Errorf("got env=%q release=%q", cfg.SentryEnvironment, cfg.SentryRelease)
	}
}

// US-R067: a tenant is made a project only with the explicit opt-in outside
// production; no NODE_ENV does it by itself.
func TestDevProjects(t *testing.T) {
	for _, env := range []string{"production", "development", "test", ""} {
		for _, devAuth := range []bool{false, true} {
			c := &Config{NodeEnv: env, DevAuth: devAuth}
			if want := devAuth && env != "production"; c.DevProjects() != want {
				t.Errorf("NODE_ENV=%q, dev auth %t: %t, want %t", env, devAuth, !want, want)
			}
		}
	}
}

// US-R387 AC-4: every secret Load reads can come from a file, and one that
// cannot be right stops the start with the setting's name and nothing of the
// secret.
func TestEverySecretCanComeFromAFile(t *testing.T) {
	const value = "a-secret-of-more-than-thirty-two-characters"
	for name, get := range map[string]func(*Config) string{
		"DATABASE_URL":            func(c *Config) string { return c.DatabaseURL },
		"RESONANS_PREVIEW_SECRET": func(c *Config) string { return c.PreviewSecret },
		"RESONANS_WEBHOOK_KEY":    func(c *Config) string { return c.WebhookKey },
		"RESONANS_APP_CODE_KEY":   func(c *Config) string { return c.AppCodeKey },
		"BUNNY_STORAGE_KEY":       func(c *Config) string { return c.StorageKey },
	} {
		t.Run(name, func(t *testing.T) {
			accountsEnv(t)
			t.Setenv(name, "")
			file := filepath.Join(t.TempDir(), "secret")
			t.Setenv(name+"_FILE", file)
			refused := func(why string) {
				t.Helper()
				if _, err := Load(); err == nil || !strings.Contains(err.Error(), name) || !strings.Contains(err.Error(), why) || strings.Contains(err.Error(), value) {
					t.Errorf("err = %v, want one that names %s and says %q", err, name, why)
				}
			}
			refused("cannot read the file")
			write := func(content string) {
				t.Helper()
				if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			write("\n")
			refused("the file is empty")
			write(value + "\r\n")
			cfg, err := Load()
			if err != nil {
				t.Fatal(err)
			}
			if get(cfg) != value {
				t.Errorf("%s from a file = %q", name, get(cfg))
			}
			t.Setenv(name, value)
			refused("not both")
		})
	}
}

// US-R387 AC-7: a program keeps the settings it started with. What changes in
// the environment, or in a secret's file, is there at the next start.
func TestAChangedSettingTakesARestart(t *testing.T) {
	accountsEnv(t)
	t.Setenv("RESONANS_WEBHOOK_KEY", "")
	key := filepath.Join(t.TempDir(), "key")
	set := func(name, key1 string) {
		t.Helper()
		t.Setenv("RESONANS_INSTALLATION_NAME", name)
		t.Setenv("RESONANS_WEBHOOK_KEY_FILE", key)
		if err := os.WriteFile(key, []byte(key1), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	first, second := strings.Repeat("1", 40), strings.Repeat("2", 40)
	set("First", first)
	running, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	set("Second", second)
	if running.Installation.Name != "First" || running.WebhookKey != first {
		t.Errorf("the running program has %q", running.Installation.Name)
	}
	restarted, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if restarted.Installation.Name != "Second" || restarted.WebhookKey != second {
		t.Errorf("after a restart it has %q", restarted.Installation.Name)
	}
}

// US-R387 AC-6: what Help says is on follows the settings.
func TestFeaturesFollowTheSettings(t *testing.T) {
	accountsEnv(t)
	for _, name := range []string{"RESONANS_JWT_ISSUER", "RESONANS_JWKS_URL", "RESONANS_JWT_AUDIENCE"} {
		t.Setenv(name, "")
	}
	cfg, err := Load()
	if err != nil || cfg.Installation.Email || cfg.Installation.SingleSignOn {
		t.Fatalf("nothing set = %+v, %v", cfg.Installation, err)
	}
	t.Setenv("RESONANS_SMTP_HOST", "smtp.example.test")
	t.Setenv("RESONANS_MAIL_FROM", studioPerson.Email)
	t.Setenv("RESONANS_JWT_ISSUER", "https://id.example.test")
	t.Setenv("RESONANS_JWKS_URL", "https://id.example.test/jwks")
	t.Setenv("RESONANS_JWT_AUDIENCE", "resotone")
	if cfg, err = Load(); err != nil || !cfg.Installation.Email || !cfg.Installation.SingleSignOn {
		t.Errorf("both set = %+v, %v", cfg.Installation, err)
	}
}
