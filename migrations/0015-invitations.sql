-- Invitations: a role waiting for a person who has not logged in yet.
--
-- An administrator invites an email address with a role. When someone first
-- logs in and the identity provider vouches for that address (email_verified),
-- they get the role at once, and the invitation is used up. Nothing here is a
-- secret: the match is on the address the provider verified, so the link an
-- administrator passes on is just the editor's address (ADR 0002).
--
-- The address is stored lower-cased and compared that way. An invitation is
-- never deleted: revoking sets revoked_at, accepting sets accepted_at and
-- accepted_by, and the row stays as the record of who was let in and by whom.
-- Personal data: email (see the README's privacy section).
--
-- Tenant-owned, with the same fail-closed row level security as users: the
-- app.tenant_id GUC must be set, or the query raises.
--
-- No grants here on purpose, as in 0010: the default privileges the setup
-- scripts attach to the migrator cover every table it creates.

create table if not exists resonans_app.invitations (
  id          uuid        primary key default gen_random_uuid(),
  tenant_id   uuid        not null,
  email       text        not null check (email <> '' and email = lower(email) and char_length(email) <= 320),
  role        text        not null check (role in ('viewer', 'editor', 'publisher', 'admin')),
  created_at  timestamptz not null default now(),
  -- The administrator who invited; null when it was not a recorded user.
  created_by  uuid,
  expires_at  timestamptz not null,
  accepted_at timestamptz,
  accepted_by uuid,
  revoked_at  timestamptz,
  constraint invitations_accepted_by check ((accepted_at is null) = (accepted_by is null)),
  constraint invitations_one_end check (accepted_at is null or revoked_at is null)
);

-- At most one open invitation per address and tenant. An expired one is still
-- open here; creating a new invitation revokes it first.
create unique index if not exists invitations_open_email_idx
  on resonans_app.invitations (tenant_id, email)
  where accepted_at is null and revoked_at is null;

create index if not exists invitations_tenant_idx on resonans_app.invitations (tenant_id, created_at);

alter table resonans_app.invitations enable row level security;
alter table resonans_app.invitations force row level security;
create policy invitations_tenant_isolation on resonans_app.invitations
  for all
  using      (tenant_id = current_setting('app.tenant_id', false)::uuid)
  with check (tenant_id = current_setting('app.tenant_id', false)::uuid);
