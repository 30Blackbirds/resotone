-- Stored files waiting to be deleted from the storage backend.
--
-- A file is deleted when its asset is removed for good (out of the bin), when
-- a replace gives an asset new bytes, and when a deleted project is purged. The
-- row that points at the file and the row here change in ONE transaction, so
-- the database never points at a file that is gone: the asset row goes first,
-- the bytes after. The server deletes the bytes at once and removes the row
-- here; when the backend fails, the row stays and the server tries again
-- (attempts, next_attempt_at, last_error), so no file is forgotten either.
--
-- Row level security. A row is written under its project's scope
-- (app.tenant_id). The server's sweep reads and removes rows of every project
-- under app.storage_sweep = 'on', which nothing else sets; the rows hold
-- storage keys only.

create or replace function resonans_app.require_scope() returns boolean
  language plpgsql stable
  as $$
begin
  if coalesce(nullif(current_setting('app.tenant_id', true), ''),
              nullif(current_setting('app.org_id', true), ''),
              nullif(current_setting('app.person_id', true), ''),
              nullif(current_setting('app.identity_sub', true), ''),
              nullif(current_setting('app.person_email', true), ''),
              nullif(current_setting('app.invitation_probe', true), ''),
              nullif(current_setting('app.operator', true), ''),
              nullif(current_setting('app.auth', true), ''),
              nullif(current_setting('app.invitation_link', true), ''),
              nullif(current_setting('app.storage_sweep', true), '')) is null then
    raise exception 'no row security scope is set (app.tenant_id, app.org_id, app.person_id, ...)'
      using errcode = '42501';
  end if;
  return true;
end
$$;

create table if not exists resonans_app.storage_deletions (
  storage_key     text        primary key check (storage_key <> ''),
  tenant_id       uuid        not null,
  queued_at       timestamptz not null default now(),
  attempts        integer     not null default 0,
  next_attempt_at timestamptz not null default now(),
  last_error      text
);
create index if not exists storage_deletions_due_idx on resonans_app.storage_deletions (next_attempt_at);

alter table resonans_app.storage_deletions enable row level security;
alter table resonans_app.storage_deletions force row level security;

drop policy if exists storage_deletions_tenant on resonans_app.storage_deletions;
create policy storage_deletions_tenant on resonans_app.storage_deletions
  for all
  using      (tenant_id = resonans_app.scope_uuid('app.tenant_id'))
  with check (tenant_id = resonans_app.scope_uuid('app.tenant_id'));
drop policy if exists storage_deletions_sweep on resonans_app.storage_deletions;
create policy storage_deletions_sweep on resonans_app.storage_deletions
  for all
  using      (resonans_app.scope_text('app.storage_sweep') = 'on')
  with check (resonans_app.scope_text('app.storage_sweep') = 'on');
drop policy if exists storage_deletions_require_scope on resonans_app.storage_deletions;
create policy storage_deletions_require_scope on resonans_app.storage_deletions
  as restrictive for all using ((select resonans_app.require_scope())) with check ((select resonans_app.require_scope()));
