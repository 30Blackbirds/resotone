-- Components in the database (redesign PR 3, schema). A project's content
-- model is its components: content types, global components, nestable
-- components and universal ones (both), each with its fields and their rules
-- as JSON (internal/schema.Field). Documents are validated against them at
-- runtime, so a schema change needs no new release of Resotone.
--
-- Fields are one JSON array in the component's row: a component is saved as
-- a whole (US-R208), with the version it was read at, so two admins cannot
-- overwrite each other. A deleted field stays in the array marked
-- "removed": true while documents keep its values, so it can be restored.

create table if not exists resonans_app.components (
  id           uuid        primary key default gen_random_uuid(),
  tenant_id    uuid        not null,
  -- The technical name (US-R210): a letter, then letters, digits or
  -- underscores, at most 64 characters. Case is kept; uniqueness ignores it.
  name         text        not null check (name ~ '^[A-Za-z][A-Za-z0-9_]{0,63}$'),
  kind         text        not null check (kind in ('content_type', 'global', 'nestable', 'universal')),
  fields       jsonb       not null default '[]'::jsonb check (jsonb_typeof(fields) = 'array'),
  list_columns jsonb       not null default '[]'::jsonb check (jsonb_typeof(list_columns) = 'array'),
  version      integer     not null default 1,
  created_at   timestamptz not null default now(),
  updated_at   timestamptz not null default now()
);

-- A name is unique among the components that can be documents, and among the
-- ones that can be nested; a universal component is both. The server refuses
-- any name already used in the project; the two indexes are what the
-- database guarantees, and they let 0020 carry over an existing doc-type and
-- block that share a name.
create unique index if not exists components_document_name
  on resonans_app.components (tenant_id, lower(name))
  where kind in ('content_type', 'global', 'universal');
create unique index if not exists components_nestable_name
  on resonans_app.components (tenant_id, lower(name))
  where kind in ('nestable', 'universal');

alter table resonans_app.components enable row level security;
alter table resonans_app.components force row level security;

-- Fail closed like documents: an unset app.tenant_id raises.
drop policy if exists components_tenant_isolation on resonans_app.components;
create policy components_tenant_isolation on resonans_app.components
  for all
  using      (tenant_id = current_setting('app.tenant_id', false)::uuid)
  with check (tenant_id = current_setting('app.tenant_id', false)::uuid);
