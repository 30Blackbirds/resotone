-- What a file says about itself (US-R119, US-R270, US-R273, US-R275, US-R277,
-- US-R282). Every column has a default that means what files were before, so no
-- row is rewritten and no site receives anything else for them.
--
-- assets.alt stays the alt text in the installation's main language;
-- alt_texts holds the other languages, by language tag. A language that is not
-- there is answered with alt.
-- assets.decorative marks an image that needs no alt text.
-- assets.content_hash is the SHA-256 of the stored bytes in hex, compared
-- within a project only. '' is a file stored before this column: it is filled
-- in the first time a file of the same size is uploaded.
-- assets.pages is how many pages a PDF has, null when that is not known.
-- assets.variants_failed is true when the image's smaller versions could not
-- be made. The original is served as ever.
--
-- All are covered by the table's row level security.
alter table resonans_app.assets
  add column if not exists alt_texts jsonb not null default '{}'::jsonb
    constraint assets_alt_texts_object check (jsonb_typeof(alt_texts) = 'object'),
  add column if not exists decorative boolean not null default false,
  add column if not exists content_hash text not null default '',
  add column if not exists pages integer
    constraint assets_pages_positive check (pages > 0),
  add column if not exists variants_failed boolean not null default false;

create index if not exists assets_tenant_size_idx
  on resonans_app.assets (tenant_id, size_bytes) where deleted_at is null;
