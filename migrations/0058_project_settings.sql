-- Project settings (US-R310, US-R313, US-R314). A column's default is what the
-- project had before there was a choice, so nothing changes for a project that
-- is there, and the version before this one, which knows none of them, keeps
-- running beside it. The table's row level security covers them all, and the
-- server checks every value.
--
-- default_type        the type of a document made without one, '' for none
-- special_slugs       whether a slug may hold letters such as æ or é
-- default_locale      the language the others fall back to, '' when the project
--                     has not chosen; one that is not among locales counts as ''
-- language_fallback   whether a missing translation gives the default language
-- max_upload_bytes    the largest file, 0 for the 25 MB there was before
-- upload_types        the MIME types that may be uploaded, [] for all of them
-- require_alt         whether an image needs alt text before it is used
alter table resonans_app.tenant_settings
  add column if not exists default_type text not null default '',
  add column if not exists special_slugs boolean not null default false,
  add column if not exists default_locale text not null default '',
  add column if not exists language_fallback boolean not null default true,
  add column if not exists max_upload_bytes bigint not null default 0
    constraint tenant_settings_max_upload_positive check (max_upload_bytes >= 0),
  add column if not exists upload_types jsonb not null default '[]'::jsonb
    constraint tenant_settings_upload_types_list check (jsonb_typeof(upload_types) = 'array'),
  add column if not exists require_alt boolean not null default false;
