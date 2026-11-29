-- Webhook targets: where a tenant asks Resotone to send a request when its
-- content changes, and which changes each target wants.
--
-- secret_sealed and header_sealed hold the signing secret and the extra
-- header's value, encrypted by the application (AES-256-GCM, key from
-- RESONANS_WEBHOOK_KEY, bound to the tenant, the row and the column). The
-- database never holds them readable, and neither does a backup of it. The
-- *_hint columns hold what the API shows instead: the last four characters, or
-- nothing for a short value.
--
-- The url is stored readable, and its shape (https, no credentials) is the
-- application's rule, checked on every write. Some deploy hooks carry their
-- token in the URL, so it is confidential too: the API returns targets to
-- administrators only.
--
-- Tenant-owned, with the same fail-closed RLS pattern as every other table:
-- the app.tenant_id GUC must be set, or the query raises. No grants here on
-- purpose, as in the tables before it: the setup scripts' default privileges
-- give the app role its rights on every table this migrator creates.

create table if not exists resonans_app.webhook_targets (
  id            uuid        primary key,
  tenant_id     uuid        not null,
  name          text        not null check (name <> ''),
  url           text        not null check (url <> ''),
  enabled       boolean     not null default true,
  events        text[]      not null check (
                  cardinality(events) > 0
                  and events <@ array['published', 'unpublished', 'deleted']::text[]),
  -- Empty = every content type.
  content_types text[]      not null default '{}',
  body_mode     text        not null default 'json' check (body_mode in ('json', 'empty')),
  secret_sealed bytea,
  secret_hint   text        not null default '',
  header_name   text        not null default '',
  header_sealed bytea,
  header_hint   text        not null default '',
  created_at    timestamptz not null default now(),
  updated_at    timestamptz not null default now(),
  -- A header value without a name would be sent nowhere; a name without a
  -- value would send an empty token.
  constraint webhook_targets_header_pair check ((header_name = '') = (header_sealed is null)),
  -- Target of composite foreign keys from tenant-owned rows that point here, so
  -- such a row can never reference another tenant's target.
  constraint webhook_targets_tenant_id_id_unique unique (tenant_id, id)
);

create index if not exists webhook_targets_tenant_idx
  on resonans_app.webhook_targets (tenant_id, created_at);

alter table resonans_app.webhook_targets enable row level security;
alter table resonans_app.webhook_targets force row level security;
create policy webhook_targets_tenant_isolation on resonans_app.webhook_targets
  for all
  using      (tenant_id = current_setting('app.tenant_id', false)::uuid)
  with check (tenant_id = current_setting('app.tenant_id', false)::uuid);
