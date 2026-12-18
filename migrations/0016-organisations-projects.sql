-- Organisations, projects, people and memberships (redesign PR 1, schema only).
--
-- The model:
--   * A project is what the code has called a tenant. projects.id IS the tenant
--     id, so every content row, key, webhook, setting and storage prefix keeps
--     its key and its row level security. Nothing is copied or rewritten.
--   * An organisation holds projects and people. Its id is minted here; it is a
--     separate id space from anything an identity provider issues.
--   * A person is one record per identity (issuer, sub) for the whole
--     installation. Memberships say what a person may do in an organisation and
--     in a project. Roles are read from these tables on every request.
--
-- This file creates tables and policies and moves no data (0017 does that), so
-- it takes no lock on any existing table.
--
-- Row level security. Every table below is enabled AND forced. The existing
-- tables are scoped by one setting, app.tenant_id, and raise when it is unset.
-- These tables are reached from several scopes, each a setting the server sets
-- inside one transaction after it has checked who is asking:
--
--   app.tenant_id         one project (and, for management, with app.org_id)
--   app.org_id            one organisation
--   app.person_id         one person's own rows: "my organisations and projects"
--   app.identity_issuer   the identity being signed in, to find or create the
--   app.identity_sub      person record
--   app.person_email      a provider-verified address: invitations sent to it
--   app.invitation_probe  'on': whether ANY open invitation exists (no rows read
--                         by the server but the existence answer)
--   app.operator          'on': the operator command line resolving an address
--                         to an id (organisations and projects, names only)
--
-- Every policy compares a row's own columns with a setting, or looks into
-- org_members / project_members / org_invitations / org_invitation_grants, which
-- never look back into organisations, projects or people. That keeps the policies free of cycles (Postgres refuses a policy that
-- reaches back into its own table through another one).
--
-- An unset scope sees nothing. When no scope at all is set, the scope helpers and
-- a RESTRICTIVE policy on every table call resonans_app.require_scope(), which
-- raises, so a query that forgot to set one fails loudly instead of returning an
-- empty answer that looks like "no data" -- the same failure the tenant tables
-- give.
--
-- No grants here on purpose, as in 0010: the default privileges the setup scripts
-- attach to the migrator give the app role select/insert/update/delete on every
-- table it creates.

-- Raises unless at least one scope is set. The scope helpers below call it, and
-- so does a restrictive policy on every table of this file.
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
              nullif(current_setting('app.operator', true), '')) is null then
    raise exception 'no row security scope is set (app.tenant_id, app.org_id, app.person_id, ...)'
      using errcode = '42501';
  end if;
  return true;
end
$$;

-- A setting as a uuid, or null when it is unset or empty. An invalid uuid raises,
-- which is the failure we want. Each helper first raises when no scope at all is
-- set: a restrictive policy alone is not enough, because the planner turns
-- `org_id = scope_uuid('app.org_id')` into an index condition, an unset scope
-- then matches no row, and a per-row check never runs. Measured: an unscoped
-- count(*) on org_members answered 0 instead of raising. The helper is in the
-- index condition itself, so it runs once per scan, rows or not.
create or replace function resonans_app.scope_uuid(setting text) returns uuid
  language sql stable
  as $$ select case when resonans_app.require_scope() then nullif(current_setting(setting, true), '')::uuid end $$;

create or replace function resonans_app.scope_text(setting text) returns text
  language sql stable
  as $$ select case when resonans_app.require_scope() then nullif(current_setting(setting, true), '') end $$;

-- ---------------------------------------------------------------------------
-- Tables
-- ---------------------------------------------------------------------------

create table if not exists resonans_app.organisations (
  id         uuid        primary key default gen_random_uuid(),
  name       text        not null check (char_length(name) between 1 and 100 and name = btrim(name)),
  -- The current address. Every address an organisation ever had is also in
  -- organisation_slugs, which is what keeps it from being given to anyone else.
  slug       text        not null,
  -- Bumped on every change; the entity tag of If-Match.
  version    integer     not null default 1,
  created_at timestamptz not null default now(),
  created_by uuid,
  updated_at timestamptz not null default now(),
  updated_by uuid,
  -- Soft delete: hidden from everyone but its owners and the operator.
  deleted_at timestamptz
);

-- Every address ever used by an organisation, installation-wide. An address is
-- never released: a bookmark or a link with an old address can never name
-- somebody else's organisation.
create table if not exists resonans_app.organisation_slugs (
  slug       text        primary key
                         check (slug ~ '^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])?$' and char_length(slug) >= 2),
  org_id     uuid        not null references resonans_app.organisations (id),
  created_at timestamptz not null default now()
);
create index if not exists organisation_slugs_org_idx on resonans_app.organisation_slugs (org_id);

create table if not exists resonans_app.projects (
  -- No default: the id is minted by the server, or adopted by the operator, and
  -- it is the tenant id every other table is keyed by.
  id         uuid        primary key,
  org_id     uuid        not null references resonans_app.organisations (id),
  name       text        not null check (char_length(name) between 1 and 100 and name = btrim(name)),
  slug       text        not null,
  version    integer     not null default 1,
  created_at timestamptz not null default now(),
  created_by uuid,
  updated_at timestamptz not null default now(),
  updated_by uuid,
  deleted_at timestamptz,
  -- Target of project_members' composite key, so a project membership always
  -- names the organisation the project is in right now.
  constraint projects_id_org_unique unique (id, org_id)
);
create index if not exists projects_org_idx on resonans_app.projects (org_id);

-- Every address a project ever had, per organisation. Unique inside an
-- organisation, reserved after a rename, a delete or a move out.
create table if not exists resonans_app.project_slugs (
  org_id     uuid        not null references resonans_app.organisations (id),
  slug       text        not null
                         check (slug ~ '^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])?$' and char_length(slug) >= 2),
  project_id uuid        not null references resonans_app.projects (id),
  created_at timestamptz not null default now(),
  primary key (org_id, slug)
);
create index if not exists project_slugs_project_idx on resonans_app.project_slugs (project_id);

-- One person per identity for the whole installation. No credentials: the
-- identity provider authenticates. Personal data: sub, display_name, email,
-- last_login_at (README, privacy).
create table if not exists resonans_app.people (
  id            uuid        primary key default gen_random_uuid(),
  issuer        text        not null check (issuer <> ''),
  sub           text        not null check (sub <> ''),
  display_name  text        not null default '',
  email         text,
  -- 'erased' only after the person's data was erased: the row stays so authorship
  -- keeps resolving, the identity is replaced, and it can never sign in again.
  -- Being blocked is a property of a membership, not of the person.
  status        text        not null default 'active' check (status in ('active', 'erased')),
  created_at    timestamptz not null default now(),
  last_login_at timestamptz,
  erased_at     timestamptz,
  constraint people_identity_unique unique (issuer, sub),
  constraint people_erased check ((status = 'erased') = (erased_at is not null))
);

create table if not exists resonans_app.org_members (
  org_id     uuid        not null references resonans_app.organisations (id),
  person_id  uuid        not null references resonans_app.people (id),
  role       text        not null check (role in ('owner', 'admin', 'member')),
  -- Disabled blocks the person in this organisation and every project in it,
  -- and nowhere else.
  status     text        not null default 'active' check (status in ('active', 'disabled')),
  -- How the membership came to be; 'claim' is reserved for a later mapping from
  -- a provider's organisation claim (OQ-14).
  source     text        not null default 'manual'
                         check (source in ('manual', 'invitation', 'migration', 'operator', 'creator', 'claim')),
  created_at timestamptz not null default now(),
  created_by uuid,
  updated_at timestamptz not null default now(),
  updated_by uuid,
  primary key (org_id, person_id)
);
create index if not exists org_members_person_idx on resonans_app.org_members (person_id);
create index if not exists org_members_role_idx on resonans_app.org_members (org_id, role) where status = 'active';

create table if not exists resonans_app.project_members (
  project_id uuid        not null,
  -- The project's organisation, kept in step by the foreign key below: a move
  -- updates it, and the second key then requires the person to be a member of
  -- the organisation the project is in. Removing someone from the organisation
  -- removes their project memberships in it, in the same statement.
  org_id     uuid        not null,
  person_id  uuid        not null references resonans_app.people (id),
  role       text        not null check (role in ('viewer', 'editor', 'publisher', 'developer', 'admin')),
  status     text        not null default 'active' check (status in ('active', 'disabled')),
  source     text        not null default 'manual'
                         check (source in ('manual', 'invitation', 'migration', 'operator', 'creator', 'claim')),
  created_at timestamptz not null default now(),
  created_by uuid,
  updated_at timestamptz not null default now(),
  updated_by uuid,
  primary key (project_id, person_id),
  constraint project_members_project_fk foreign key (project_id, org_id)
    references resonans_app.projects (id, org_id) on update cascade,
  constraint project_members_org_member_fk foreign key (org_id, person_id)
    references resonans_app.org_members (org_id, person_id) on update cascade on delete cascade
);
create index if not exists project_members_person_idx on resonans_app.project_members (person_id);
create index if not exists project_members_org_idx on resonans_app.project_members (org_id, person_id);

-- An invitation to an organisation, optionally with a role in some of its
-- projects (grants). It names an address, not a person: whoever signs in with
-- that address, verified by the provider, may accept it.
create table if not exists resonans_app.org_invitations (
  id          uuid        primary key default gen_random_uuid(),
  org_id      uuid        not null references resonans_app.organisations (id),
  email       text        not null check (email <> '' and email = lower(email) and char_length(email) <= 320),
  org_role    text        not null default 'member' check (org_role in ('owner', 'admin', 'member')),
  created_at  timestamptz not null default now(),
  created_by  uuid,
  expires_at  timestamptz not null,
  accepted_at timestamptz,
  accepted_by uuid,
  revoked_at  timestamptz,
  declined_at timestamptz,
  -- Closed because it had expired (a new invitation for the address replaced
  -- it). Its status stays "expired".
  closed_at   timestamptz,
  constraint org_invitations_accepted_by check ((accepted_at is null) = (accepted_by is null)),
  constraint org_invitations_one_end check (
    (accepted_at is not null)::int + (revoked_at is not null)::int
      + (declined_at is not null)::int + (closed_at is not null)::int <= 1)
);
create unique index if not exists org_invitations_open_email_idx
  on resonans_app.org_invitations (org_id, email)
  where accepted_at is null and revoked_at is null and declined_at is null and closed_at is null;
create index if not exists org_invitations_email_idx on resonans_app.org_invitations (email)
  where accepted_at is null and revoked_at is null and declined_at is null and closed_at is null;
create index if not exists org_invitations_org_idx on resonans_app.org_invitations (org_id, created_at);

create table if not exists resonans_app.org_invitation_grants (
  invitation_id uuid not null references resonans_app.org_invitations (id) on delete cascade,
  -- The invitation's organisation. A grant whose project has since moved to
  -- another organisation, or was deleted, is skipped at acceptance.
  org_id        uuid not null references resonans_app.organisations (id),
  project_id    uuid not null references resonans_app.projects (id),
  role          text not null check (role in ('viewer', 'editor', 'publisher', 'developer', 'admin')),
  primary key (invitation_id, project_id)
);

-- Which per-tenant user row (0010) became which person (0017). Kept so ids that
-- were recorded before the upgrade (an API key's creator, a webhook event's
-- editor) can still be resolved, and so the upgrade can be audited.
create table if not exists resonans_app.person_legacy_users (
  legacy_user_id uuid primary key,
  tenant_id      uuid not null,
  person_id      uuid not null references resonans_app.people (id)
);

-- ---------------------------------------------------------------------------
-- Row level security
-- ---------------------------------------------------------------------------

alter table resonans_app.organisations          enable row level security;
alter table resonans_app.organisations          force row level security;
alter table resonans_app.organisation_slugs     enable row level security;
alter table resonans_app.organisation_slugs     force row level security;
alter table resonans_app.projects               enable row level security;
alter table resonans_app.projects               force row level security;
alter table resonans_app.project_slugs          enable row level security;
alter table resonans_app.project_slugs          force row level security;
alter table resonans_app.people                 enable row level security;
alter table resonans_app.people                 force row level security;
alter table resonans_app.org_members            enable row level security;
alter table resonans_app.org_members            force row level security;
alter table resonans_app.project_members        enable row level security;
alter table resonans_app.project_members        force row level security;
alter table resonans_app.org_invitations        enable row level security;
alter table resonans_app.org_invitations        force row level security;
alter table resonans_app.org_invitation_grants  enable row level security;
alter table resonans_app.org_invitation_grants  force row level security;
alter table resonans_app.person_legacy_users    enable row level security;
alter table resonans_app.person_legacy_users    force row level security;

-- Restrictive: no scope at all raises, on every table.
create policy organisations_require_scope on resonans_app.organisations
  as restrictive for all using ((select resonans_app.require_scope())) with check ((select resonans_app.require_scope()));
create policy organisation_slugs_require_scope on resonans_app.organisation_slugs
  as restrictive for all using ((select resonans_app.require_scope())) with check ((select resonans_app.require_scope()));
create policy projects_require_scope on resonans_app.projects
  as restrictive for all using ((select resonans_app.require_scope())) with check ((select resonans_app.require_scope()));
create policy project_slugs_require_scope on resonans_app.project_slugs
  as restrictive for all using ((select resonans_app.require_scope())) with check ((select resonans_app.require_scope()));
create policy people_require_scope on resonans_app.people
  as restrictive for all using ((select resonans_app.require_scope())) with check ((select resonans_app.require_scope()));
create policy org_members_require_scope on resonans_app.org_members
  as restrictive for all using ((select resonans_app.require_scope())) with check ((select resonans_app.require_scope()));
create policy project_members_require_scope on resonans_app.project_members
  as restrictive for all using ((select resonans_app.require_scope())) with check ((select resonans_app.require_scope()));
create policy org_invitations_require_scope on resonans_app.org_invitations
  as restrictive for all using ((select resonans_app.require_scope())) with check ((select resonans_app.require_scope()));
create policy org_invitation_grants_require_scope on resonans_app.org_invitation_grants
  as restrictive for all using ((select resonans_app.require_scope())) with check ((select resonans_app.require_scope()));
create policy person_legacy_users_require_scope on resonans_app.person_legacy_users
  as restrictive for all using ((select resonans_app.require_scope())) with check ((select resonans_app.require_scope()));

-- org_members and project_members look into nothing: they are the leaves the
-- other policies may look into.
create policy org_members_org on resonans_app.org_members
  for all
  using      (org_id = resonans_app.scope_uuid('app.org_id'))
  with check (org_id = resonans_app.scope_uuid('app.org_id'));
create policy org_members_self on resonans_app.org_members
  for select
  using (person_id = resonans_app.scope_uuid('app.person_id'));

create policy project_members_project on resonans_app.project_members
  for all
  using      (project_id = resonans_app.scope_uuid('app.tenant_id'))
  with check (project_id = resonans_app.scope_uuid('app.tenant_id'));
create policy project_members_org on resonans_app.project_members
  for all
  using      (org_id = resonans_app.scope_uuid('app.org_id'))
  with check (org_id = resonans_app.scope_uuid('app.org_id'));
create policy project_members_self on resonans_app.project_members
  for select
  using (person_id = resonans_app.scope_uuid('app.person_id'));

create policy organisations_org on resonans_app.organisations
  for all
  using      (id = resonans_app.scope_uuid('app.org_id'))
  with check (id = resonans_app.scope_uuid('app.org_id'));
-- A person sees the organisations they are a member of.
create policy organisations_member on resonans_app.organisations
  for select
  using (exists (select 1 from resonans_app.org_members m
                 where m.org_id = organisations.id
                   and m.person_id = resonans_app.scope_uuid('app.person_id')));
-- The invited person sees the name of an organisation that invited their
-- verified address, so the invitation can say who it is from.
create policy organisations_invited on resonans_app.organisations
  for select
  using (exists (select 1 from resonans_app.org_invitations i
                 where i.org_id = organisations.id
                   and i.email = resonans_app.scope_text('app.person_email')));
create policy organisations_operator on resonans_app.organisations
  for select
  using (resonans_app.scope_text('app.operator') = 'on');

create policy organisation_slugs_org on resonans_app.organisation_slugs
  for all
  using      (org_id = resonans_app.scope_uuid('app.org_id'))
  with check (org_id = resonans_app.scope_uuid('app.org_id'));
create policy organisation_slugs_operator on resonans_app.organisation_slugs
  for select
  using (resonans_app.scope_text('app.operator') = 'on');

create policy projects_project on resonans_app.projects
  for all
  using      (id = resonans_app.scope_uuid('app.tenant_id'))
  with check (id = resonans_app.scope_uuid('app.tenant_id'));
create policy projects_org on resonans_app.projects
  for all
  using      (org_id = resonans_app.scope_uuid('app.org_id'))
  with check (org_id = resonans_app.scope_uuid('app.org_id'));
-- A person sees the projects they hold a role in, and every project of an
-- organisation they own or administer (implicit project admin). An organisation
-- member sees no other project, not even by name.
create policy projects_member on resonans_app.projects
  for select
  using (
    exists (select 1 from resonans_app.project_members pm
            where pm.project_id = projects.id
              and pm.person_id = resonans_app.scope_uuid('app.person_id'))
    or exists (select 1 from resonans_app.org_members om
               where om.org_id = projects.org_id
                 and om.person_id = resonans_app.scope_uuid('app.person_id')
                 and om.role in ('owner', 'admin')));
-- Likewise the names of the projects an invitation to them grants a role in.
create policy projects_invited on resonans_app.projects
  for select
  using (exists (select 1 from resonans_app.org_invitation_grants g
                 where g.project_id = projects.id
                   and exists (select 1 from resonans_app.org_invitations i
                               where i.id = g.invitation_id
                                 and i.email = resonans_app.scope_text('app.person_email'))));
create policy projects_operator on resonans_app.projects
  for select
  using (resonans_app.scope_text('app.operator') = 'on');

create policy project_slugs_org on resonans_app.project_slugs
  for all
  using      (org_id = resonans_app.scope_uuid('app.org_id'))
  with check (org_id = resonans_app.scope_uuid('app.org_id'));
create policy project_slugs_project on resonans_app.project_slugs
  for all
  using      (project_id = resonans_app.scope_uuid('app.tenant_id'))
  with check (project_id = resonans_app.scope_uuid('app.tenant_id'));
create policy project_slugs_operator on resonans_app.project_slugs
  for select
  using (resonans_app.scope_text('app.operator') = 'on');

-- People: one's own row; the identity being signed in; and the members of the
-- organisation or project in scope. Nobody can list the installation's people.
create policy people_self on resonans_app.people
  for all
  using      (id = resonans_app.scope_uuid('app.person_id'))
  with check (id = resonans_app.scope_uuid('app.person_id'));
create policy people_identity on resonans_app.people
  for all
  using      (issuer = resonans_app.scope_text('app.identity_issuer')
              and sub = resonans_app.scope_text('app.identity_sub'))
  with check (issuer = resonans_app.scope_text('app.identity_issuer')
              and sub = resonans_app.scope_text('app.identity_sub'));
create policy people_org on resonans_app.people
  for select
  using (exists (select 1 from resonans_app.org_members m
                 where m.person_id = people.id
                   and m.org_id = resonans_app.scope_uuid('app.org_id')));
create policy people_project on resonans_app.people
  for select
  using (exists (select 1 from resonans_app.project_members m
                 where m.person_id = people.id
                   and m.project_id = resonans_app.scope_uuid('app.tenant_id')));

create policy org_invitations_org on resonans_app.org_invitations
  for all
  using      (org_id = resonans_app.scope_uuid('app.org_id'))
  with check (org_id = resonans_app.scope_uuid('app.org_id'));
-- The invited person reads the invitations sent to their verified address.
-- Accepting and declining are written under the organisation's scope.
create policy org_invitations_addressee on resonans_app.org_invitations
  for select
  using (email = resonans_app.scope_text('app.person_email'));
-- "Is there any open invitation at all": the cheap question asked before the
-- provider is asked for an address. Open rows only.
create policy org_invitations_probe on resonans_app.org_invitations
  for select
  using (resonans_app.scope_text('app.invitation_probe') = 'on'
         and accepted_at is null and revoked_at is null and declined_at is null
         and closed_at is null and expires_at > now());

create policy org_invitation_grants_org on resonans_app.org_invitation_grants
  for all
  using      (org_id = resonans_app.scope_uuid('app.org_id'))
  with check (org_id = resonans_app.scope_uuid('app.org_id'));
create policy org_invitation_grants_addressee on resonans_app.org_invitation_grants
  for select
  using (exists (select 1 from resonans_app.org_invitations i
                 where i.id = org_invitation_grants.invitation_id
                   and i.email = resonans_app.scope_text('app.person_email')));

create policy person_legacy_users_tenant on resonans_app.person_legacy_users
  for select
  using (tenant_id = resonans_app.scope_uuid('app.tenant_id'));
