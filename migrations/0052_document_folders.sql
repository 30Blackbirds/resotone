-- Folders for pages, and the addresses a page had before.
--
-- A page's address follows its folder: a page in the folder "releases" has the
-- slug "releases/midnat-havn". documents.slug stays the whole address, so
-- everything that finds a page by it works as before. `path` is a folder's
-- whole address, its parents' included; the server keeps it, and the slugs
-- below it, right when a folder is renamed.
--
-- Folders belong to one project and go at most three levels deep. The server
-- refuses to delete one that holds a page or a folder; the foreign keys are the
-- guard behind that. A page in the bin does not count and moves to the top
-- level.
--
-- Everything here is new or has a default, so the version before this one keeps
-- running beside it.

create table if not exists resonans_app.document_folders (
  id          uuid        primary key default gen_random_uuid(),
  tenant_id   uuid        not null,
  parent_id   uuid,
  name        text        not null check (char_length(name) between 1 and 80),
  path        text        not null check (path ~ '^[a-z0-9-]+(/[a-z0-9-]+){0,2}$'),
  created_at  timestamptz not null default now(),
  updated_at  timestamptz not null default now(),
  unique (tenant_id, id),
  unique (tenant_id, path),
  -- Composite, so a folder is never inside another project's folder.
  constraint document_folders_parent_fk foreign key (tenant_id, parent_id)
    references resonans_app.document_folders (tenant_id, id)
);

create index if not exists document_folders_parent_idx
  on resonans_app.document_folders (tenant_id, parent_id);

alter table resonans_app.document_folders enable row level security;
alter table resonans_app.document_folders force row level security;

drop policy if exists document_folders_tenant_isolation on resonans_app.document_folders;
create policy document_folders_tenant_isolation on resonans_app.document_folders
  for all
  using      (tenant_id = current_setting('app.tenant_id', false)::uuid)
  with check (tenant_id = current_setting('app.tenant_id', false)::uuid);

alter table resonans_app.documents
  add column if not exists folder_id uuid;

-- `not valid` for the reason migrations/0041 gives: a least-privilege migrator
-- cannot scan the rows, and folder_id is null in every one of them.
alter table resonans_app.documents
  drop constraint if exists documents_folder_fk;
alter table resonans_app.documents
  add constraint documents_folder_fk
  foreign key (tenant_id, folder_id)
  references resonans_app.document_folders (tenant_id, id)
  not valid;

create index if not exists documents_folder_idx
  on resonans_app.documents (tenant_id, folder_id)
  where folder_id is not null;

-- The addresses a page was published at before the one it has now. The delivery
-- API sends a visitor from one of them to the page's address of today, so a row
-- names the page and never another address. Written by the publish that changes
-- the address, in its transaction.
create table if not exists resonans_app.document_addresses (
  tenant_id   uuid        not null,
  document_id uuid        not null,
  slug        text        not null,
  replaced_at timestamptz not null default now(),
  primary key (tenant_id, document_id, slug)
);

create index if not exists document_addresses_slug_idx
  on resonans_app.document_addresses (tenant_id, slug);

alter table resonans_app.document_addresses enable row level security;
alter table resonans_app.document_addresses force row level security;

drop policy if exists document_addresses_tenant_isolation on resonans_app.document_addresses;
create policy document_addresses_tenant_isolation on resonans_app.document_addresses
  for all
  using      (tenant_id = current_setting('app.tenant_id', false)::uuid)
  with check (tenant_id = current_setting('app.tenant_id', false)::uuid);

-- The address a page had until the change an event tells of, "" when it kept
-- its address: a site refreshes both.
alter table resonans_app.webhook_events
  add column if not exists previous_slug text not null default '';
