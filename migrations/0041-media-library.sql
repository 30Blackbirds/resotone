-- The media library (redesign PR 9): folders, and the details a file carries
-- wherever it is used (alt text, copyright, focus point, tags).
--
-- Folders are one level deep, as in the prototype. A file is in at most one
-- folder, or at the top level ("All media" shows every file). A folder name is
-- unique within the project, ignoring case.
--
-- Deleting a folder never deletes a file: the server refuses while a live file
-- is in it (409 with the count), and moves files that are in the bin to the top
-- level in the same transaction. The foreign key is the guard behind that.
--
-- The focus point lives in the existing `hotspot` column as {"x":0..1,"y":0..1}
-- ({} when unset), so nothing is copied.
--
-- `search_text` holds the file name, alt text and tags lowercased and without
-- accents, written by the server on every change, so search ignores case and
-- accents without the unaccent extension (which needs a superuser to install).
-- Files uploaded before this migration have an empty search_text; search falls
-- back to their lowercased file name, so nothing is backfilled here (an UPDATE
-- would meet the RLS policy as a least-privilege migrator, with no project set).

create table if not exists resonans_app.asset_folders (
  id          uuid        primary key default gen_random_uuid(),
  tenant_id   uuid        not null,
  name        text        not null check (char_length(name) between 1 and 80),
  created_at  timestamptz not null default now(),
  updated_at  timestamptz not null default now(),
  unique (tenant_id, id)
);

create unique index if not exists asset_folders_tenant_name_uniq
  on resonans_app.asset_folders (tenant_id, lower(name));

alter table resonans_app.asset_folders enable row level security;
alter table resonans_app.asset_folders force row level security;

drop policy if exists asset_folders_tenant_isolation on resonans_app.asset_folders;
create policy asset_folders_tenant_isolation on resonans_app.asset_folders
  for all
  using      (tenant_id = current_setting('app.tenant_id', false)::uuid)
  with check (tenant_id = current_setting('app.tenant_id', false)::uuid);

alter table resonans_app.assets
  add column if not exists folder_id   uuid,
  add column if not exists alt         text        not null default '',
  add column if not exists copyright   text        not null default '',
  add column if not exists tags        text[]      not null default '{}',
  add column if not exists search_text text        not null default '',
  add column if not exists updated_at  timestamptz not null default now();

-- Composite, so a file can never point at another project's folder.
--
-- `not valid`: validating scans the existing rows with a query that the RLS
-- policy applies to, and a least-privilege migrator has no project set, so it
-- fails. There is nothing to validate: folder_id was added above and is null
-- in every row. New and updated rows are checked as with any foreign key.
alter table resonans_app.assets
  drop constraint if exists assets_folder_fk;
alter table resonans_app.assets
  add constraint assets_folder_fk
  foreign key (tenant_id, folder_id)
  references resonans_app.asset_folders (tenant_id, id)
  not valid;

-- The folder view of the library.
create index if not exists assets_tenant_folder_live_idx
  on resonans_app.assets (tenant_id, folder_id, created_at desc)
  where deleted_at is null;
