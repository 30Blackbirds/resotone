package auth

import (
	"context"

	"github.com/google/uuid"
)

// Identity is who a verified token says the caller is, in which tenant.
type Identity struct {
	Tenant      uuid.UUID
	Issuer      string
	Sub         string
	DisplayName string
	Email       string
}

// UserRecord is what Resotone itself knows about a user in a tenant.
type UserRecord struct {
	ID       uuid.UUID
	Disabled bool
	// NoProject is set when the identity's project does not exist, or it or
	// its organisation was deleted. Role is then RoleNone and a role claim
	// grants nothing.
	NoProject bool
	// Copying is set while the project is being copied from another one. Role
	// is then RoleNone, and a role claim grants nothing.
	Copying bool
	// Role is the locally assigned role; RoleNone when none was assigned.
	Role Role
}

// UserStore is Resotone's own user table. Login finds the user for the identity
// or creates it (just in time, at the first successful login) with NO role, and
// records the login. It never assigns a role.
type UserStore interface {
	Login(ctx context.Context, id Identity) (UserRecord, error)
}

// Invitations lets an invitation an administrator made give a new user their
// role at the first login, instead of the user waiting for an administrator.
type Invitations interface {
	// Redeem gives the user the role of the tenant's open, unexpired invitation
	// for email, if there is one and the user holds no role yet, and uses the
	// invitation up. email must be an address the provider verified. It returns
	// the role the user holds afterwards: RoleNone when no invitation matched.
	Redeem(ctx context.Context, tenant, user uuid.UUID, email string) (Role, error)
	// HasOpen reports whether the tenant has any open, unexpired invitation. It
	// is the cheap question asked before the provider is asked for an address.
	HasOpen(ctx context.Context, tenant uuid.UUID) (bool, error)
}

// EmailLookup asks the identity provider for the verified email address of the
// holder of an access token (OpenID Connect UserInfo). It is used when the token
// itself carries no verified email. It returns "" when the provider names no
// address, or does not say it verified it.
type EmailLookup interface {
	VerifiedEmail(ctx context.Context, accessToken, sub string) (string, error)
}

// ResolveRole is the one place the effective role is decided.
//
// The role Resotone itself assigned (local) is authoritative. The identity
// provider's role claim (claim: RESONANS_ROLE_CLAIM / RESONANS_ROLE_MAP) is an
// optional input and is ignored unless the operator opted in with
// RESONANS_ROLE_CLAIM_GRANTS=1 (claimGrants). With the opt-in the claim can only
// ADD: the result is the higher of the two, so a claim never removes access that
// was assigned here, and never lowers it.
//
//	local   claim   claimGrants  effective
//	none    any     false        none      (a new user has no role until assigned)
//	editor  admin   false        editor    (a higher claim is ignored)
//	editor  viewer  false        editor
//	editor  admin   true         admin
//	editor  viewer  true         editor    (local wins when it is higher)
//	none    editor  true         editor
func ResolveRole(local, claim Role, claimGrants bool) Role {
	if claimGrants && claim > local {
		return claim
	}
	return local
}
