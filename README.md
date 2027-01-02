# Resotone

> A self-hosted, multi-tenant headless CMS written in Go. *Formerly Resonans.*

[![CI](https://github.com/30Blackbirds/resotone/actions/workflows/ci-go.yml/badge.svg?branch=main)](https://github.com/30Blackbirds/resotone/actions/workflows/ci-go.yml)
[![License: AGPL-3.0](https://img.shields.io/github/license/30Blackbirds/resotone)](LICENSE)
[![Latest release](https://img.shields.io/github/v/release/30Blackbirds/resotone)](https://github.com/30Blackbirds/resotone/releases)
![Status: beta](https://img.shields.io/badge/status-beta-orange)

One content engine behind many surfaces: a learning platform, a blog, marketing pages, a
knowledge base. Content types are declared in YAML, so adding one takes no Go code. Tenants
are isolated by the database itself. One Go binary and Postgres; no Redis, no queue, no
search cluster.

> **Name note.** The project was called Resonans. The name in this README is now
> **Resotone**, but the container images, the Go binary, the environment variables and
> the database objects still carry the old name (`resotone`, `RESONANS_*`), and this
> document uses them exactly as they are.

**Status: beta.** The API (`/api/v1`), the configuration and the content model can still
change in ways that need you to act. The major version number does not mean a stable API:
it comes from the release tooling, which bumps the major only for changes marked as
breaking. Pin an exact version and read [CHANGELOG.md](CHANGELOG.md) for every version you
skip; operator steps are listed there under **ACTION REQUIRED**.

## Contents

- [Quickstart](#quickstart): [try it in 60 seconds](#try-it)
- [Features](#features)
- [Is it ready?](#is-it-ready)
- [Self-hosting in production](#self-hosting-in-production)
- [Configuration](#configuration)
- [Error monitoring (Sentry, optional)](#error-monitoring-sentry-optional)
- [Login and roles](#login-and-roles)
- [Upgrading](#upgrading)
- [Reference](#reference): [tenant isolation](#tenant-isolation), [personal data](#personal-data), [content model](#content-model), [HTTP surfaces](#http-surfaces), [deleting content](#deleting-content), [asset storage](#asset-storage)
- [Development](#development): [a demo with sample content](#demo-content-pack-and-seed-script)
- [Contributing](#contributing) · [Security](#security) · [License](#copyright-and-license) · [Links](#links)

## Quickstart

You need Docker with Compose 2.24 or newer. Each option below builds the images from your
checkout unless it says otherwise, so no registry account is needed. The first build takes a
few minutes.

### Try it

No login provider of your own needed:

```bash
git clone https://github.com/30blackbirds/resotone.git
cd resotone
docker compose --env-file deploy/try/env -f compose.yml -f compose.try.yml up -d --build
```

That one command starts the whole product from this repository: Postgres, the database
migrations, the content API on <http://localhost:3000> and the editor on
<http://localhost:8080>. Nothing else needs to be installed or cloned. (The clone URL is
the repository's original address, which GitHub redirects to
<https://github.com/30Blackbirds/resotone>; CI runs this block as written.)

Open <http://localhost:8080> and press log in. You land as an administrator without a
password: [Dex](https://dexidp.io), an independent OpenID Connect provider, runs alongside
with a connector that approves everyone. The passwords in `deploy/try/env` are public, so
this stack only listens on 127.0.0.1 and is for your own machine. CI boots this exact stack
from a clean clone on every pull request. If your browser cannot resolve `dex.localhost`,
add `127.0.0.1 dex.localhost` to `/etc/hosts`.

To read content from a site you need a
[delivery key](#read-only-keys-for-the-delivery-api). Give the try stack's one user their role in
the project first, so that the editor lists it; the value is Dex's fixed id for that user:

```bash
docker compose --env-file deploy/try/env -f compose.yml -f compose.try.yml \
  run --rm api admin grant --sub Cg0wLTM4NS0yODA4OS0wEgRtb2Nr
```

Reload the editor, open the project, then **Project settings > API keys > New key** with access
**Published**. The key is shown once. Try it:

```bash
curl http://localhost:3000/delivery/v1/schema -H "Authorization: Bearer rk_pub_..."
```

To remove it and its data, run the same command with `down -v` in place of `up -d --build`.

### Run it with your own settings

```bash
cp .env.example .env
$EDITOR .env          # fill in the passwords, the session secret and your mail server
docker compose up -d --build
```

Editor at <http://localhost:8080>, content API at <http://localhost:3000>.

### Without Docker

```bash
RESONANS_DEV_AUTH=1 go run ./cmd/resotone
```

That runs with an in-memory store and no login, taking the tenant from an `X-Dev-Tenant`
header in the editor API and from `X-Scope-OrgID` in the delivery API when the request holds
no key, from any caller. With
a database, an id it does not know becomes a project of the default organisation, from that
header or from the tenant claim of a sign-in token. Without `RESONANS_DEV_AUTH=1`, and always
in production, such a token gets `403` and nothing is created.
It is for development only, and `RESONANS_DEV_AUTH=1` together with
`NODE_ENV=production` is refused rather than honoured.

## Features

- **Headless and content-type agnostic.** Content types and a shared block library are
  YAML ([content model](#content-model)); documents are validated JSONB.
- **Editor and API.** A web editor with rich text and media, a page built of components you
  choose on the page or in a tree, draft, preview, publish, history, rollback and a bin; a
  REST editor API and a read-only delivery API for your own front-ends, with locales, ETags
  and preview. OpenAPI reference at `/docs/v1/`.
- **A client for sites.** [`@resotone/client`](docs/client.md) reads pages and drafts with types
  and no dependencies, in any JavaScript framework. For Nuxt, [`@resotone/nuxt`](docs/nuxt.md)
  also makes the routes and the preview page. **Getting started** in Studio shows the files of a
  site in Nuxt, Next.js, Astro and SvelteKit that uses them.
- **Multi-tenant from the first commit**, enforced by Postgres row level security rather
  than by remembering a `where` clause ([tenant isolation](#tenant-isolation)).
- **Its own accounts, with optional OpenID Connect single sign-on**, six roles and a
  single-tenant mode. Resotone keeps its own small user table and assigns roles itself
  ([login and roles](#login-and-roles), [personal data](#personal-data)).
- **Refuses to boot into an unsafe state.** No authentication, no database or no durable
  asset storage configured: the server exits instead of starting degraded.
- **No CDN required.** Assets go on a volume and are served by the app; put a CDN in front
  when you want one ([asset storage](#asset-storage)).
- **Yours.** AGPL-3.0, no seat pricing, no request quota. Data lives in your Postgres.

### Start a website

[`examples/nuxt-grundtone`](examples/nuxt-grundtone/README.md) is a small website to copy and go on
from: a page made of blocks, menus, two languages and a live preview in Studio. It is made with
[Nuxt](docs/nuxt.md). Any other site uses [the client](docs/client.md) or the REST API.

**Works well with [Grundtone](https://docs.grundtone.dev)**, an open source set of Vue components.
Studio is built with it, and the example uses it. Resotone does not need it. Grundtone's own guide is
[Grundtone with a CMS](https://docs.grundtone.dev/guide/cms.html).

## Is it ready?

The version number cannot say when Resotone is ready to rely on, so this list does.

| # | Capability | Today |
| --- | --- | --- |
| 1 | Clone it, run one command, and reach a working editor and API, with no registry account. | **Yes.** It builds from source, and CI boots it from a clean clone. Published images also exist, for amd64 and arm64. |
| 2 | Editors log in through any standard OpenID Connect provider, with six roles and a single-tenant mode. | **Yes, for two providers.** CI logs in through Dex; the authors run BetterAuth. Others are untested. |
| 3 | Write in an English editor: rich text, blocks and media, then draft, preview, publish, history, rollback and a bin. | **Yes.** All of it works in English or Danish. |
| 4 | Define your own content types. | **Yes.** Each project has its own components, stored in the database. You change them on the Components screen in Studio or through the API, at once and with no rebuild. |
| 5 | A site or app reads published content over a documented REST API, with locales, ETags and preview. | **Yes, with limits.** One request expands references four levels deep and 500 documents at most. Lists page with a cursor, 200 documents at most per page. |
| 6 | Tenants are isolated by the database, and CI proves it on every change. | **Yes.** See [Tenant isolation](#tenant-isolation). |
| 7 | The authors run the same public release that you do. | **Yes, since 2027-01-02.** The authors' production runs 5.23.0, and its editors sign in through OpenID Connect. A completed sign-in there is not confirmed yet. |
| 8 | The basics for trusting a project: licence, security policy, contributor agreement, signed images with an SBOM, and docs that match the code. | **Yes.** The contributor agreement is a required check. |

## Self-hosting in production

`compose.yml` is the reference deployment: four services (`postgres`, `migrate`, `api`,
`studio`) and two named volumes (`postgres_data`, `assets_data`). Secrets come from the
environment, never from a file in an image.

### Use the published images

The images `ghcr.io/30blackbirds/resotone` (API) and `ghcr.io/30blackbirds/resotone-studio`
(editor) are public, so no login is needed. They are built for amd64 and arm64.

```bash
export RESONANS_VERSION=5.23.0   # the tag has no "v"
docker compose pull
docker compose up -d --no-build
```

`docker compose up --pull always` does not do this: it skips a service that can also be
built. Pin a version for anything you care about.

### Reverse proxy and TLS

`compose.yml` deliberately does **not** terminate TLS, and it publishes its ports on
`BIND_ADDRESS` (default 127.0.0.1), editor on `STUDIO_PORT` (8080), API on `API_PORT`
(3000). Put your own reverse proxy (Caddy, nginx, Traefik, whatever you already run) in
front of both, and set `EDITOR_URL` and `PUBLIC_URL` to the public https addresses.
Publishing an editor to the internet is a decision only you can make, so it is not a
default.

### Onto a Postgres you already run

If you are not using the bundled postgres, create the database and the two roles with
[deploy/manual-setup.sql](deploy/manual-setup.sql) — not by copying statements out of
[deploy/initdb/](deploy/initdb/).

```bash
RESONANS_MIGRATOR_PASSWORD=$(openssl rand -hex 24) \
RESONANS_APP_PASSWORD=$(openssl rand -hex 24) \
  psql -v ON_ERROR_STOP=1 -U postgres -d postgres -f deploy/manual-setup.sql

DATABASE_URL='postgres://resotone_migrator:...@HOST:5432/resotone' resotone migrate
psql -v ON_ERROR_STOP=1 -U postgres -d resotone -f deploy/assert-rls-coverage.sql
```

Two files rather than one because they run in **different contexts**, and three statements
change with the context. `deploy/initdb/` is executed by the postgres image as
`POSTGRES_USER`, which in `compose.yml` *is* the migrator and therefore owns the database.
A hand-run setup is a third role that owns nothing, and there the migrator needs to own the
database (or `create schema` is refused with `42501` even when the schema exists),
`alter default privileges` needs an explicit `for role`, and the change of database has to
be a command instead of a comment. Each of those has a measurement written beside it in
`manual-setup.sql`.

Use **hex**, not base64: a `/` in a base64 password breaks DSN parsing in several clients.

The two roles, `resotone_migrator` and `resotone_app`, are plain Postgres roles created
by the SQL in this repository and nothing else. They are members of no other role and need
no extension, no cloud-provider role and no external service. The app role is created
`nosuperuser nocreatedb nocreaterole noinherit nobypassrls`, which is what keeps tenant
isolation in force. (The schema that holds the tables is still named `resonans_app`.)

### Backups

State lives in two places, and a backup needs both: the Postgres database (`resotone`) and
the asset files (the `assets_data` volume, mounted at `/var/lib/resotone/assets`, unless
you use Bunny storage). With the bundled Postgres, a database dump looks like this:

```bash
docker compose exec -T postgres pg_dump -U resotone_migrator -Fc resotone > resotone.dump
```

An [export](docs/project-export.md) of a project is not a backup: it cannot be imported.

Back the asset volume up with whatever you already use for Docker volumes, and test a
restore. Deleted assets keep their bytes (see [Deleting content](#deleting-content)).

### Before you go live

- Set the variables marked required in [Configuration](#configuration); the server exits at
  boot if one is missing, and in production it also refuses a database role that can
  bypass row level security.
- Set `RESONANS_SOURCE_URL` if you run a modified version (see [License](#copyright-and-license)).
- Check `GET /healthz` and `GET /readyz`; `/healthz` reports the `version` and `revision`
  that is running.

## Configuration

Every setting is an environment variable. [Every setting](#every-setting) lists them all
with their defaults, and [.env.example](.env.example) explains them. The ones that decide
whether the server starts at all:

| Variable | Required in production | What it does |
| --- | --- | --- |
| `DATABASE_URL` | yes | Postgres DSN. Unset in production the server exits: the in-memory store loses content *and* does not enforce tenant isolation. |
| `EDITOR_URL` → `RESONANS_EDITOR_URL`, `NUXT_EDITOR_URL` | yes, **https** with mail | Where the editor is, as browsers reach it. Mailed links point there, so with mail on the server exits in production unless it is `https`. |
| `EDITOR_SESSION_SECRET` → `NUXT_EDITOR_SESSION_SECRET` | yes | Seals the editor's session cookie. At least 32 characters, or the editor refuses every sign-in. |
| `RESONANS_SMTP_HOST` + `RESONANS_MAIL_FROM` | for mail | Without a mail server Resotone sends none: people sign in with a password only, nobody can create an account or reset a password by themselves, and an invitation's link is shown to its sender. The operator makes [the first owner](#the-first-owner-without-mail) and helps after a forgotten password from the command line. Once a host is set, every mail setting must be right or the server exits. See [Accounts and mail](#accounts-and-mail). |
| `RESONANS_JWT_ISSUER` + `RESONANS_JWKS_URL` | only for single sign-on; both, and **https** | Optional single sign-on. Either one missing and the server exits rather than exposing the editor API to an unauthenticated header. In production both must be `https`, because the JWKS is the trust anchor — over plain http anyone on the path can substitute the signing keys. `RESONANS_ALLOW_INSECURE_JWKS=1` waives it deliberately, and every boot then logs the URL. |
| `RESONANS_JWT_AUDIENCE` | yes, with the two above | The `aud` your provider puts in Resotone's access tokens. Without it the server exits: it would otherwise accept a token minted for any other service at the same provider. |
| `RESONANS_TENANT_MODE` + `RESONANS_TENANT_ID` | for one organisation | `single` with a UUID serves one tenant and never reads a tenant claim. Default `multi` reads the tenant from `RESONANS_TENANT_CLAIM` (`org`). |
| `RESONANS_STORAGE_DIR` *or* all three `BUNNY_STORAGE_*` | yes, one of them | Where asset bytes live. Neither set, the server exits instead of accepting uploads it will drop on restart. |
| `PUBLIC_URL` | recommended | The API's externally reachable base URL. Asset URLs are built from it, so a wrong value shows up as broken images, not as an error. |
| `RESONANS_DEV_AUTH` | never | The single value `1` opens the unauthenticated development paths, outside production only. |

### Every setting

An empty variable is the same as one that is not set. **A changed setting needs a restart**
of the service that reads it: both read their settings once, when they start. No setting can
be changed from Studio or through the API. Help in Studio shows whether email, single
sign-on and a support address are on, and never how they are set up.

A wrong setting that Resotone cannot do without stops the start with one line that names it;
a wrong optional one is logged as a warning, and its default is used.

**The server**

| Variable | Default | Secret | What it does |
| --- | --- | --- | --- |
| `NODE_ENV` | `development` | no | `production` in a real installation (compose.yml sets it): development paths are then refused. |
| `HOST` | `0.0.0.0` | no | The address the API listens on. |
| `PORT` | `3000` | no | The port the API listens on. |
| `LOG_LEVEL` | `info` | no | `debug`, `info`, `warn` or `error`. |
| `PUBLIC_URL` | `http://localhost:3000` | no | The API as browsers reach it. File addresses are built from it. |
| `DATABASE_URL` | none | yes | The Postgres address, password included. compose.yml builds it from the two passwords below. |
| `POSTGRES_PASSWORD` | none | yes | compose.yml only: the password of the role that owns the schema. |
| `RESONANS_APP_PASSWORD` | none | yes | compose.yml only: the password of the role the server uses. |
| `RESONANS_DEFAULT_LOCALE` | `da` | no | The content language when a request names none. |
| `RESONANS_SOURCE_URL` | this repository | no | Where the source of the running version is. Change it if you changed the code. |
| `RESONANS_BIN_RETENTION_DAYS` | `30` | no | Days before what is in the bin is removed for good; `0` keeps it. |
| `RESONANS_ACTIVITY_RETENTION_DAYS` | `90` | no | Days an entry of Activity, who changed what, is kept; `0` keeps every entry. |
| `RESONANS_DEV_AUTH` | off | no | `1` opens the development paths without sign-in. Refused in production. |
| `RESONANS_SEED_TENANT` | none | no | The project `resotone seed` fills with examples. |
| `HEALTHCHECK_HOST` | `localhost` | no | The host `resotone healthcheck` asks. |
| `HEALTHCHECK_TIMEOUT_MS` | `3000` | no | How long it waits. |

**Accounts and mail**

| Variable | Default | Secret | What it does |
| --- | --- | --- | --- |
| `RESONANS_EDITOR_URL` | `PUBLIC_URL` | no | Studio as browsers reach it (`EDITOR_URL` in `.env`). Mailed links point there. |
| `RESONANS_INSTALLATION_NAME` | `Resotone` | no | The name on the sign-in screens and in mails. |
| `RESONANS_SUPPORT_EMAIL` | none | no | Shown to people who need help, and behind Contact support. |
| `RESONANS_SELF_REGISTRATION` | `open` | no | `off`: only invited people can create an account. |
| `RESONANS_ORG_CREATION` | `open` | no | `operator`: only the command line creates organisations. |
| `RESONANS_SMTP_HOST` | none | no | The mail server. Without it no mail is sent. |
| `RESONANS_SMTP_PORT` | 587, 465 or 25 | no | Follows `RESONANS_SMTP_SECURITY`. |
| `RESONANS_SMTP_SECURITY` | `starttls` | no | `starttls`, `tls` or `none`. |
| `RESONANS_SMTP_USER` | none | no | The user at the mail server. |
| `RESONANS_SMTP_PASSWORD` | none | yes | The password at the mail server. |
| `RESONANS_MAIL_FROM` | none | no | The sender. Required with a mail server. |
| `RESONANS_MAIL_FROM_NAME` | the installation name | no | The name of the sender. |
| `RESONANS_MAIL_POLL` | `10s` | no | How often queued mail is sent. |
| `RESONANS_LIMIT_SIGNIN_ACCOUNT` | `10/15m` | no | Failed sign-ins per account. |
| `RESONANS_LIMIT_SIGNIN_SOURCE` | `100/15m` | no | Failed sign-ins per source address. |
| `RESONANS_LIMIT_MAIL` | `5/1h` | no | Mails per address. |
| `RESONANS_LIMIT_DELIVERY_SOURCE` | `100/15m` | no | Wrong delivery keys per source address. |
| `RESONANS_TRUSTED_PROXIES` | private ranges | no | Networks whose `X-Forwarded-For` is believed; `none` for no one. |
| `RESONANS_APP_CODE_KEY` | none | yes | Encrypts the apps people set up for sign-in codes. Empty: nobody can set one up. |
| `RESONANS_SECOND_STEP_REQUIRED` | `0` | no | `1` requires a second sign-in step in powerful roles ([how](docs/second-sign-in-step.md)). |
| `RESONANS_MAX_ORGS_PER_PERSON` | `20` | no | Organisations a person can belong to. |
| `RESONANS_MAX_PROJECTS_PER_ORG` | `200` | no | Projects in an organisation. |
| `RESONANS_MAX_INVITATIONS_PER_ORG` | `200` | no | Open invitations in an organisation. |
| `RESONANS_MAX_KEYS_PER_PROJECT` | `100` | no | Active API keys in a project. |

**Single sign-on, in the API**

| Variable | Default | Secret | What it does |
| --- | --- | --- | --- |
| `RESONANS_JWT_ISSUER` | none | no | The provider. Set it with the two below. |
| `RESONANS_JWKS_URL` | none | no | Where the provider publishes its keys. |
| `RESONANS_JWT_AUDIENCE` | none | no | The `aud` of the access tokens for Resotone. |
| `RESONANS_ALLOW_INSECURE_JWKS` | off | no | `1` allows a provider over plain http. |
| `RESONANS_SSO_NAME` | `single sign-on` | no | The provider's name, after "Continue with" on the button. |
| `RESONANS_ROLE_CLAIM` | `resonans_role` | no | The claim with a role. |
| `RESONANS_ROLE_MAP` | none | no | Translates the values of that claim to roles. |
| `RESONANS_ROLE_CLAIM_GRANTS` | off | no | `1` lets the claim raise a role. |
| `RESONANS_REQUIRE_EMAIL_VERIFIED` | on | no | `0` stores an address the provider did not verify. |
| `RESONANS_USERINFO_URL` | from discovery | no | The UserInfo endpoint of the provider. |
| `RESONANS_TENANT_MODE` | `multi` | no | `single`: one project, and no tenant claim is read. |
| `RESONANS_TENANT_ID` | none | no | That project. |
| `RESONANS_TENANT_CLAIM` | `org` | no | The claim that names the project otherwise. |
| `RESONANS_SECOND_STEP_TIME_CLAIM` | none | no | The claim with the time of the second step. |
| `RESONANS_SECOND_STEP_METHOD_CLAIM` | none | no | The claim with its method. |
| `RESONANS_SECOND_STEP_METHODS` | none | no | The methods that count. |

**Studio's server**

| Variable | Default | Secret | What it does |
| --- | --- | --- | --- |
| `NUXT_EDITOR_URL` | none | no | Studio as browsers reach it (`EDITOR_URL` in `.env`). |
| `NUXT_EDITOR_API_URL` | none | no | The API as this server reaches it. Set by compose.yml. |
| `NUXT_EDITOR_SESSION_SECRET` | none | yes | Seals the session cookie (`EDITOR_SESSION_SECRET` in `.env`). At least 32 characters. |
| `NUXT_OIDC_ISSUER` | none | no | The provider (`RESONANS_JWT_ISSUER` in `.env`). |
| `NUXT_OIDC_CLIENT_ID` | none | no | `OIDC_CLIENT_ID` in `.env`. |
| `NUXT_OIDC_CLIENT_SECRET` | none | yes | `OIDC_CLIENT_SECRET` in `.env`. |
| `NUXT_OIDC_SCOPES` | `openid profile email` | no | `OIDC_SCOPES` in `.env`. |
| `NUXT_OIDC_RESOURCE` | none | no | `OIDC_RESOURCE` in `.env`. |
| `NUXT_OIDC_ALLOW_INSECURE` | off | no | `RESONANS_ALLOW_INSECURE_JWKS` in `.env`. |
| `NUXT_OIDC_REQUIRE_PROVIDER_LOGOUT` | off | no | `OIDC_REQUIRE_PROVIDER_LOGOUT` in `.env`. |
| `NUXT_OIDC_SECOND_STEP_PARAMS` | none | no | `OIDC_SECOND_STEP_PARAMS` in `.env`. |
| `NUXT_OIDC_SIGN_IN_ENDS_CLAIM` | none | no | `OIDC_SIGN_IN_ENDS_CLAIM` in `.env`. |
| `NUXT_OIDC_EDITOR_URL` | none | no | The earlier name of `NUXT_EDITOR_URL`. |
| `NUXT_OIDC_API_URL` | none | no | The earlier name of `NUXT_EDITOR_API_URL`. |
| `NUXT_OIDC_SESSION_SECRET` | none | yes | The earlier name of `NUXT_EDITOR_SESSION_SECRET`. |
| `NUXT_PUBLIC_EDITOR_LOCALE` | `en` | no | The language of Studio until a person chooses (`EDITOR_LOCALE` in `.env`). |
| `NUXT_PUBLIC_SENTRY_DSN` | none | no | See [Error monitoring](#error-monitoring-sentry-optional). |
| `NUXT_PUBLIC_SENTRY_ENV` | `staging` | no | The environment on those events. |
| `NUXT_PUBLIC_API_BASE` | none | no | Development only: the API, asked by the browser itself. |
| `NUXT_PUBLIC_DEV_TENANT` | none | no | Development only: the project without sign-in. |
| `RESONANS_DEV_API` | `http://localhost:3999` | no | Development only: the API behind `pnpm dev`. |
| `RESONANS_STUDIO_VERSION` | set by the image | no | The version `/healthz` reports. |
| `RESONANS_STUDIO_REVISION` | set by the image | no | The commit it reports. |

**Studio's Help menu and colours**

| Variable | Default | Secret | What it does |
| --- | --- | --- | --- |
| `RESONANS_DOCS_URL` | from the source | no | Documentation; `off` hides it. |
| `RESONANS_CHANGELOG_URL` | from the source | no | What's new; `off` hides it. |
| `RESONANS_ISSUES_URL` | from the source | no | Report a problem; `off` hides it. |
| `RESONANS_THEME_INK` | `#1b1a2e` | no | Outlines, text and the primary action. |
| `RESONANS_THEME_SELECTION` | `#c4a359` | no | What is selected. |
| `RESONANS_THEME_SELECTION_SOFT` | `#f3ead6` | no | A quiet selection. |
| `RESONANS_THEME_ACCENT` | `#e94560` | no | Focus, danger and "changed". |
| `RESONANS_THEME_SUCCESS` | `#2f9e44` | no | "Published". |

**Files, previews and webhooks**

| Variable | Default | Secret | What it does |
| --- | --- | --- | --- |
| `RESONANS_STORAGE_DIR` | none | no | The folder with uploaded files. Set by compose.yml. |
| `BUNNY_STORAGE_ENDPOINT` | none | no | Storage at Bunny instead; set the three together. |
| `BUNNY_STORAGE_ZONE` | none | no | The storage zone. |
| `BUNNY_STORAGE_KEY` | none | yes | The key to it. |
| `BUNNY_CDN_BASE` | `PUBLIC_URL` | no | The address of the CDN in front. |
| `RESONANS_MAX_UPLOAD_MB` | `50` | no | The largest file a project may choose to allow. |
| `RESONANS_VARIANT_CACHE_MB` | `1024` | no | Room for resized images; `0` for none. |
| `RESONANS_VARIANT_CACHE_DIR` | in the storage | no | Where they are kept. |
| `RESONANS_VIDEO_PROVIDER` | none | no | `vimeo` turns on videos from Vimeo. |
| `RESONANS_PREVIEW_SECRET` | none | yes | Signs preview links. Empty: no previews. |
| `RESONANS_WEBHOOK_KEY` | none | yes | Encrypts the secrets of webhook targets. |
| `RESONANS_WEBHOOK_ALLOW_PRIVATE` | off | no | Development only: `1` lets a webhook reach a private address. |

**Monitoring**

| Variable | Default | Secret | What it does |
| --- | --- | --- | --- |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | none | no | See [Observability](#observability-opentelemetry), also for the `_TRACES_`, `_METRICS_` and `_LOGS_` ones. |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` | none | no | Traces to another collector. |
| `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT` | none | no | Metrics to another collector. |
| `OTEL_EXPORTER_OTLP_LOGS_ENDPOINT` | none | no | Logs to another collector. |
| `OTEL_SDK_DISABLED` | `false` | no | `true` turns export off. |
| `OTEL_SERVICE_NAME` | `resotone` | no | The name of the server in what is exported. |
| `SENTRY_DSN` | none | no | The API's errors to your own Sentry. |
| `SENTRY_ENVIRONMENT` | `NODE_ENV` | no | The environment on them. |
| `SENTRY_RELEASE` | the version | no | The release on them. |

**The MCP server, on the machine that runs it**

| Variable | Default | Secret | What it does |
| --- | --- | --- | --- |
| `RESOTONE_URL` | none | no | The API `resotone mcp` uses ([how](docs/mcp.md)). |
| `RESOTONE_API_KEY` | none | yes | The API key it uses. |
| `RESOTONE_TENANT_ID` | none | no | The project it works in. |
| `RESOTONE_DELIVERY_TOKEN` | none | yes | A delivery key, for what is published. |
| `RESOTONE_UPLOAD_DIR` | none | no | The only folder it uploads from. |

**No longer used**

| Variable | Default | Secret | What it does |
| --- | --- | --- | --- |
| `RESONANS_DELIVERY_TOKEN` | none | no | Opens nothing and only logs a warning. Use a delivery key of the project. |
| `RESONANS_SCHEMA_PACKS` | none | no | Does nothing and only logs a warning. Content types are components. |

#### Secrets from files

Every setting marked as a secret can come from a file, the way Docker and Kubernetes hand
out secrets: set its name with `_FILE` to the path. The last line break is not part of the
secret. Setting both, or naming a file that is empty or cannot be read, is an error that
names the setting and never the secret. `POSTGRES_PASSWORD_FILE` is read by the Postgres
image itself; `RESONANS_APP_PASSWORD` is only used to build `DATABASE_URL` and has no file
of its own.

With compose, add the files in a `compose.override.yml`. `!reset null` removes the variable
that compose.yml sets:

```yaml
services:
  api:
    environment:
      RESONANS_SMTP_PASSWORD: !reset null
      RESONANS_SMTP_PASSWORD_FILE: /run/secrets/smtp_password
    secrets: [smtp_password]
  studio:
    environment:
      NUXT_OIDC_CLIENT_SECRET: !reset null
      NUXT_OIDC_CLIENT_SECRET_FILE: /run/secrets/oidc_client_secret
    secrets: [oidc_client_secret]
secrets:
  smtp_password: { file: ./secrets/smtp_password }
  oidc_client_secret: { file: ./secrets/oidc_client_secret }
```

The servers do not run as root, so the files must be readable by their user.

## Error monitoring (Sentry, optional)

The editor (Studio) can report browser errors, and problem reports typed in by editors, to
a [Sentry](https://sentry.io) project that **you** own. It is off unless you set a DSN.

**What is covered:** the editor's browser app. It captures unhandled errors, and the
**Help & inspiration → Report a problem** button opens a feedback form whose reports go to
the same project. The Go server (API) reports its own errors and panics when `SENTRY_DSN`
is set (see [.env.example](.env.example)); each event carries the request's `trace_id` as
a tag, so it leads to its trace. Traces, metrics and logs go through
[OpenTelemetry](#observability-opentelemetry), never to Sentry.

**Privacy:** events go to the DSN you configure and nowhere else. Nothing is sent to the
maintainers of Resotone. With no DSN set, the editor does not start Sentry and sends
nothing. Errors and feedback can contain page addresses and whatever an editor types into
the form, so treat the project like any other place that holds your editors' data.

The editor reads two environment variables **at runtime**, when the container starts, so
there is no code change and no rebuild:

| Variable | Default | What it does |
| --- | --- | --- |
| `NUXT_PUBLIC_SENTRY_DSN` | empty (off) | The DSN of your Sentry project. A DSN is not a secret, because it is delivered to every editor's browser. |
| `NUXT_PUBLIC_SENTRY_ENV` | `staging` | The `environment` tag on events. Set it to `production` on a production site. |

With the reference `compose.yml`, put them in `.env` (it passes both to the `studio`
service) and restart the editor:

```bash
NUXT_PUBLIC_SENTRY_DSN=https://<key>@<your-sentry-host>/<project-id>
NUXT_PUBLIC_SENTRY_ENV=production
```

```bash
docker compose up -d studio
```

Without compose, pass them to the editor image directly:

```bash
docker run -d -p 8080:3000 \
  -e NUXT_PUBLIC_SENTRY_DSN=https://<key>@<your-sentry-host>/<project-id> \
  -e NUXT_PUBLIC_SENTRY_ENV=production \
  ghcr.io/30blackbirds/resotone-studio:latest
```

(That command shows only the Sentry variables; the editor also needs its login settings
from [Configuration](#configuration) to be usable.)

**Using your own Sentry project:**

1. In Sentry, create a project with the platform **JavaScript → Nuxt** (the editor is a
   Nuxt single-page app; the browser SDK is `@sentry/vue`).
2. Open **Settings → Projects → your project → Client Keys (DSN)** and copy the DSN.
3. Set `NUXT_PUBLIC_SENTRY_DSN` as above and restart the editor.
4. Check that it works: open the editor, choose **Help & inspiration → Report a problem**
   and send a report. It appears under **User Feedback** in your project. To test error
   capture, run `setTimeout(() => { throw new Error('sentry test') })` in the browser
   console on the editor page; the event appears under **Issues**.

## Observability (OpenTelemetry)

The server speaks OpenTelemetry through the standard variables and nothing else:

| Variable | What it does |
| --- | --- |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Your collector (OTLP/HTTP, e.g. `http://otel-collector:4318`). Export of traces, metrics and logs is **on when this is set** and off when it is empty. Per-signal endpoints work too. |
| `OTEL_SDK_DISABLED` | `true` turns export off even with an endpoint. |
| `OTEL_SERVICE_NAME` | Default `resotone`. |
| `OTEL_RESOURCE_ATTRIBUTES` | Default `service.namespace=resotone`; add e.g. `deployment.environment.name=production`. |
| `OTEL_TRACES_SAMPLER` | Default parent-based, always on: sample in your collector. |

There is no other switch: `OTEL_ENABLED` and `OTEL_SERVICE_NAMESPACE` were removed.

**Traces.** A server span per request, named after its route template
(`GET /delivery/v1/{type}/{slug}`, never a raw path); a client span per database statement
(`SELECT documents`, with the statement but never its values); a client span per outgoing
call (identity provider keys and user info, webhooks, video oEmbed, storage), which sends
the W3C `traceparent` header on.

**Metrics.** `http.server.request.duration` and `http.client.request.duration` by route,
method and status; the database pool (`db.client.connection.*`); the Go runtime; and three
counters that say whether Resotone does its job:

| Counter | Labels |
| --- | --- |
| `resotone.document.published` | `trigger`: `editor` or `schedule` |
| `resotone.asset.uploaded` | `kind`: `image` or `file` |
| `resotone.delivery.request` | none |

No tenant, user, document or request id is ever a metric label.

**Logs.** JSON on stdout, always. Each line written during a request carries the span's
`trace_id` and `span_id`, and every request writes one `http_request` line (method, route,
status, duration; the health probes at debug level). With export on, the same records go to
the collector.

**Personal data.** Before anything leaves the process, a scrubber drops or redacts email
addresses, tokens, passwords, cookies, `Authorization` headers, query strings and client
addresses on spans, log lines and Sentry events. A server span and a Sentry event name the
route (`/api/v1/invitation-links/{token}`), never the path that was asked for. Opaque ids (the tenant, the user's `sub`)
stay on spans and logs, never on metrics.

## Login and roles

People sign in to the editor with a **Resotone account**: an email address and a password,
or a link mailed to them. Resotone can also offer **single sign-on** through any
standards-compliant OpenID Connect provider — Keycloak, Authentik, Zitadel, Authelia, Dex,
BetterAuth's OIDC provider, or a central login of your own — next to its own accounts.
Either way Resotone keeps its own record of each person and decides **what they may do**:
it stores users and assigns roles itself. The decisions are in
[ADR 0003](docs/adr/0003-resotone-accounts.md) (accounts) and
[ADR 0001](docs/adr/0001-editor-login-with-standard-oidc.md) (single sign-on).

### Accounts and mail

- **Creating an account** asks for a name, an email address and a password. The account is confirmed by a mailed link (24 hours) before it can sign in,
  and the person chooses the account's password again when confirming: only that password
  works, so someone who signed up with another person's address never gets in. Until then,
  signing up again with the address replaces the name and mails a new link.
  `RESONANS_SELF_REGISTRATION=off` lets only invited people create one.
- **A password** has at least 12 characters and is not one that many people use. Resotone
  checks that against a list it ships with, so nothing about a password leaves your server.
  There is no demand for digits or symbols. The rule applies wherever a password is chosen;
  passwords chosen before it keep working.
- **Signing in** takes the password, or a mailed sign-in link that works once for 15
  minutes. **Forgot password** mails a link that works once for an hour. Both answer the
  same whether an account uses the address or not. A new password or a confirmed new
  address ends every link mailed before it, and a reset also ends every session.
- **Codes from an app:** with `RESONANS_APP_CODE_KEY` set, anybody can set up an app on *My
  account*. Signing in then asks for a code too, or one of ten recovery codes
  ([how](docs/second-sign-in-step.md#resotones-own-accounts)).
- **Disabled people:** someone who is disabled in every organisation they belong to cannot
  sign in, and is told so. An open invitation to another organisation lets them in again,
  so that they can accept it.
- **The language of Studio** is English or Danish. Each person chooses it in the user menu,
  and it follows their account; until then `EDITOR_LOCALE` applies. It is not the language
  of your content.
- **My account** (from the profile page) changes the name, the address (confirmed by a link
  sent to the new address) and the password. Changing the address or the password asks for
  the current password.
- **Invitations** open a page that shows who invited you, to which organisation and
  projects, with which role. Accept by signing in or by creating an account there; the
  invited address needs no separate confirmation. Accepting opens the project the
  invitation gives. Signed in as someone else, the page offers to switch account.
- **A confirmation link that no longer works** says why: an expired one offers a new link, a
  used one the sign-in screen. A sign-in link that expired or was used can be sent again
  from the page it opens.
- **Passwords** are stored as argon2id hashes. Sessions and links are random tokens of
  which the database keeps only a SHA-256. The one exception is a mail still waiting to be
  sent: the outbox keeps its text, link included, until the mail is sent or given up, then
  clears it. Sessions last eight hours; signing out ends the session at the API.
- **Rate limits:** 10 failed sign-ins per account and 100 per source address per 15
  minutes, 5 mails per address per hour. Change them with `RESONANS_LIMIT_*`. Wrong
  [delivery keys](#read-only-keys-for-the-delivery-api) have a limit of their own. Behind a
  reverse proxy, `RESONANS_TRUSTED_PROXIES` says whose `X-Forwarded-For` to believe.
- **Mail** is plain text over SMTP (`RESONANS_SMTP_*`, `RESONANS_MAIL_FROM`). Queued mail
  goes out every 10 seconds; `RESONANS_MAIL_POLL` changes that (a duration from `100ms`
  to `10m`). The installation's name (`RESONANS_INSTALLATION_NAME`) and an optional support address
  (`RESONANS_SUPPORT_EMAIL`) appear in mails and on the sign-in screens.
- **Checking the mail server:** `resotone admin mail-check --to you@example.org` (with
  compose: `docker compose run --rm api admin mail-check --to …`) sends one test mail right
  away and says which step the mail server refused, never the password. The server's log
  says at start whether mail is on (`email_sending_on`, with host, port and security) or
  off.
- **When a mail cannot be delivered** it is tried again for about nine hours. After that,
  the person who asked for it is told if they are signed in: *My account* says that the
  link to a new address could not be sent, and the list of invitations marks the one whose
  mail failed. The sign-in screens never tell, because that would show who has an account;
  they offer to send it again. An answer there is also given before Resotone looks for the
  account, so its time says nothing either.
- **Without a mail server** a person who forgot their password is asked to contact the
  administrator, with the support address when there is one. The operator then makes a link
  to choose a new one and sends it to them:

  ```bash
  docker compose run --rm api admin password-link --email <address>
  ```

  It is the link that **Forgot password** mails: it works once, for an hour, and using it
  ends every session. Somebody with an app still gives a code. The account must be a
  confirmed Resotone account; a password of a single sign-on provider is changed there.
- **Studio's Help menu and colours.** Documentation, What's new and Report a problem
  point at the pages of `RESONANS_SOURCE_URL` when it is a GitHub repository; set
  `RESONANS_DOCS_URL`, `RESONANS_CHANGELOG_URL` or `RESONANS_ISSUES_URL` to move one,
  or `off` to hide it. Getting started links to the documentation and to
  `RESONANS_SOURCE_URL`. Contact support shows only with `RESONANS_SUPPORT_EMAIL`. The
  colours are `RESONANS_THEME_INK`, `_SELECTION`, `_SELECTION_SOFT`, `_ACCENT` and
  `_SUCCESS` (see `.env.example`); Studio reads them at start, no rebuild needed.

### Single sign-on (optional)

1. Register the editor at your provider as a **confidential** client using the
   authorization code flow with PKCE, redirect URI `<EDITOR_URL>/auth/callback`. If the
   provider offers logout (`end_session_endpoint`), also register the post-logout
   redirect URI `<EDITOR_URL>/login`, and set `OIDC_REQUIRE_PROVIDER_LOGOUT=1` so that
   logout fails rather than ending only the editor's session if the provider ever
   stops advertising it.
2. Make the provider issue **JWT access tokens** with an audience
   (`RESONANS_JWT_AUDIENCE`, e.g. `resotone`) and, in multi-tenant mode, the tenant id.
3. Fill in the single sign-on block of [.env.example](.env.example). `RESONANS_SSO_NAME`
   names the button: "Continue with <name>".
4. [Make the first admin](#the-first-admin), who then assigns everyone else's role.

**When the provider is down,** the button leads back to the sign-in screen, which says so,
and signing in with a password still works. The editor's server reads the provider's
discovery document when it starts, without waiting for it, and again every hour; while it
cannot be read, the last one is used.

**A person who has a password and signs in through the provider becomes a second person,**
even with the same address. Resotone never connects the two by address alone: whoever can
register that address at the provider would get into the account. Invite the new person, or
give them a role, like anyone else.

The editor's server is the OIDC client. It keeps the tokens and gives the browser only a
sealed `HttpOnly; SameSite=Strict` cookie, so a script that got into the editor page could
not read a token even if it tried.

### Users and roles

A user is a person who has logged in, identified by the provider's **issuer** and the
token's **`sub`**, within one tenant. Resotone creates the record at the person's first
successful login, with **no role**. Every request needs a role, and there is no default:
until an admin assigns one, the person gets `403`. A **disabled** user gets `403` on every
request, whatever role they hold.

| Role | Can |
| --- | --- |
| `viewer` | Read documents, their drafts and versions, schema, assets and settings, see the preview, and comment; edit and delete their own comments. |
| `reviewer` | + approve pages that were sent for review, or send them back. Cannot edit or publish. |
| `editor` | + create and edit drafts, send them for review, the draft of a published document included, upload assets. |
| `publisher` | + publish, approve pages or send them back, edit a published document directly, delete and restore, roll back to an earlier version. |
| `developer` | + change the project's settings, and manage its API keys and webhook targets. |
| `admin` | + manage the project's people and their roles. |

Approving a page is the one thing that does not follow the order: a reviewer, publisher,
developer or admin may, an editor may not. An approval belongs to a person, so an API key
cannot be a reviewer and cannot approve. An admin can require that pages are approved by
someone other than the last person who changed them before they are published; the setting
is per project, off from the start, and holds for every way to publish a page.

The six roles are Resotone's own; the provider does not define them. Roles are assigned
**inside Resotone**, by an admin of the same tenant through the API below. A person who
works in two tenants has one record, and one role, per tenant. An admin can never see or
change another tenant's users.

**Last-admin protection.** Demoting, disabling or erasing the last *active* admin of a
tenant is refused with `409`, so a tenant cannot lock itself out.

#### The first admin

Nobody can assign a role until an admin exists, and there is no open registration window
and no default role. The operator makes the first admin with a command that needs access
to the database:

```bash
docker compose run --rm api admin grant --issuer https://id.example.org --sub <their-sub> --project <project-uuid>
```

`api` is the compose service, which already carries the database and issuer settings.
`--sub` is the `sub` claim in that person's token. The person is created if they have not
logged in yet, and becomes an admin of the project and a member of its organisation.
`--issuer` defaults to `RESONANS_JWT_ISSUER`, and `--project` (or its old name `--tenant`)
to `RESONANS_TENANT_ID` in single-tenant mode, where the project is created if it is not
there yet, so a one-project install passes only `--sub`. In multi-project mode the project
must exist ([organisations and projects](#organisations-and-projects)). Running it again
changes nothing. It never re-enables a disabled person, and it does not write the subject
to the log. Use it again at any time, for instance to recover a project whose admin has
left.

#### Managing users (admin API)

All admin only, reads included, because they hold personal data. The tenant is always the
caller's own, taken from the verified token; see the OpenAPI reference at `/docs/v1/`.

| Route | Does |
| --- | --- |
| `GET /api/v1/users` | List the tenant's users with role and status. |
| `GET /api/v1/users/{id}` | One user. |
| `PUT /api/v1/users/{id}/role` | Assign `viewer`, `reviewer`, `editor`, `publisher`, `developer` or `admin`. |
| `POST /api/v1/users/{id}/disable`, `.../enable` | Block or allow login without losing the record. |
| `GET /api/v1/users/{id}/export` | The user's data as Resotone holds it, as a JSON download. |
| `DELETE /api/v1/users/{id}` | Erase the person's data ([see below](#personal-data)). |

Without a database (the in-memory development mode) these answer `501`.

#### Inviting people

An organisation owner or admin invites people on the organisation's **Members** page: an email
address, a role in the organisation and a role in each project. A project admin invites to
their own project from its settings. Nobody can give a role above their own. The page lists
the invitations that wait, expired or were declined. One that waits can be withdrawn or sent
again; the others are renewed. Sending again makes a new invitation with the same roles, and
the earlier link stops working. Renewing and sending again leave out a project that was
deleted or moved since.

With a mail server configured, Resotone mails the invitation. Without one, or when the address
has had its invitation mails for the hour (`RESONANS_LIMIT_MAIL`, counted apart from other mail), Studio shows its link once, to copy and send
yourself. The link shows the invitation and lets its holder decline
it or create the invited account, so treat it as private; an account that exists accepts only
when its verified address is the invited one.

- **A person in no organisation yet** joins everything their verified address is invited to
  when they first sign in, and lands in the project they were given.
- **A person who is already in an organisation** is asked: *Invitations* in Studio's menu bar
  lists what waits for them, to accept or decline (`GET /api/v1/me`,
  `POST /api/v1/me/invitations/{id}/accept` or `/decline`).

Only an address the sign-in provider vouches for (`email_verified`) matches an invitation.

The address comes from the access token when it carries `email` with `email_verified: true`.
Many providers put it only in the ID token, so otherwise Resotone asks the provider's
**UserInfo endpoint** with the user's own access token, read from the issuer's discovery
document (or set `RESONANS_USERINFO_URL`). An answer about another `sub`, or one without
`email_verified: true`, matches nothing. `RESONANS_REQUIRE_EMAIL_VERIFIED=0` never lets an
unverified address redeem an invitation. If none of this works with your provider, people
still get in the old way: they log in once, and an admin assigns their role.

| Route | Does |
| --- | --- |
| `POST /api/v1/organisations/{orgId}/invitations` | Invite: `{"email": "eve@example.org", "orgRole": "member", "grants": [{"projectId": "…", "role": "editor"}], "expiresInDays": 14}`. The answer says whether it was `mailed`, and holds the `link` when it was not. A refusal has a `code`: `already_invited`, `already_member`, `too_many_invitations`, `invalid_email`. Add `"replaces": "<id>"` to send an open invitation to the same address again: the new one takes its place in one step. The refusals are then also `invitation_closed` and `other_projects`. |
| `GET /api/v1/organisations/{orgId}/invitations` | Its invitations, newest first. A project admin who is an ordinary member gets those to their own projects. |
| `DELETE /api/v1/organisations/{orgId}/invitations/{id}` | Withdraw an open invitation. |

The older project routes stay for API clients. They invite to one project, send no mail and
return no link; Studio does not use them.

| Route | Does |
| --- | --- |
| `POST /api/v1/invitations` | Invite: `{"email": "eve@example.org", "role": "editor", "expiresInDays": 14}` (`expiresInDays` optional, 1–90, default 14). `409` when the address already has an open invitation, or a member already has it. |
| `GET /api/v1/invitations` | Every invitation, newest first, with `status`: `pending`, `accepted`, `revoked` or `expired`. |
| `DELETE /api/v1/invitations/{id}` | Revoke an open invitation. |

Admin only, reads included. Why it works this way: [ADR 0002](docs/adr/0002-member-invitations.md).

#### Read-only keys for the delivery API

A site reads its content with a **delivery key** of its project. The key says which project it
reads, so the site needs nothing else. In Studio: **Project settings > API keys > New key**.

| Access | Key starts with | Reads |
| --- | --- | --- |
| `published` | `rk_pub_` | What is published. Asked for a draft, it gets the published version. |
| `preview` | `rk_prv_` | What is published, and with `?draft=true` a document as it was last saved. |

```bash
curl "$RESOTONE/delivery/v1/page/home" -H "Authorization: Bearer $RESOTONE_DELIVERY_KEY"
```

- It is made, listed and revoked on the same three routes as a key for scripts (below), with
  `access` in place of `role`: `{"name": "Production site", "access": "published"}`.
- The name is required and used once among the project's delivery keys that are not revoked.
  Another key with the name is `409` with code `name_taken`.
- It is read-only and opens `/delivery` alone; the editor API answers it with `401`.
- `X-Scope-OrgID` can be left out. One that names another project is `403`.
- A key that is missing, malformed, unknown, revoked or expired gets `401`, and the body says
  which. A revoked or expired key gets it from the next call: Resotone caches no key.
- A published answer may be kept by a cache but is checked with Resotone each time. An answer
  to a preview key, and every refusal, is `no-store`.
- **Wrong keys are limited** to 100 per source address in 15 minutes
  (`RESONANS_LIMIT_DELIVERY_SOURCE`). Over the limit a wrong key gets `429` with `Retry-After`
  instead of `401`. A right key always gets in, because several sites can share an address. A
  missing key is not counted. Each API process counts for itself and starts over when it
  restarts, so with three processes an address can send up to three times as many. A process
  counts up to 10,000 addresses at a time; while all are in use, a wrong key from one more
  address gets `429` too. `RESONANS_TRUSTED_PROXIES` says whose `X-Forwarded-For` to believe.
- `?draft=true` is for one document: by slug, by id or a singleton. A list holds published
  documents, and refuses `draft=true` from a preview key with `400`.
- Keep a key on the server, preview keys above all. Never call `/delivery` from a browser.

How a delivery request is let in:

```mermaid
flowchart TD
    R[Request to /delivery] --> H{Holds a key?}
    H -- no --> M[401 missing]
    H -- yes --> V{Is the key right?}
    V -- yes --> P{X-Scope-OrgID names<br/>another project?}
    P -- no, or left out --> OK[Reads the key's project]
    P -- yes --> F[403]
    V -- no --> C[Count it for the source address]
    C --> L{Over the limit?}
    L -- no --> W[401 malformed, unknown,<br/>revoked or expired]
    L -- yes --> T[429 with Retry-After]
```

#### API keys for scripts and agents

A script, a build job or an agent cannot log in through a browser. An administrator gives it
an **API key** instead: a credential that belongs to one tenant and carries one role.

| Route | Does |
| --- | --- |
| `POST /api/v1/api-keys` | Create a key: `{"name": "build job", "role": "editor", "expiresAt": "2027-01-01T00:00:00Z"}` (`expiresAt` optional). A delivery key has `access` in place of `role`. The answer holds `key`, **once**. |
| `GET /api/v1/api-keys` | The tenant's keys: name, role or access, created, last used, expiry, revoked. Never the key; a delivery key has `masked`, its prefix and last four characters. |
| `DELETE /api/v1/api-keys/{id}` | Revoke a key. It stops working at once and stays in the list as revoked. |

The client sends the key as it would a token:

```bash
curl -X PATCH "$RESOTONE/api/v1/documents/$ID" \
  -H "Authorization: Bearer $RESOTONE_API_KEY" -H "Content-Type: application/json" \
  -d '{"ops": [{"op": "set", "path": "order", "value": 3}]}'
```

What to know before you hand one out:

- **The key is shown once.** Resotone stores only a hash of it. If it is lost, revoke it and
  make another. Keep it where you keep other secrets, never in a repository.
- **A key holds `viewer`, `editor` or `publisher`, never `admin`.** It can therefore not manage
  users or keys, whoever holds it. An `editor` key creates and changes drafts; a
  `publisher` key can also publish, edit what is published, delete and roll back.
- **Only a `publisher` key changes what is live**, as with a person. An `editor` key that sends
  `PUT` or `PATCH` to a published document gets `403`; it saves the change as a draft with
  `PUT /api/v1/documents/{id}/draft`, and a publisher publishes it.
- **A key is its tenant.** It names the tenant it was created in and works nowhere else. It is
  not a user: it creates no user record, and the audit log names it by its id.
- **A leaked key works until you revoke it** (or until `expiresAt`). Set an expiry for
  anything temporary, and check `lastUsedAt` in the list for keys nobody uses.
- A tenant holds at most 100 keys that are not revoked (`RESONANS_MAX_KEYS_PER_PROJECT`).

The three routes are admin only, reads included. Creating and revoking are written to the
log with the administrator's user id, the key's id and its role or access, never the key or its name,
and counted as `resotone.apikey.created` and `resotone.apikey.revoked` by role or access.

#### The provider's role claim is optional

Earlier versions took the role only from the token. That still works, as an **opt-in**:
`RESONANS_ROLE_CLAIM` (default `resonans_role`) names the claim, and `RESONANS_ROLE_MAP`
maps values your provider already issues, such as groups, to roles, e.g.
`RESONANS_ROLE_MAP=cms-admins=admin,cms-writers=editor`. The claim may be a string or an
array; its highest role counts. **By default it is ignored.** Set
`RESONANS_ROLE_CLAIM_GRANTS=1` (exactly `1`) to let it count, and the rule is:

| Assigned in Resotone | Role claim | Effective role |
| --- | --- | --- |
| none | any | **none** (without the opt-in) |
| `editor` | `admin` | `editor` (without the opt-in the higher claim is ignored) |
| `editor` | `viewer` | `editor` |
| none | `editor` | `editor` (with the opt-in) |
| `editor` | `admin` | `admin` (with the opt-in) |
| `admin` | `viewer` | `admin` (with the opt-in: the higher of the two) |

So the assignment in Resotone is authoritative, and the claim can only ever **add** to it.
With the opt-in on, removing a role in Resotone does not remove access the provider still
grants; take it away at the provider too.

**Example: a provider with organizations.** A provider that puts the organization id
in `org` and the person's roles in that organization in an array claim such as
`org_role` can give each organization's owners the `admin` role in their tenant with
`RESONANS_ROLE_CLAIM=org_role`, `RESONANS_ROLE_MAP=owner=admin` and
`RESONANS_ROLE_CLAIM_GRANTS=1`. Other members still get their roles in Resotone, by
invitation or from an admin.

**Upgrading from a release that read the role only from the token:** until you assign
roles in Resotone, or set `RESONANS_ROLE_CLAIM_GRANTS=1`, every existing editor has no
role and gets `403`. Do one of the two before you upgrade; for the first, start with
[the first admin](#the-first-admin).

#### A second sign-in step for powerful roles

With `RESONANS_SECOND_STEP_REQUIRED=1`, an organisation's owners and admins and a project's
publishers, developers and admins must have used a second step in this sign-in: at your
provider, or a code from an app on their Resotone account. Until then everything under that
role is refused with `403` and the code `second_step_required`, and Studio shows the way. It
is off by default and does not cover API keys. What to set, what your provider must send and
how to turn it off again: [docs/second-sign-in-step.md](docs/second-sign-in-step.md).

### Organisations and projects

A **project** is what earlier releases called a tenant: one site's content, settings, API
keys and webhooks, isolated from every other project by row level security. Its id is the
tenant id, so the delivery API, API keys and the `X-Scope-OrgID` header are unchanged. An
**organisation** holds projects and people. A **person** is one identity (issuer and
`sub`) across all of them.

| In the organisation | Can |
| --- | --- |
| `member` | See the organisation, and the projects they hold a role in. |
| `admin` | + every project, as its admin; invite people, change members between member and admin, create projects. |
| `owner` | + make and remove owners, rename the address, delete the organisation, move projects. |

An organisation always keeps one active owner: demoting, disabling or removing the last
one is refused with `409`. Disabling someone in one organisation changes nothing in
another.

**Removing and leaving.** Anyone may leave an organisation or a project, and an admin
removes others. Removing somebody from an organisation takes away their role in each of
its projects and withdraws its open invitations to them. What they made stays: content,
versions, webhooks and API keys, which keep working until somebody revokes them.

**Deleting and moving.** An owner deletes a project, or an organisation without projects,
by typing its address. Owners can restore it until the [retention](#deleting-content)
removes it. An owner of two organisations moves a project between them: content, keys,
webhooks and ids stay the same, and the new organisation's owners and admins take over from
the old one's. An address already used in the new organisation stops the move until another
is chosen. Project members who join the new organisation with the move are plain members there,
and stay disabled if they were.

**A new project.** It takes a name and, if you like, the site's address, its languages and
another project to start from. The address becomes the first preview address, "Production", with
`/preview/{type}/{slug}?token={token}&locale={locale}` after it, or is kept as it is when it
has `{token}` in it. Started from another project, it gets a copy of that project's
components and of the lists they use, and no documents or files.

**Where a project opens.** In the editor, on its home page: the page chosen under Settings,
else the oldest page with the slug `home`, else the list of content. The choice is the
document, so a new slug does not lose it. While that page is in the bin the project opens as
if none was chosen, and on it again once it is restored. A window narrower than
768 px opens on the list of content, because the editor does not fit there yet.

**A page's address.** A page can be in a folder, and its address then starts with the
folder's. See [Folders and addresses](#folders-and-addresses).

**Renaming a global component.** The site finds a published one by its old name until it is
published again, and by the new name after that.

**Changing a field that has values.** A field can get another type, be translated or not, take
one value or several, and get a time or lose it, while documents use it. Values follow where they
can: text, textarea and rich text to each other, a number, a date or a choice to text, text that
reads as a number to a number, and so on. `GET /api/v1/field-types` has the whole table in
`convertsTo`; to a type that is not in it, every value is lost. To several, each value becomes a
list with it first; to one, the first stays. A field that is no longer translated keeps the value
in the main language, or the first language with one when that is empty. A day that gets a time
begins at 00:00 in the project's time zone, or in that of the person who saves when the project
has none.

At Save, Studio shows how many values fit, and which are removed and from where, live ones first.
Nothing changes until that is confirmed, and when a document was saved in the meantime it asks
again. Published content, drafts, planned publishes and the bin are then converted in one
transaction, and saves of documents wait for it. The site gets the new values at once, so change
its code at the same time; no webhook is sent for a change of the model. History keeps its versions
as they were, and restoring one converts it. Files stay in Media.
Through the API the save is refused with a `409` (`confirm_dropped`) that names the values and
gives a `confirm` value; send that as the field's `confirmDropped` to go on. A write of a document
that was checked against the field as it was is refused (`409`, `model_changed`).

**A Component field on documents that exist.** Each of them gets one component with its default
values, in the save that adds the field, also where it is live. Studio says first how many, and
warns when a required field in it has no default, because they cannot be published again until it
is filled in. A later change of a default does not touch documents that have the component. Through
the API: `409` (`confirm_filled`) and the field's `confirmFilled`. A component that would hold
itself, directly or through others, is left out. Fields of this kind from before are filled in the
next time their component is saved.

**A choice that documents use.** An option field stores the value of a choice and shows its name,
which can be written in each language and changed at any time. A site gets the value only. A value
that documents use can be removed, not changed: they keep it, live pages stay up, and none of them
can be published again until an editor picks another. Studio says how many there are first.
Through the API the save is refused with a `409` (`confirm_removed`) that counts them for each
field and gives a `confirm` value; send that as the field's `confirmRemoved` to go on.
`GET /api/v1/components/{id}/fields/{field}/choices` says which values are in use.

**The time zone of a project.** Set under Project settings > Project; empty from the start. Studio then
shows and reads every date with a time, and Publish later, on that clock and names it. Without one,
each person sees their own time zone, which is named too. Stored times are instants and never
change with it, and a planned page keeps its moment. The earliest and latest day of a date with a
time are days in the project's time zone, or in UTC when it has none.

**Which project a request is for.** In this order: an API key's own project; in
single-tenant mode, `RESONANS_TENANT_ID`; the `X-Resotone-Project` header; the token's
tenant claim. A header naming a project the person has no role in gets the same `404
unknown project` as a project that does not exist, and the provider's role claim only ever
counts for the token's own project, never for one the header names. The editor sends the
header when you pick a project under your account; it lists them from `GET /api/v1/me`.

**Who creates organisations.** `RESONANS_ORG_CREATION=open` (the default) lets any signed-in
person create one and become its owner. `operator` leaves it to the command line, and Studio
then offers no "New organisation" and tells a newcomer to ask the administrator:

```bash
docker compose run --rm api admin org-create --name "Agency" --slug agency --sub <owner-sub>
docker compose run --rm api admin project-create --org agency --name "Site" [--id <tenant-uuid>]
```

#### The first owner without mail

With neither mail nor single sign-on nobody can sign up, so the operator invites the first
owner:

1. Set `EDITOR_URL` to where Studio is, as browsers reach it. The link points there.
2. Create the organisation: `docker compose run --rm api admin org-create --name "Agency" --slug agency`
3. Make the link: `docker compose run --rm api admin invite --org agency --email <address> --role owner`
4. Send it to the person. They open it, choose a name and a password, and are signed in as
   the owner. From there they create projects and invite others in Studio, which shows them
   each invitation's link to pass on.

The link works once, for 14 days. If it is lost, run `invite` again with `--replace`: it
makes a new link, and the earlier one stops working. `--role` also takes `admin` and
`member`, and the command works the same with a mail server, but never sends a mail.

`invite` and `password-link` print their link in the terminal and nowhere else. Whoever
holds it can use it, so send it privately. Where Docker sends the output of containers to a
log service, use `docker compose exec api /app/resotone admin ...` in place of
`docker compose run --rm api admin ...`: that output stays in your terminal.

**How much can be created.** So that a loop or a hostile caller cannot fill the database, the
server stops at a number, answers `409` and names the limit. Set your own with these; lowering
one takes nothing away, it only refuses the next:

| Variable | Default | What it limits |
| --- | --- | --- |
| `RESONANS_MAX_ORGS_PER_PERSON` | 20 | Organisations one person can belong to |
| `RESONANS_MAX_PROJECTS_PER_ORG` | 200 | Projects in an organisation, the ones in the bin included |
| `RESONANS_MAX_INVITATIONS_PER_ORG` | 200 | Open invitations in an organisation |
| `RESONANS_MAX_KEYS_PER_PROJECT` | 100 | API keys in a project that are not revoked |

`project-create --id` adopts an existing tenant id, which is how content written before
this release, or a tenant id your provider already issues, becomes a project. An
organisation's id is never accepted as a project id. The other operator commands are
`invite` and `password-link` (see [the first owner without mail](#the-first-owner-without-mail)),
`access-compare` (see [Upgrading](#upgrading)), `org-rename`, `org-owner`, `org-deleted` (the
deleted organisations and when they were deleted), `org-restore`, `org-purge`,
`org-remove-member`, `project-move`
(`--dry-run`, `--add-missing-members`, `--slug`), `project-deleted` (the deleted
projects and when they were deleted, of one organisation with `--org`), `project-restore`,
`project-purge`, `person-remove-app` (for somebody who lost their app and their recovery
codes) and `person-erase`; `resotone help` lists their flags. `org-remove-member` and `person-erase`
refuse the last active owner of an organisation unless `--last-owner` is given; name a new
owner with `org-owner`. `project-move` prints who gains and who loses access and which
project members the target organisation lacks, and with `--dry-run` only that. It stops at an
address that is taken in the target; pass another in `--slug`. A rename, a restore or a move
that is run again changes nothing and succeeds.

The management routes (`/api/v1/me`, `/api/v1/organisations/...`, `/api/v1/projects/...`)
are for signed-in people only; an API key gets `403`. They are listed in
[docs/api/openapi.yaml](docs/api/openapi.yaml).

### Standalone: what Resotone asks of a provider

Verified against the code, not assumed:

- **Configured, not built in.** The issuer (`RESONANS_JWT_ISSUER`), the keys
  (`RESONANS_JWKS_URL`), the audience, and the names of the tenant and role claims are
  settings. Nothing in the server names a particular provider. The editor's own login
  discovers every endpoint from the issuer's discovery document.
- **JWT access tokens**, signed with RS256, ES256 or EdDSA, with the configured issuer
  (compared exactly, so a trailing slash matters) and audience. Opaque access tokens are
  refused; some providers need a resource indicator to issue a JWT (`OIDC_RESOURCE`).
- **A stable `sub`.** Together with the issuer it is the user's identity. If the
  provider changes someone's `sub`, they become a new user with no role.
- **Top-level claims only.** The tenant and role claims are read from the top level of
  the token, as a string (or, for the role, an array of strings). A claim nested in an
  object, such as Keycloak's `realm_access.roles`, is not read: use a mapper at the
  provider to put it at the top level, or assign roles in Resotone instead.
- **Name and email are optional.** They are read from the access token's `name` (or
  `preferred_username`) and `email` claims, and many providers put them only in the ID
  token. If absent the user is listed by `sub` alone. They never decide access, with one
  exception: a verified email can redeem an [invitation](#inviting-people).
- **With single sign-on, email is trusted from the provider, never verified here.** It
  stores an address only when the access token also says
  `email_verified` is true; without that claim no email is stored. A provider that has no
  email verification can be accommodated with `RESONANS_REQUIRE_EMAIL_VERIFIED=0`, and
  then the stored address is **unverified**: treat it as a label, not as proof that the
  person owns it. Roles are assigned by issuer and `sub`; the only way an address leads to a
  role is an invitation, and only when the provider verified it.
- **Identity comes only from the verified access token.** The user store is asked about
  the issuer, `sub`, name, email and tenant in the access token the API verified, and
  nothing else. Headers, parameters or a body naming someone else change nothing.
- **Untested at other providers.** CI logs in through Dex and the authors run
  BetterAuth; other providers follow the standard but are not part of CI.
- **Defaults carry one name:** the default role claim is `resonans_role`. It is a
  default, overridable with `RESONANS_ROLE_CLAIM`.

### Logging in and out

- **After login** the editor takes you back to the page you started from. Only a page
  of the editor itself counts: a login link that names any other address takes you to
  the editor's start page instead.
- **Logging out ends your session at the provider too**, when the provider advertises an
  `end_session_endpoint`. The editor's server tells the provider which login to end, so
  the next login asks for your credentials again instead of signing you straight back
  in. The editor ends its own session only once the provider confirms. If it does not,
  you stay logged in and the editor says so, rather than showing a logout that did not
  happen.
- **A provider without an `end_session_endpoint`** (Dex, which the quickstart uses, is
  one) ends only the editor's session. Your session at the provider lasts until the
  provider ends it.
- **The post-logout redirect URI must be exactly `<EDITOR_URL>/login`**, registered at the
  provider alongside the login redirect URI. Providers compare it character for
  character, so `<EDITOR_URL>/` or `<EDITOR_URL>/login/` is a different URI.

### Working in more than one tenant

In multi-tenant mode a token names one tenant, so a person who works in several logs in
once per tenant. The provider decides which tenant a login is for: one with
organizations typically lets the user pick an organization during login.

- **Switch project.** When the provider's discovery document lists `select_account` in
  `prompt_values_supported`, the editor shows **Switch project** under the account
  button to a person who has no project of their own in Resotone, because then only the
  token says which project it is for. Everybody else picks a project in the menu bar.
  It starts a new login with the standard `prompt=select_account`, and the provider asks
  again which account or organization the new token is for. The editor never chooses a
  tenant itself: the API serves the tenant in the new token.
- **A provider that does not advertise it** gets no switch: a prompt it does not support
  could fail the login. Logging out and in again then has the same effect, if the
  provider lets the user choose at login.
- **A refresh keeps the tenant** its grant was issued for, so a switch is always a new
  login.

Upgrading from before 3.2.2 to a provider with an `end_session_endpoint`: register the
post-logout redirect URI first. Until it is registered, a provider that checks it refuses
the logout, and editors stay logged in with a message saying so.

## Upgrading

> **Coming from a release before Resotone stored users?** Read step 6 first: without
> `resotone admin grant` or `RESONANS_ROLE_CLAIM_GRANTS=1`, every editor gets `403`.

1. **Take a [backup](#backups), of the database and of the files, immediately before you
   start.** Releases are not guaranteed to be reversible, and the backup is the only way back
   ([going back](#going-back)).
2. Read [CHANGELOG.md](CHANGELOG.md) for **every** version between yours and the target.
   Steps you must take are listed there under **ACTION REQUIRED**.
3. **Rehearse it on a copy.** Restore the backup into a scratch database and run the new
   version's `migrate` against that. For step 7 below, run the operator commands on the copy
   first as well. A server started on the copy sends the mails and webhooks that wait in it,
   so give it no mail server and no way out to the network.
4. Change `RESONANS_VERSION` to the new exact tag, then `docker compose pull` and
   `docker compose up -d --no-build` (or `git pull` and `up -d --build` when building from
   source). Database migrations run when the stack starts, in the `migrate` service.
5. **From a version that still used the roles `resonans_migrator` and `resonans_app`:** rename
   them once, as a superuser, before you start the new version. The schema, its tables and
   the default privileges follow the role, so nothing else changes:

   ```sql
   alter role resonans_migrator rename to resotone_migrator;
   alter role resonans_app rename to resotone_app;
   ```

   A rename clears a password that is stored as MD5, so set both passwords again with
   `alter role ... password '...'` if a login then fails. Point `DATABASE_URL` at the new
   names.
6. **ACTION REQUIRED when upgrading from a release before Resotone stored users.** Roles
   are now assigned inside Resotone, and the identity provider's role claim is ignored by
   default. Until you act, every editor, existing ones included, has no role and gets
   `403`. Before you start the new version do one of these:
   - run `docker compose run --rm api admin grant --sub <their-sub>` for your first admin
     ([the first admin](#the-first-admin)), who then assigns the others; or
   - set `RESONANS_ROLE_CLAIM_GRANTS=1` to keep taking roles from your provider's claim
     as before ([how the two combine](#the-providers-role-claim-is-optional)).
7. **Upgrading to organisations and projects.** Stop every server of the old version before
   you migrate; running both versions at once is not supported. `resotone migrate` turns
   every existing tenant into a project of one new organisation, `Default organisation`
   (address `default`), merges each person's per-tenant user records into one person, keeps
   every role exactly as it was, and folds open invitations to the same address into one.
   With exactly one tenant its active admins become the organisation's owners. **ACTION
   REQUIRED with more than one tenant:** nobody becomes owner, because nobody owned all
   tenants before; name one with
   `docker compose run --rm api admin org-owner --org default --sub <their-sub>`, and move
   projects into their own organisations with `admin org-create` and `admin project-move`.
   The project admins keep working in their projects meanwhile.

   Check who can do what with `docker compose run --rm api admin access-compare`, right after
   the upgrade and before anybody changes a role, on the copy and then on the real one. It
   reads only. It prints every role that is not what it was, and fails when there is one; and
   it lists, by itself, who administers a project through a role in the organisation. A role
   somebody changes afterwards is printed as a difference too.

   **ACTION REQUIRED for a script that sends a provider's token and no project.** The token's
   tenant claim still finds a project whose id it names. When your provider stops sending the
   claim, or the project you want is another one, send its id in the `X-Resotone-Project`
   header. API keys are not affected: a key belongs to its project.
8. **Exports and duplicates of projects** came with migration 0060, which adds one table and
   one column. With the `disk` storage each archive is kept beside the media files for seven
   days, and a project duplicated with its content stores its media twice, so leave
   [room for them](docs/project-export.md#for-the-operator). When several servers share the
   database, duplicate no project until all of them are upgraded: an older one does not know
   that a new project [is not ready](docs/project-duplicate.md#for-the-operator).
9. After migrating a database you manage yourself, run
   [deploy/assert-rls-coverage.sql](deploy/assert-rls-coverage.sql) again. It now also
   checks the organisation, project and person tables.
10. **ACTION REQUIRED when `RESONANS_DELIVERY_TOKEN` is set.** The delivery API accepts only
   the projects' own [read-only keys](#read-only-keys-for-the-delivery-api). In this order:
   1. Make a key for each project: **Project settings > API keys > New key**, or
      `POST /api/v1/api-keys`. An MCP server that used the token needs one too, as
      `RESOTONE_DELIVERY_TOKEN`.
   2. Give each site the key of its own project, in the `Authorization: Bearer` header where
      it sent the token. It can keep sending `X-Scope-OrgID` with its own project's id.
   3. Upgrade.
   4. Remove `RESONANS_DELIVERY_TOKEN`. While a server still has it, the server starts as
      usual and logs one warning, `config_setting_ignored`.

   Delivery keys exist since 3.31.0. From an older version, upgrade to the newest 3.x first.

**If a migration fails,** the server does not start and the log names the file. That file's
changes are rolled back and the ones before it stay. Correct the cause and start again: it
goes on from the file that failed.

### Going back

Going back to the earlier version means restoring the backup from step 1, the database and the
files. Do not only start the old version on the new database. A release from before
organisations does start there, and reads the users and roles it left behind, but it sees
nobody who was invited since, no role that was changed since and no organisation. After a
restore, everything written since the backup is gone.

## Reference

Behaviour worth knowing before you build on it.

### Tenant isolation

Every document carries a `tenant_id` and a `dataset` (default `production`). Three things
have to hold, and each is checked in a different place:

1. **The tenant comes from a verified token.** The middleware reads the `org` claim of a
   JWT it has verified against the issuer's JWKS. It is never read from a request body or
   header — those are attacker-controlled.
2. **Postgres enforces it.** Every content table has `enable row level security` *and*
   `force row level security`, with policies on an `app.tenant_id` GUC that the
   application sets per transaction. The policies read it as
   `current_setting('app.tenant_id', false)` — not optional — so a query with the GUC
   unset **raises an error** rather than returning an empty result. That is deliberate:
   an empty result is a plausible answer a caller might act on, and an error is not.

   Tables live in the `resonans_app` schema, not `public`. The role that connects needs
   `usage` on that schema and default privileges granted *in* it; granting on `public`
   instead produces a role that cannot read its own tables.

   `force` binds the table owner too — but read [deploy/initdb/](deploy/initdb/) for what
   that does and does not buy you, because a superuser owner bypasses RLS regardless.
3. **Every tenant table actually carries the policy.** The first two hold once and stay
   true; this one is re-decided by every migration, and a migration that forgets is
   *invisible* to the role model — the role stays correct while the data reads across
   tenants. Run [deploy/assert-rls-coverage.sql](deploy/assert-rls-coverage.sql) after
   migrating; it exits non-zero and names the offending tables, and it fails rather than
   passing if it finds no tenant table at all.
4. **The application connects as a role that cannot bypass it.** RLS is ignored by any
   role with `SUPERUSER` or `BYPASSRLS`, which is why the shipped compose file creates two
   roles: a migrator that owns the schema, and the role the server actually uses. See
   [deploy/initdb/](deploy/initdb/). Collapsing them into one is the mistake this design
   exists to prevent. **In production the server checks this itself:** at boot it reads
   its own role from `pg_roles` and refuses to start if that role is `SUPERUSER` or
   `BYPASSRLS`, naming the role — and refuses too if it cannot read it. Outside
   production it starts with a `db_role_bypasses_rls` warning, because a local database
   is usually a single owner role.

   **If you write your own provisioning instead of using that file, read its comment on
   `alter default privileges` first.** Those grants attach to the role that *runs* them, so
   a human executing the same statements as a superuser grants for objects the superuser
   creates — and the app role ends up with nothing once the migrator creates the tables.
   Name the creating role with `for role`. This has already cost one deployment plan.

### Personal data

What Resotone stores about the people who log in, so you can tell them and answer for it.
You run it, so you decide purpose, legal basis and retention; this is the factual list.

| Field | Where | Source | Why |
| --- | --- | --- | --- |
| `sub`, `issuer`, `display_name`, `email`, `last_login_at` | `people` | as for `users` below, once per person rather than per tenant; `email` also from the provider's user information, when an invitation is accepted with it | Identify the person across organisations and projects. Earlier releases kept this in `users`, which this release keeps, read-only, for one release. |
| `language` | `people` | the person, in Studio's user menu | The language Studio is shown in. |
| `role`, `status` | `org_members`, `project_members` | an owner or admin, `admin` commands, or an invitation | What the person may do in an organisation and in each project. |
| `email`, roles, `created_by`, `accepted_by`, dates | `org_invitations` | an organisation admin | An invitation to an address; kept after it closes, as the record of who let whom in. |
| `sub` and `issuer` | `users` | the access token | Identify the user. |
| `display_name` | `users` | token claim `name`, else `preferred_username` (may be empty) | Show who is who to admins. |
| `email` | `users` | token claim `email`, only with `email_verified` true unless `RESONANS_REQUIRE_EMAIL_VERIFIED=0` (optional) | Show who is who to admins. |
| `status`, `created_at`, `last_login_at` | `users` | Resotone | Disable a user; the first login; the latest login, rewritten at most every 15 minutes. |
| `role`, `assigned_at` | `user_roles` | an admin, `admin grant`, or an invitation | What the user may do. |
| `email`, `role`, `created_by`, `accepted_by`, dates | `invitations` | an admin | A role waiting for an address; kept after it is accepted or revoked, as the record of who let whom in. |
| `deleted_at` | `users` | Resotone | Marks an erased user. |
| `created_by` | `api_keys` | Resotone | The id of the administrator who created an API key. Kept when that user is erased: it is the user's id in Resotone, and names no one once the user's row is pseudonymised. |

| `email`, `password_hash` (argon2id), `confirmed_at`, dates | `accounts` | the person | A Resotone account: sign in, and the address its mails go to. |
| `email`, `token_hash` (SHA-256), purpose, dates | `auth_links` | Resotone | A mailed link to confirm an address, sign in, reset a password or change the address. |
| `token_hash` (SHA-256), method, dates | `auth_sessions` | Resotone | A signed-in session; ended at sign-out. |
| `secret` (encrypted with `RESONANS_APP_CODE_KEY`), the last code used, dates | `account_apps`, `account_app_setups` | the person | The app that gives sign-in codes, and one being set up. |
| `code_hash` (SHA-256), when used | `account_recovery_codes` | Resotone | Recovery codes. |
| `token_hash` (SHA-256), method, expiry | `auth_challenges` | Resotone | A sign-in that waits for a code. |
| `to_addr`, `subject`, `body`, dates | `mail_outbox` | Resotone | A mail to send. The body, which may hold a link, is cleared once the mail is sent or given up. |
| a SHA-256 of an address or source, counts | `auth_throttle` | Resotone | Rate limits. Holds no address in clear. |

The `users`, `user_roles` and `invitations` rows are what releases before organisations wrote.
Resotone writes nothing new there; erasing a person clears them there too.

There are no passwords in clear and no provider tokens in these tables. `api_keys` holds a SHA-256 of each
API key's secret, never the key, and of a delivery key also its last four characters. A key's `name` is free text an administrator chose. Beyond
them:

- **Content carries no names.** Versions, comments and webhook events record the editor's
  id (or, for a request with no person behind it, the token's subject), never a name or
  an address; documents and assets record no user. A mention in a comment is stored as the
  person's id, and the name is looked up when it is read, for members only.
- **Traces.** With an OTLP endpoint set, the token's `sub` goes on each request's trace span
  as `enduser.id`, with the tenant id. It is sent to the collector you configure. Email
  addresses, tokens, cookies, query strings and client addresses are removed first
  ([Observability](#observability-opentelemetry)).
- **Logs.** Login refusals and admin actions are logged with the user's *id* and tenant,
  not their name, email or `sub`.
- **The editor's cookie** is sealed and holds the provider's tokens for that browser
  session ([login and roles](#login-and-roles)); it is not a copy of the user table.
- **Your provider** holds the account itself. Erasing a user here does not touch it.

**Disable, or erase.** *Disable* blocks a member in an organisation and its projects
and keeps the record, so a person who is away can come back with the same role. *Erase*
(`DELETE /api/v1/organisations/{orgId}/members/{personId}?erase=true`, or
`resotone admin person-erase`) removes the person from the organisation and its projects.
Once they belong to no organisation, their personal data is erased everywhere, in the same
transaction:

| Table | What erase does |
| --- | --- |
| `people` | The row stays, so content, versions, comments, webhook events, API keys and invitations that hold the person's id keep resolving. Name, address, language and last sign-in are cleared; issuer and `sub` are replaced, so nobody can sign in as this person again. |
| `accounts` | Deleted: the address and the password hash. |
| `auth_links` | Deleted: every link mailed to the person, and the addresses they went to. |
| `auth_sessions` | Deleted: every session ends. |
| `account_apps`, `account_app_setups`, `account_recovery_codes`, `auth_challenges` | Deleted: the app, the recovery codes and every half-finished sign-in. |
| `mail_outbox` | Every mail to any of the person's addresses is deleted, sent or not. |
| `org_invitations` | Invitations sent to one of the person's addresses, or accepted by them, keep their row and dates; the address is replaced with `erased-<id>@erased.invalid`, and an open one is revoked. |
| `users`, `user_roles` | The per-project user rows of earlier releases that became this person, carry their identity or an address of theirs: name, address and last login are cleared, issuer and `sub` replaced, roles deleted. |
| `invitations` | As `org_invitations`, for the per-project invitations of earlier releases. |
| `getting_started_dismissed` | Deleted: which guides the person dismissed. |
| `org_members`, `project_members` | Already deleted by the removal. |

Every organisation and project is visited, deleted ones included. What erase leaves: the
person's id where content and records point at it (it names no one once the `people` row
is erased); text the person wrote into content, comments or names of keys and webhooks,
which belongs to the project; `auth_throttle`, which holds only hashes; and backups you
have already taken. *Erase* on a project's route (`DELETE /api/v1/users/{id}`) only
removes the person's role in that project.

**Export.** `GET /api/v1/users/{id}/export` returns everything Resotone holds about one
user (the record above and their role) as a JSON file.

**Retention.** A user record stays until an admin erases it, and last-login times are kept while
the record is. Set your own policy and use erase to carry it out. An entry of
[Activity](#activity) holds the id of the person who made the change, never a name or an email,
and is removed after `RESONANS_ACTIVITY_RETENTION_DAYS`.

### Content model

Content types are declarative, in `internal/schema/schemas/` — YAML, versioned in git.
Document types live in `types/*.yaml`, and they share one block library (`blocks.yaml`).
Each type's `body` field names an `allow` list, so a marketing page and a lesson draw
their blocks from the same library without offering each other's.

A document body is JSONB, validated against its schema on write: required fields, unknown
fields, the block allowlist, per-field shape, nested blocks and arrays. `title`, `slug`
and `status` are columns, not body fields.

**Singleton types.** `singleton: true` at the top of a type's YAML means the type has exactly one
document per tenant (site settings, an about page). Its slug is fixed: the type name lower-cased,
other characters turned into single hyphens (`siteSettings` → `sitesettings`), and served as `slug`
in `GET /api/v1/schema`. Creating it needs no slug or title; another slug is a 400, a second
document is a 409, and a document of another type cannot be changed into a singleton type. Read
it without an id or slug: `GET /delivery/v1/singleton/{type}` (published, same envelope and ETag
as `/delivery/v1/{type}/{slug}`) and `GET /api/v1/singleton/{type}` (editor, draft or published).
Both are 404 for a type that is not a singleton. `singleton` is a reserved type name. Studio opens
the document directly instead of a list.

**Global components.** A component of the kind Global has one document per project, edited in
Studio under *Global settings*: the general settings, the SEO defaults and the navigations. A site
reads each by its exact name with the same singleton call. A navigation called `Header`:

```bash
curl -H "Authorization: Bearer $DELIVERY_KEY" "$RESOTONE_URL/delivery/v1/singleton/Header"
```

```json
{
  "type": "Header",
  "data": {
    "items": [
      { "label": "Releases", "kind": "page", "page": { "id": "0b0e…", "type": "page", "slug": "releases" } },
      { "label": "Shop", "kind": "url", "url": "https://example.com/shop", "newTab": true }
    ]
  }
}
```

The envelope is shortened here. A page has the slug it has now, not the one from when the menu was
saved. An item whose page is not published, or is in the bin, is left out, and comes back with the
page. `newTab` is there only when it is true. An unknown name is a 404, and so is a navigation that
was never published or is removed; a renamed one answers to its new name from the next publish.

Field types: `string · text · richtext · number · boolean · date · datetime · url · enum ·
asset · link · reference · blocks · array`.

- `richtext` — [Portable Text](docs/api/rich-text.md), an array of blocks; one per language when `i18n`.
  A string is a 422. Until 5.0 it was HTML: [upgrading](docs/api/upgrade-5.0.md).
- `date` — a calendar date `YYYY-MM-DD` (`2026-01-31`); impossible dates such as `2026-02-30` are rejected.
- `datetime` — an RFC 3339 string, e.g. `2026-01-31T09:30:00Z` or `2026-01-31T10:30:00+01:00`.
- `url` — an absolute URL with no credentials, no whitespace or control characters, at most 2048
  bytes. It is validated, never fetched. By default `http` and `https` are accepted. Optional:
  `schemes: [https, mailto]` (any of `http`, `https`, `mailto`; `mailto` takes one plain address) and
  `hosts: [example.com, "*.example.com"]` (exact host, or a wildcard that needs at least one label
  and a dot boundary: `*.bandcamp.com` matches `a.bandcamp.com`, not `evilbandcamp.com` or
  `bandcamp.com`; for `mailto` the host is the address domain). Matching is case-insensitive.
- `enum` — one of the strings listed under `options` in the type YAML (required, distinct,
  non-empty): `{ name: kind, type: enum, options: [album, single, ep] }`.
- `string` options: `pattern` (an RE2 regular expression, matched against the whole value; checked
  when the schema loads) and `format: email` (at most 254 bytes, one `@`, a printable-ASCII local
  part without whitespace or `<>()[]\,;:"`, a domain of two or more letters-digits-hyphen labels;
  no quoted or internationalised addresses, and the domain is not looked up). Neither applies to
  `i18n` fields.

- `array` — a list. With `of:` (sub-fields) each element is an object; with `items: string` each
  element is a string (`{ name: tags, type: array, items: string }`). Add `options: [a, b]` to limit
  the items to those values with no repeats; Studio then shows a multi-select. Arrays nest: an
  object array may contain string arrays (`timeline[].tech[]`). For several files use an `asset`
  field with `multiple`; each is delivered with the alt text written on the file. `minItems` and
  `maxItems` on such a field say how many files it takes: a draft is saved whatever the number,
  and publishing waits until it fits.
  Errors name the element, e.g. `project.timeline[0].tech[1]`.

- **`_key` on array items.** Every object item of an object array, at any depth (also inside block
  fields), gets a server-generated `_key` (12 hex characters) when it is saved without one. A `_key`
  the client sends back is kept, so reordering or editing an item does not change it. Keys must be
  1-64 characters of `A-Z a-z 0-9 _ -` and unique within their own array (the same key may appear in
  two different arrays); a bad or repeated key is a 400. Delivery returns `_key` on each item.
  Documents stored before this keep validating without keys and receive them the next time they
  are saved; nothing rewrites stored documents on its own. String arrays have no keys.
- **`_key` on components.** The server gives the components in a `blocks` or `component` field no key.
  Studio does: it writes a `_key` on each one when it saves a document, and a copy of a component gets
  new keys at every depth. A component written through the API may carry its own.
- `link` — `{kind, target, newTab}` to a page, a web address, an email address or a file. `reference` —
  the id of another document. Delivery adds where a link leads (`href`, or `page: {id, type, slug}`) and
  gives a reference as `{ref: {id, type, slug}}`. One to a document that is not published is left
  out. See [Links and references](docs/api/links-and-references.md).
- A `reference` or `link` inside an array item is validated and delivered like a top-level one, and an
  `asset` is resolved the same way.
- `mediaEmbed` — a player from Bandcamp, YouTube, Vimeo, SoundCloud, Tidal or Qobuz. Write a pasted
  URL or an `<iframe>` embed snippet (or send the stored object back); it is stored and delivered as
  `{provider, id, url, options}`. See [Media embeds](#media-embeds). Also available as the
  `media_embed` block (`embed` + optional `title`) in `post`, `page` and `lesson` bodies.
- `asset` — an asset id. Alt text is written once, on the file, in each language of the project;
  delivery returns the resolved asset `{url, width, height, sizeBytes}` plus `id`, `alt` in the
  request's locale and, for an image, `decorative`. A value with its own alt text, `{ "asset":
  "<id>", "alt": "…" }`, is still accepted (`alt` is a string, or a locale-keyed object such as
  `{"da": "…", "en": "…"}`, at most 1000 bytes each) and wins over the file's. When Resotone serves
  the asset bytes itself (disk or in-memory backend) an image it can resize also gets `srcset:
  {avif, webp}`, ready `srcset` values for a `<picture>` element (see
  [docs/images.md](docs/images.md)) (a translated alt is resolved to the request's locale, with the
  usual fallback). `id` is also added to the asset of an image block. An asset that does not resolve
  is passed through as stored.

`GET /api/v1/schema` serves the registry so an editor can generate its own forms and
list of components from it. A field's `default` is in the form it is filled in with. A new document
gets the defaults of the fields its body leaves out, in the components inside it too; a client that
adds a component to a document later fills them in itself, since a save never does.

### Lists and tags

**Lists** are choices that several fields share: a value, which documents store and sites read, and
a name for each language of the project, which editors see. An administrator manages them in Studio
under **Lists**; every member can read and export them. A list has at most 5,000 values.

- *Deleting a value* that documents use is possible after a question that says how many, and how many
  are live. They keep the value and stay up, and cannot be published again until another is chosen.
  A list cannot be deleted while a field uses it.
- *Renaming a list* takes the fields that use it along. No document changes, but the schema that a
  site reads has the new name.
- *CSV*: the first column is `value`, then one per language (`value,da,en`), UTF-8, with commas or
  semicolons. Studio shows what a file does before anything is stored. New values are added and
  names updated, an empty cell keeps the name, and nothing is deleted. One bad row stops the file.

**Tags** sort documents and files. They count at once, also on a published document, and a site
[asks for them](docs/api/delivery-query.md#tags) with `?tag=`. Renaming or deleting a tag changes
every document at once and [sends no webhook](docs/webhooks.md#events).

### Media embeds

A `mediaEmbed` value is recognised from the pasted text alone. **The URL is never fetched.** Rules
for every provider: `https` only; no credentials, no port, no whitespace or control characters; the
host must equal one of the hosts below exactly (no suffix matching, so `youtube.com.evil.example`
matches nothing); the id must have the provider's shape. From an `<iframe>` snippet only the first
iframe's `src` is read, and it goes through the same rules; no HTML is stored. On every save the
object is rebuilt from `url`, so `provider`, `id` and `options` cannot be set by hand. Anything
else, including Spotify and Apple Music, is a 400. Input is at most 4096 bytes.

| Provider | Accepted hosts | Accepted forms | `id` | `options` | Canonical `url` |
| --- | --- | --- | --- | --- | --- |
| `bandcamp` | `bandcamp.com` | `/EmbeddedPlayer/album=N/…`, `/EmbeddedPlayer/track=N/…` (the `src` of the embed code) | digits; the album when both are given | `type` `album`\|`track`; `track` (featured track of an album player); `size` `large`\|`small`; `bgcol`, `linkcol` (6 hex); `tracklist` `true`\|`false`; `artwork` `small`\|`big`\|`none`. Other parameters are dropped | `https://bandcamp.com/EmbeddedPlayer/album=N/…` |
| `youtube` | `www.youtube.com`, `youtube.com`, `m.youtube.com`, `music.youtube.com`, `youtu.be`, `www.youtube-nocookie.com` | `/watch?v=ID`, `youtu.be/ID`, `/embed/ID`, `/shorts/ID`, `/live/ID` | 11 characters `A-Z a-z 0-9 _ -` | `start` (whole seconds, from `t=` or `start=`) | `https://www.youtube.com/watch?v=ID[&t=N]` |
| `vimeo` | `vimeo.com`, `www.vimeo.com`, `player.vimeo.com` | `/ID`, `/ID/HASH`, `player.vimeo.com/video/ID[?h=HASH]` | digits | `hash` (unlisted videos) | `https://vimeo.com/ID[/HASH]` |
| `soundcloud` | `soundcloud.com`, `www.soundcloud.com`, `m.soundcloud.com` | `/USER/TRACK`, `/USER/sets/SET` | the canonical URL (SoundCloud URLs carry no stable id) | `type` `track`\|`playlist` | `https://soundcloud.com/USER/TRACK` |
| `tidal` | `tidal.com`, `www.tidal.com`, `listen.tidal.com`, `embed.tidal.com` | `[/browse]/{track,album,playlist,video}/ID`; on `embed.tidal.com` `/{tracks,albums,playlists,videos}/ID` | digits; a UUID for a playlist | `type` | `https://tidal.com/browse/TYPE/ID` |
| `qobuz` | `open.qobuz.com`, `play.qobuz.com`, `widget.qobuz.com`, `www.qobuz.com` | `/{album,track,playlist}/ID`; on `www.qobuz.com` `/LOCALE/album/SLUG/ID` | album: lower-case letters and digits; track, playlist: digits | `type` | `https://open.qobuz.com/TYPE/ID` |

Not accepted, on purpose: a Bandcamp page URL (`artist.bandcamp.com/album/…` has no embed id, and
the page is not fetched; the error says to paste the embed code; use a `url` field for a buy link);
a bare YouTube id without a URL; YouTube playlists and channels; SoundCloud short links
(`on.soundcloud.com`), widget and API URLs, and private-share links; artist pages on any provider.
The accepted and rejected forms are the tables in `internal/mediaembed/mediaembed_test.go`.

### HTTP surfaces

**Editor API** — `/api/v1`, tenant from the verified token.

| Method | Route |
| --- | --- |
| `GET` | `/api/v1/schema` · `/api/v1/schema/{type}` |
| `GET` `PUT` | `/api/v1/settings` · `/api/v1/settings/preview-addresses` · `/api/v1/settings/preview` · `/api/v1/settings/home` · `/api/v1/settings/languages` · `/api/v1/settings/documents` · `/api/v1/settings/media` · `/api/v1/settings/locales` · `/api/v1/settings/time-zone` |
| `GET` | `/api/v1/documents?type=&status=&deleted=` · `/api/v1/documents/{id}` |
| `GET` | `/api/v1/content/{type}/{slug}` (the slug may have `/` in it) |
| `GET` `POST` | `/api/v1/document-folders` |
| `PATCH` `DELETE` | `/api/v1/document-folders/{id}` |
| `GET` `POST` | `/api/v1/lists` · `/api/v1/tags` |
| `PATCH` `DELETE` | `/api/v1/lists/{list}` · `/api/v1/tags/{tag}` |
| `GET` `POST` | `/api/v1/lists/{list}/entries` |
| `PATCH` `DELETE` | `/api/v1/lists/{list}/entries/{value}` |
| `POST` `GET` | `/api/v1/lists/{list}/import` · `GET /api/v1/lists/{list}/export` |
| `POST` `PUT` | `/api/v1/documents` · `/api/v1/documents/{id}` |
| `PATCH` | `/api/v1/documents/{id}` |
| `GET` `POST` `DELETE` | `/api/v1/api-keys` · `/api/v1/api-keys` · `/api/v1/api-keys/{id}` |
| `GET` `POST` `DELETE` | `/api/v1/invitations` · `/api/v1/invitations` · `/api/v1/invitations/{id}` |
| `POST` | `/api/v1/documents/{id}/publish` |
| `POST` | `/api/v1/documents/{id}/unpublish` |
| `DELETE` `POST` | `/api/v1/documents/{id}` · `/api/v1/documents/{id}/restore` |
| `GET` | `/api/v1/documents/{id}/versions` · `/api/v1/documents/{id}/versions/{version}` |
| `POST` | `/api/v1/documents/{id}/rollback/{version}` |
| `POST` `GET` | `/api/v1/assets?deleted=` · `GET /api/v1/assets/{id}` |
| `DELETE` `POST` | `/api/v1/assets/{id}` · `/api/v1/assets/{id}/restore` |
| `GET` | `/api/v1/video/embed?id=` · `/api/v1/video/resolve?id=` |
| `GET` `PATCH` | `/api/v1/getting-started` · `PUT /api/v1/getting-started/dismissed` · `GET /api/v1/example-page` |
| `POST` | `/api/v1/problems` |
| `POST` | `/api/v1/preview-token` · `/api/v1/preview/envelope` |
| `GET` `POST` | `/api/v1/webhooks` |
| `GET` `PUT` `DELETE` | `/api/v1/webhooks/{id}` |
| `GET` | `/api/v1/webhooks/{id}/deliveries?limit=` |
| `POST` | `/api/v1/webhooks/{id}/run` · `/api/v1/webhooks/{id}/retry` · `/api/v1/webhooks/{id}/test` · `/api/v1/webhooks/{id}/secret` |
| `GET` | `/api/v1/webhook-status` · `/api/v1/site-builds` |
| `GET` `POST` | `/api/v1/exports` · `GET /api/v1/exports/{id}/download` |
| `GET` `POST` | `/api/v1/projects/{projectId}/duplicates` ([Duplicate a project](docs/project-duplicate.md)) |

#### Webhook targets

Everything about webhooks in one place, with worked examples for a Vercel deploy hook and a
GitHub `repository_dispatch`: [docs/webhooks.md](docs/webhooks.md). The short version follows.

A webhook target is an address a tenant wants a request sent to when its content changes.
The routes are for Developers and Admins, reads included, because a deploy hook's address often
carries its token. A Publisher can [start a build](docs/webhooks.md#sending-a-call-by-hand), and sees no
address.

```json
{
  "name": "Site rebuild",
  "url": "https://hooks.example.org/build",
  "enabled": true,
  "events": ["published", "unpublished", "deleted"],
  "contentTypes": ["post"],
  "bodyMode": "json",
  "secret": "at least 16 characters",
  "headerName": "Authorization",
  "headerValue": "Bearer ..."
}
```

- `url`: absolute `https`, with a host, without credentials and without a fragment, and not
  an address the server may not send to ([Where a webhook may be sent](#where-a-webhook-may-be-sent)).
- `events`: at least one of the three. `contentTypes`: empty or left out means every type.
- `bodyMode`: `empty` is a build hook, a plain POST that gets one call for all that changed within
  a minute; `json` is signed JSON, one call for each change; `github_dispatch` is for GitHub's
  `repository_dispatch` endpoint.
- `secret` (for signing) and `headerValue` (one extra request header, for hooks that want a
  token) are **write-only**. They are encrypted before they are stored (AES-256-GCM, key from
  `RESONANS_WEBHOOK_KEY`) and no response returns them: a target shows `hasSecret`,
  `secretHint` and `headerHint`, which are the last four characters, or nothing for a value
  shorter than 16. A new `json` target without a `secret` gets one that Resotone makes: it is in the
  answer to that request, and to `POST /api/v1/webhooks/{id}/secret`, which makes a new one, and in
  no other.
- On `PUT`, every field is replaced by the body, except that a `secret` or `headerValue` left
  out stays as stored. `"secret": ""` removes the secret; an empty `headerName` removes the
  header. Renaming the header needs its value again, and so does another host in the `url`.
- Without `RESONANS_WEBHOOK_KEY` a target with a `secret` or `headerValue`, and so every new `json`
  target, is a 409; the others work. The key must be at least 32 characters, and a shorter one stops the boot.
  With a different key the stored values cannot be read and have to be entered again.
- A tenant can have 20 targets. Header names the sender sets itself (`Host`, `Content-Type`,
  `Idempotency-Key`, `X-Resotone-*` and the like) are refused.

The Studio has the same under Project settings > Webhooks, with each target's last call, its log, and
**Run now**, **Retry** and **Send a test**
([Sending a call by hand](docs/webhooks.md#sending-a-call-by-hand)).

**Events.** An event is a change to what the delivery API serves, except `draft_saved`, which a
target gets only when it asks for it.

| Event | When |
| --- | --- |
| `published` | A document is published; a published document is edited (`PUT`, `PATCH`: the edit is live at once). |
| `unpublished` | A published document goes back to a draft (rollback). |
| `deleted` | A published document is put in the bin. |
| `draft_saved` | A draft is saved. Sent after 10 seconds, and not when the document is published in that time. |

The event is written in the same database transaction as the change, with one pending
delivery per target that asked for it, so neither exists without the other.

**Request.** `POST` to the target's `url`. With `bodyMode: "json"` the body is:

```json
{
  "id": "4b8f6c1e-...",
  "type": "published",
  "tenant": "11111111-...",
  "contentType": "post",
  "documentId": "0d9c2a7b-...",
  "slug": "hello",
  "locales": ["da", "en"],
  "version": 7,
  "editor": "5f0e...",
  "occurredAt": "2026-01-02T03:04:05Z",
  "status": "published"
}
```

It says what changed and holds none of the content: read the document through the API.
`locales` are the languages the document has text in, `version` is the document's version
after the change, `status` is what the document then is, and `editor` is the user's id in Resotone (the token subject where there is
no user record), never a name or an email. With `bodyMode: "empty"` the body is empty and the
headers still say everything below. With `bodyMode: "github_dispatch"` the payload is wrapped
as `{"event_type": "resotone_<type>", "client_payload": {...}}`.

| Header | Value |
| --- | --- |
| `X-Resotone-Event` | The event type. |
| `X-Resotone-Event-Id` | The event's id: the same for every target. |
| `X-Resotone-Delivery`, `Idempotency-Key` | The delivery's id: the same for every attempt of this event to this target. |
| `X-Resotone-Timestamp` | Unix seconds when this attempt was sent. |
| `X-Resotone-Signature` | Only for a target with a `secret`: `v1=` + hex of HMAC-SHA256, keyed with the secret, over the timestamp, a `.`, and the exact body bytes (nothing after the `.` for an empty body). |

To verify: recompute the signature from the timestamp header and the raw body, compare in
constant time, and refuse a timestamp more than a few minutes from now. `webhooks.Verify` in
`internal/webhooks/send.go` is that check.

**Delivery** is at least once, never exactly once: use the idempotency key. A 2xx answer is a
success; anything else, a redirect included (none is followed), is retried after 15 s, 30 s,
1, 2, 4, 8 and 15 minutes (each give or take a fifth), 8 attempts in all, then the delivery is
`failed`. A request times out after 10 seconds, the response body is discarded, and at most 4
requests are in flight at once. There is no ordering between deliveries. A target disabled
after an event is not sent to. `GET /api/v1/webhooks/{id}/deliveries` is the log: state,
attempts, last status code, last error, timestamps. It never holds the target's address or a
body, and rows are kept for 30 days.

##### Where a webhook may be sent

A target is written by a project's Developer or Admin, who is not the operator of the network the
server runs in. So the server sends a webhook to a public address over https and to nothing
else: not to itself, its database, a neighbour on a private network, or a cloud metadata
endpoint.

| Rule | What is refused |
| --- | --- |
| Scheme | Anything but `https`. |
| Credentials | A URL with `user:password@`. Use the extra header for a token. |
| Address | Loopback (`127.0.0.0/8`, `::1`), private (`10/8`, `172.16/12`, `192.168/16`, `fc00::/7`), link-local (`169.254.0.0/16`, which holds the cloud metadata endpoints, and `fe80::/10`), carrier-grade NAT (`100.64.0.0/10`), multicast, unspecified, reserved, documentation and benchmarking ranges, and any IPv6 address outside `2000::/3`. An IPv4 address inside an IPv6 one (`::ffff:a.b.c.d`, NAT64 `64:ff9b::/96`, 6to4 `2002::/16`) is judged by the IPv4 address. |
| Redirects | None is followed. A `3xx` answer is a failed attempt, so a public target cannot forward the request inward. |
| Proxy | None is used, whatever `HTTPS_PROXY` says: through a proxy the address rule would judge the proxy. |
| Response | Headers above 16 KiB fail the attempt; the body is read up to 64 KiB and discarded. |

The address rule is applied **to the address the connection actually goes to, at the moment it
connects**, for every attempt. The host name is not resolved once and trusted afterwards, so a
name that answers a public address to a check and a private one to the connection gains
nothing. A URL whose host is written as an address is also refused when the target is saved,
with a 400 that says why. A refused attempt is in the delivery log as
`address not allowed: <rule>`, and is retried like any other failure.

There is no allow-list of hosts and no restriction on the port.

For local development only, `RESONANS_WEBHOOK_ALLOW_PRIVATE=1` admits every address and plain
`http`, so a hook can reach a receiver on your own machine. It is off unless set to exactly
`1`, every boot logs a warning while it is on, and **the server refuses to start with it in
production**.

#### Changing part of a document

`PUT` replaces the whole body. `PATCH /api/v1/documents/{id}` changes part of it: a list of
operations, applied in order, and written only if all of them apply and the result is a valid
document (the same validation and sanitising as a `PUT`).

```json
{
  "ifVersion": 7,
  "title": "New title",
  "ops": [
    { "op": "set",    "path": "order", "value": 3 },
    { "op": "set",    "path": "headline.en", "value": "First" },
    { "op": "unset",  "path": "summary" },
    { "op": "insert", "path": "links", "value": { "label": "Docs" }, "after": "a1b2c3d4e5f6" },
    { "op": "set",    "path": "links[a1b2c3d4e5f6].label", "value": "Home" },
    { "op": "remove", "path": "links[0f9e8d7c6b5a]" },
    { "op": "insert", "path": "tags", "value": "go" },
    { "op": "remove", "path": "tags", "value": "old" }
  ]
}
```

| Operation | What it does |
| --- | --- |
| `set` `path` `value` | Sets a field, or a key inside it (`headline.en` sets one locale and leaves the others). On `field[key]` it replaces that item, which keeps its `_key`. |
| `unset` `path` | Removes a field or a key inside it. Removing what is not there is not an error. |
| `insert` `path` `value` | Adds an item to a list: at the end, or with `"position": "start"`, or `"before"` / `"after"` the `_key` of another item. A new object item gets its `_key` from the server unless the value carries one. |
| `remove` `path[key]` | Removes the item of a list of objects that has this `_key`. |
| `remove` `path` `value` | Removes every element equal to `value` from a list of strings. |

A path is field names joined by `.`; `name[key]` selects the item of a list whose `_key` is
`key`, and a path may continue into it (`timeline[k1].tech`). A path that names an item that
does not exist is a `400`, as is an operation that does not fit (inserting into a field that
is not a list, replacing an item with a string). A patch holds at most 50 operations, and
`title` alone is a valid patch.

**Two writers.** A patch is applied to the document as it is when the patch arrives, and is
written only if the document has not changed in between; if it has, the patch is applied
again to the newer document, so two patches to different fields both land. Send `ifVersion`
(the `version` you read) to refuse the patch instead when anything has changed since: the
answer is then `409` and nothing is written. `PUT` takes the same `ifVersion`.

The answer is the document after the change.

**A published document.** A `PATCH` or `PUT` to it is live at once, so it needs the
`publisher` role; an editor gets `403` and saves a draft instead (`PUT …/draft`). The edit
passes the same rules as publishing: one that breaks a rule is a `422` with code
`rule_broken` and the list of problems, and nothing is written. It is recorded in the
document's history as a publication.

**Delivery API** — `/delivery/v1`, read-only, for your own server-side front-ends. The
caller authenticates with a [read-only key](#read-only-keys-for-the-delivery-api) of its
project. It serves published content; a preview key also gets a draft with `?draft=true`. Never call this from a browser.

| Method | Route |
| --- | --- |
| `GET` | `/delivery/v1/schema` |
| `GET` | `/delivery/v1/{type}` · `/delivery/v1/{type}/{slug}` |
| `GET` | `/delivery/v1/by-id/{type}/{id}` |
| `GET` | `/delivery/v1/preview/{type}/{slug}` |

A slug may have `/` in it, for a page in a [folder](#folders-and-addresses). Write it plainly or as `%2F`.

A document says in `status` and `updatedAt` what the answer holds and when that was last changed:
`published` for published content, and for a preview key that asks for a draft also `changed` (a
published page with a newer draft) or `draft`. The schema lists the project's components, its
`languages` and the `defaultLocale`; its `version` changes with the components, not with the
languages.

The list takes `filter`, `sort`, `offset` and `total` next to `limit` and `cursor`, for example
`/delivery/v1/post?filter=category.slug == "news"&sort=-publishedAt&limit=20&total=true`
(URL-encoded). `fields=title,excerpt` on the list or on a single document returns only those
fields, and makes a list item carry the document's body instead of a summary.
`expand=category` adds the referenced document next to a reference, up to four references
deep. Syntax, rules and examples: [docs/api/delivery-query.md](docs/api/delivery-query.md).

**API reference** — `/docs/v1/` renders the OpenAPI document, which is served at
`/docs/v1/openapi.yaml` and kept in [docs/api/openapi.yaml](docs/api/openapi.yaml). It lists
every route above. The delivery API's responses carry schemas, and a test checks the
handlers' responses against them; the editor API's response bodies are not described yet.

**Unauthenticated** — `/healthz`, `/readyz`, the API reference under `/docs/v1/`, the
visual-editing script at `/bridge/v2/resotone-bridge.js` (how a site uses it:
[with the client](docs/client.md#the-preview-page), [in Nuxt](docs/nuxt.md#the-preview-page), or
[by itself](examples/visual-editing/README.md); v1 is still served to sites
that use it), and `/_assets/{key}` when
Resotone serves asset bytes itself.

### Folders and addresses

A project's pages can be in folders, up to three deep. A folder has a name and an address
made from it, and the `slug` of a page in it is the whole address: `releases/midnat-havn`.

- **The address follows the folder.** Moving a page, or renaming a folder, changes the
  address in the page's draft. Visitors keep the old one until the page is published.
- **Old addresses redirect.** When a publish changes a live address, `GET
  /delivery/v1/{type}/{old slug}` answers `307` with the page's newest address, with the
  cache rules of any other answer. A page that has the old address now is served instead,
  and a page that is not published any more is a `404`.
- **Through the API**, send the whole address as `slug`, or `folderId` with only the last
  part. A slug whose folder does not exist is a `422` (`no_folder`): no folder is made for you.
- **Only an empty folder can be deleted.** Pages in the bin do not count; they come back
  without a folder.
- An Editor makes, renames and deletes folders and moves pages, also published ones.

**What your site must do.** Its route for a page must take several parts: `[...slug]` in
Nuxt and Next.js, not `[slug]`. A client that follows redirects, as `fetch` does, gets the page
from its old address, with its new `slug`. Send the visitor on when the two differ, with a
permanent redirect and `Cache-Control: no-cache`, as the page can move back:

```js
const res = await fetch(`${RESOTONE_URL}/delivery/v1/page/${slug}`, {
  headers: { Authorization: `Bearer ${key}` },
})
if (res.status === 404) return notFound()
const page = await res.json()
if (page.slug !== slug) return redirect(301, `/${encodeURI(page.slug)}`, { 'Cache-Control': 'no-cache' })
```

[`@resotone/client`](docs/client.md) does this reading for you, and keeps `page.slug` for the
redirect. In a Nuxt site [`@resotone/nuxt`](docs/nuxt.md) redirects by itself.

A site that is built from [webhooks](docs/webhooks.md) reads `previousSlug` there and
refreshes both addresses.

### Deleting content

`DELETE` moves a document or an asset to a bin: it disappears from every read path, and
`?deleted=only` lists what is in there. `POST …/restore` brings it back. Deleting twice,
or restoring something that is already live, is a `409` rather than a quiet no-op — so a
double click cannot overwrite the original deletion time.

A deleted item answers `409`, not `404`. "In the bin" and "never existed" are different
answers, and an editor who gets a 404 goes looking for something that is one click from
returning. Across tenants it *is* a `404`, because a 409 would confirm that the id exists.

**Documents:** a restored document is always a draft. A document that was published is not
live again until someone publishes it: its unpublished changes become its content, a
planned publish is dropped, and its history is kept.

The slug is freed while a document sits in the bin, because a full unique
index would let a deleted page hold its own address hostage forever. The cost is named:
restoring into a slug someone has since taken fails with a conflict rather than silently
renaming anything. The `409` (`slug_taken`) says who has the slug and gives a `free` one;
`POST …/restore` with `{"slug": "…"}` brings the document back with that. An Editor may
restore, since nothing goes live by it.

`DELETE /api/v1/documents/{id}/permanent` (Publisher) removes a document in the bin for
good, with its versions, draft, schedule and comments. A document that is not in the bin is
a `409`.

**Assets:** the stored **bytes are not touched** by `DELETE`, which is what makes the undo
real. A file that a document uses is refused with `409 asset_in_use`, naming the documents.
`DELETE /api/v1/assets/{id}/permanent` (Admin) removes a file in the bin for good: the
record, then the bytes. Replacing a file's bytes (`PUT …/content`) deletes the old bytes
the same way, and so does purging a deleted project (`resotone admin project-purge
--project UUID`), which removes every row of the project from every table, or a deleted
organisation (`resotone admin org-purge --org ID|SLUG`), which purges each of its projects
and removes its members, invitations and the organisation.

The record and a row in `storage_deletions` change in one transaction, so the database
never points at a file that is gone. The server then deletes the bytes. When the storage
backend fails, the row stays, the failure is logged (`media_file_delete_failed`) and the
server tries again every minute that a retry is due, waiting one minute after the first
failure and doubling up to six hours, until the delete succeeds. A file that is already
gone counts as deleted. The image versions in Resotone's own variant cache are deleted
with their original, as part of the same queued delete. Nothing is retracted from a CDN's
cache.

**Retention.** What stays in the bin longer than `RESONANS_BIN_RETENTION_DAYS` (default
30; `0` turns it off) is removed for good by the server, which looks once an hour. Each
item's age counts from its own deletion:

| In the bin | Removed with it |
| --- | --- |
| a document (page or entry) of a live project | its versions, draft, schedule and comments |
| a file of a live project | its record; its bytes and image versions through the deletion queue |
| a deleted project | everything in it, as `project-purge` |
| a deleted organisation | its members, invitations and slugs, as `org-purge` |

Documents and files of a deleted project are not counted one by one: they go with the
project. Each removal is logged (`bin_purged`, `project_purged`, `organisation_purged`).

### Activity

A change writes an entry in `resonans_app.activity`, in the same transaction: who made it, when,
the action (`tag.created`), and what it was made to, with its title at that moment. A change that
is rolled back leaves no entry, and neither does one that is refused or that changes nothing. What
the server does by itself, such as a planned publish, and the operator's commands write entries too.
After the upgrade a project also has the publishes of the last 90 days.

- **Not in an entry:** the value of a field, the text of a comment, the name of a file, a secret, a
  webhook's address, and a person's name or email.
- **Who:** the person; with an API key, the person who made the key; for a planned change, the
  person who planned it; or the server itself.
- **Whose:** an entry belongs to a project or to an organisation. A project's entries go when the
  project is purged. What the organisation has about a project, such as its deletion, stays.
- **How long:** entries older than `RESONANS_ACTIVITY_RETENTION_DAYS` (default 90; `0` turns it
  off) are removed by the server, which looks once an hour. This does not depend on what the bin
  keeps. The log has `activity_expired` with the number.
- **Who reads it:** everyone in the project, at `GET /api/v1/activity`, with the rows and details
  their role may see: API keys and webhooks are for Developers and Admins, and members, roles,
  exports and copies are for Admins. An organisation's own list is for its owners and admins, at
  `GET /api/v1/organisations/{orgId}/activity`. An API key reads neither.
- **How it is read:** newest first and a week at a time, in the project's time zone; an organisation
  has none, so the request names one. Weeks with nothing are skipped. One person's saves of a page
  in a row are one row with a number, and so are files uploaded within ten minutes of each other.
  A person is named by the list of members when it is read, so somebody who left has no name.
- **As a file:** `GET /api/v1/activity.csv`, for Admins of the project, takes the filters of the feed
  and has every entry that is kept, one to a line: `time`, `person`, `action`, `type`, `name` and
  `status`. It holds no more than the feed shows an Admin. It is read and sent 500 entries at a time,
  so it has no limit and needs no memory for its size. An export that fails on the way is broken off,
  never a file that looks whole. It writes the entry `activity.exported`.
- **In Studio:** **Activity** in the menu bar has the rows, what waits and the project's numbers. A
  row opens what it is about. It is text when that is gone or the role may not open it. An
  organisation's own list is the tab **What happened** on its members page.
- **Next to it:** `GET /api/v1/activity/waiting` has what needs the caller now, such as a build hook
  that failed, and `GET /api/v1/activity/summary` the publishes per day and the size of the project.
  The [API's own description](docs/api/openapi.yaml) has every field.
- An entry is never changed: the table has no policy for update. It is not in a
  [project export](docs/project-export.md), nor in a [copy of a project](docs/project-duplicate.md).

### Usage

What each project uses is in `resonans_app.usage_daily`: a row for each project and day, in the
project's own time zone. An Admin of the project reads it in Studio, under **Activity > Usage**, at
`GET /api/v1/usage`, and as a file at `GET /api/v1/usage.csv`. There is no setting for it and no limit.

- **Requests:** delivery calls that were answered, with content or with `304`. Calls that are refused
  or fail are not counted, nor are calls with a preview key.
- **Traffic:** the bytes Resotone sent for those calls, and for the files it serves itself at
  `/_assets/`, also to Studio. What a CDN, a proxy with a cache or Bunny serves is not in it.
- **Storage:** the bytes of the files in Media, without the bin and without the smaller versions of
  pictures. The server writes it once an hour and when it starts.
- **How it is counted:** in memory, so a delivery call does not wait for the database. Each server
  process adds what it counted to the day's row every 30 seconds and when it is stopped, so several
  processes add up. A write that fails is kept and tried again; the log has `usage_write_failed`.
  **A crash, or a stop without `SIGTERM`, loses at most the last 30 seconds**, or what waited if the
  database was away; when the last write fails, the log has `usage_lost`.
- **From when:** counting begins with the upgrade. A day before that was not counted, which the page
  says, and the API answers `null` for it and not `0`.
- **How long:** 25 months, so that twelve months can be compared with the twelve before.
- It holds nothing about a person. It goes when the project is purged, and is not in a
  [project export](docs/project-export.md) or a [copy of a project](docs/project-duplicate.md).

### Asset storage

| Backend | Selected by | Bytes served by | Survives a restart |
| --- | --- | --- | --- |
| `bunny` | `BUNNY_STORAGE_ENDPOINT` + `_ZONE` + `_KEY`, all three | Bunny CDN pull-zone | yes |
| `disk` | `RESONANS_STORAGE_DIR` | Resotone, at `GET /_assets/<key>` | yes, with a volume |
| `memory` | neither of the above | Resotone, at `GET /_assets/<key>` | **no** |

Bunny wins when both are configured: a CDN in front beats an origin shipping image bytes.
`BUNNY_CDN_BASE` defaults to `PUBLIC_URL` + `/_assets`, so leave it empty unless you
actually use Bunny.

**Asset URLs are for the reader's browser.** Every asset URL in a delivery response is
built from `BUNNY_CDN_BASE`, which is fixed at startup, so one address goes into every page
a site renders. Set `PUBLIC_URL` to the address readers reach Resotone at, never to a
container or internal hostname. A consumer that fetches asset bytes itself, such as a
server that resizes images inside the same network as Resotone, should not rely on that
public address resolving there. When Resotone serves the bytes (`disk` or `memory`, with
the default `BUNNY_CDN_BASE`), such a consumer replaces the `PUBLIC_URL` part of each URL
with the address it already uses to reach Resotone, and keeps the rest of the URL as it
is. With `bunny` the URLs point at the CDN, which a server fetches the same way a browser
does.

Uploads are typed from their **content**, never from the filename or the client's
`Content-Type`, against a short allowlist (PNG, JPEG, GIF, WebP, still AVIF, PDF, ZIP,
MP3), up to the size the project chose under Project settings > Media: 50 MB in a new project,
25 MB in one from before there was a choice, and never more than `RESONANS_MAX_UPLOAD_MB`. No `text/*` type is accepted, because an SVG or HTML file carrying a
script sniffs as `text/plain` and would then execute on the origin serving it.
[docs/images.md](docs/images.md#what-can-be-uploaded) has the details and the SVG policy. `/_assets` re-derives the
type from the bytes with the same allowlist on the way out, so a file that reached the
volume by some other route still cannot be served. The disk backend confines itself with
`os.Root`, so the root is enforced by the kernel rather than by string checks.

`/_assets` also resizes, crops and re-encodes images itself, with no image service:
`/_assets/<key>?w=640&fm=auto` gives a 640 pixel wide AVIF or WebP, whichever the browser
accepts. The parameters (`w`, `h`, `fit`, `fm`, `q`, `up`) take only listed values, so
the number of variants per image is bounded; the full list is in the API reference. At
most two transforms run at once and eight more may wait; past that the route answers 503
with `Retry-After`. A URL without these parameters serves the original, as before.

A file in the bin answers 404 at `/_assets`, image versions included, until it is
restored. Browsers and CDNs may keep a copy for an hour. See
[docs/images.md](docs/images.md#files-in-the-bin), also for Bunny, which serves the bytes
itself.

Computed variants are cached, so a repeated request is answered without decoding (`X-Cache:
HIT`): measured 0.4–0.5 ms per hit, the lookup in the database included, against 0.2–3.5 s
to compute one. With the disk backend they live in `.variants` inside `RESONANS_STORAGE_DIR` and survive a restart; with the
in-memory backend they are held in memory (at most 64 MB). The cache holds at most
`RESONANS_VARIANT_CACHE_MB` megabytes (default 1024; `0` turns it off) and evicts the least
recently used variant first. `RESONANS_VARIANT_CACHE_DIR` puts it somewhere else, such as
its own volume; a directory set there that cannot be used stops the boot, while a default
one that cannot be used is logged and the variants are computed each time. Requests for the
same variant that arrive together share one transform. The cache sits on the storage
volume by default, so leave room for it there. The cache directory is never served through
`/_assets`, and a variant is only served while its source exists and is not in the bin.

**Give the container at least 1 GB of memory** when images are transformed. AVIF is the
expensive format: one AVIF variant peaked at 0.4–0.5 GB of RSS (1200–1600 px wide, from
a 12-megapixel JPEG), so at most one runs at a time and an AVIF is never wider or taller
than 1600 px. A burst of 20 mixed requests peaked at 583 MB. Those numbers are from
arm64; the `Tenant isolation` CI job logs the same measurements on linux/amd64 for every
pull request (search its log for `TIMING`). The licence notices of the bundled image
libraries are in `THIRD_PARTY_NOTICES`, which the image carries at
`/app/THIRD_PARTY_NOTICES`.

Video is an optional plugin (`RESONANS_VIDEO_PROVIDER=vimeo`) resolving embeds and oEmbed
metadata over public endpoints, with no token.

## Development

| Action | Command |
| --- | --- |
| Build | `go build ./...` |
| Test | `go test -race ./...` |
| Vet | `go vet ./...` |
| Lint | `golangci-lint run` + `gosec ./...` |
| Format | `gofumpt -w .` |

`golangci-lint` does not include `gosec`, so running only the former is a green about a
different set of tools than CI's.

The npm packages for sites are in `packages/`, a pnpm workspace of its own
([how to test them](CONTRIBUTING.md#the-packages)).

With [Tilt](https://tilt.dev), `tilt up` runs the same stack as [Try it](#try-it), built
from your checkout. If ports 8080 and 3000 are taken, use
`STUDIO_PORT=3010 API_PORT=3015 tilt up`. `tilt up -- --dev` runs the development
stack instead: no login, and the editor as a live-reloading dev server.

### Demo content and seed script

For a public demo, or to try the editor with something other than the example types, there is a
music-industry model of three content types, `band`, `album` and `tour` (an album and a tour
point at their band through a `reference` field; the bio and the descriptions are per locale).

**How the types get into a project.** Components are stored per project. A new project starts
with a general model (post, page, course and their blocks) that its admins can change; the demo
types are not part of it. A project that held documents of these types when it was upgraded past
migration 0020 has them already. For any other project, an admin creates them through
`POST /api/v1/components` and `PUT /api/v1/components/{id}`, with the fields in
`internal/schema/fixture/demo/types/`. `RESONANS_SCHEMA_PACKS`, which selected compiled packs
before, is ignored; the server logs a warning when it is set.

**Filling it.** `scripts/seed-demo.mjs` (Node 20 or later, no packages to install) creates
documents through the HTTP API with a bearer token that has the editor role, then publishes
them. The data is generated by the rockfaker (30blackbirds' fake-data library)
library from a seed, so it is the same every time and contains no real person: the script only
imports rockfaker's built `dist/`, it writes nothing there.

```bash
export RESOTONE_API_URL=https://demo.example.com
export RESOTONE_TOKEN=...            # an editor's access token; never put it in a file in git
node scripts/seed-demo.mjs --rockfaker ../rockfaker --dry-run   # what would be created
node scripts/seed-demo.mjs --rockfaker ../rockfaker             # create and publish
```

Run it again and nothing is duplicated: each document is looked up by type and slug first, and
one that exists is left as it is, including edits made since. `--input file.json` takes
`{"bands": [], "albums": [], "tours": []}` in rockfaker's shape instead of a checkout; `--bands`,
`--albums`, `--tours`, `--seed` and `--locale` shape the generated set (default 8 bands, 2 albums
each, 4 tours, seed 42, `da`). The mapping is tested with `node --test scripts/lib/seed-demo.test.mjs`.

**A smaller set.** `resotone seed` puts a chemistry course, a page and three blog posts into the
project named by `RESONANS_SEED_TENANT`. The blog posts are in Danish and English, the rest in
Danish. Their people, band and venue are invented, and a test keeps it that way.

**Test data.** Every test takes its fake people, organisations, bands, albums, venues, tours,
tags and short texts from rockfaker too, with seed 42, through one committed file:
`internal/testfake/rockfaker.seed-42.json`. Go tests read it with `internal/testfake`
(`testfake.Person(0).Email`), Studio tests and the tests of `packages/` with
`studio/test/fake.ts` (`person(0).email`), so
neither CI nor a contributor needs a rockfaker checkout. rockfaker is MIT-licensed
([30Blackbirds/rockfaker](https://github.com/30Blackbirds/rockfaker)); its output is generated
and names no real person. Regenerate, or check that the file still matches rockfaker, with:

```bash
node scripts/gen-testdata.mjs --rockfaker ../rockfaker          # rewrite the fixture
node scripts/gen-testdata.mjs --rockfaker ../rockfaker --check  # exit 1 if it drifted
```

Inputs that test validation (`""`, `"-x"`, `"not an address"`, an overlong address) are not fake
people and stay in the test that uses them.

## Contributing

Read [CONTRIBUTING.md](CONTRIBUTING.md) before you spend an evening on a patch: it covers
setup, conventional commits, and the contributor licence agreement that outside
contributions need before they can be merged. Everyone taking part is expected to follow
the [Code of Conduct](CODE_OF_CONDUCT.md). Questions and help: [SUPPORT.md](SUPPORT.md).

## Security

Please do not open a public issue for a vulnerability. Use GitHub's
[private vulnerability reporting](https://github.com/30Blackbirds/resotone/security/advisories/new);
[SECURITY.md](SECURITY.md) says what counts and what happens next.

## Copyright and license

Copyright (C) 2026 The Resonans Authors. Published by **30blackbirds**, the trading name of
Asp Productions ApS (CVR 36708077, Denmark). Licensed under the
[GNU AGPL-3.0](LICENSE) — [NOTICE](NOTICE) says why the holder is the authors and not the
company. The npm packages in
[`packages/`](packages) and the starter site in [`examples/nuxt-grundtone/`](examples/nuxt-grundtone)
are the exception: they are [MIT](packages/LICENSE).

If you modify Resotone and offer it to users over a network, §13 says those users are
entitled to your source. Set `RESONANS_SOURCE_URL` to your repository and `/healthz` will
tell them where to find it — leaving it at the upstream default is only truthful if you
changed nothing. It must be an `http(s)` URL; anything else is refused at startup.

That field is **informative**: it is a string for a human to read, and tooling should not
fetch it automatically. A scanner that followed it would be making this instance issue
requests to an address its operator chose.

If the AGPL does not fit what you want to build, ask us — but note that a different licence
needs the agreement of everyone who holds copyright in the part you want, and that is the
authors rather than the company. See [NOTICE](NOTICE).

## Links

- [CHANGELOG.md](CHANGELOG.md) · [SUPPORT.md](SUPPORT.md) · [SECURITY.md](SECURITY.md)
- [ADR 0001: editor login with standard OIDC](docs/adr/0001-editor-login-with-standard-oidc.md)
- [ADR 0002: members are invited by verified email address](docs/adr/0002-member-invitations.md)
- [ADR 0003: Resotone has its own accounts; single sign-on is optional](docs/adr/0003-resotone-accounts.md)
- [A second sign-in step for powerful roles](docs/second-sign-in-step.md)
- [OpenAPI document](docs/api/openapi.yaml)
- [Releases](https://github.com/30Blackbirds/resotone/releases)
