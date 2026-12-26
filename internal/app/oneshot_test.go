package app

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/media"
)

// Each one-shot refuses to run without a database, naming its own command, and
// says so before it tries to connect anywhere.
func TestOneShotsRequireADatabase(t *testing.T) {
	t.Setenv("NODE_ENV", "development")
	t.Setenv("DATABASE_URL", "")
	ctx := context.Background()
	for name, run := range map[string]func() error{
		"seed":              func() error { return Seed(ctx) },
		"sanitize-backfill": func() error { return SanitizeBackfill(ctx, false) },
		"slug-audit":        func() error { return SlugAudit(ctx) },
		"migrate":           func() error { return Migrate(ctx) },
	} {
		if err := run(); err == nil || !strings.Contains(err.Error(), "DATABASE_URL is required for "+name) {
			t.Errorf("%s without DATABASE_URL = %v, want the refusal naming %q", name, err, name)
		}
	}
}

// The seed's tenant is checked before any connection: a typo must not reach
// the database as some other tenant.
func TestSeedRequiresATenantUUID(t *testing.T) {
	t.Setenv("NODE_ENV", "development")
	t.Setenv("DATABASE_URL", "postgres://nobody@127.0.0.1:1/none?sslmode=disable")
	for _, bad := range []string{"", "not-a-uuid", "1234"} {
		t.Setenv("RESONANS_SEED_TENANT", bad)
		if err := Seed(context.Background()); err == nil || !strings.Contains(err.Error(), "RESONANS_SEED_TENANT must be a tenant uuid") {
			t.Errorf("RESONANS_SEED_TENANT=%q: Seed = %v, want the tenant refusal", bad, err)
		}
	}
}

func TestParseLevel(t *testing.T) {
	for in, want := range map[string]slog.Level{
		"fatal": slog.LevelError, "ERROR": slog.LevelError, "warn": slog.LevelWarn,
		"debug": slog.LevelDebug, "trace": slog.LevelDebug, "info": slog.LevelInfo, "": slog.LevelInfo, "loud": slog.LevelInfo,
	} {
		if got := parseLevel(in); got != want {
			t.Errorf("parseLevel(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestVersionAndRevisionAreTheStampedValues(t *testing.T) {
	oldV, oldR := version, revision
	t.Cleanup(func() { version, revision = oldV, oldR })
	version, revision = "1.2.3", "abc123"
	if Version() != "1.2.3" || Revision() != "abc123" {
		t.Errorf("Version/Revision = %q/%q", Version(), Revision())
	}
}

// The delivery envelope expands an asset id through this resolver. A bad or
// foreign id resolves to nothing (the id then passes through), and only the
// dimensions an asset actually has are reported.
func TestMediaAssetResolver(t *testing.T) {
	ctx := context.Background()
	store := media.NewMemoryStore()
	svc := media.NewService(store, media.NewMemoryBackend(), media.NewURLBuilder("https://cdn.example"))
	r := &mediaAssetResolver{media: svc}
	tenant, other := uuid.New(), uuid.New()
	w, h := 800, 600
	img, err := store.Create(ctx, tenant, media.Asset{Kind: media.KindImage, StorageKey: "t/i.png", Width: &w, Height: &h, SizeBytes: 42})
	if err != nil {
		t.Fatal(err)
	}
	file, err := store.Create(ctx, tenant, media.Asset{Kind: media.KindFile, StorageKey: "t/f.pdf"})
	if err != nil {
		t.Fatal(err)
	}

	got, ok := r.ResolveAsset(ctx, tenant, img.ID.String(), "da")
	if !ok || got["url"] != "https://cdn.example/t/i.png" || got["width"] != 800 || got["height"] != 600 || got["sizeBytes"] != int64(42) {
		t.Errorf("image = %v, %v", got, ok)
	}
	got, ok = r.ResolveAsset(ctx, tenant, file.ID.String(), "da")
	_, hasW := got["width"]
	_, hasSize := got["sizeBytes"]
	if !ok || hasW || hasSize {
		t.Errorf("file = %v; want a url and no dimensions or size it does not have", got)
	}
	for name, id := range map[string]string{"not a uuid": "asset-1", "unknown": uuid.NewString()} {
		if got, ok := r.ResolveAsset(ctx, tenant, id, "da"); ok {
			t.Errorf("%s resolved to %v", name, got)
		}
	}
	if got, ok := r.ResolveAsset(ctx, other, img.ID.String(), "da"); ok {
		t.Errorf("another tenant resolved the asset: %v", got)
	}
}

// With Resotone serving the bytes, a resizable image also carries a srcset
// hint per format; a file does not.
func TestMediaAssetResolverAddsTheSrcSetHint(t *testing.T) {
	ctx := context.Background()
	store := media.NewMemoryStore()
	svc := media.NewService(store, media.NewMemoryBackend(), media.NewURLBuilder("https://cms.example/_assets", media.WithVariantHints()))
	r := &mediaAssetResolver{media: svc}
	tenant := uuid.New()
	w, h := 800, 600
	img, err := store.Create(ctx, tenant, media.Asset{Kind: media.KindImage, StorageKey: "t/i.jpg", Mime: "image/jpeg", Width: &w, Height: &h})
	if err != nil {
		t.Fatal(err)
	}
	file, err := store.Create(ctx, tenant, media.Asset{Kind: media.KindFile, StorageKey: "t/f.pdf", Mime: "application/pdf"})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := r.ResolveAsset(ctx, tenant, img.ID.String(), "da")
	set, ok := got["srcset"].(media.SrcSet)
	if !ok || set.WebP != "https://cms.example/_assets/t/i.jpg?w=320&fm=webp 320w, https://cms.example/_assets/t/i.jpg?w=640&fm=webp 640w" || set.AVIF == "" {
		t.Errorf("image srcset = %#v", got["srcset"])
	}
	if got, _ := r.ResolveAsset(ctx, tenant, file.ID.String(), "da"); got["srcset"] != nil {
		t.Errorf("a file got a srcset: %v", got["srcset"])
	}
}

// admin grant checks its arguments before it connects anywhere: a typo in the
// tenant must not reach the database as another tenant, and nothing is granted
// to an empty subject.
func TestAdminGrantRefusesBadArgumentsBeforeConnecting(t *testing.T) {
	t.Setenv("NODE_ENV", "development")
	t.Setenv("DATABASE_URL", "postgres://nobody@127.0.0.1:1/none?sslmode=disable")
	t.Setenv("RESONANS_JWT_ISSUER", "")
	t.Setenv("RESONANS_JWKS_URL", "")
	t.Setenv("RESONANS_TENANT_ID", "")
	t.Setenv("RESONANS_TENANT_MODE", "")
	ctx := context.Background()
	good := uuid.NewString()
	for name, c := range map[string]struct{ issuer, sub, tenant, want string }{
		"no issuer":      {"", "u1", good, "--issuer is required"},
		"no sub":         {"https://idp.example", "  ", good, "--sub is required"},
		"tenant typo":    {"https://idp.example", "u1", "acme", "--project must be a project uuid"},
		"no tenant":      {"https://idp.example", "u1", "", "--project must be a project uuid"},
		"unreachable db": {"https://idp.example", "u1", good, "connect db"},
	} {
		if err := AdminGrant(ctx, c.issuer, c.sub, c.tenant); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: AdminGrant = %v, want an error containing %q", name, err, c.want)
		}
	}
}

func TestAdminGrantRequiresADatabase(t *testing.T) {
	t.Setenv("NODE_ENV", "development")
	t.Setenv("DATABASE_URL", "")
	err := AdminGrant(context.Background(), "https://idp.example", "u1", uuid.NewString())
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL is required for admin grant") {
		t.Errorf("AdminGrant without DATABASE_URL = %v", err)
	}
}
