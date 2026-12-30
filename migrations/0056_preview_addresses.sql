-- A project can show its site from more than one address (US-R311), each with a
-- name.
--
-- preview_url stays the first of them, so what a project has today is the first
-- one, called "Production", and nothing is copied. The version before this one
-- reads and writes preview_url alone and keeps running beside this one: it
-- changes the first address and leaves the others as they are.
--
-- more_previews is the rest, in order: [{"name": "...", "url": "..."}]. The
-- server checks the names and the addresses. The table's row level security
-- covers both columns.
alter table resonans_app.tenant_settings
  add column if not exists preview_name text not null default 'Production',
  add column if not exists more_previews jsonb not null default '[]'::jsonb;
