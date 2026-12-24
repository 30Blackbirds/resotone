# ADR 0002 — Members are invited by verified email address

- **Status:** Proposed (implemented in the pull request that adds this file).
- **Date:** 2026-12-17
- **Decided by:** Allan (direction: invite by email with a role, no mail sent by Resotone);
  this record written by [resotone]
- **Scope:** `internal/users` (store), `internal/auth` (login), `internal/httpapi` (admin
  routes), the editor's Members page, and migration `0015-invitations.sql`. Builds on
  ADR 0001 §5 as amended on 2026-11-18: Resotone keeps its own users and assigns roles itself.
- **Amended 2026-12-24:** invitations belong to an organisation and are mailed where the
  installation can send mail (ADR 0003). Studio invites through
  `/api/v1/organisations/{orgId}/invitations` and shows the invitation's own link when no mail
  was sent, so §4 describes only the project routes of §5, which stay for API clients. A
  person with no membership joins every open invitation to their verified address when they
  first sign in; anyone else accepts or declines each one in Studio.

## Context

Since 2026-11-18 a user is created at their first login with **no role**, and every request
they make is 403 until an administrator assigns one (`PUT /api/v1/users/{id}/role`). Adding a
person therefore takes two people at two different times:

1. the newcomer logs in, sees a refusal, and has to tell the administrator they did;
2. the administrator then finds them in Members and picks a role.

The Members page said so: "People appear here after their first sign-in. Invitations are not
built yet." On 2026-12-17 the authors' own administrator tried to add people and found no way
to do it ahead of time.

Constraints that shape the answer:

- **Resotone is open source and provider-neutral** (ADR 0001). The identity provider is any
  OpenID Connect provider. Nothing may assume one product, and Resotone holds no passwords.
- **Resotone sends no email** and has no SMTP (README, "what Resotone asks of a provider").
  Adding a mail transport for this one feature would add a dependency every self-hoster must
  configure.
- **Identity comes only from the verified access token** (`internal/auth/middleware.go`,
  `resolveUser`). Nothing the editor's server forwards from its ID token is trusted by the API.
- **Many providers put `email` only in the ID token or in UserInfo**, not in the access token
  (OIDC Core §5.4 lets them). resotone#308 met exactly this in the editor: the callback now
  fills missing claims from the provider's `userinfo_endpoint`.

## Decision

### 1. An invitation is a pending role for an email address

A new tenant-owned table, `resonans_app.invitations`: address (stored lower-cased), role (any
of the four, admin included), expiry, who created it, and when and by whom it was accepted or
revoked. Same fail-closed row level security as `users`. At most one **open** invitation per
address and tenant (a partial unique index); at most 200 open per tenant. Rows are never
deleted, so the table is also the record of who let whom in.

An invitation expires after 14 days by default; the administrator may choose 1–90.

### 2. It is redeemed at first login, on an address the provider verified

When a user who holds **no role** makes a request, the login middleware looks for an open,
unexpired invitation for their verified address, and if one exists, in one transaction:
assigns its role, marks it accepted by that user, and keeps the address on the user if they
had none. The same request then carries the new role, so the newcomer never sees a 403.

The address must be **verified by the provider**:

- from the access token, when it says `email_verified: true`; otherwise
- from the provider's **UserInfo endpoint** (OIDC Core §5.3), asked with the caller's own
  access token. The endpoint is read from the issuer's discovery document, or set with
  `RESONANS_USERINFO_URL`. An answer about another `sub` is refused (§5.3.4). It must also say
  `email_verified: true`.

UserInfo is asked only while the user holds no role, the token has no verified address, and
the tenant has at least one open invitation. A tenant that invited nobody costs its new users
no extra call. A failure anywhere (store, discovery, UserInfo) is logged and leaves the user
without a role, exactly as before this change.

`RESONANS_REQUIRE_EMAIL_VERIFIED=0` does **not** extend to invitations: with it, an unverified
address is stored as a label, but it never redeems an invitation. Otherwise anyone who could
register an account at the provider under someone else's address would get that person's role.

### 3. A user who already holds a role is never touched

Redemption runs only for a user with no role. It never lowers, raises or replaces an assigned
role, and the provider's role claim rules (ADR 0001 §5, `RESONANS_ROLE_CLAIM_GRANTS`) are
applied after it, unchanged. A disabled or erased user redeems nothing.

### 4. Resotone sends no email; the administrator passes on a link

The invitation itself is the secret-free part: the match is on the verified address, so there
is no token to deliver. After inviting, the Members page shows the editor's login URL with a
Copy button, and the administrator sends it however they like. A self-hoster who wants
automatic mail can call `POST /api/v1/invitations` from their own tooling.

### 5. API

Admin only, like users and API keys, including the read (the list holds addresses):

- `GET /api/v1/invitations` — every invitation, newest first, with `status`
  (`pending`, `accepted`, `revoked`, `expired`).
- `POST /api/v1/invitations` — `{email, role, expiresInDays?}`. 409 when the address already
  has an open invitation or a member of the tenant already has the address (change that
  member's role instead). An expired invitation for the address is closed first, so it can be
  re-invited.
- `DELETE /api/v1/invitations/{id}` — revoke. Idempotent; an accepted one is 409.

Audit lines carry ids and the role, never the address.

## Consequences

- Adding a person is one step by one person, ahead of time.
- **An email address now decides access**, where before only issuer + `sub` did. The address is
  only as trustworthy as the provider's `email_verified`. That is the same trust every
  "invite by email" system places in its mail provider. It is stated in the README.
- **An invitation is bound to an address, not to a person.** Whoever first logs in with that
  verified address gets the role. If two accounts at the provider share an address, the first
  one wins and the invitation is used up (measured: concurrent redemptions give the role to
  one user only).
- **Outbound call to the provider** from the API, sometimes. Bounded by a 5-second timeout and
  a 64 KiB answer, https only in production (plain http needs `RESONANS_ALLOW_INSECURE_JWKS=1`,
  the same waiver as for the JWKS). A failed discovery is retried after 5 minutes, not on every
  request.
- **New personal data**: the invited address, kept after acceptance as the record. Listed in
  the README's personal-data table.

## Rejected alternatives

- **A secret invite token in the link**, redeemed by whoever opens it. It works without a
  verified address, but it makes the link a bearer credential that can be forwarded, and it
  needs a redemption flow in the editor that survives the round trip to the provider. Matching
  on the verified address needs neither. It can be added later for providers that verify no
  address.
- **Trusting the address the editor's server read from the ID token.** The API would have to
  trust a value forwarded by another component, which ADR 0001 rules out on purpose.
- **Pre-creating the user by `sub`.** The administrator does not know the newcomer's `sub`
  before they exist at the provider.
- **Sending mail from Resotone.** It adds SMTP configuration to every deployment for one
  feature, and the README promises Resotone sends none.
- **Provisioning through the provider's role claim** (`RESONANS_ROLE_CLAIM_GRANTS=1`). It is
  already possible, but it moves role assignment back to the provider, which ADR 0001 §5 (as
  amended) moved into Resotone.

## Open questions (UNMEASURED)

- **Does the authors' provider (BetterAuth `oauth-provider`) answer UserInfo for an access
  token minted for a resource** (`RESONANS_JWT_AUDIENCE`)? OIDC Core expects UserInfo to accept
  the provider's own access tokens, but this has not been tried against it. If it does not,
  invitations still work whenever the access token itself carries `email` and
  `email_verified`, and otherwise the user falls back to today's path (log in, get a role
  assigned).
- No UI shows accepted or revoked invitations; the API does. Add one if administrators ask.
  (Studio shows pending, expired and declined ones.)
