-- Webhook events and deliveries: the outbox.
--
-- webhook_events holds one row per change to what the delivery API serves,
-- written in the SAME transaction as the change, and only when at least one
-- target asked for it. It names the document and holds none of its content.
-- 'test' is an event an administrator sends to one target by hand.
--
-- webhook_deliveries holds one row per (event, target): the work queue while it
-- is pending and the delivery log afterwards. next_attempt_at is both the
-- retry time and the lease: claiming a delivery moves it forward, so a process
-- that dies mid-request leaves a row that becomes due again by itself.
--
-- Both are tenant-owned with the same fail-closed RLS policy as every other
-- table. No grants here on purpose, as before: the setup scripts' default
-- privileges give the app role its rights on tables this migrator creates.

create table if not exists resonans_app.webhook_events (
  id           uuid        primary key,
  tenant_id    uuid        not null,
  event_type   text        not null check (event_type in ('published', 'unpublished', 'deleted', 'test')),
  content_type text        not null default '',
  document_id  uuid,
  slug         text        not null default '',
  locales      text[]      not null default '{}',
  version      integer     not null default 0,
  -- Resotone's user id or the token subject. Never a name or an email.
  editor       text        not null default '',
  occurred_at  timestamptz not null default now(),
  constraint webhook_events_tenant_id_id_unique unique (tenant_id, id)
);

create index if not exists webhook_events_tenant_time_idx
  on resonans_app.webhook_events (tenant_id, occurred_at);
-- Retention looks for old events across tenants.
create index if not exists webhook_events_time_idx
  on resonans_app.webhook_events (occurred_at);

create table if not exists resonans_app.webhook_deliveries (
  id              uuid        primary key default gen_random_uuid(),
  tenant_id       uuid        not null,
  event_id        uuid        not null,
  target_id       uuid        not null,
  state           text        not null default 'pending'
                              check (state in ('pending', 'succeeded', 'failed')),
  attempts        integer     not null default 0,
  next_attempt_at timestamptz not null default now(),
  -- HTTP status of the last attempt; null when no response arrived.
  last_status     integer,
  -- Why the last attempt failed, without the target's URL (it can carry a token).
  last_error      text        not null default '',
  last_duration_ms integer,
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now(),
  completed_at    timestamptz,
  -- Composite keys, so a delivery can never join an event or a target of
  -- another tenant. Deleting either removes its deliveries.
  constraint webhook_deliveries_event_fk foreign key (tenant_id, event_id)
    references resonans_app.webhook_events (tenant_id, id) on delete cascade,
  constraint webhook_deliveries_target_fk foreign key (tenant_id, target_id)
    references resonans_app.webhook_targets (tenant_id, id) on delete cascade,
  constraint webhook_deliveries_once unique (event_id, target_id)
);

-- The dispatcher's question: what is due.
create index if not exists webhook_deliveries_due_idx
  on resonans_app.webhook_deliveries (next_attempt_at) where state = 'pending';
-- The log's question: one target's deliveries, newest first.
create index if not exists webhook_deliveries_target_idx
  on resonans_app.webhook_deliveries (tenant_id, target_id, created_at desc);

alter table resonans_app.webhook_events enable row level security;
alter table resonans_app.webhook_events force row level security;
create policy webhook_events_tenant_isolation on resonans_app.webhook_events
  for all
  using      (tenant_id = current_setting('app.tenant_id', false)::uuid)
  with check (tenant_id = current_setting('app.tenant_id', false)::uuid);

alter table resonans_app.webhook_deliveries enable row level security;
alter table resonans_app.webhook_deliveries force row level security;
create policy webhook_deliveries_tenant_isolation on resonans_app.webhook_deliveries
  for all
  using      (tenant_id = current_setting('app.tenant_id', false)::uuid)
  with check (tenant_id = current_setting('app.tenant_id', false)::uuid);

-- The dispatcher is not a request and has no tenant: it has to ask "which
-- tenants have work" before it can act for one. These two policies answer
-- exactly that and nothing more: SELECT only, and only in a transaction that
-- set app.webhook_dispatcher itself. The dispatcher reads tenant ids through
-- them, then does every read of a row's content and every write inside that
-- tenant's own transaction, under the policies above. Neither table holds
-- document content, a URL or a secret.
--
-- The tenant policies raise when app.tenant_id is unset, and policies are
-- OR-ed, so the dispatcher's scan sets it to the nil UUID, which owns no rows.
create policy webhook_events_dispatcher_scan on resonans_app.webhook_events
  for select
  using (current_setting('app.webhook_dispatcher', true) = 'on');
create policy webhook_deliveries_dispatcher_scan on resonans_app.webhook_deliveries
  for select
  using (current_setting('app.webhook_dispatcher', true) = 'on');
