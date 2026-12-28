# A second sign-in step for powerful roles

You can require that people in powerful roles used a second step when they signed in, such
as a code from an app. A stolen password or an open mailbox is then not enough to publish,
or to give somebody access. It is off by default, and upgrading does not turn it on.

The step happens in one of two places: at your single sign-on provider, or in Resotone
itself, for people who sign in with Resotone's own accounts. An installation can have
either or both.

- [Who it is for](#who-it-is-for)
- [Resotone's own accounts](#resotones-own-accounts)
- [What your provider must send](#what-your-provider-must-send)
- [Turn it on](#turn-it-on)
- [What people see](#what-people-see)
- [API keys, agents and the command line](#api-keys-agents-and-the-command-line)
- [Get back in, or turn it off](#get-back-in-or-turn-it-off)
- [When the sign-in ends](#when-the-sign-in-ends)

## Who it is for

| Where | Asked for the step | Not asked |
| --- | --- | --- |
| Organisation | `owner`, `admin` | `member` |
| Project | `publisher`, `developer`, `admin` | `viewer`, `reviewer`, `editor` |

An organisation's owners and admins are admins of all its projects, so they need it there
too. Creating an organisation makes you its owner, so that needs the step as well.

Without the step a person cannot use the role at all: every request under it, reads
included, is answered `403` with the code `second_step_required`. The role is not lowered to
one that is allowed. A lower role in another project keeps working. They can still see who
they are and what they belong to, answer an invitation and sign out.

## Resotone's own accounts

A person with a Resotone account sets up an app, such as an authenticator or a password
manager, on **My account**. From then on every sign-in asks for a code from it, whether or
not their role needs one and whether or not the requirement is on.

```mermaid
sequenceDiagram
    participant P as Person
    participant S as Studio
    participant A as Resotone API
    P->>S: Password, or the link from the mail
    S->>A: Signs in
    A-->>S: A code is needed, and a token for that only
    S-->>P: Asks for the code
    P->>S: Code from the app, or a recovery code
    S->>A: Token and code
    A->>A: Checks the code, once
    A-->>S: A session that used the second step
    S-->>P: The page they were going to
```

Set one variable for it, on the API:

```bash
RESONANS_APP_CODE_KEY=   # openssl rand -base64 48
```

It encrypts the apps' keys in the database (AES-256-GCM, bound to the person). It must be at
least 32 characters. Without it nobody can set up an app, and everything else works. Keep
it with your other secrets, and in the same place as your backups' passwords, not in the
backup.

What people should know:

- **A code works once**, and for about 90 seconds in all, to allow for a clock that is a
  little off. A server whose clock is wrong refuses everybody's codes.
- **Ten recovery codes** are shown once, when the app is set up. Each works once in place of
  a code. New ones can be made on My account, and the old ones then stop.
- **Wrong codes are limited** per person and per network address, like wrong passwords
  (`RESONANS_LIMIT_SIGNIN_ACCOUNT` and `RESONANS_LIMIT_SIGNIN_SOURCE`). Starting the sign-in
  again does not give more attempts. A half-finished sign-in lasts ten minutes.
- **Changing the app** (set up, replace, remove, new recovery codes) asks for the password,
  and for a code or a recovery code when there is an app. Setting up, replacing and removing
  sign the person out everywhere else.
- **A mail tells the person** when an app is set up, replaced or removed, when new recovery
  codes are made and when one is used, if the installation sends mail.
- **Resetting the password by mail does not remove the app** and does not count as the step.
  For 24 hours after a reset, or after the email address was changed, a person without an
  app cannot set one up. Otherwise an open mailbox would be enough to get a powerful role.
  My account says from when it is possible. With an app, a code or recovery code is enough.

### Somebody lost both the app and the recovery codes

Make sure it is really them, then:

```bash
docker compose run --rm api admin person-remove-app --email <address>
```

It removes the app and the recovery codes and ends all their sessions, and it is logged with
the person's id. They sign in with their password and set up a new app. It does not shorten
the 24 hours after a password reset.

### Changing or losing the key

There is one key at a time. With another key the stored apps cannot be read, and codes from
them are refused. Recovery codes are not encrypted with it and keep working. So either:

- keep the key, which is the normal thing to do; or
- change it, and ask everybody with an app to sign in with a recovery code and replace the
  app on My account. For those who have none, use `person-remove-app`.

The API logs `app_code_unreadable` at the start when a stored app cannot be read with the
key, and refuses to start when apps are stored and there is no key at all.

## What your provider must send

```mermaid
sequenceDiagram
    participant P as Person
    participant S as Studio
    participant A as Resotone API
    participant I as Sign-in provider
    P->>S: Opens a project as publisher
    S->>A: Asks what the person may use
    A-->>S: The role needs the second step
    S-->>P: Says why, with one button
    P->>S: Presses the button
    S->>I: Sends the person to sign in
    I->>P: Asks for the second step
    P->>I: Uses it
    I-->>S: New token that says the step was used
    S->>A: Requests with the new token
    A-->>S: Checks the token and answers
```

This is for single sign-on. The step happens at your OpenID Connect provider. Resotone reads from the access token
whether it was used in this sign-in. The browser can change what is asked for on the way
there, so only the token counts. Name one of these claims, or both; when both are named,
both must say yes:

| Setting | The claim |
| --- | --- |
| `RESONANS_SECOND_STEP_TIME_CLAIM` | The time of the step in Unix seconds. Absent means it was not used. |
| `RESONANS_SECOND_STEP_METHOD_CLAIM` and `RESONANS_SECOND_STEP_METHODS` | The method, as a string or an array, and the values that count, separated by commas. |

There are no defaults, because providers differ. A claim that is absent, or a method that is
not in the list, means the step was not used.

Example, for a provider that puts the standard `amr` claim in its access tokens:

```bash
RESONANS_SECOND_STEP_REQUIRED=1
RESONANS_SECOND_STEP_METHOD_CLAIM=amr
RESONANS_SECOND_STEP_METHODS=mfa,otp,hwk
OIDC_SECOND_STEP_PARAMS=acr_values=mfa
```

Example, for a provider with a time and a method of its own:

```bash
RESONANS_SECOND_STEP_REQUIRED=1
RESONANS_SECOND_STEP_TIME_CLAIM=mfa_at
RESONANS_SECOND_STEP_METHOD_CLAIM=mfa_method
RESONANS_SECOND_STEP_METHODS=app
```

`OIDC_SECOND_STEP_PARAMS` (`NUXT_OIDC_SECOND_STEP_PARAMS` in Studio's own environment) is
what Studio adds when it sends somebody to the provider for the step, written as a query
string. It cannot replace what the sign-in itself decides, such as `state` or
`redirect_uri`. Without it the person is sent to sign in again and nothing more is asked
for, which is enough only if your provider asks for the step by itself.

Leave out methods that prove no more than the first step did. A code sent by email, to a
person who signs in with a link sent by email, is one.

## Turn it on

**With Resotone's own accounts:** set `RESONANS_APP_CODE_KEY`, restart, and let owners and
admins set up an app first. Then set `RESONANS_SECOND_STEP_REQUIRED=1` and restart. The claim
settings are not needed.

**With single sign-on:**

1. Set up single sign-on, and check that you can sign in with it.
2. Set up the second step for yourself at the provider.
3. Look at an access token from a sign-in that used the step, and at one that did not. They
   must differ in the claim you name.
4. Make sure that every organisation has an owner who can use the step: with single sign-on,
   or with a Resotone account and `RESONANS_APP_CODE_KEY` set. The operator can add one: `docker compose run --rm api admin org-owner --org <slug> --sub <sub>`.
5. Set the variables and restart the API and Studio.

The server refuses to start when nobody could meet the requirement: no single sign-on and no
`RESONANS_APP_CODE_KEY`, or single sign-on with no claim named, or a method claim without
accepted values. The line it stops with says which.
It cannot see whether the claim you named is the right one; step 3 does that. When it is on,
the log says so at the start (`second_step_required`).

**People who are signed in now** are not signed out. Their next request in a powerful role is
refused until they used the step, and Studio asks them to. Unsaved work in the editor stays
on the screen while it says so; save or copy it first, because going to the provider, or to
My account to set up an app, leaves the page. Somebody with an app gives the code there and
stays.

**A new installation:** the first person signs in, uses the step or sets up an app, and
creates the organisation. Or the operator makes it for them, with `admin org-create --sub`.

## What people see

Studio reads from `GET /api/v1/me` what the person may use. Where the step is missing it
says why instead of showing the page, with one button that goes to the provider and comes
back to the same place. For a Resotone account it asks for the code there, or leads to
setting up an app on My account and back. If a role is raised while somebody works, the same words come as a
dialog over the page. When the provider sends a person back without the step, Studio says so
and waits; it never sends anybody on by itself.

A refusal is logged as `second_step_refused` with the project or organisation context, the
person's id and the route, and nothing personal. A wrong code and a change of an app are
logged with the person's id, never with the code.

## API keys, agents and the command line

An API key is not a person. Keys for scripts, [agents](mcp.md) and delivery keep working and
are never asked for a second step. Making or revoking one is done by a developer or admin,
so that needs the step. Give a key the lowest role that does its job, and an expiry date.

`resotone admin …` works on the database and asks for no sign-in. The
`X-Dev-Tenant` header of a development setup is not asked either; it does not exist in
production.

## Get back in, or turn it off

If a person lost their app at your provider, the provider helps them: with a recovery code, or
by having an administrator there remove it. For a Resotone account, see
[above](#somebody-lost-both-the-app-and-the-recovery-codes).

If nobody can meet the requirement, for instance because the provider stopped sending the
claim, turn it off:

1. Set `RESONANS_SECOND_STEP_REQUIRED=0`, or remove it.
2. Restart the API: `docker compose up -d api`.

Everything works as before at once, and nothing has to be cleaned up. Apps that people set up
stay, and are still asked for when they sign in. Before you go back to an older version of your provider that does not send the claim,
turn it off first.

## When the sign-in ends

Some providers say in the ID token when a sign-in ends for good. Name that claim in
`OIDC_SIGN_IN_ENDS_CLAIM` (`NUXT_OIDC_SIGN_IN_ENDS_CLAIM` in Studio's own environment), as
Unix seconds. Studio then ends its session at that time, however fresh its token is. The time
is read at sign-in, and a refresh does not move it. Without the claim, Studio's session
ends eight hours after sign-in. In both cases it ends at once when the provider refuses
to refresh the token, and Studio asks the person to sign in again.

This works on its own, also when no second step is required.
