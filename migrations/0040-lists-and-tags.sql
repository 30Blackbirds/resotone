-- Lists and tags (redesign PR 4).
--
-- Lists replace the never-built "datasources": shared values (genres, venues)
-- that option fields take their choices from. A list has a technical name that
-- fields refer to and a label people read; each entry has a value that
-- documents store and a name per language.
--
-- Tags label documents for the page tree and the delivery API. A document holds
-- the technical names of its tags in documents.tags; a trigger refuses a name
-- the project has no tag for, so a tag can never be dangling, whichever code
-- path writes the document. Renaming or deleting a tag rewrites documents.tags
-- in the same transaction (internal/tags).
--
-- Tenant-owned, with the same fail-closed RLS pattern as every other tenant
-- table: app.tenant_id must be set, or the query raises. No grants here on
-- purpose: the setup scripts' default privileges give the app role its rights
-- on every table this migrator creates.

create table if not exists resonans_app.lists (
  id         uuid        primary key default gen_random_uuid(),
  tenant_id  uuid        not null,
  -- The name fields refer to. Same shape as a component or field name.
  name       text        not null check (name ~ '^[a-z][a-z0-9_]{0,62}$'),
  label      text        not null check (char_length(label) between 1 and 100 and label = btrim(label)),
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint lists_tenant_name_unique unique (tenant_id, name),
  -- Target of the entries' composite foreign key, so an entry can never belong
  -- to another tenant's list.
  constraint lists_tenant_id_id_unique unique (tenant_id, id)
);

alter table resonans_app.lists enable row level security;
alter table resonans_app.lists force row level security;
create policy lists_tenant_isolation on resonans_app.lists
  for all
  using      (tenant_id = current_setting('app.tenant_id', false)::uuid)
  with check (tenant_id = current_setting('app.tenant_id', false)::uuid);

create table if not exists resonans_app.list_entries (
  tenant_id  uuid        not null,
  list_id    uuid        not null,
  -- What a document stores. No control characters, no surrounding space.
  value      text        not null check (char_length(value) between 1 and 200
                                         and value = btrim(value) and value !~ '[[:cntrl:]]'),
  -- One name per language: {"da": "Vega", "en": "Vega"}.
  names      jsonb       not null default '{}'::jsonb check (jsonb_typeof(names) = 'object'),
  -- Manual order (US-R253/254). Gaps are allowed; ties break on value.
  position   integer     not null,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  primary key (tenant_id, list_id, value),
  constraint list_entries_list_fk foreign key (tenant_id, list_id)
    references resonans_app.lists (tenant_id, id) on delete cascade
);

create index if not exists list_entries_order_idx
  on resonans_app.list_entries (tenant_id, list_id, position, value);

alter table resonans_app.list_entries enable row level security;
alter table resonans_app.list_entries force row level security;
create policy list_entries_tenant_isolation on resonans_app.list_entries
  for all
  using      (tenant_id = current_setting('app.tenant_id', false)::uuid)
  with check (tenant_id = current_setting('app.tenant_id', false)::uuid);

create table if not exists resonans_app.tags (
  id         uuid        primary key default gen_random_uuid(),
  tenant_id  uuid        not null,
  -- The technical tag the delivery API filters by ("press", "2027").
  name       text        not null check (name ~ '^[a-z0-9][a-z0-9_-]{0,62}$'),
  label      text        not null check (char_length(label) between 1 and 100 and label = btrim(label)),
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint tags_tenant_name_unique unique (tenant_id, name)
);

alter table resonans_app.tags enable row level security;
alter table resonans_app.tags force row level security;
create policy tags_tenant_isolation on resonans_app.tags
  for all
  using      (tenant_id = current_setting('app.tenant_id', false)::uuid)
  with check (tenant_id = current_setting('app.tenant_id', false)::uuid);

-- A document's tags, by technical name. Adding a column with a constant default
-- is a catalog-only change in Postgres 11+: no table rewrite.
alter table resonans_app.documents
  add column if not exists tags text[] not null default '{}';

create index if not exists documents_tags_idx
  on resonans_app.documents using gin (tags);

-- Refuses a tag name the document's project does not have. The tag rows are
-- locked FOR KEY SHARE, so a concurrent rename or delete of one of them (which
-- updates or deletes the unique name) waits for this write, or this write waits
-- for it and then fails: a document can never keep a tag that is gone.
-- Runs as the caller, so the tags it can see are those RLS lets it see.
create or replace function resonans_app.documents_tags_known() returns trigger
  language plpgsql
  as $$
declare
  missing text;
begin
  if cardinality(new.tags) = 0 then
    return new;
  end if;
  if tg_op = 'UPDATE' and new.tags is not distinct from old.tags then
    return new;
  end if;
  perform 1 from resonans_app.tags t
    where t.tenant_id = new.tenant_id and t.name = any (new.tags)
    for key share;
  select x into missing
    from unnest(new.tags) as x
    where not exists (select 1 from resonans_app.tags t
                      where t.tenant_id = new.tenant_id and t.name = x)
    limit 1;
  if missing is not null then
    raise exception 'unknown tag %', missing
      using errcode = '23503', constraint = 'documents_tags_known';
  end if;
  return new;
end
$$;

drop trigger if exists documents_tags_known on resonans_app.documents;
create trigger documents_tags_known
  before insert or update of tags on resonans_app.documents
  for each row execute function resonans_app.documents_tags_known();
