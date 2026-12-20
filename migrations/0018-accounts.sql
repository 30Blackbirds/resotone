-- Resotone's own accounts (redesign PR 2): a password, the links mailed for
-- confirming an address, signing in and resetting a password, the sessions a
-- sign-in starts, the counters that slow repeated attempts, and the queue the
-- mails wait in.
--
-- An account is a person whose identity is (issuer 'resotone', sub = the
-- account's own id). It is never linked to a person of another issuer by
-- address: the same human signing in through a provider is another person.
--
-- Row level security. These tables belong to the installation, not to a
-- project, and only the accounts service reaches them. It sets app.auth = 'on'
-- (and nothing else reads that setting), so a query from any other part of the
-- server sees none of these rows, and a query with no scope at all raises, as
-- everywhere else. The people of issuer 'resotone' are reachable under the same
-- scope; people of other issuers are not.
--
-- Tokens are stored as their SHA-256, never as themselves. A mail's body holds
-- its link until the mail is sent; the body is cleared then.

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
              nullif(current_setting('app.invitation_link', true), '')) is null then
    raise exception 'no row security scope is set (app.tenant_id, app.org_id, app.person_id, ...)'
      using errcode = '42501';
  end if;
  return true;
end
$$;

-- Whether the accounts service is the one asking.
create or replace function resonans_app.auth_scope() returns boolean
  language sql stable
  as $$ select resonans_app.require_scope() and coalesce(current_setting('app.auth', true), '') = 'on' $$;

create table if not exists resonans_app.accounts (
  person_id     uuid        primary key references resonans_app.people (id) on delete cascade,
  -- The sign-in address, lower case. One account per address.
  email         text        not null check (email = lower(email) and email <> ''),
  -- An argon2id hash in the PHC string format.
  password_hash text        not null,
  confirmed_at  timestamptz,
  created_at    timestamptz not null default now(),
  updated_at    timestamptz not null default now(),
  constraint accounts_email_unique unique (email)
);

create table if not exists resonans_app.auth_links (
  id          uuid        primary key default gen_random_uuid(),
  person_id   uuid        not null references resonans_app.people (id) on delete cascade,
  purpose     text        not null check (purpose in ('confirm', 'sign_in', 'reset', 'email_change')),
  token_hash  bytea       not null,
  -- The address the link was sent to: for email_change, the new address.
  email       text        not null,
  created_at  timestamptz not null default now(),
  expires_at  timestamptz not null,
  used_at     timestamptz,
  constraint auth_links_token_unique unique (token_hash)
);
create index if not exists auth_links_person_idx on resonans_app.auth_links (person_id, purpose);

create table if not exists resonans_app.auth_sessions (
  id           uuid        primary key default gen_random_uuid(),
  person_id    uuid        not null references resonans_app.people (id) on delete cascade,
  token_hash   bytea       not null,
  method       text        not null check (method in ('password', 'email_link', 'confirm', 'invitation')),
  created_at   timestamptz not null default now(),
  expires_at   timestamptz not null,
  ended_at     timestamptz,
  constraint auth_sessions_token_unique unique (token_hash)
);
create index if not exists auth_sessions_person_idx on resonans_app.auth_sessions (person_id) where ended_at is null;

-- One row per throttled key: a hash of what is counted (an address, a source
-- address), never the value itself.
create table if not exists resonans_app.auth_throttle (
  key           bytea       primary key,
  window_start  timestamptz not null,
  count         integer     not null default 0,
  blocked_until timestamptz
);

create table if not exists resonans_app.mail_outbox (
  id              uuid        primary key default gen_random_uuid(),
  kind            text        not null,
  to_addr         text        not null,
  subject         text        not null,
  body            text,
  created_at      timestamptz not null default now(),
  attempts        integer     not null default 0,
  next_attempt_at timestamptz not null default now(),
  lease_until     timestamptz,
  sent_at         timestamptz,
  failed_at       timestamptz,
  last_error      text,
  constraint mail_outbox_one_end check (sent_at is null or failed_at is null)
);
create index if not exists mail_outbox_due_idx on resonans_app.mail_outbox (next_attempt_at)
  where sent_at is null and failed_at is null;

-- An invitation's link: the SHA-256 of the token mailed or handed to the person.
-- Whoever holds the link may read what it invites to, and decline it.
alter table resonans_app.org_invitations add column if not exists link_hash bytea;
create unique index if not exists org_invitations_link_idx on resonans_app.org_invitations (link_hash)
  where link_hash is not null;

do $$
declare t text;
begin
  foreach t in array array['accounts', 'auth_links', 'auth_sessions', 'auth_throttle', 'mail_outbox'] loop
    execute format('alter table resonans_app.%I enable row level security', t);
    execute format('alter table resonans_app.%I force row level security', t);
    execute format('drop policy if exists %I on resonans_app.%I', t || '_auth', t);
    execute format('create policy %I on resonans_app.%I for all using (resonans_app.auth_scope()) with check (resonans_app.auth_scope())',
                   t || '_auth', t);
    -- As on every other table: no scope at all raises, rather than reading as empty.
    execute format('drop policy if exists %I on resonans_app.%I', t || '_require_scope', t);
    execute format('create policy %I on resonans_app.%I as restrictive for all using ((select resonans_app.require_scope())) with check ((select resonans_app.require_scope()))',
                   t || '_require_scope', t);
  end loop;
end
$$;

-- The accounts service creates and changes the people of its own issuer, and
-- reads people (an account's own record) under the same scope.
drop policy if exists people_auth_read on resonans_app.people;
create policy people_auth_read on resonans_app.people
  for select using (resonans_app.auth_scope() and issuer = 'resotone');
drop policy if exists people_auth_insert on resonans_app.people;
create policy people_auth_insert on resonans_app.people
  for insert with check (resonans_app.auth_scope() and issuer = 'resotone');
drop policy if exists people_auth_update on resonans_app.people;
create policy people_auth_update on resonans_app.people
  for update using (resonans_app.auth_scope() and issuer = 'resotone')
  with check (resonans_app.auth_scope() and issuer = 'resotone');

-- app.invitation_link: the hex SHA-256 of an invitation link. It shows that one
-- invitation, its grants, the names of its organisation and projects, and the
-- name of the person who sent it; and lets it be declined.
create or replace function resonans_app.invitation_link() returns bytea
  language sql stable
  as $$ select decode(resonans_app.scope_text('app.invitation_link'), 'hex') $$;

drop policy if exists org_invitations_link on resonans_app.org_invitations;
create policy org_invitations_link on resonans_app.org_invitations
  for all using (link_hash = resonans_app.invitation_link())
  with check (link_hash = resonans_app.invitation_link());
drop policy if exists org_invitation_grants_link on resonans_app.org_invitation_grants;
create policy org_invitation_grants_link on resonans_app.org_invitation_grants
  for select using (exists (select 1 from resonans_app.org_invitations i
                            where i.id = org_invitation_grants.invitation_id
                              and i.link_hash = resonans_app.invitation_link()));
drop policy if exists organisations_link on resonans_app.organisations;
create policy organisations_link on resonans_app.organisations
  for select using (exists (select 1 from resonans_app.org_invitations i
                            where i.org_id = organisations.id
                              and i.link_hash = resonans_app.invitation_link()));
drop policy if exists projects_link on resonans_app.projects;
create policy projects_link on resonans_app.projects
  for select using (exists (select 1 from resonans_app.org_invitation_grants g
                            join resonans_app.org_invitations i on i.id = g.invitation_id
                            where g.project_id = projects.id
                              and i.link_hash = resonans_app.invitation_link()));
drop policy if exists people_link on resonans_app.people;
create policy people_link on resonans_app.people
  for select using (exists (select 1 from resonans_app.org_invitations i
                            where i.created_by = people.id
                              and i.link_hash = resonans_app.invitation_link()));
