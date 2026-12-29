-- The project's time zone (US-R041, US-R221, US-R133): an IANA name such as
-- Europe/Copenhagen, '' when it has not chosen one.
--
-- It says which clock a date with a time is shown and typed on, and which day
-- it falls on when a field has an earliest or latest day. No stored time is
-- changed, here or when the zone is. The server checks the name, so the version
-- before this one, which does not know the column, keeps running beside it. The
-- table's row level security covers it.
alter table resonans_app.tenant_settings
  add column if not exists time_zone text not null default '';
