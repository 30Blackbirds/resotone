package users

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// runDeliveryKeyCases is the behavior of the read-only delivery keys every
// KeyAdmin must have. It runs against the in-memory store here and against
// Postgres in the integration build.
func runDeliveryKeyCases(t *testing.T, s KeyAdmin) {
	t.Helper()
	ctx := context.Background()
	name := testfake.Tour(0).Name
	create := func(t *testing.T, tenant uuid.UUID, in NewAPIKey) (APIKey, string) {
		t.Helper()
		k, key, err := s.CreateKey(ctx, tenant, in)
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		return k, key
	}

	t.Run("US-R336 AC-4: the prefix says the access", func(t *testing.T) {
		tenant := uuid.New()
		for access, prefix := range map[auth.DeliveryAccess]string{auth.DeliveryPublished: "rk_pub_", auth.DeliveryPreview: "rk_prv_"} {
			k, key := create(t, tenant, NewAPIKey{Name: string(access), Access: access})
			if !strings.HasPrefix(key, prefix) || k.Access != access || k.Role != "" {
				t.Errorf("%s: record %+v, prefix right: %t", access, k, strings.HasPrefix(key, prefix))
			}
			a, err := s.VerifyDeliveryKey(ctx, key)
			if err != nil || a.Tenant != tenant.String() || a.Delivery != access || a.Role != auth.RoleNone || a.UserID != uuid.Nil {
				t.Errorf("%s: actor %+v, %v", access, a, err)
			}
		}
	})

	t.Run("US-R336 AC-5: the list masks the key", func(t *testing.T) {
		tenant := uuid.New()
		_, key := create(t, tenant, NewAPIKey{Name: name, Access: auth.DeliveryPublished})
		list, err := s.ListKeys(ctx, tenant)
		if err != nil || len(list) != 1 {
			t.Fatalf("list = %+v, %v", list, err)
		}
		if want := "rk_pub_••••" + key[len(key)-4:]; list[0].Masked != want {
			t.Errorf("the masked key is not the prefix and the last four characters")
		}
	})

	t.Run("US-R336 AC-6: a name is used once among the live delivery keys", func(t *testing.T) {
		tenant := uuid.New()
		first, _ := create(t, tenant, NewAPIKey{Name: name, Access: auth.DeliveryPublished})
		for _, again := range []string{name, " " + name + " ", strings.ToUpper(name)} {
			if _, key, err := s.CreateKey(ctx, tenant, NewAPIKey{Name: again, Access: auth.DeliveryPreview}); !errors.Is(err, ErrKeyNameTaken) || key != "" {
				t.Errorf("%q again: %v, key returned: %t", again, err, key != "")
			}
		}
		create(t, uuid.New(), NewAPIKey{Name: name, Access: auth.DeliveryPublished}) // another project
		create(t, tenant, NewAPIKey{Name: name, Role: auth.RoleViewer})              // a key for scripts
		if _, err := s.RevokeKey(ctx, tenant, first.ID); err != nil {
			t.Fatal(err)
		}
		create(t, tenant, NewAPIKey{Name: name, Access: auth.DeliveryPublished}) // the name is free again
	})

	t.Run("US-R336 AC-7: neither kind of key opens the other's API", func(t *testing.T) {
		tenant := uuid.New()
		_, published := create(t, tenant, NewAPIKey{Name: name, Access: auth.DeliveryPublished})
		_, script := create(t, tenant, NewAPIKey{Name: name, Role: auth.RolePublisher})
		swap := func(key, from, to string) string { return to + strings.TrimPrefix(key, from) }
		for what, key := range map[string]string{
			"a delivery key":                       published,
			"a delivery key renamed to a script's": swap(published, "rk_pub_", "rsk_"),
		} {
			if _, err := s.VerifyKey(ctx, key); !errors.Is(err, auth.ErrInvalidKey) {
				t.Errorf("%s on the editor API: %v", what, err)
			}
		}
		for what, key := range map[string]string{
			"a script key":                         script,
			"a script key renamed to a delivery's": swap(script, "rsk_", "rk_prv_"),
			"a published key renamed to preview":   swap(published, "rk_pub_", "rk_prv_"),
			"an empty key":                         "",
		} {
			if _, err := s.VerifyDeliveryKey(ctx, key); !errors.Is(err, auth.ErrInvalidKey) {
				t.Errorf("%s on the delivery API: %v", what, err)
			}
		}
		// Control: both work where they belong.
		if _, err := s.VerifyDeliveryKey(ctx, published); err != nil {
			t.Errorf("control, delivery key: %v", err)
		}
		if _, err := s.VerifyKey(ctx, script); err != nil {
			t.Errorf("control, script key: %v", err)
		}
	})

	t.Run("US-R336 AC-8: a key that names another project is nobody's", func(t *testing.T) {
		tenant, other := uuid.New(), uuid.New()
		_, key := create(t, tenant, NewAPIKey{Name: name, Access: auth.DeliveryPreview})
		hexOf := func(id uuid.UUID) string { return strings.ReplaceAll(id.String(), "-", "") }
		moved := strings.Replace(key, hexOf(tenant), hexOf(other), 1)
		if moved == key {
			t.Fatal("the key does not name its project")
		}
		if _, err := s.VerifyDeliveryKey(ctx, moved); !errors.Is(err, auth.ErrInvalidKey) {
			t.Errorf("the key under another project: %v", err)
		}
	})

	t.Run("US-R336 AC-9: no expiry unless one is set", func(t *testing.T) {
		tenant := uuid.New()
		if k, _ := create(t, tenant, NewAPIKey{Name: "none", Access: auth.DeliveryPublished}); k.ExpiresAt != nil {
			t.Errorf("expires %v", k.ExpiresAt)
		}
		soon := time.Now().Add(time.Second)
		_, key := create(t, tenant, NewAPIKey{Name: "soon", Access: auth.DeliveryPublished, ExpiresAt: &soon})
		if _, err := s.VerifyDeliveryKey(ctx, key); err != nil {
			t.Fatalf("before the expiry: %v", err)
		}
		time.Sleep(time.Until(soon) + 300*time.Millisecond)
		if _, err := s.VerifyDeliveryKey(ctx, key); !errors.Is(err, auth.ErrInvalidKey) {
			t.Errorf("after the expiry: %v", err)
		}
	})

	t.Run("a key has an access or a role", func(t *testing.T) {
		for what, in := range map[string]NewAPIKey{
			"both":              {Name: name, Role: auth.RoleViewer, Access: auth.DeliveryPublished},
			"an unknown access": {Name: name, Access: "everything"},
		} {
			if _, key, err := s.CreateKey(ctx, uuid.New(), in); !errors.Is(err, ErrKeyInvalid) || key != "" {
				t.Errorf("%s: %v", what, err)
			}
		}
	})

	t.Run("US-R337 AC-2 and AC-4: revoking ends the key at once and for good", func(t *testing.T) {
		tenant := uuid.New()
		k, key := create(t, tenant, NewAPIKey{Name: name, Access: auth.DeliveryPublished})
		if _, err := s.RevokeKey(ctx, uuid.New(), k.ID); !errors.Is(err, ErrKeyNotFound) {
			t.Errorf("another project revoking it: %v", err)
		}
		if _, err := s.VerifyDeliveryKey(ctx, key); err != nil {
			t.Fatalf("control: %v", err)
		}
		revoked, err := s.RevokeKey(ctx, tenant, k.ID)
		if err != nil || revoked.RevokedAt == nil || revoked.Access != auth.DeliveryPublished {
			t.Fatalf("revoke = %+v, %v", revoked, err)
		}
		if _, err := s.VerifyDeliveryKey(ctx, key); !errors.Is(err, auth.ErrInvalidKey) {
			t.Errorf("a revoked key: %v", err)
		}
	})
}

func TestMemoryStoreDeliveryKeys(t *testing.T) { runDeliveryKeyCases(t, NewMemoryStore()) }
