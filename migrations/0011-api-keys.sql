-- API keys: credentials for non-interactive clients of the editor API.
--
-- A key belongs to one tenant and carries one role. The key itself is shown once,
-- when it is created; this table holds only a SHA-256 of its secret part, which
-- is 32 random bytes, so the hash cannot be searched for the secret. A key is
-- never deleted: revoking sets revoked_at, and the row stays as the record of
-- what existed and who made it.
--
-- `admin` is not a role a key can hold, here as well as in the code: a key that
-- could manage users or create more keys would turn one leaked secret into a
-- standing foothold.
--
-- Tenant-owned, with the same fail-closed row level security as users: the
-- app.tenant_id GUC must be set, or the query raises. A request authenticating
-- with a key names its tenant inside the key, and the lookup runs under that
-- tenant, so a key can only ever be found in the tenant it was created in.
--
-- No grants here on purpose, as in 0010: the default privileges the setup
-- scripts attach to the migrator cover every table it creates.

create table if not exists resonans_app.api_keys (
  id           uuid        primary key default gen_random_uuid(),
  tenant_id    uuid        not null,
  name         text        not null check (name <> '' and char_length(name) <= 100),
  role         text        not null check (role in ('viewer', 'editor', 'publisher')),
  secret_hash  bytea       not null check (octet_length(secret_hash) = 32),
  created_at   timestamptz not null default now(),
  -- The user who created the key; null when it was not a recorded user.
  created_by   uuid,
  last_used_at timestamptz,
  expires_at   timestamptz,
  revoked_at   timestamptz
);

create index if not exists api_keys_tenant_idx on resonans_app.api_keys (tenant_id, created_at);

alter table resonans_app.api_keys enable row level security;
alter table resonans_app.api_keys force row level security;
create policy api_keys_tenant_isolation on resonans_app.api_keys
  for all
  using      (tenant_id = current_setting('app.tenant_id', false)::uuid)
  with check (tenant_id = current_setting('app.tenant_id', false)::uuid);
