-- Activity: who changed what, in a project and in an organisation (US-R341).
--
-- Every change writes its entry in its own transaction (internal/activity), so
-- there is an entry exactly when the change happened. An entry has ids, the
-- name of the action, a title as it was at that moment, and small details. It
-- never has the value of a field, a secret, or a person's name or address.
--
-- An entry belongs to a project (tenant_id) or to an organisation (org_id),
-- never to both. What an organisation has to know about a project, such as
-- its deletion, is the organisation's entry with the project as its target: it
-- stays when the project is purged, which removes the rows with its tenant_id.
--
-- Nobody changes an entry: there is no policy for update. The server removes
-- entries after the installation's retention period, under
-- app.activity_sweep = 'on', which nothing else sets.
--
-- For someone writing SQL by hand: person_id has no foreign key, and target_id
-- may be the id of something that is gone. kind and action are the names in
-- internal/activity/actions.go.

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
              nullif(current_setting('app.storage_sweep', true), ''),
              nullif(current_setting('app.activity_sweep', true), '')) is null then
    raise exception 'no row security scope is set (app.tenant_id, app.org_id, app.person_id, ...)'
      using errcode = '42501';
  end if;
  return true;
end
$$;

create table resonans_app.activity (
  id          uuid        primary key default gen_random_uuid(),
  tenant_id   uuid,
  org_id      uuid,
  -- The clock, not the transaction's start: two entries of one change keep
  -- their order.
  at          timestamptz not null default clock_timestamp(),
  person_id   uuid,
  actor       text        not null check (actor in ('person', 'api_key', 'schedule', 'system')),
  action      text        not null check (action <> ''),
  kind        text        not null check (kind <> ''),
  target_type text        not null check (target_type <> ''),
  target_id   uuid        not null,
  title       text        not null default '',
  details     jsonb       not null default '{}',
  check (num_nonnulls(tenant_id, org_id) = 1)
);

-- Newest first, with (at, id) as the cursor; alone, by kind and by person.
create index activity_project_idx on resonans_app.activity (tenant_id, at desc, id desc) where tenant_id is not null;
create index activity_kind_idx on resonans_app.activity (tenant_id, kind, at desc, id desc) where tenant_id is not null;
create index activity_person_idx on resonans_app.activity (tenant_id, person_id, at desc, id desc) where tenant_id is not null;
create index activity_org_idx on resonans_app.activity (org_id, at desc, id desc) where org_id is not null;
-- For the clean-up.
create index activity_at_idx on resonans_app.activity (at);

-- Publishes per day.
create index activity_publish_idx on resonans_app.activity (tenant_id, at)
  where action in ('document.published', 'global.published');

-- A failed call is an entry, and waits until somebody deals with it.
--
-- webhook_deliveries.pages       the pages whose publish the call tells of, the
--                                newest first
-- webhook_targets.failed_call    the call that was given up ({at, status}),
--                                null when none was or it has been dealt with
alter table resonans_app.webhook_deliveries add column pages uuid[] not null default '{}';
alter table resonans_app.webhook_targets add column failed_call jsonb;

-- The publishes of the last 90 days, from the pages' history, so a feed is not
-- empty after the upgrade. The person is named only where the history names one
-- we know. A global setting is its component, as in the entries the server
-- writes. The tables read here have forced row level security, which holds for
-- a migrator that is no superuser too: it is lifted while they are read.
do $backfill$
declare
  bypass boolean;
  source text;
  sources constant text[] := array['document_versions', 'documents', 'components', 'people', 'person_legacy_users', 'api_keys'];
begin
  select rolsuper or rolbypassrls into bypass from pg_roles where rolname = current_user;
  if not coalesce(bypass, false) then
    foreach source in array sources loop
      execute format('alter table resonans_app.%I no force row level security', source);
    end loop;
  end if;

  insert into resonans_app.activity (tenant_id, at, person_id, actor, action, kind, target_type, target_id, title)
  select v.tenant_id, v.created_at, coalesce(p.id, l.person_id, k.created_by),
         case when v.action = 'scheduled_publish' then 'schedule'
              when v.editor like 'apikey:%' then 'api_key'
              else 'person' end,
         case when g.id is not null then 'global.published' else 'document.published' end,
         case when g.id is not null then 'settings' else 'pages' end,
         case when g.id is not null then 'global' else 'document' end,
         coalesce(g.id, v.document_id), left(coalesce(g.name, v.title), 200)
  from resonans_app.document_versions v
  join resonans_app.documents d on d.id = v.document_id and d.tenant_id = v.tenant_id
  left join resonans_app.components g on g.tenant_id = d.tenant_id and g.name = d.type and g.kind = 'global'
  left join resonans_app.people p on p.id::text = v.editor
  left join resonans_app.person_legacy_users l on l.legacy_user_id::text = v.editor and l.tenant_id = v.tenant_id
  left join resonans_app.api_keys k on 'apikey:' || k.id::text = v.editor and k.tenant_id = v.tenant_id
  where v.action in ('published', 'scheduled_publish') and v.created_at > now() - interval '90 days';

  if not coalesce(bypass, false) then
    foreach source in array sources loop
      execute format('alter table resonans_app.%I force row level security', source);
    end loop;
  end if;
end
$backfill$;

alter table resonans_app.activity enable row level security;
alter table resonans_app.activity force row level security;

create policy activity_require_scope on resonans_app.activity
  as restrictive for all using ((select resonans_app.require_scope())) with check ((select resonans_app.require_scope()));

create policy activity_project_read on resonans_app.activity for select
  using (tenant_id = resonans_app.scope_uuid('app.tenant_id'));
create policy activity_project_write on resonans_app.activity for insert
  with check (tenant_id = resonans_app.scope_uuid('app.tenant_id'));
create policy activity_project_delete on resonans_app.activity for delete
  using (tenant_id = resonans_app.scope_uuid('app.tenant_id'));

create policy activity_org_read on resonans_app.activity for select
  using (org_id = resonans_app.scope_uuid('app.org_id'));
create policy activity_org_write on resonans_app.activity for insert
  with check (org_id = resonans_app.scope_uuid('app.org_id'));
create policy activity_org_delete on resonans_app.activity for delete
  using (org_id = resonans_app.scope_uuid('app.org_id'));

create policy activity_sweep_read on resonans_app.activity for select
  using (resonans_app.scope_text('app.activity_sweep') = 'on');
create policy activity_sweep_delete on resonans_app.activity for delete
  using (resonans_app.scope_text('app.activity_sweep') = 'on');
