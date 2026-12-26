-- Projects and global settings (US-R041, US-R043, US-R153, US-R154).
--
-- tenant_settings.home_document_id is the project's home page, by document id,
-- so it survives a changed slug. No foreign key: a page in the bin, or gone for
-- good, reads as "not set", and one that is restored is the home page again.
-- tenant_settings.locales are the languages the project says it is written in,
-- in its order. Both are covered by the table's row level security.
alter table resonans_app.tenant_settings
  add column if not exists home_document_id uuid,
  add column if not exists locales jsonb not null default '[]'::jsonb
    constraint tenant_settings_locales_list check (jsonb_typeof(locales) = 'array');

-- documents.live_name is the name the site still finds the document of a
-- renamed global component by, until it is published again; null for every
-- other document.
alter table resonans_app.documents
  add column if not exists live_name text;

-- A site asks for global settings and navigations by name, so theirs may have
-- dashes. Every name that was allowed still is.
alter table resonans_app.components drop constraint if exists components_name_check;
alter table resonans_app.components add constraint components_name_check
  check (name ~ '^[A-Za-z][A-Za-z0-9_]{0,63}$'
         or (kind = 'global' and name ~ '^[A-Za-z][A-Za-z0-9_-]{0,63}$'));
