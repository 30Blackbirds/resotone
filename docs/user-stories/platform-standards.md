# Resotone platform standards (draft)

Status: Draft, 2026-12-18. The "Measured" and "Gap" parts were checked against release 3.17.0 on 2026-12-21, after milestones M1 to M6 and M9 of `build-plan.md`. They are not updated with every release.

Referenced by the **Operations** block in every Resotone story. Rules are written once; a story only says what differs.

## How to read this file

Three marks are used on purpose:

- **Measured** (with a file path): read in this repository (3.17.0, commit `bfcb927`).
- **Rule**: a standard for the stories, whether or not the code meets it yet. A **Gap** line names a feature that is still to be built.
- **Not measured**: not checked in the code. Treat as unknown.

Vocabulary: a project is what the code first called a tenant, and the project id is the tenant id. Older tables, settings and log lines still say `tenant`. This file says "project" for the rule and "tenant" where it quotes the code.

---

## 1. Feedback to the user

**Rule.** Every Studio screen that loads or saves has four states, each with plain text (not only colour):

- Loading: skeleton or spinner, never a blank page.
- Success: a short confirmation that says what happened.
- Error: says what went wrong and what to do; keeps what the user typed; for an unexpected error shows a reference (see section 2).
- Empty: says why it is empty and what to do next.

Status is never colour alone: the status lamp (Published, Draft, Changed) always has a text label or accessible name too.

**Measured.**
- Studio shows API errors with Grundtone alerts or in a region with `role="alert"`. The Lists and Tags overlays have an empty state (`studio/app/components/taxonomy/EmptyState.vue`), and the editor keeps what was typed when someone else saved first (`ConflictDialog.vue`). Whether every page has the four states: not measured.
- The API answers in English with a short message (`{"error": "<message>"}`, section 6). Studio's own text is English by key with a Danish dictionary (section 10).

**Gap.** There is no shared Studio convention: loading is a spinner in some places and the text "Loading…" in others, and the empty state is a component of Lists and Tags only.

---

## 2. Errors and Sentry

**Rule.**
- Sentry receives unexpected errors and panics only (5xx, failed jobs, crashes). Expected outcomes (validation, denied access, not found, conflict) are OTel events and logs, not Sentry issues.
- Session replay is off. Personal data and content are scrubbed: no document text, field values, file names, email addresses, tokens, API keys, webhook URLs or secrets.
- Each unexpected error carries the project id and a request id. The user sees the request id as a reference (new, see Gap).
- A failure at a boundary (SMTP, OIDC provider, a webhook receiver, object storage) names the boundary in the log, not the payload.
- Sentry is optional for an installation (section 9): no DSN means Sentry is off and nothing breaks.

**Measured.**
- Go server: `internal/observability/sentry.go`. Sentry starts only when `SENTRY_DSN` is set; otherwise a disabled no-op. Only errors and panics are sent. `TracesSampleRate` is 0; traces, metrics and logs stay on OpenTelemetry. `scrubEvent` keeps only the error, stack trace, request method and URL; it drops headers, cookies, query string, body, client address and user. Panics are reported and re-panicked (`sentryhttp`, `Repanic: true`). A fatal server error is sent with `CaptureError` (`internal/app/app.go`). Tests: `internal/observability/sentry_test.go`.
- Handlers log unexpected errors with `slog` at error level and answer 500 without detail, for example `content_store_error`, `media_store_error`, `delivery_store_error`, `users_api_failed`, `orgs_store_failed` and `accounts_failed`.
- Studio: `studio/app/plugins/sentry.client.ts` uses `@sentry/vue`, only when `NUXT_PUBLIC_SENTRY_DSN` is set. It captures errors only: no replay integration and no feedback form ("Report a problem" in the Help menu opens the installation's issue address). The comment in the file says Sentry SaaS EU region.
- Request id: no request id is generated, logged or returned today (searched `request_id`, `X-Request-Id`: no hits).

**Gaps.**
- No request id and no error reference in API responses. Introduce one request id per request (the OTel trace id is a candidate), log it, send it as a header and show it in Studio's error state. Stories that need an error reference should use it and mark `[CLARIFY: request id not built]`.

---

## 3. Telemetry

**Rule.**
- Event names are `domain.action` in lower case, for example `document.published`, `project.created`.
- One span per request. Spans carry the project id; they never carry content or personal data.
- No personal data in attributes. Counts instead of lists. No email, name, IP, document text, field values, file names, tokens or webhook URLs.
- Telemetry is optional for an installation: no OTLP endpoint means no export and plain stdout logs.
- Retention is the operator's choice; Resotone sets none.

**Measured.**
- OpenTelemetry setup: `internal/observability/observability.go`. Traces, metrics and logs go out over OTLP/HTTP through the standard `OTEL_*` variables. With no endpoint set (or `OTEL_SDK_DISABLED=true`) it is a no-op and logs are plain JSON on stdout. Propagators: W3C trace context and baggage. Route-named server spans, database and outgoing client spans, `trace_id` on log lines and a scrubber for personal data: see the README's Observability section.
- HTTP: the whole server is wrapped in `otelhttp.NewHandler(..., "resotone.http")` (`internal/app/app.go`).
- Span attributes set by the auth middleware (`setSpanActor` in `internal/auth/middleware.go`): `tenant.id` (the project id) and an id of the user. They are on spans only, never on the resource (comment in `observability.go`: cardinality).
- Resource attributes: `service.name`, `service.version`, `service.namespace`, `deployment.environment.name`.
- Custom OTel metrics (counters, histograms) and custom spans: none found (searched `Meter(`, `Counter(`, `Histogram(`, `Tracer(`, `tracer.Start` in non-test Go code).
- Named product events: none in telemetry. What exists are structured log lines. Most have snake_case names, for example `webhook_delivery`, `tool_call`, `user_role_set`, `api_key_created`, `project_created`; the schedule runner writes `document.schedule_ran` and `document.schedule_failed`.

**Gaps.**
- Most log lines are snake_case (`user_role_set`), not `domain.action`. The stories use `domain.action`. Either rename in code as each story is built, or keep the log line names and map them. `[CLARIFY: one naming rule]`.
- "Usage" in Activity (API requests, delivery traffic, media storage) is counted in memory and kept by day in `resonans_app.usage_daily` (`migrations/0063_usage.sql`, `internal/activity/usage.go`).

---

## 4. Activity (audit entries)

**Rule.**
- Every change a person can see in Activity writes one audit entry, in the same database transaction as the change. Entry name `domain.action` (for example `document.published`, `apikey.revoked`, `member.role_changed`). All names are in one list, `internal/activity/actions.go`, with who may see each and which details it may have.
- An entry holds: project or organisation id, actor (Resotone user id, never email or name, and whether it was a person, an API key, a schedule or the system), name, target kind and id, the title at that moment, time, and a small set of safe details (for example the new role). No document content, no field values, no secrets, no file bytes. A failed webhook is an entry with a status.
- Entries are product data owned by the project, separate from telemetry and logs. Retention for the feed is 90 days, or `RESONANS_ACTIVITY_RETENTION_DAYS`. Export to CSV is for project admins.
- Reads are not audited, except exporting a person's data, the project and its activity.
- Actions by a person with an organisation role are written under the project they acted in. What happens to an organisation, its members, its invitations, and to a project as a whole (created, renamed, deleted, restored, purged, moved) is an entry of the organisation, for its owners and admins, and is never in a project's feed.

**Measured.**
- Changes to people, roles, keys, webhooks, invitations, components, organisations and projects write a structured `slog` line at info level, with the ids of the actor and the target and no name or email (`internal/httpapi`, `internal/orgs/http.go`). Examples: `user_role_set`, `api_key_created`, `org_member_added`, `project_moved`.
- Webhook events and deliveries are stored in tables with 30 days retention (`internal/webhooks/dispatcher.go`, `Retention: 30 * 24 * time.Hour`; purge logged as `webhook_events_purged`). These are the delivery queue, not an activity feed.
- Document history is stored per document (`migrations/0005-document-versions.sql`, `0030-document-drafts-schedules.sql`).

- Activity entries are in `resonans_app.activity` (`migrations/0062_activity.sql`, `internal/activity`). Every change writes them, in its own transaction. `internal/activity/activitytest` has every writing route with its actions or the reason why it has none, and what the server and the operator write by themselves; `internal/httpapi/activity_routes_test.go` fails for a route that is not in it.

**Note.** The feed is read in the API (`internal/activity/read.go`) and shown in Studio's Activity and on an organisation's members page. Webhook event retention (30 days) differs from the 90 day feed; they are different things and must not be confused.

---

## 5. Roles and permissions

**Rule.**
- Roles live in Resotone and are data. The OIDC provider only says who a person is. A role claim from a provider counts only if the operator opts in (see Measured).
- Organisation roles, lowest first: Member, Admin, Owner (US-R030). The organisation owner can do everything in the organisation and all its projects.
- Project roles, lowest first: Viewer reads. Reviewer also approves pages or sends them back (US-R165). Editor writes drafts, edits global settings and media. Publisher also publishes, schedules and unpublishes. Developer also changes project settings, the preview addresses, webhooks and API keys (US-R051). Admin also changes components, lists and tags and manages people. Everyone with a role may comment. Approving is not part of the order: Reviewer, Publisher, Developer and Admin may, an Editor may not.
- Every story's Operations block names the lowest role that may do the thing. A higher role may always do it, except approve (above).
- Every API route has a minimum role in one table; there is no route without a role. A role check happens on the server; the UI hiding a button is only a convenience.
- A user with no role, or a disabled user, gets 403 on every route (Measured below).
- API keys never carry the admin role and cannot manage keys or users.

**Measured.**
- Six ordered project roles `viewer < reviewer < editor < publisher < developer < admin`, plus `none` as the zero value that can do nothing: `internal/auth/role.go`. Three organisation roles, `member < admin < owner`: `internal/orgs/policy.go`.
- A route table registers each project route with its minimum role; there is no other way onto the mux: `Routes()` in `internal/httpapi/httpapi.go`. `RequireRole` answers 403 `{"error":"requires role <name>"}` for too low a role and 404 for a project the person has no role in; 401 with `WWW-Authenticate: Bearer` for no or a bad token (`internal/auth/`). Routes about organisations, projects and people need a signed-in person and check the role in the store (`RequirePerson`, `internal/orgs/`).
- Roles are Resotone's own records: memberships per organisation and per project (`migrations/0016-organisations-projects.sql`, `internal/orgs/`). The provider's role claim counts only if the operator sets `RESONANS_ROLE_CLAIM_GRANTS=1`; a map from provider values to roles is `RESONANS_ROLE_MAP` (`internal/auth/role.go`, `internal/config/config.go`). Settings, keys and webhooks need developer; users, invitations, components, lists and tags need admin; reading the schema, settings and comments, and writing comments, need viewer.
- Tests per role: `internal/httpapi/roles_test.go`, `internal/orgs/policy_test.go`.


---

## 6. API (management and delivery, error codes, versioning)

**Two surfaces (Measured: `docs/api/openapi.yaml`, `docs/api/README.md`).**

| Surface | Path | Who calls it | How it authenticates | Project comes from |
|---|---|---|---|---|
| Management (the editor API) | `/api/v1/...` | Studio, scripts, MCP | A Resotone account's session or an OIDC JWT (and API keys `rsk_...`); role from Resotone's own memberships | The `X-Resotone-Project` header, checked against the person's memberships; without it the token's claim. An API key belongs to one project |
| Delivery | `/delivery/v1/...` | Sites, server to server | A read-only delivery key of the project (`rk_pub_...`, `rk_prv_...`) | The key itself |
| Other | `/healthz`, `/readyz`, `/docs/v1/`, `/bridge/v1/resotone-bridge.js`, `/bridge/v2/resotone-bridge.js`, `/_assets/{key}` | Probes, readers, sites | none | n/a |

The delivery API is read-only and serves published documents. A preview key also gets a document as it was last saved, with `?draft=true`; and `/delivery/v1/preview/{type}/{slug}` serves a draft to a signed preview token. Delivery must never be called from a browser (`openapi.yaml` description).

**Rule: errors.**
- Every error body is JSON: `{"error": "<plain English message>"}`, and on newer endpoints a stable `code` beside it.
- Status codes (Measured, see `internal/httpapi/`, `internal/orgs/http.go`, `internal/accounts/errors.go`, `internal/delivery/delivery.go`):
  - 400 invalid input, invalid slug, invalid JSON, invalid query (a filter is never ignored: a bad field, operator or value is a 400 that names the problem; `docs/api/delivery-query.md`).
  - 401 no or invalid token (editor API); 401 invalid or expired preview token. A refused preview token has the code `invalid_preview_token`, so a site can tell it from a refused key.
  - 403 role too low, no role, disabled user, unknown tenant scope.
  - 404 not found. Across projects always 404, never 403 or 409, so a caller cannot learn that an id exists elsewhere (`openapi.yaml`).
  - 409 conflict. A deleted document or asset is 409, not 404 ("in the bin" differs from "never existed"). 409 also for a version conflict: "document changed since that version; read it again" (`content.ErrVersionConflict`, optimistic concurrency on the version).
  - 413 upload over the project's largest file, which is never above `RESONANS_MAX_UPLOAD_MB`; request bodies are capped at 1 MiB (`decodeJSON`, unknown fields rejected).
  - 410 a link or an invitation that has expired or was used.
  - 422 a value that breaks a rule of the content model, a list, a tag or a schedule.
  - 429 too many requests, with `Retry-After`.
  - 304 for a matching ETag on delivery.
  - 500 unexpected, body `{"error":"internal error"}`, no detail.
  - 501 a feature that is not configured (no database, no mail, no user store).
  - 503 a store or the mail server cannot be reached.
- New stories keep these codes.

**Gap: error codes.** The account routes (`internal/accounts/errors.go`), the editor routes and comments (`internal/httpapi/editor.go`, `comments.go`) answer with a stable `code`, for example `version_conflict`, `slug_taken`, `throttled`. The other routes return a message only, so a client must match on text. Rule for new endpoints: add a stable `code` beside `error`, additive and backwards compatible, and document it in `openapi.yaml`. `[CLARIFY: when the older routes get one]`.

**Rule: rate limits.** The sign-in routes, the management API and the delivery API are rate limited. A request over a limit answers 429 with `Retry-After`. The operator sets the limits. On the delivery API only wrong keys count, per source address and API process; a right key always gets in. An account is never locked for good.

**Rule: the client package.** `@resotone/client` (`packages/client`, guide in `docs/client.md`) is how a site's server reads the delivery API, and `@resotone/client/bridge` is what its preview page runs in the browser. Keys exist only in the first, which does not load in a browser. Its types are compared with `openapi.yaml` and with answers from the real server in CI, so a change to the delivery API's shape changes the package in the same pull request.

**Rule: the Nuxt module.** `@resotone/nuxt` (`packages/nuxt`, guide in `docs/nuxt.md`) is how a Nuxt site does the same. The client's code is compiled into it from `packages/client/src`, so there is one source. Its public parts are `useResotonePage`, `resotoneAttrs` and the option `resotone.types`, the content types a visitor may read. A draft is never stored, and no answer holds a key or an address of the installation but the bridge script's.

**Rule: publishing the packages.** After a release, a package that differs from the newest version on npm is handed over to npm with the server's version, when the repository variable `NPM_PUBLISH` is `true`. npm keeps it until a person approves it with two-factor. There is no npm token. Both packages are MIT, so a site that uses them can have any licence; the rest of Resotone stays AGPL-3.0 ([how](../npm-packages.md)).

**Rule: versioning.**
- The URL carries the major version: `/api/v1`, `/delivery/v1`, `/docs/v1`, `/bridge/v2`. The bridge's v1 is served as long as sites use it. A breaking change gets a new major path; additive changes (new fields, new optional parameters, new error `code`) stay in v1. The OpenAPI document's `info.version` is `'1'`.
- The software is versioned by semantic-release from conventional commits (`release.config.*`, `CHANGELOG.md`). A breaking change needs a `BREAKING CHANGES` footer; an operator action needs an `ACTION REQUIRED:` footer (`CONTRIBUTING.md`, `scripts/release_notes_guard.mjs`).
- Content routes keep their v1 paths; the project comes from the `X-Resotone-Project` header (management) or from the delivery key (delivery). Routes about one organisation or project name it in the path (`/api/v1/organisations/{orgId}`, `/api/v1/projects/{projectId}`).

**Rule: documentation cannot go stale.** Every registered route must be in `docs/api/openapi.yaml`, with the right role and response codes. The test `internal/apidocs` compares the registered routes (read from the syntax tree) to the file in both directions and validates the file as OpenAPI 3.1 (`docs/api/README.md`, `internal/apidocs/drift_test.go`, `valid_test.go`, `delivery_guard_test.go`, `delivery_responses_test.go`). A story that adds an endpoint is not done until this test is green.

**Other measured delivery behaviour.**
- Lists page with `limit` (1-200, default 200) and `cursor`; `offset`, `total`, `fields`, `expand`, `filter`, `sort`, `locale` (`docs/api/delivery-query.md`).
- Responses carry a weak ETag (hash of the bytes sent and the request values) and `Cache-Control: public, max-age=0, must-revalidate`; preview responses are `no-store` (`internal/delivery/delivery.go`).
- `GET /delivery/v1/schema` and `GET /api/v1/schema` answer from the project's own components in the database (`internal/components/`).
- An MCP server exposes tools over the editor API (`internal/mcpserver`, `docs/mcp.md`). Not measured further.

---

## 7. Background work (webhooks, scheduling, import)

**Rule.**
- Work that waits for time or must be retried (webhooks, publish later, import) runs as a job stored in the project's database, never as a sleep or an in-memory timer in a request.
- Resotone must run with no service other than Postgres. A job runner outside Postgres (Temporal or similar) is not part of the product.
- A job is idempotent: running it twice has the same result. It has a stable delivery id that is the same on every attempt.
- A job's status is stored and visible to the person it affects (webhook last call and failures in Activity; import progress and report).
- Job input and logs hold ids, not content or secrets. A webhook URL is never logged.
- Deadlines, retries and retention are configuration, not constants in code (see how the dispatcher takes a policy).

**Measured: webhooks (`internal/webhooks/`, `docs/webhooks.md`).**
- A change writes an event row in the same transaction as the change; a dispatcher reads due deliveries from a Postgres queue using `for update skip locked` (`queue_postgres.go`, `queue_integration_test.go`).
- Default policy (`dispatcher.go`, `DefaultPolicy`): poll every 1 second, concurrency 4, batch 20, 8 attempts, backoff from 15 seconds doubling up to 15 minutes (give or take a fifth), lease 2 minutes, events and logs kept 30 days.
- Request headers `X-Resotone-Event`, `X-Resotone-Event-Id`, `X-Resotone-Delivery` (same on every attempt), `X-Resotone-Timestamp`, and `X-Resotone-Signature: v1=<hex>` (HMAC over `timestamp "." body`) when a secret is set. Body modes `json`, `empty`, `github_dispatch`. The secret and a custom header value are encrypted at rest with `RESONANS_WEBHOOK_KEY`.
- An address guard refuses private, loopback, link-local and metadata addresses unless `RESONANS_WEBHOOK_ALLOW_PRIVATE=1` (`guard.go`). 20 targets per tenant. Events: `published`, `unpublished`, `deleted`, `draft_saved`, and `test`.

**Measured: publish later and mail.**
- A scheduled publish is a row in `document_schedules` (`migrations/0030-document-drafts-schedules.sql`). Every process looks for due rows every 30 seconds, and the store makes sure each one runs once (`internal/content/schedule_runner.go`). A schedule that could not publish stays, with the reason.
- Mail goes through an outbox table, is sent over SMTP and is retried after 1, 5 and 30 minutes, 2 hours and 6 hours (`internal/mail/outbox.go`). The log line names the mail by id and kind.

**Measured: jobs of a project (`internal/jobs/`).**
- Long work on a whole project is a row in `project_jobs` (`migrations/0060_project_jobs.sql`), one of a kind at a time in a project. Every process looks for one every 5 seconds and holds it with a lease of 2 minutes, which it renews. A job whose process died is taken up again, and fails after three attempts. The first kind is `export` (US-R318).

**Gaps (redesign vs code).**
- What happens within one minute is bundled into one call for a build hook; "Run now" starts a build by hand; draft saved is an event. The kinds are the body modes: a build hook is `empty`, Signed JSON is `json` with a secret, and a GitHub workflow is `github_dispatch` (docs/webhooks.md).
- Import from Storyblok (M13): not built. A long import needs the same rules: stored status, resumable or restartable, a downloadable report, token used once and never stored.

---

## 8. Data isolation (RLS)

**Rule.**
- Every table that holds project data has a project id column, row-level security ENABLED and FORCED, and a policy that fails closed. A new table in a story is not done without this.
- The server connects as a role that is not a superuser and has no `BYPASSRLS`. The migrator is a different role.
- The project id is set per transaction from the verified actor, never from request input.
- Foreign keys between project-owned tables are composite on `(tenant_id, id)`, so a row can never reference another project's row.
- Reads and writes across projects answer 404, never reveal existence.
- Tables that belong to an organisation or a person are isolated on that id in the same way (Measured below).

**Measured.**
- Policy shape for project tables (`migrations/0002-documents-rls.sql` and later): `enable row level security`, `force row level security`, policy `using` and `with check` on `tenant_id = current_setting('app.tenant_id', false)::uuid`. The `false` makes it raise when the setting is unset: fail closed.
- Organisations, projects, people, memberships and organisation invitations (`migrations/0016-organisations-projects.sql`) are reached from several scopes, each a setting for one transaction: `app.org_id`, `app.person_id`, `app.tenant_id` and a few narrow ones. A restrictive policy on every table raises when no scope is set.
- The dispatcher is not a request and has no tenant, so migration 0012 adds two narrow policies guarded by `app.webhook_dispatcher` for listing tenants with work.
- Roles and the least-privilege split: `deploy/initdb/10-app-role.sql`, `deploy/manual-setup.sql`. The server role is `nosuperuser nobypassrls`.
- A deploy gate asserts that every table with a `tenant_id`, `org_id`, `project_id` or `person_id` column, and the organisations, projects and people tables, has RLS enabled and forced. It fails with the table names, and refuses to pass if it finds no table at all: `deploy/assert-rls-coverage.sql`.
- Tests: `internal/persistence/rls_integration_test.go` (the assertion fires on a table that forgot; RLS holds for a non-bypassing role), `migrate_leastpriv_integration_test.go`, `role_integration_test.go`. These need the `integration` build tag and a Postgres database (`internal/testpg/testpg.go`). CI job `Tenant isolation` (`.github/workflows/ci-go.yml`).
- Migrations (`internal/persistence/migrate.go`): embedded `migrations/NNNN-name.sql`, run in filename order at boot, each in its own transaction, tracked in `resonans_app.schema_migrations`, idempotent on every boot. No down migrations exist in the repository (only forward `.sql` files were found). Every migration is forward-only.

**Rule: migrations.** Forward-only; one transaction per file; a destructive step (drop column, delete rows) is its own migration; a data migration that changes meaning must be tested against a restored copy of an installation's data with row counts compared before and after. A migration that adds a project table must also pass `assert-rls-coverage.sql`.

---

## 9. Open source and configuration

**Rule.**
- Resotone is open source (AGPL-3.0). No customer, organisation or site name, id or special case in code, schema, tests that assert behaviour, or default data. Musikskolen Gasolin', Sangakademiet Mew, Kulturskolen Nephew and Kobber Natbus are example data only. An installation's own names and ids belong to its operator, never in Resotone.
- Resotone ships no organisations, no projects and no content types. The compiled learning-platform types (`course`, `lesson`, `module`, `quiz`, `post`) left the product in M3; they remain as a test fixture and for the development seed (`internal/schema/fixture/`).
- Resotone must run with one container and Postgres. No required SaaS: no Sentry, no OTel collector, no email provider, no OIDC provider to run.
- Anything specific to an installation is an **installation setting**: set by the operator through environment or configuration, not a Studio screen unless a story says so. Defaults are safe and visible; a missing required setting stops boot with a clear message.
- Secrets come from the environment, never from a file in the image (`CLAUDE.md`). Secrets are never returned by the API, never logged and never in telemetry. Write-only fields show a hint of the last four characters.
- The keys of apps that give sign-in codes (US-R016) are encrypted at rest with `RESONANS_APP_CODE_KEY`, bound to the person. Recovery codes and half-finished sign-ins are stored as hashes.
- Contact addresses (support, security) are installation settings; no address of a particular company in code.
- Colours and theme are an installation default, not code.

**Measured: installation settings (all environment variables; `internal/config/`, most of them explained in `.env.example`).**
- Core: `NODE_ENV`, `LOG_LEVEL`, `PUBLIC_URL`, `DATABASE_URL`.
- Sign-in with a provider: `RESONANS_JWT_ISSUER`, `RESONANS_JWKS_URL`, `RESONANS_JWT_AUDIENCE`, `RESONANS_TENANT_CLAIM`, `RESONANS_ROLE_CLAIM`, `RESONANS_ROLE_MAP`, `RESONANS_ROLE_CLAIM_GRANTS`, `RESONANS_REQUIRE_EMAIL_VERIFIED`, `RESONANS_USERINFO_URL`, `RESONANS_ALLOW_INSECURE_JWKS`, `RESONANS_SSO_NAME`, `RESONANS_DEV_AUTH`, `RESONANS_SECOND_STEP_REQUIRED`, `_TIME_CLAIM`, `_METHOD_CLAIM`, `_METHODS`; for Resotone's own accounts `RESONANS_APP_CODE_KEY`; in Studio `NUXT_OIDC_*`.
- Accounts: `RESONANS_SELF_REGISTRATION`, `RESONANS_ORG_CREATION`, `RESONANS_LIMIT_SIGNIN_ACCOUNT`, `RESONANS_LIMIT_SIGNIN_SOURCE`, `RESONANS_LIMIT_MAIL`, `RESONANS_TRUSTED_PROXIES`.
- How much can be created: `RESONANS_MAX_ORGS_PER_PERSON`, `RESONANS_MAX_PROJECTS_PER_ORG`, `RESONANS_MAX_INVITATIONS_PER_ORG`, `RESONANS_MAX_KEYS_PER_PROJECT`.
- Mail: `RESONANS_SMTP_HOST`, `_PORT`, `_SECURITY`, `_USER`, `_PASSWORD` (or `_PASSWORD_FILE`), `RESONANS_MAIL_FROM`, `RESONANS_MAIL_FROM_NAME`, `RESONANS_MAIL_POLL`. No host means the installation sends no mail.
- Name, addresses and theme: `RESONANS_INSTALLATION_NAME`, `RESONANS_EDITOR_URL`, `RESONANS_SUPPORT_EMAIL`, `RESONANS_DOCS_URL`, `RESONANS_CHANGELOG_URL`, `RESONANS_ISSUES_URL`, `RESONANS_THEME_INK`, `_SELECTION`, `_SELECTION_SOFT`, `_ACCENT`, `_SUCCESS`.
- Delivery and preview: `RESONANS_LIMIT_DELIVERY_SOURCE` (default `100/15m`), `RESONANS_PREVIEW_SECRET`, `RESONANS_DEFAULT_LOCALE` (default `da`).
- Webhooks: `RESONANS_WEBHOOK_KEY`, `RESONANS_WEBHOOK_ALLOW_PRIVATE`.
- Storage: `RESONANS_STORAGE_DIR` or `BUNNY_STORAGE_*` and `BUNNY_CDN_BASE`; `RESONANS_VARIANT_CACHE_DIR`, `RESONANS_VARIANT_CACHE_MB`; `RESONANS_VIDEO_PROVIDER`.
- Tenancy: `RESONANS_TENANT_MODE` (default `multi`) and `RESONANS_TENANT_ID` for single-tenant.
- Source link: `RESONANS_SOURCE_URL` (AGPL source offer).
- `RESONANS_SCHEMA_PACKS` is ignored since components moved to the database; the server says so at boot.
- Telemetry and errors: `OTEL_*` (standard variables only), `SENTRY_DSN`, `SENTRY_ENVIRONMENT`, `SENTRY_RELEASE`.
- Studio: `NUXT_EDITOR_URL`, `NUXT_EDITOR_API_URL`, `NUXT_EDITOR_SESSION_SECRET`, `NUXT_PUBLIC_EDITOR_LOCALE`, `NUXT_PUBLIC_SENTRY_DSN`, `NUXT_PUBLIC_SENTRY_ENV`.
- Naming: the variable prefix is `RESONANS_` (the product's old name), not `RESOTONE_`.

**Gaps and conflicts with this rule (measured).**
- The default locale is `da`, not a neutral choice.
- Example code lives under `examples/` and names no real site. The demo content of `resotone seed` and the help text name no company or real person; unit tests check both (`internal/seed`, `cmd/resotone`).
- Installation settings that the redesign needs and the code lacks: a map from a provider's claim to organisations. `[CLARIFY]` per story where it matters. Usage limits are not built (US-R386, decided).
- Single-tenant mode (`RESONANS_TENANT_MODE=single`) is one project in one organisation: the server creates the project at boot when it is missing, and ignores the project header.

---

## 10. Accessibility and language

**Rule: accessibility.**
- Target WCAG 2.2 AA for Studio. `[CLARIFY]` no target is written in the repository.
- All of Studio works with the keyboard. Overlays trap focus, close with Esc and return focus to what opened them. Visible focus on every control. Shortcuts have a list and do not fire while typing in a field.
- Status never by colour alone (the lamp has a text or accessible label). Contrast is checked on the brand colours (navy, gold, coral) in the default theme.
- Controls have accessible names; icons without text have a label. Errors are announced (`role="alert"`). Drag and drop has a keyboard alternative (page tree, field order).
- Respect reduced motion.
- A double-click on a button that closes a dialog acts once, and the second click reaches nothing under the dialog.

**Measured.**
- 13 of the 55 E2E scenarios check the screen with axe against the WCAG 2.1 A and AA rules, in the light and dark theme (`studio/e2e/steps/common.ts`). They cover sign-in, accounts and invitations.
- Overlays and windows use Grundtone's modal, which moves focus in, keeps it there and returns it (`studio/app/components/shell/ShellOverlay.vue`). A list of shortcuts exists (`ShortcutsDialog.vue`). A visible focus style exists for links, buttons, inputs, selects and textareas (`studio/app/assets/theme.css`, `:focus-visible`).
- A field that must be filled in has a star after its label. Grundtone draws it on its fields that are `required`; a native field gets the same star with an empty `<span class="gt-input-label__required" aria-hidden="true" />` right after the label. The star is no part of the label's text. It is hidden from screen readers, which are told by the field itself (`required` or `aria-required`).
- Clicks reach the page as soon as a dialog closes. Only the spot that was clicked last is covered, by Grundtone's dialogs, for 500 ms from the moment the dialog closes, so the second click of a double-click reaches nothing. This also holds when the answer took longer than that.
- A dark theme variant exists, opt-in with `data-theme="dark"` (`theme.css`); Studio has no switch for it. `prefers-reduced-motion` is respected (`theme.css`). Toasts keep their time with it, which Grundtone sees to.
- Not found: a written accessibility target. Not measured: keyboard behaviour of the editor and the page tree, and axe on the screens behind sign-in.

**Rule: language.**
- Two different languages must not be confused: the interface language of Studio and the content languages of a project.
- Interface text is English in source; the English text is the key (`t('Save')`). Another language is a dictionary. A string with no translation shows the English, so nothing breaks. A person chooses their language in the user menu; the installation's applies until then. A test fails when a string has no translation in one of the languages, when a translation is left over, and when text is written in a template or a message without `t()`.
- Content language is per field (`i18n: true`, value per locale), per project languages with a default and a fallback.
- Stories are written in English. Example content in Gherkin may be any language as data.

**Measured.**
- Interface: `studio/app/composables/useT.ts` (English key, optional dictionary, `{name}` placeholders). The languages are listed in `studio/app/i18n/languages.ts`: English, and Danish with its dictionary `studio/app/i18n/da.ts`. The person's own choice (`people.language`, `PATCH /api/v1/me`) is used first, then `NUXT_PUBLIC_EDITOR_LOCALE`, default `en`. Dates and numbers follow the language. Test `studio/app/i18n/i18n.test.ts` fails when a `t('...')` key has no Danish, when a Danish entry has no matching key, and when Danish text stays in the source.
- The API's messages are English. Studio translates the ones it shows by their `code`, or by their text (`studio/app/i18n/apiTexts.ts`); one it does not know becomes a general sentence in the person's language. Mails are English.
- Content: translation per field with a value per locale; default locale `da`, set by `RESONANS_DEFAULT_LOCALE`; `?locale=` on delivery with fallback to the default (`internal/delivery/delivery.go`, `docs/api/delivery-query.md`).

**Gap.** Dictionary completeness (every string has a Danish entry) is enforced by a test; a new language needs one dictionary and one entry in the list; the same test then covers it. Right-to-left and plural rules: not measured, not handled by `translate` (only `{name}` substitution).

**Rule: icons.** Studio's icons come from `@grundtone/icons`. A missing icon is added there first; Studio has no icon files or inline icon SVGs of its own.

---

## 11. Testing

Every acceptance criterion in a story ends with its layer in brackets: **Unit**, **Integration**, **API**, **E2E**. The marker says where the criterion can be seen. It asks for an automated test in CI, at the lowest layer that proves it. **E2E** asks for a browser scenario only when the criterion belongs to a key flow (below); any other criterion marked E2E gets a unit, integration or API test.

| Layer | What it is in Resotone (measured) | Where it runs |
|---|---|---|
| Unit | Go `*_test.go` files beside the code, run with `go test -race ./...`, using in-memory stores (`internal/content/memory.go`, `internal/users/memory_test.go`, `internal/media/memory.go`). Studio: Vitest + jsdom, `*.test.ts` files in `app`, `server`, `test` and `e2e` (`studio/vitest.config.ts`). | CI job `Lint + Test` (Go), `Studio typecheck + build` (Studio, `pnpm test`) |
| Integration | Go tests with `//go:build integration` against a real Postgres, in the packages listed in `coverage-floors-integration.json`. Each cell gets its own database from `internal/testpg/testpg.go`, cluster from `RESONANS_TEST_DB_URL`. | CI job `Tenant isolation`; `go test -tags=integration -count=1 ...` |
| API | Go tests that call the HTTP handlers (`internal/httpapi/*_test.go`, `internal/delivery/*_test.go`, `internal/app/routes_test.go`) and the contract tests in `internal/apidocs` (route drift, OpenAPI validity, delivery response shapes). | `Lint + Test` |
| Packages | `packages/`: Vitest unit tests beside the code (`pnpm test`), and each packed package installed in a site of its own and used against the real server and Postgres (`pnpm test:packed`), for Nuxt also in Chromium. They prove criteria marked Unit and Integration. | CI job `Packages` |
| Starter sites | `packages/starters/`: the site of each framework that Getting started shows, made with its commands, files and newest versions, built for production and used against the real server, in Chromium where it takes a browser (`pnpm test:starters`). They prove criteria marked Integration, every night. | `starter-sites.yml`, every night and by hand |
| Example site | `packages/starters/example/`: unit tests of the pure parts of `examples/nuxt-grundtone` (`pnpm test`), and the folder copied, set up twice, built and used against the real server and in Chromium (`pnpm test:example`). | `Packages` for the unit tests; `example-site.yml` on pull requests that touch it, and every night |
| E2E | Playwright with playwright-bdd: `studio/e2e/features/**/*.feature`, run with `pnpm e2e` in `studio/` against the stack `scripts/e2e-stack.sh` starts. | CI job `E2E (Playwright)` |

**Rule: E2E (decided 2026-12-21, changed 2026-12-23).**
- Browser tests cover the key flows only: signing in, creating and publishing a page, uploading a file, roles and access, deletion, and switching a field between one file and several. A fix needs a unit, integration or API test; only a change to a key flow needs a browser scenario.
- Tool: Playwright with playwright-bdd; Cypress and Nightwatch were rejected.
- Each key-flow criterion is one Gherkin scenario in a `.feature` file, tagged with its story and criterion (`@US-R… @AC-…`). The scenarios describe what a person sees: visible text and roles, no selectors.
- The scenarios run on Playwright's own runner: in parallel, with retries and traces, with axe. A pull request and a push to main run Chromium in the light and dark theme (`pnpm e2e`). Chromium, Firefox and WebKit in both themes run every night and when started by hand (`pnpm e2e:full`); a night that does not pass opens an issue.
- CI starts the stack (`scripts/e2e-stack.sh`: Postgres, the API with fakes, and Studio), runs the scenarios, publishes JUnit results, and keeps the trace and HTML report on failure.
- A coverage check (`pnpm e2e:coverage`) reads the stories in this folder and fails when a criterion of a key flow has no scenario. The key flows are listed in `studio/e2e/story-coverage.json`.

**Rule: fixtures and test data.**
- Tests build their own data. Names such as Musikskolen Gasolin', Kobber Natbus or Agnes Hedegaard may appear as data only.
- A test that needs a project creates one with a fresh id and a separate database or transaction. Never share state between tests.
- Seed or demo data is explicit and optional (`internal/seed/seed.go`, `scripts/seed-demo.mjs`). The development seed is still a chemistry course in the learning-platform types, now read from a fixture. Not decided what replaces it.
- Test credentials are generated or taken from the project's own fixture files (`deploy/try/`). Never real passwords.

**Rule: tests must be able to fail.** A test that selects zero tests is a failure, not a pass. Do not run `go test -run <pattern>` to verify; use `python3 scripts/gotest_run_guard.py <pattern> [packages]` (`CLAUDE.md`, `scripts/gotest_run_guard.py`). A guard must state its denominator ("33 of 33 routes documented").

**Rule: coverage.**
- Coverage floors are per package, not a total (`coverage-floors.json`, `scripts/coverage_gate.py`, CI step `Coverage gate`). Each floor is the measured value rounded down; a new package without a floor fails; a floor of 0 is a decision written down, not a gap (the file explains each zero: `persistence`, `cmd/resotone`, `observability`, `apidocs`, `migrations`, `deploycheck`, `docs/api`).
- Integration floors are separate (`coverage-floors-integration.json`, step `Integration coverage gate`). The two files hold the current numbers.
- A story that changes a package must not lower its floor, and should raise the floor when it raises coverage (a ratchet by hand).
- Studio and `packages/` have a coverage command (`pnpm test:coverage`, Vitest v8, lcov for SonarQube) but no floor.

**Other gates (measured, `.github/workflows/ci-go.yml`, `ci-studio.yml`).** `gofumpt`, `golangci-lint`, `gosec` (with a check that it scanned something), `govulncheck`, `go mod tidy` verified, `go test -race`, gitleaks, secret-hygiene, commitlint (conventional commits, header at most 100 characters), actionlint, release-notes guard, CLA check, Sonar (`sonar.yml`, `sonar-project.properties`). Studio: frozen lockfile install, typecheck, unit tests, build, and a check that the build produced an artefact. Packages (`ci-packages.yml`): frozen lockfile install, typecheck, unit tests, a dry run of publishing to npm, and the packed package against the real server. Every night, and not on a pull request: the full browser set (`ci-e2e.yml`) and the starter sites (`starter-sites.yml`). The example site (`example-site.yml`) runs every night and on a pull request that touches it. A night that does not pass opens an issue (`report-night.yml`).

---

## Conflicts between the code today and the redesign

For the reader of this file. Each one is a decision or a piece of work, not a finding against either side.

1. **Naming of projects.** Organisations, projects and memberships are built (M1). Columns, settings and headers from before still say `tenant` or `org` (`tenant_id`, `RESONANS_TENANT_MODE`, `X-Scope-OrgID`), and "org" in `X-Scope-OrgID` means the project.
2. **Sign-in with a provider.** Resotone's own accounts, mail and sign-in limits are built (M2), beside single sign-on. A map from a provider's groups to organisations is not.
3. **Components.** Components are stored per project in the database (M3) and lists are built (M4). The delivered JSON still uses `_type`, and the field type is still `blocks`. Studio has the Components screen (M8).
4. **Activity.** Every change writes its entry, kept for 90 days. The API has the feed and Studio shows it; an Admin exports it as CSV.
5. **Webhooks.** As the redesign has them since M10: build hooks bundled within one minute, Run now, and kinds. A failed call writes an entry, which Activity shows.
6. **Import.** No importer exists (M13).
7. **Error shape.** Only the newer routes have a stable `code`, and no route has a request id. The stories ask for error codes and references.
8. **Naming of events.** Most log events are snake_case; stories use `domain.action`.
9. **Telemetry.** No custom metrics. "Usage" (API requests, delivery traffic, storage) has its own counters (US-R347).
10. **Project settings.** As the redesign has them since M10 (`migrations/0058_project_settings.sql`). A project that never chose its languages uses those of the installation.
11. **Localisation.** Studio interface is English-key with a Danish dictionary. The default content locale is `da`. The redesign says nothing on defaults; `da` as a product default is open. `[CLARIFY]`.
12. **Studio structure.** The menu bar, overlays, command palette (M5) and the editor (M6) are built. Global settings (M7), Getting started (M5) and Activity (M11) are built too.
