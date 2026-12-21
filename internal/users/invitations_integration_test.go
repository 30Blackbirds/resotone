//go:build integration

package users

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/auth"
)

func invite(ctx context.Context, t *testing.T, s *PostgresStore, tenant uuid.UUID, email string, role auth.Role) Invitation {
	t.Helper()
	in, err := s.CreateInvitation(ctx, tenant, NewInvitation{Email: email, Role: role})
	if err != nil {
		t.Fatalf("invite %s: %v", email, err)
	}
	return in
}

// newcomer logs a user in for the first time, as the middleware does, and
// returns their id. The token carries no email, as with many providers.
func newcomer(ctx context.Context, t *testing.T, s *PostgresStore, tenant uuid.UUID, sub string) uuid.UUID {
	t.Helper()
	rec, err := s.Login(ctx, auth.Identity{Tenant: tenant, Issuer: "https://idp.example", Sub: sub})
	if err != nil {
		t.Fatalf("login %s: %v", sub, err)
	}
	return rec.ID
}

func TestInvitationIsRedeemedOnceAtFirstLogin(t *testing.T) {
	ctx := context.Background()
	s, admin := stores(t)
	tenant := uuid.New()
	by := seed(ctx, t, s, tenant, "boss", auth.RoleAdmin)
	in, err := s.CreateInvitation(ctx, tenant, NewInvitation{Email: " " + strings.ToUpper(evePerson.Email) + " ", Role: auth.RoleEditor, Days: 3, CreatedBy: by})
	if err != nil {
		t.Fatal(err)
	}
	if in.Email != evePerson.Email || in.Status != InvitationPending || in.CreatedBy == nil || *in.CreatedBy != by {
		t.Fatalf("created %+v", in)
	}
	if open, err := s.HasOpen(ctx, tenant); err != nil || !open {
		t.Fatalf("HasOpen = %v, %v; want true", open, err)
	}

	eve := newcomer(ctx, t, s, tenant, "eve")
	role, err := s.Redeem(ctx, tenant, eve, strings.ToUpper(evePerson.Email))
	if err != nil || role != auth.RoleEditor {
		t.Fatalf("Redeem = %v, %v; want editor", role, err)
	}
	if got := roleOf(ctx, t, s, tenant, eve); got != "editor" {
		t.Fatalf("stored role %q", got)
	}
	u, _ := s.Get(ctx, tenant, eve)
	if u.Email != evePerson.Email {
		t.Fatalf("user email %q; the invited address should be kept when the user had none", u.Email)
	}
	list, _ := s.ListInvitations(ctx, tenant)
	if len(list) != 1 || list[0].Status != InvitationAccepted || list[0].AcceptedBy == nil || *list[0].AcceptedBy != eve {
		t.Fatalf("after redeem: %+v", list)
	}
	if open, _ := s.HasOpen(ctx, tenant); open {
		t.Fatal("an accepted invitation is still open")
	}

	// A second request redeems nothing new; a second person with the same
	// address gets nothing, because the invitation is used up.
	if role, err := s.Redeem(ctx, tenant, eve, evePerson.Email); err != nil || role != auth.RoleEditor {
		t.Fatalf("second Redeem = %v, %v", role, err)
	}
	other := newcomer(ctx, t, s, tenant, "eve-twin")
	if role, err := s.Redeem(ctx, tenant, other, evePerson.Email); err != nil || role != auth.RoleNone {
		t.Fatalf("used invitation redeemed again: %v, %v", role, err)
	}
	var roles int
	_ = admin.QueryRow(ctx, `select count(*) from resonans_app.user_roles where tenant_id = $1`, tenant).Scan(&roles)
	if roles != 2 {
		t.Fatalf("%d role rows, want 2 (boss and eve)", roles)
	}
	if _, err := s.RevokeInvitation(ctx, tenant, in.ID); !errors.Is(err, ErrInvitationClosed) {
		t.Fatalf("revoking an accepted invitation: %v", err)
	}
}

func TestRedeemMatchesNothingElse(t *testing.T) {
	ctx := context.Background()
	s, admin := stores(t)
	tenant, other := uuid.New(), uuid.New()
	invite(ctx, t, s, tenant, openPerson.Email, auth.RoleAdmin)
	expired := invite(ctx, t, s, tenant, latePerson.Email, auth.RoleAdmin)
	revoked := invite(ctx, t, s, tenant, gonePerson.Email, auth.RoleAdmin)
	invite(ctx, t, s, other, elsewherePerson.Email, auth.RoleAdmin)
	if _, err := admin.Exec(ctx, `update resonans_app.invitations set expires_at = now() - interval '1 minute' where id = $1`, expired.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RevokeInvitation(ctx, tenant, revoked.ID); err != nil {
		t.Fatal(err)
	}

	user := newcomer(ctx, t, s, tenant, "who")
	for _, email := range []string{latePerson.Email, gonePerson.Email, elsewherePerson.Email, nobodyPerson.Email, "not an address"} {
		if role, err := s.Redeem(ctx, tenant, user, email); err != nil || role != auth.RoleNone {
			t.Errorf("Redeem(%q) = %v, %v; want nothing", email, role, err)
		}
	}

	// A user who already holds a role keeps it; the invitation stays open.
	held := seed(ctx, t, s, tenant, "held", auth.RoleViewer)
	if role, err := s.Redeem(ctx, tenant, held, openPerson.Email); err != nil || role != auth.RoleViewer {
		t.Fatalf("user with a role: %v, %v; want viewer kept", role, err)
	}
	// A disabled user gets nothing.
	off := newcomer(ctx, t, s, tenant, "off")
	if _, err := admin.Exec(ctx, `update resonans_app.users set status = 'disabled' where id = $1`, off); err != nil {
		t.Fatal(err)
	}
	if role, err := s.Redeem(ctx, tenant, off, openPerson.Email); err != nil || role != auth.RoleNone {
		t.Fatalf("disabled user: %v, %v", role, err)
	}
	if open, _ := s.HasOpen(ctx, tenant); !open {
		t.Fatal("the open invitation was used up by a refusal")
	}
	// Another tenant's user is not found under this tenant.
	if _, err := s.Redeem(ctx, tenant, newcomer(ctx, t, s, other, "x"), openPerson.Email); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another tenant's user: %v, want ErrNotFound", err)
	}
	if open, _ := s.HasOpen(ctx, uuid.New()); open {
		t.Fatal("an empty tenant has an open invitation")
	}
}

func TestConcurrentRedeemsGiveTheRoleToOnePerson(t *testing.T) {
	ctx := context.Background()
	s, _ := stores(t)
	tenant := uuid.New()
	invite(ctx, t, s, tenant, sharedPerson.Email, auth.RolePublisher)
	const n = 8
	ids := make([]uuid.UUID, n)
	for i := range ids {
		ids[i] = newcomer(ctx, t, s, tenant, uuid.NewString())
	}
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		wins int
	)
	for _, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			role, err := s.Redeem(ctx, tenant, id, sharedPerson.Email)
			if err != nil {
				t.Errorf("redeem: %v", err)
				return
			}
			if role != auth.RoleNone {
				mu.Lock()
				wins++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if wins != 1 {
		t.Fatalf("%d people got the role from one invitation, want 1", wins)
	}
}

func TestCreateInvitationRefusals(t *testing.T) {
	ctx := context.Background()
	s, admin := stores(t)
	tenant := uuid.New()

	first := invite(ctx, t, s, tenant, adaPerson.Email, auth.RoleEditor)
	if _, err := s.CreateInvitation(ctx, tenant, NewInvitation{Email: strings.ToUpper(adaPerson.Email), Role: auth.RoleViewer}); !errors.Is(err, ErrInvitationExists) {
		t.Fatalf("second open invitation: %v, want ErrInvitationExists", err)
	}
	// The same address in another tenant is a different invitation.
	invite(ctx, t, s, uuid.New(), adaPerson.Email, auth.RoleEditor)

	// An expired invitation is closed by the next one.
	if _, err := admin.Exec(ctx, `update resonans_app.invitations set expires_at = now() - interval '1 day' where id = $1`, first.ID); err != nil {
		t.Fatal(err)
	}
	again := invite(ctx, t, s, tenant, adaPerson.Email, auth.RoleAdmin)
	list, _ := s.ListInvitations(ctx, tenant)
	if len(list) != 2 || list[0].ID != again.ID || list[0].Status != InvitationPending || list[1].Status != InvitationRevoked {
		t.Fatalf("after re-inviting an expired address: %+v", list)
	}

	// An address a member already has is refused; an erased member's is not.
	member, err := s.Login(ctx, auth.Identity{Tenant: tenant, Issuer: "https://idp.example", Sub: "m", Email: strings.ToUpper(memberPerson.Email)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateInvitation(ctx, tenant, NewInvitation{Email: memberPerson.Email, Role: auth.RoleEditor}); !errors.Is(err, ErrAlreadyMember) {
		t.Fatalf("member's address: %v, want ErrAlreadyMember", err)
	}
	if err := s.Erase(ctx, tenant, member.ID); err != nil {
		t.Fatal(err)
	}
	invite(ctx, t, s, tenant, memberPerson.Email, auth.RoleEditor)

	if _, err := s.CreateInvitation(ctx, tenant, NewInvitation{Email: "nope", Role: auth.RoleEditor}); !errors.Is(err, ErrInvitationInvalid) {
		t.Fatalf("bad address: %v", err)
	}

	// The cap counts open invitations only.
	full := uuid.New()
	if _, err := admin.Exec(ctx, `
		insert into resonans_app.invitations (tenant_id, email, role, expires_at)
		select $1, 'p' || g || '@example.org', 'viewer', now() + interval '1 day' from generate_series(1, $2) g`,
		full, maxOpenInvitations); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateInvitation(ctx, full, NewInvitation{Email: oneMorePerson.Email, Role: auth.RoleViewer}); !errors.Is(err, ErrTooManyInvitations) {
		t.Fatalf("over the cap: %v, want ErrTooManyInvitations", err)
	}
}

func TestRevokeInvitation(t *testing.T) {
	ctx := context.Background()
	s, _ := stores(t)
	tenant := uuid.New()
	in := invite(ctx, t, s, tenant, adaPerson.Email, auth.RoleEditor)

	if _, err := s.RevokeInvitation(ctx, uuid.New(), in.ID); !errors.Is(err, ErrInvitationNotFound) {
		t.Fatalf("from another tenant: %v, want ErrInvitationNotFound", err)
	}
	if _, err := s.RevokeInvitation(ctx, tenant, uuid.New()); !errors.Is(err, ErrInvitationNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
	got, err := s.RevokeInvitation(ctx, tenant, in.ID)
	if err != nil || got.Status != InvitationRevoked || got.RevokedAt == nil {
		t.Fatalf("revoke: %+v, %v", got, err)
	}
	again, err := s.RevokeInvitation(ctx, tenant, in.ID)
	if err != nil || !again.RevokedAt.Equal(*got.RevokedAt) {
		t.Fatalf("revoking twice changed it: %+v, %v", again, err)
	}
	if open, _ := s.HasOpen(ctx, tenant); open {
		t.Fatal("a revoked invitation is open")
	}
	// The address can be invited again.
	invite(ctx, t, s, tenant, adaPerson.Email, auth.RoleViewer)
}

// Row level security: the app role sees only the tenant it set, even when a
// query forgets its own tenant filter.
func TestInvitationsAreTenantIsolatedByRLS(t *testing.T) {
	ctx := context.Background()
	s, _ := stores(t)
	a, b := uuid.New(), uuid.New()
	invite(ctx, t, s, a, anyonePerson.Email, auth.RoleEditor)
	invite(ctx, t, s, b, bPerson.Email, auth.RoleEditor)
	var n int
	err := s.inTenantTx(ctx, a, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select count(*) from resonans_app.invitations`).Scan(&n)
	})
	if err != nil || n != 1 {
		t.Fatalf("tenant a sees %d invitations (%v), want 1", n, err)
	}
	list, _ := s.ListInvitations(ctx, b)
	if len(list) != 1 || list[0].Email != bPerson.Email {
		t.Fatalf("tenant b lists %+v", list)
	}
}
