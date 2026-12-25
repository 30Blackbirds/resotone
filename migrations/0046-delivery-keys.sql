-- Read-only keys for the delivery API, beside the keys for scripts and agents.
--
-- A row holds an access or a role, never both. `access` says what a delivery
-- key reads: published content, or drafts as well. Its role is 'none', which
-- grants nothing in the editor API, so the two kinds cannot stand in for each
-- other whichever release reads the row.
--
-- `key_hint` is the last four characters of the key, for telling keys apart in
-- a list. The other 39 characters of the secret stay unknown (it is hashed).
--
-- A delivery key's name is used once among the project's live delivery keys;
-- revoking a key frees its name.
--
-- No grants and no policy here: the table's own from 0013 cover the columns.
alter table resonans_app.api_keys
  add column if not exists access   text check (access in ('published', 'preview')),
  add column if not exists key_hint text check (char_length(key_hint) = 4),
  drop constraint if exists api_keys_role_check,
  drop constraint if exists api_keys_access_or_role,
  add constraint api_keys_role_check check (role in ('none', 'viewer', 'editor', 'publisher')),
  add constraint api_keys_access_or_role check ((access is null) = (role <> 'none'));

create unique index if not exists api_keys_delivery_name_idx
  on resonans_app.api_keys (tenant_id, lower(name))
  where access is not null and revoked_at is null;
