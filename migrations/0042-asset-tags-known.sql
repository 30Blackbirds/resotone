-- Files join the project's tags (US-R285).
--
-- 0041 stored file tags in the shape the project's tags use (media.TagName) but
-- did not tie them to the tags table. This joins them, without losing a tag:
--
-- 1. every tag a file carries becomes a project tag, labelled with its name;
-- 2. one trigger function, resonans_app.tags_known(), now guards documents and
--    assets alike: a write that ADDS a tag the project has no tag for is
--    refused with 23503 and the constraint "<table>_tags_known"
--    (documents_tags_known stays the name content maps to ErrUnknownTag).
--
-- The trigger checks only tags a write adds, so a row holding a tag that could
-- not become a project tag (one outside the name shape) is never stuck: it can
-- still be saved, and the tag can still be removed.
--
-- Re-runnable: the insert skips tags that exist; the function and triggers are
-- replaced.
--
-- Step 1 reads files across tenants, so it must not be filtered by row level
-- security. A superuser or BYPASSRLS migrator is not; a migrator that only owns
-- the tables is, because they FORCE it. For that role the two tables are
-- unforced for this transaction and forced again before it commits, as in 0017.

do $join$
declare
  bypass  boolean;
  t       text;
  touched text[] := array['assets', 'tags'];
begin
  select rolsuper or rolbypassrls into bypass from pg_roles where rolname = current_user;
  if not coalesce(bypass, false) then
    foreach t in array touched loop
      execute format('alter table resonans_app.%I no force row level security', t);
    end loop;
  end if;

  insert into resonans_app.tags (tenant_id, name, label)
  select distinct a.tenant_id, x, x
    from resonans_app.assets a, unnest(a.tags) as x
   where x ~ '^[a-z0-9][a-z0-9_-]{0,62}$'
  on conflict (tenant_id, name) do nothing;

  if not coalesce(bypass, false) then
    foreach t in array touched loop
      execute format('alter table resonans_app.%I force row level security', t);
    end loop;
  end if;
end
$join$;

create or replace function resonans_app.tags_known() returns trigger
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
  -- The tags this write relies on cannot be deleted until it commits.
  perform 1 from resonans_app.tags t
    where t.tenant_id = new.tenant_id and t.name = any (new.tags)
    for key share;
  select x into missing
    from unnest(new.tags) as x
    where not exists (select 1 from resonans_app.tags t
                      where t.tenant_id = new.tenant_id and t.name = x)
      and (tg_op = 'INSERT' or not (x = any (old.tags)))
    limit 1;
  if missing is not null then
    raise exception 'unknown tag %', missing
      using errcode = '23503', constraint = tg_table_name || '_tags_known';
  end if;
  return new;
end
$$;

drop trigger if exists documents_tags_known on resonans_app.documents;
create trigger documents_tags_known
  before insert or update of tags on resonans_app.documents
  for each row execute function resonans_app.tags_known();

drop function if exists resonans_app.documents_tags_known();

drop trigger if exists assets_tags_known on resonans_app.assets;
create trigger assets_tags_known
  before insert or update of tags on resonans_app.assets
  for each row execute function resonans_app.tags_known();

create index if not exists assets_tags_idx on resonans_app.assets using gin (tags);
