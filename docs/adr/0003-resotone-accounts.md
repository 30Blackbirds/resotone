# ADR 0003 — Resotone has its own accounts; single sign-on is optional

- **Status:** Proposed (implemented in the pull request that adds this file).
- **Date:** 2026-12-19
- **Decided by:** Allan (direction: the account stories US-R001–R011, R014 and the
  installation settings US-R380–R387); this record written by [resotone]
- **Scope:** `internal/accounts` (accounts, links, sessions), `internal/mail` (the one mail
  path), `internal/config` (the settings), `internal/auth` (session tokens), the editor's
  sign-in screens and its server (`studio/server`), and migration `0018-accounts.sql`.
- **Changes:** under ADR 0001 every editor logged in through an OpenID Connect provider,
  and the README promised that Resotone never sees or stores a password. Neither holds
  now. ADR 0001 still describes single sign-on, which stays.

## Context

ADR 0001 made Resotone provider-neutral by needing a provider: anyone running Resotone had
to run Keycloak, Authentik, Dex or similar first. For a team that only wants a CMS, that is
a second system to install, secure and keep up before the first person can sign in. The
try stack (`compose.try.yml`) needs Dex for the same reason.

The account stories ask for what most hosted editors offer: create an account with an
email address and a password, confirm it by mail, sign in with a password or a mailed link,
reset a forgotten password, and accept an invitation by creating an account on the spot.

## Decision

1. **Accounts are always on when there is a database.** An account is a person of issuer
   `resotone` whose `sub` is their own id. It is never joined to a person of another issuer
   by address (OQ-16): someone who also signs in through single sign-on is two people.
2. **Passwords are argon2id** (19 MiB, 2 passes, 1 lane, 16-byte salt), PHC-formatted so
   the parameters can be raised later and old hashes still verify. The one strength rule is
   12 characters or more.
3. **One token service for every link** (confirm, sign in, reset, change address). A link
   token is random, mailed once, and the database keeps only its SHA-256 (and, until the
   mail is sent or given up, the mail's text in the outbox). A link works once
   and for a fixed time: sign-in 15 minutes, reset one hour, the others 24 hours. Links carry
   the token in the URL's `#fragment`, so it reaches neither a server log nor a `Referer`;
   the editor reads it and clears it from the address bar. A new password or a confirmed
   new address ends every unused link of the account, in the same transaction as the
   change; a reset also ends every session there.
4. **Sessions are opaque tokens**, hashed the same way, lasting eight hours. The editor's
   server keeps the token in its sealed `HttpOnly` cookie, as it does single sign-on's
   tokens: the browser never holds one. Signing out deletes the session.
5. **One mail path.** Every mail goes through one `Mailer` interface, plain text, rendered
   from one set of templates. Without an SMTP server Resotone sends none and says so: no
   self-registration, no reset, and an invitation's link is shown to the person who sent it.
6. **No account enumeration where it can be avoided.** "Forgot password" and "email me a
   link" answer the same whether an account exists or not. Creating an account with a taken
   address is refused with one generic sentence.
7. **Rate limits** on failed sign-ins per account and per source address, and on mails per
   address. A password check counts before it runs, so concurrent guesses cannot all get
   in under the limit, and a right password gives its count back. A refusal is `429` with
   `Retry-After`. The source address comes from `X-Forwarded-For` only through proxies the
   operator trusts.
8. **Single sign-on stays, as an option.** With `RESONANS_JWT_*` and the editor's
   `NUXT_OIDC_*` set, the sign-in screen also offers "Continue with …" (ADR 0001).
9. **Confirming chooses the password** (decided 2026-12-19). Anyone can sign up with an
   address they do not own, with a password they know; if the owner later confirms that
   account, by the sign-up mail or by asking for a sign-in link, the other person could
   sign in (pre-account hijacking). So the confirmation page asks for a password, and that
   one becomes the account's: the password given at sign-up is never usable, before or
   after. Confirming ends every other link and session of the account in the same
   transaction. An address change has its own link and page (`/confirm-email`) and asks
   for no password: the account behind it is already confirmed.

## Consequences

- An installation can be started with only a database, a session secret and, for mail, an
  SMTP server. compose no longer requires a provider.
- Resotone now stores password hashes. A copy of the database exposes them to offline
  guessing at argon2id's cost; it does not expose a session or a link, which are stored
  hashed.
- The editor's server has a second kind of session (`kind: account`). It cannot refresh an
  account session: when it ends, the person signs in again.
- Not decided here, and not built: a language setting on the account, disabling an account
  across organisations, and HTML mail.
