-- Usage: what a project uses on this installation, day by day (US-R347).
--
--   day       the day in the project's own time zone (UTC without one), as it
--             was when the row was written
--   requests  delivery calls that were answered
--   sent      bytes this server sent for those calls, and for the files it
--             serves itself
--   stored    bytes in Media, as last measured that day; null until then
--
-- The server counts in memory and adds to the row, so several processes add up.
-- A day before the project's first row was not counted, which is not the same
-- as no use. There is nothing here about a person.
--
-- A row goes with its project. The server removes rows older than 25 months,
-- under the project's own scope: no scope sees the rows of two projects.
--
-- The table is new and empty, so the version before this one keeps running
-- beside it, and nothing waits for more than a moment.
create table resonans_app.usage_daily (
  tenant_id  uuid    not null references resonans_app.projects (id) on delete cascade,
  day        date    not null,
  requests   bigint  not null default 0 check (requests >= 0),
  sent       bigint  not null default 0 check (sent >= 0),
  stored     bigint  check (stored >= 0),
  primary key (tenant_id, day)
);

alter table resonans_app.usage_daily enable row level security;
alter table resonans_app.usage_daily force row level security;

create policy usage_daily_require_scope on resonans_app.usage_daily
  as restrictive for all using ((select resonans_app.require_scope())) with check ((select resonans_app.require_scope()));

create policy usage_daily_project on resonans_app.usage_daily
  for all
  using      (tenant_id = resonans_app.scope_uuid('app.tenant_id'))
  with check (tenant_id = resonans_app.scope_uuid('app.tenant_id'));
