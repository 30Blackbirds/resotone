package users

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
)

// runKeyCases is the behavior every KeyAdmin must have. It runs against the
// in-memory store here and against Postgres in the integration build.
func runKeyCases(t *testing.T, s KeyAdmin) {
	t.Helper()
	ctx := context.Background()
	tenant, other := uuid.New(), uuid.New()
	creator := uuid.New()

	k, key, err := s.CreateKey(ctx, tenant, NewAPIKey{Name: "  build job ", Role: auth.RoleEditor, CreatedBy: creator})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if k.Name != "build job" || k.Role != "editor" || k.CreatedBy == nil || *k.CreatedBy != creator || k.RevokedAt != nil {
		t.Fatalf("created key = %+v", k)
	}
	if !keyPattern.MatchString(key) {
		t.Fatalf("the key does not have the documented shape")
	}

	t.Run("a key authenticates as its tenant and role, and as no user", func(t *testing.T) {
		a, err := s.VerifyKey(ctx, key)
		if err != nil {
			t.Fatalf("verify: %v", err)
		}
		if a.Tenant != tenant.String() || a.Role != auth.RoleEditor || a.Sub != "apikey:"+k.ID.String() || a.UserID != uuid.Nil || a.KeyOwner != creator {
			t.Fatalf("actor = %+v", a)
		}
		list, _ := s.ListKeys(ctx, tenant)
		if len(list) != 1 || list[0].LastUsedAt == nil {
			t.Fatalf("after use, the list = %+v", list)
		}
	})

	t.Run("anything that is not exactly the key is refused the same way", func(t *testing.T) {
		tHex, idHex, secret := key[4:36], key[37:69], key[70:]
		flipped := "A" + secret[1:]
		if secret[0] == 'A' {
			flipped = "B" + secret[1:]
		}
		otherHex := strings.ReplaceAll(other.String(), "-", "")
		for name, bad := range map[string]string{
			"empty":                   "",
			"prefix only":             "rsk_",
			"a jwt":                   "eyJhbGciOiJSUzI1NiJ9.e30.sig",
			"wrong secret":            "rsk_" + tHex + "_" + idHex + "_" + flipped,
			"short secret":            "rsk_" + tHex + "_" + idHex + "_" + secret[:42],
			"long secret":             key + "A",
			"another tenant named":    "rsk_" + otherHex + "_" + idHex + "_" + secret,
			"unknown key id":          "rsk_" + tHex + "_" + otherHex + "_" + secret,
			"upper case tenant":       "rsk_" + strings.ToUpper(tHex) + "_" + idHex + "_" + secret,
			"sql in the id":           "rsk_" + tHex + "_' or 1=1 --" + "_" + secret,
			"leading space":           " " + key,
			"secret of the right len": "rsk_" + tHex + "_" + idHex + "_" + strings.Repeat("A", 43),
		} {
			if _, err := s.VerifyKey(ctx, bad); !errors.Is(err, auth.ErrInvalidKey) {
				t.Errorf("%s: %v, want ErrInvalidKey", name, err)
			}
		}
		// Positive control in the same run: the real key still works.
		if _, err := s.VerifyKey(ctx, key); err != nil {
			t.Fatalf("control: the real key stopped working: %v", err)
		}
	})

	t.Run("the list is the tenant's own and holds no secret", func(t *testing.T) {
		if list, err := s.ListKeys(ctx, other); err != nil || len(list) != 0 {
			t.Fatalf("another tenant lists %d keys, %v", len(list), err)
		}
		_, otherKey, err := s.CreateKey(ctx, other, NewAPIKey{Name: "theirs", Role: auth.RoleViewer})
		if err != nil {
			t.Fatal(err)
		}
		list, _ := s.ListKeys(ctx, tenant)
		if len(list) != 1 || list[0].ID != k.ID {
			t.Fatalf("tenant lists %+v", list)
		}
		a, err := s.VerifyKey(ctx, otherKey)
		if err != nil || a.Tenant != other.String() || a.Role != auth.RoleViewer || a.KeyOwner != uuid.Nil {
			t.Fatalf("the other tenant's key = %+v, %v", a, err)
		}
	})

	t.Run("what cannot become a key", func(t *testing.T) {
		past := time.Now().Add(-time.Minute)
		for name, in := range map[string]NewAPIKey{
			"no name":       {Name: "  ", Role: auth.RoleEditor},
			"long name":     {Name: strings.Repeat("n", maxKeyNameLen+1), Role: auth.RoleEditor},
			"admin":         {Name: "x", Role: auth.RoleAdmin},
			"reviewer":      {Name: "x", Role: auth.RoleReviewer},
			"no role":       {Name: "x", Role: auth.RoleNone},
			"expiry passed": {Name: "x", Role: auth.RoleEditor, ExpiresAt: &past},
		} {
			if _, secret, err := s.CreateKey(ctx, tenant, in); !errors.Is(err, ErrKeyInvalid) || secret != "" {
				t.Errorf("%s: %v (key returned: %v), want ErrKeyInvalid and no key", name, err, secret != "")
			}
		}
	})

	t.Run("an expiry ends the key", func(t *testing.T) {
		soon := time.Now().Add(1500 * time.Millisecond)
		_, short, err := s.CreateKey(ctx, tenant, NewAPIKey{Name: "short", Role: auth.RolePublisher, ExpiresAt: &soon})
		if err != nil {
			t.Fatal(err)
		}
		if a, err := s.VerifyKey(ctx, short); err != nil || a.Role != auth.RolePublisher {
			t.Fatalf("before the expiry: %+v, %v", a, err)
		}
		time.Sleep(time.Until(soon) + 300*time.Millisecond)
		if _, err := s.VerifyKey(ctx, short); !errors.Is(err, auth.ErrInvalidKey) {
			t.Fatalf("after the expiry: %v, want ErrInvalidKey", err)
		}
	})

	t.Run("revoking ends the key, only in its tenant, and stays", func(t *testing.T) {
		if _, err := s.RevokeKey(ctx, other, k.ID); !errors.Is(err, ErrKeyNotFound) {
			t.Fatalf("another tenant revoking it: %v, want ErrKeyNotFound", err)
		}
		if _, err := s.VerifyKey(ctx, key); err != nil {
			t.Fatalf("the other tenant's attempt revoked the key: %v", err)
		}
		if _, err := s.RevokeKey(ctx, tenant, uuid.New()); !errors.Is(err, ErrKeyNotFound) {
			t.Fatalf("unknown id: %v", err)
		}
		r1, err := s.RevokeKey(ctx, tenant, k.ID)
		if err != nil || r1.RevokedAt == nil {
			t.Fatalf("revoke: %+v, %v", r1, err)
		}
		if _, err := s.VerifyKey(ctx, key); !errors.Is(err, auth.ErrInvalidKey) {
			t.Fatalf("a revoked key: %v, want ErrInvalidKey", err)
		}
		r2, err := s.RevokeKey(ctx, tenant, k.ID)
		if err != nil || !r2.RevokedAt.Equal(*r1.RevokedAt) {
			t.Fatalf("revoking again moved the time: %v -> %v, %v", r1.RevokedAt, r2.RevokedAt, err)
		}
		list, _ := s.ListKeys(ctx, tenant)
		found := false
		for _, it := range list {
			found = found || (it.ID == k.ID && it.RevokedAt != nil)
		}
		if !found {
			t.Fatalf("the revoked key left the list: %+v", list)
		}
	})

	t.Run("a tenant holds a bounded number of live keys", func(t *testing.T) {
		full := uuid.New()
		var last APIKey
		for i := 0; i < DefaultMaxKeys; i++ {
			var err error
			if last, _, err = s.CreateKey(ctx, full, NewAPIKey{Name: "k", Role: auth.RoleViewer}); err != nil {
				t.Fatalf("key %d: %v", i, err)
			}
		}
		if _, _, err := s.CreateKey(ctx, full, NewAPIKey{Name: "k", Role: auth.RoleViewer}); !errors.Is(err, ErrTooManyKeys) {
			t.Fatalf("one past the cap: %v, want ErrTooManyKeys", err)
		}
		if _, err := s.RevokeKey(ctx, full, last.ID); err != nil {
			t.Fatal(err)
		}
		if _, _, err := s.CreateKey(ctx, full, NewAPIKey{Name: "k", Role: auth.RoleViewer}); err != nil {
			t.Fatalf("after revoking one: %v", err)
		}
	})
}

func TestMemoryStoreAPIKeys(t *testing.T) { runKeyCases(t, NewMemoryStore()) }

func TestKeyShape(t *testing.T) {
	tenant, id := uuid.New(), uuid.New()
	secret, hash, err := newSecret()
	if err != nil || len(secret) != 43 || len(hash) != 32 {
		t.Fatalf("secret %d chars, hash %d bytes, %v", len(secret), len(hash), err)
	}
	for _, access := range []auth.DeliveryAccess{"", auth.DeliveryPublished, auth.DeliveryPreview} {
		p, ok := parseKey(formatKey(access, tenant, id, secret))
		if !ok || p.tenant != tenant || p.id != id || string(p.hash) != string(hash) || p.forDelivery() != (access != "") {
			t.Fatalf("a formatted key of access %q did not parse back", access)
		}
	}
	if got := maskedKey(auth.DeliveryPreview, ""); got != "" {
		t.Errorf("a key stored without its last characters is shown as %q", got)
	}
	other, _, _ := newSecret()
	if other == secret {
		t.Fatal("two secrets were equal")
	}
	now := time.Now()
	past, future := now.Add(-time.Second), now.Add(time.Second)
	wrong := append([]byte{}, hash...)
	wrong[0] ^= 1
	for name, c := range map[string]struct {
		presented        []byte
		revoked, expires *time.Time
		want             error
	}{
		"live":                {hash, nil, nil, nil},
		"expires later":       {hash, nil, &future, nil},
		"expired":             {hash, nil, &past, auth.ErrKeyExpired},
		"revoked":             {hash, &past, nil, auth.ErrKeyRevoked},
		"revoked and expired": {hash, &past, &past, auth.ErrKeyRevoked},
		"wrong hash":          {wrong, nil, nil, auth.ErrInvalidKey},
		"wrong and short":     {hash[:8], nil, nil, auth.ErrInvalidKey},
		// Only the right secret is told that the key was revoked or expired.
		"wrong hash, revoked": {wrong, &past, nil, auth.ErrInvalidKey},
		"wrong hash, expired": {wrong, nil, &past, auth.ErrInvalidKey},
	} {
		k := storedKey{hash: hash, access: auth.DeliveryPublished, revoked: c.revoked, expires: c.expires}
		p := presentedKey{hash: c.presented, prefix: auth.DeliveryPublished.KeyPrefix()}
		if got := k.refusal(p, now); got != c.want { //nolint:errorlint // the exact reason, not one it wraps
			t.Errorf("%s: refusal = %v, want %v", name, got, c.want)
		}
	}
}
