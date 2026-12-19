-- Upgrade an existing installation to organisations and projects (redesign PR 1,
-- data step). Schema is in 0016; nothing here changes a table's shape.
--
-- What it does, generically -- no organisation, site or person is named here:
--
--   1. Tenants are every distinct tenant id found in any tenant table. A tenant
--      that held only content, or only a webhook, is still a tenant.
--   2. No tenants: nothing is created. Otherwise one organisation, "Default
--      organisation" (address `default`), and one project per tenant with
--      id = tenant id. The project is named after the host of its preview URL,
--      or "Project " and the first 8 characters of the id; the operator renames.
--   3. Per-tenant user rows become people: one person per identity (issuer, sub).
--      The survivor is the earliest row (ties: lowest id) and its id is the
--      person id; name and email come from the most recently signed-in row.
--      Erased rows are never merged. person_legacy_users records the mapping.
--   4. Every role becomes a project membership with the same role and the same
--      status (a person disabled in one tenant stays blocked only there), and
--      everyone with a role becomes an organisation `member`, which grants
--      nothing by itself. With exactly ONE tenant its active admins become the
--      organisation's owners; with several, nobody does (an admin of one project
--      must not become admin of the others) and the operator names owners.
--   5. Invitations become organisation invitations with one grant of the old
--      role. Open ones for the same address in several tenants fold into one
--      with a grant each and the later expiry. Expired ones stay expired.
--   6. Ids recorded before the upgrade -- an API key's creator, an invitation's
--      creator and acceptor, a webhook event's editor -- are repointed from a
--      merged user row to its person.
--
-- Re-runnable: every insert is keyed and skips what exists, so a database that
-- was restored and upgraded again converges to the same result.
--
-- Rows are read across tenants, so this must not be filtered by row level
-- security. A superuser or BYPASSRLS migrator is not; a migrator that only OWNS
-- the tables (deploy/manual-setup.sql) is, because the tables FORCE it. For that
-- role the tables are unforced for the length of this transaction and forced
-- again before it commits; no other session ever sees them unforced.

do $upgrade$
declare
  bypass         boolean;
  t              text;
  touched        text[] := array[
    'documents', 'document_versions', 'assets', 'tenant_settings', 'users', 'user_roles',
    'api_keys', 'invitations', 'webhook_targets', 'webhook_events', 'webhook_deliveries',
    'organisations', 'organisation_slugs', 'projects', 'project_slugs', 'people',
    'org_members', 'project_members', 'org_invitations', 'org_invitation_grants',
    'person_legacy_users'];
  tenant_count   int;
  default_org    uuid;
  rec            record;
  base           text;
  candidate      text;
  n              int;
  people_merged  int;
  memberships    int;
  owners         int;
  invitations_n  int;
begin
  select rolsuper or rolbypassrls into bypass from pg_roles where rolname = current_user;
  if not coalesce(bypass, false) then
    foreach t in array touched loop
      execute format('alter table resonans_app.%I no force row level security', t);
    end loop;
  end if;

  create temporary table upgrade_tenants (tenant_id uuid primary key) on commit drop;
  insert into upgrade_tenants
    select tenant_id from resonans_app.documents
    union select tenant_id from resonans_app.document_versions
    union select tenant_id from resonans_app.assets
    union select tenant_id from resonans_app.tenant_settings
    union select tenant_id from resonans_app.users
    union select tenant_id from resonans_app.user_roles
    union select tenant_id from resonans_app.api_keys
    union select tenant_id from resonans_app.invitations
    union select tenant_id from resonans_app.webhook_targets
    union select tenant_id from resonans_app.webhook_events
    union select tenant_id from resonans_app.webhook_deliveries;
  select count(*) into tenant_count from upgrade_tenants;

  if tenant_count = 0 then
    raise notice 'organisations upgrade: no tenants found, nothing created';
  else
    -- 2. The organisation and the projects.
    select org_id into default_org from resonans_app.organisation_slugs where slug = 'default';
    if default_org is null then
      insert into resonans_app.organisations (name, slug)
        values ('Default organisation', 'default') returning id into default_org;
      insert into resonans_app.organisation_slugs (slug, org_id) values ('default', default_org);
    end if;

    for rec in
      select u.tenant_id,
             substring(coalesce(s.preview_url, '') from '^[A-Za-z][A-Za-z0-9+.-]*://([^/:?#{}]+)') as host
      from upgrade_tenants u
      left join resonans_app.tenant_settings s on s.tenant_id = u.tenant_id
      where not exists (select 1 from resonans_app.projects p where p.id = u.tenant_id)
      order by u.tenant_id
    loop
      insert into resonans_app.projects (id, org_id, name, slug)
        values (rec.tenant_id, default_org,
                coalesce(left(nullif(lower(rec.host), ''), 100), 'Project ' || left(rec.tenant_id::text, 8)),
                '')
        on conflict (id) do nothing;
      base := btrim(left(btrim(regexp_replace(lower(coalesce(rec.host, '')), '[^a-z0-9]+', '-', 'g'), '-'), 36), '-');
      if char_length(base) < 2 then
        base := 'project-' || left(rec.tenant_id::text, 8);
      end if;
      candidate := base;
      n := 1;
      loop
        exit when not exists (select 1 from resonans_app.project_slugs
                              where org_id = default_org and slug = candidate);
        n := n + 1;
        candidate := base || '-' || n;
      end loop;
      insert into resonans_app.project_slugs (org_id, slug, project_id)
        values (default_org, candidate, rec.tenant_id);
      update resonans_app.projects set slug = candidate where id = rec.tenant_id;
    end loop;

    -- 3. People. Survivors first, then erased rows, then the map.
    insert into resonans_app.people (id, issuer, sub, display_name, email, created_at, last_login_at)
      select g.survivor, g.issuer, g.sub, g.display_name, g.email, g.created_at, g.last_login_at
      from (
        select issuer, sub,
               (array_agg(id order by created_at, id))[1] as survivor,
               min(created_at) as created_at,
               max(last_login_at) as last_login_at,
               (array_agg(display_name order by last_login_at desc nulls last, created_at desc, id desc))[1] as display_name,
               (array_agg(email order by last_login_at desc nulls last, created_at desc, id desc))[1] as email
        from resonans_app.users
        where deleted_at is null
        group by issuer, sub
      ) g
      on conflict do nothing;

    insert into resonans_app.people (id, issuer, sub, display_name, email, status, created_at, last_login_at, erased_at)
      select id, 'erased', 'erased:' || id::text, '', null, 'erased', created_at, last_login_at, deleted_at
      from resonans_app.users where deleted_at is not null
      on conflict do nothing;

    insert into resonans_app.person_legacy_users (legacy_user_id, tenant_id, person_id)
      select u.id, u.tenant_id, coalesce(p.id, u.id)
      from resonans_app.users u
      left join resonans_app.people p
        on u.deleted_at is null and p.issuer = u.issuer and p.sub = u.sub
      on conflict do nothing;

    select count(*) into people_merged
      from resonans_app.person_legacy_users where legacy_user_id <> person_id;

    -- 4. Memberships. The organisation row first: a project membership needs it.
    insert into resonans_app.org_members (org_id, person_id, role, status, source)
      select distinct default_org, m.person_id, 'member', 'active', 'migration'
      from resonans_app.user_roles r
      join resonans_app.person_legacy_users m on m.legacy_user_id = r.user_id
      on conflict do nothing;

    insert into resonans_app.project_members (project_id, org_id, person_id, role, status, source)
      select r.tenant_id, p.org_id, m.person_id, r.role, u.status, 'migration'
      from resonans_app.user_roles r
      join resonans_app.users u on u.id = r.user_id and u.tenant_id = r.tenant_id
      join resonans_app.person_legacy_users m on m.legacy_user_id = u.id
      join resonans_app.projects p on p.id = r.tenant_id
      on conflict do nothing;
    select count(*) into memberships from resonans_app.project_members where source = 'migration';

    if tenant_count = 1 then
      update resonans_app.org_members om set role = 'owner'
      where om.org_id = default_org and om.role <> 'owner'
        and om.person_id in (
          select m.person_id
          from resonans_app.user_roles r
          join resonans_app.users u on u.id = r.user_id and u.tenant_id = r.tenant_id
          join resonans_app.person_legacy_users m on m.legacy_user_id = u.id
          where r.role = 'admin' and u.status = 'active' and u.deleted_at is null);
    end if;
    select count(*) into owners from resonans_app.org_members
      where org_id = default_org and role = 'owner' and status = 'active';

    -- 5. Invitations. Open and unexpired ones fold per address.
    create temporary table upgrade_open_invitations on commit drop as
      select * from resonans_app.invitations
      where accepted_at is null and revoked_at is null and expires_at > now();

    insert into resonans_app.org_invitations (id, org_id, email, org_role, created_at, created_by, expires_at)
      select g.id, default_org, g.email, 'member', g.created_at,
             (select person_id from resonans_app.person_legacy_users where legacy_user_id = g.created_by),
             g.expires_at
      from (
        select email,
               (array_agg(id order by expires_at desc, id))[1] as id,
               (array_agg(created_by order by expires_at desc, id))[1] as created_by,
               min(created_at) as created_at,
               max(expires_at) as expires_at
        from upgrade_open_invitations group by email
      ) g
      on conflict do nothing;

    insert into resonans_app.org_invitation_grants (invitation_id, org_id, project_id, role)
      select i.id, default_org, o.tenant_id, o.role
      from upgrade_open_invitations o
      join resonans_app.org_invitations i
        on i.org_id = default_org and i.email = o.email
       and i.accepted_at is null and i.revoked_at is null and i.declined_at is null and i.closed_at is null
      on conflict do nothing;

    insert into resonans_app.org_invitations
        (id, org_id, email, org_role, created_at, created_by, expires_at,
         accepted_at, accepted_by, revoked_at, closed_at)
      select i.id, default_org, i.email, 'member', i.created_at,
             (select person_id from resonans_app.person_legacy_users where legacy_user_id = i.created_by),
             i.expires_at, i.accepted_at,
             coalesce((select person_id from resonans_app.person_legacy_users where legacy_user_id = i.accepted_by), i.accepted_by),
             i.revoked_at,
             case when i.accepted_at is null and i.revoked_at is null then i.expires_at end
      from resonans_app.invitations i
      where not exists (select 1 from upgrade_open_invitations o where o.id = i.id)
      on conflict do nothing;

    insert into resonans_app.org_invitation_grants (invitation_id, org_id, project_id, role)
      select i.id, default_org, i.tenant_id, i.role
      from resonans_app.invitations i
      where not exists (select 1 from upgrade_open_invitations o where o.id = i.id)
      on conflict do nothing;
    select count(*) into invitations_n from resonans_app.org_invitations where org_id = default_org;

    -- 6. Ids recorded before the upgrade.
    update resonans_app.api_keys k set created_by = m.person_id
      from resonans_app.person_legacy_users m
      where m.legacy_user_id = k.created_by and m.person_id <> m.legacy_user_id;
    update resonans_app.webhook_events e set editor = m.person_id::text
      from resonans_app.person_legacy_users m
      where m.legacy_user_id::text = e.editor and m.person_id <> m.legacy_user_id;

    raise notice 'organisations upgrade: % tenant(s) -> projects in organisation %; % user row(s) merged into another person; % project membership(s); % invitation(s); % active owner(s)%',
      tenant_count, default_org, people_merged, memberships, invitations_n, owners,
      case when owners = 0 then ' -- no owner set: run `resotone admin org-owner`' else '' end;
  end if;

  if not coalesce(bypass, false) then
    foreach t in array touched loop
      execute format('alter table resonans_app.%I force row level security', t);
    end loop;
  end if;
end
$upgrade$;
