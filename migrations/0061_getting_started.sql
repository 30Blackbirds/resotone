-- How far a project is with Getting started (US-R300, US-R306).
--
-- getting_started is the project's: everyone in it sees the same marks.
--   done        the steps marked as done, by name (internal/gettingstarted)
--   source      whether the site is new or exists; '' until someone chose
--   framework   what the site is built with; '' until someone chose
--
-- getting_started_dismissed has a row for each person who took Getting started
-- out of their menu bar in a project. person_id is an id, never a name, and all
-- zeros in development, where nobody signs in.
--
-- The names are checked by the server and not here, so a later version can add
-- a step without a migration. A project without a row has nothing done.
--
-- Everything here is new, so the version before this one keeps running beside
-- it.
create table if not exists resonans_app.getting_started (
  tenant_id   uuid        primary key,
  done        text[]      not null default '{}',
  source      text        not null default '',
  framework   text        not null default '',
  updated_at  timestamptz not null default now()
);

create table if not exists resonans_app.getting_started_dismissed (
  tenant_id     uuid        not null,
  person_id     uuid        not null,
  dismissed_at  timestamptz not null default now(),
  primary key (tenant_id, person_id)
);

alter table resonans_app.getting_started enable row level security;
alter table resonans_app.getting_started force row level security;
alter table resonans_app.getting_started_dismissed enable row level security;
alter table resonans_app.getting_started_dismissed force row level security;

drop policy if exists getting_started_tenant_isolation on resonans_app.getting_started;
create policy getting_started_tenant_isolation on resonans_app.getting_started
  for all
  using      (tenant_id = current_setting('app.tenant_id', false)::uuid)
  with check (tenant_id = current_setting('app.tenant_id', false)::uuid);

drop policy if exists getting_started_dismissed_tenant_isolation on resonans_app.getting_started_dismissed;
create policy getting_started_dismissed_tenant_isolation on resonans_app.getting_started_dismissed
  for all
  using      (tenant_id = current_setting('app.tenant_id', false)::uuid)
  with check (tenant_id = current_setting('app.tenant_id', false)::uuid);
