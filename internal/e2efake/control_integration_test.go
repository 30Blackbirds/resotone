//go:build integration

package e2efake

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/testpg"
)

// PoolAger runs as a role that row security binds, as the test stack's owner
// role is, and still ages the open links and invitations of an address, and
// only those.
func TestPoolAgerUnderRowSecurity(t *testing.T) {
	ctx := context.Background()
	admin, scopedDSN := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, admin); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ager := PoolAger{Pool: testpg.AppPool(t, admin, scopedDSN, "e2efake_it_app")}
	me, other := strings.ToLower(reader.Email), strings.ToLower(writer.Email)
	future := time.Now().Add(24 * time.Hour)

	// Arranged as the migrator, which row security does not bind.
	var person string
	if err := admin.QueryRow(ctx, `insert into resonans_app.people (issuer, sub, email) values ('test', 'e2efake', $1) returning id`, me).Scan(&person); err != nil {
		t.Fatal(err)
	}
	for i, l := range []struct{ email, used string }{{me, ""}, {strings.ToUpper(me), ""}, {me, "used"}, {other, ""}} {
		usedAt := any(nil)
		if l.used != "" {
			usedAt = time.Now()
		}
		if _, err := admin.Exec(ctx, `insert into resonans_app.auth_links (person_id, purpose, token_hash, email, expires_at, used_at)
			values ($1, 'sign_in', $2, $3, $4, $5)`, person, []byte{byte(i)}, l.email, future, usedAt); err != nil {
			t.Fatal(err)
		}
	}
	org := func(i int) string {
		var id string
		name := testfake.Organisation(i).Name
		if err := admin.QueryRow(ctx, `insert into resonans_app.organisations (name, slug) values ($1, $2) returning id`,
			name, strings.ToLower(strings.ReplaceAll(name, " ", "-"))).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	first, second := org(0), org(1)
	for _, inv := range []struct{ org, email string }{{first, me}, {second, me}, {first, other}} {
		if _, err := admin.Exec(ctx, `insert into resonans_app.org_invitations (org_id, email, expires_at) values ($1, $2, $3)`,
			inv.org, inv.email, future); err != nil {
			t.Fatal(err)
		}
	}

	if n, err := ager.Age(ctx, AgeLinks, me); err != nil || n != 2 {
		t.Fatalf("age links = %d, %v; want the two unused links of the address", n, err)
	}
	if n, err := ager.Age(ctx, AgeInvitations, me); err != nil || n != 2 {
		t.Fatalf("age invitations = %d, %v; want one in each organisation", n, err)
	}
	var fresh int
	if err := admin.QueryRow(ctx, `select (select count(*) from resonans_app.auth_links where expires_at > now())
		+ (select count(*) from resonans_app.org_invitations where expires_at > now())`).Scan(&fresh); err != nil {
		t.Fatal(err)
	}
	if fresh != 3 { // the used link, and the other address's link and invitation
		t.Fatalf("%d rows still open, want 3", fresh)
	}
}
