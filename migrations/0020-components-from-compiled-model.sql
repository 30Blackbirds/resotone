-- Components in the database (redesign PR 3, data step). Schema is in 0019.
--
-- Until this release Resotone compiled a content model into its binary: the
-- doc-types course, lesson, module, page, post, quiz and resource, a shared
-- block library, and an opt-in demo pack (album, band, tour). From this
-- release a project's components are rows, and none is compiled in.
--
-- So that every existing project keeps reading, editing and delivering exactly
-- what it did, this migration copies that model, as rows, into every project
-- that exists when it runs:
--
--   * Every project gets the compiled model (doc-types become content types,
--     blocks become nestable components). A project that never used some of
--     them can delete those; they are not in use.
--   * The demo types are added only to a project that has a document of one
--     of them: they were opt-in, so a project without such a document never
--     had them.
--   * The block "quiz" and the doc-type "quiz" are two components with the
--     same name, as they were two things with one name before. New components
--     cannot share a name (the server refuses it); the unique indexes of 0019
--     are per kind group so that this existing pair can be carried over
--     without renaming stored content.
--
-- No document is changed. A project created after this migration gets the same
-- model, without the demo types, from the server when it is created.
-- Re-runnable: a component that exists is skipped.
--
-- Rows are read across projects, so this must not be filtered by row level
-- security; as in 0017, a migrator that only owns the tables unforces them for
-- the length of this transaction.

do $upgrade$
declare
  bypass  boolean;
  t       text;
  touched text[] := array['components', 'projects', 'documents'];
  n       int;
begin
  select rolsuper or rolbypassrls into bypass from pg_roles where rolname = current_user;
  if not coalesce(bypass, false) then
    foreach t in array touched loop
      execute format('alter table resonans_app.%I no force row level security', t);
    end loop;
  end if;

  insert into resonans_app.components (tenant_id, name, kind, fields, list_columns)
    select p.id, c.name, c.kind, c.fields, c.list_columns
    from resonans_app.projects p
    cross join jsonb_to_recordset($model$[
  {"name":"album","kind":"content_type","fields":[{"name":"artist","type":"reference","required":true,"ref":"band"},{"name":"description","type":"text","i18n":true},{"name":"year","type":"number"},{"name":"label","type":"string"},{"name":"genre","type":"string"},{"name":"tracks","type":"array","of":[{"name":"number","type":"number"},{"name":"title","type":"string"},{"name":"durationSec","type":"number"},{"name":"bpm","type":"number"},{"name":"key","type":"string"},{"name":"isrc","type":"string"}]}],"list_columns":["title","year","label","status","updatedAt"],"demo":true},
  {"name":"band","kind":"content_type","fields":[{"name":"bio","type":"text","i18n":true},{"name":"genre","type":"string"},{"name":"formedYear","type":"number"},{"name":"origin","type":"string"},{"name":"members","type":"array","of":[{"name":"name","type":"string"},{"name":"stageName","type":"string"},{"name":"instrument","type":"string"}]}],"list_columns":["title","genre","origin","status","updatedAt"],"demo":true},
  {"name":"callout","kind":"nestable","fields":[{"name":"variant","type":"string"},{"name":"value","type":"richtext","i18n":true}],"list_columns":[],"demo":false},
  {"name":"code","kind":"nestable","fields":[{"name":"language","type":"string"},{"name":"value","type":"text","required":true},{"name":"filename","type":"string"}],"list_columns":[],"demo":false},
  {"name":"columns","kind":"nestable","fields":[{"name":"columns","type":"array","of":[{"name":"content","type":"blocks","allow":["rich_text","image","callout","code","download","iframe_embed","video_embed","media_embed","quiz","cta"]}]}],"list_columns":[],"demo":false},
  {"name":"course","kind":"content_type","fields":[{"name":"description","type":"text","i18n":true},{"name":"coverImage","type":"asset"},{"name":"subject","type":"string"},{"name":"modules","type":"array","of":[{"name":"module","type":"reference","required":true,"ref":"module"}]}],"list_columns":["title","subject","status","updatedAt"],"demo":false},
  {"name":"cta","kind":"nestable","fields":[{"name":"heading","type":"string","i18n":true},{"name":"label","type":"string","i18n":true,"required":true},{"name":"href","type":"string","required":true}],"list_columns":[],"demo":false},
  {"name":"download","kind":"nestable","fields":[{"name":"asset","type":"asset","required":true},{"name":"label","type":"string","i18n":true},{"name":"description","type":"string","i18n":true}],"list_columns":[],"demo":false},
  {"name":"feature_grid","kind":"nestable","fields":[{"name":"variant","type":"string"},{"name":"features","type":"array","of":[{"name":"title","type":"string","i18n":true,"required":true},{"name":"body","type":"string","i18n":true},{"name":"icon","type":"string"}]}],"list_columns":[],"demo":false},
  {"name":"hero","kind":"nestable","fields":[{"name":"eyebrow","type":"string","i18n":true},{"name":"heading","type":"string","i18n":true,"required":true},{"name":"subheading","type":"string","i18n":true},{"name":"image","type":"asset"},{"name":"imageAlt","type":"string","i18n":true},{"name":"ctaLabel","type":"string","i18n":true},{"name":"ctaHref","type":"string"},{"name":"secondaryCtaLabel","type":"string","i18n":true},{"name":"secondaryCtaHref","type":"string"}],"list_columns":[],"demo":false},
  {"name":"iframe_embed","kind":"nestable","fields":[{"name":"url","type":"string","required":true},{"name":"title","type":"string","i18n":true},{"name":"aspectRatio","type":"string"}],"list_columns":[],"demo":false},
  {"name":"image","kind":"nestable","fields":[{"name":"asset","type":"asset","required":true},{"name":"alt","type":"string","i18n":true},{"name":"caption","type":"string","i18n":true}],"list_columns":[],"demo":false},
  {"name":"lesson","kind":"content_type","fields":[{"name":"summary","type":"text","i18n":true},{"name":"estimatedMinutes","type":"number"},{"name":"module","type":"reference","ref":"module"},{"name":"body","type":"blocks","allow":["rich_text","video_embed","media_embed","image","callout","code","download","iframe_embed","quiz","columns"]}],"list_columns":["title","module","status","updatedAt"],"demo":false},
  {"name":"media_embed","kind":"nestable","fields":[{"name":"embed","type":"mediaEmbed","required":true},{"name":"title","type":"string","i18n":true}],"list_columns":[],"demo":false},
  {"name":"module","kind":"content_type","fields":[{"name":"description","type":"text","i18n":true},{"name":"course","type":"reference","ref":"course"},{"name":"lessons","type":"array","of":[{"name":"lesson","type":"reference","required":true,"ref":"lesson"}]}],"list_columns":["title","course","status","updatedAt"],"demo":false},
  {"name":"page","kind":"content_type","fields":[{"name":"body","type":"blocks","allow":["rich_text","image","hero","section_header","feature_grid","cta","quote","callout","iframe_embed","video_embed","media_embed","columns"]},{"name":"seoTitle","type":"string","i18n":true},{"name":"seoDescription","type":"string","i18n":true}],"list_columns":["title","status","updatedAt"],"demo":false},
  {"name":"post","kind":"content_type","fields":[{"name":"excerpt","type":"text","i18n":true},{"name":"body","type":"blocks","allow":["rich_text","image","callout","code","iframe_embed","video_embed","media_embed","cta","columns"]},{"name":"author","type":"string"},{"name":"category","type":"string"},{"name":"coverImage","type":"asset"}],"list_columns":["title","author","category","status","updatedAt"],"demo":false},
  {"name":"quiz","kind":"content_type","fields":[{"name":"question","type":"string","i18n":true,"required":true},{"name":"type","type":"string"},{"name":"options","type":"array","of":[{"name":"id","type":"string","required":true},{"name":"label","type":"string","i18n":true,"required":true},{"name":"correct","type":"boolean"}]},{"name":"explanation","type":"string","i18n":true}],"list_columns":["title","status","updatedAt"],"demo":false},
  {"name":"quiz","kind":"nestable","fields":[{"name":"quizRef","type":"reference","required":true,"ref":"quiz"}],"list_columns":[],"demo":false},
  {"name":"quote","kind":"nestable","fields":[{"name":"quote","type":"string","i18n":true,"required":true},{"name":"author","type":"string"},{"name":"role","type":"string"}],"list_columns":[],"demo":false},
  {"name":"resource","kind":"content_type","fields":[{"name":"file","type":"asset","required":true},{"name":"description","type":"text","i18n":true}],"list_columns":["title","status","updatedAt"],"demo":false},
  {"name":"rich_text","kind":"nestable","fields":[{"name":"value","type":"richtext","i18n":true,"required":true},{"name":"format","type":"string"}],"list_columns":[],"demo":false},
  {"name":"section_header","kind":"nestable","fields":[{"name":"anchor","type":"string"},{"name":"variant","type":"string"},{"name":"eyebrow","type":"string","i18n":true},{"name":"navLabel","type":"string","i18n":true},{"name":"heading","type":"string","i18n":true,"required":true},{"name":"lead","type":"string","i18n":true}],"list_columns":[],"demo":false},
  {"name":"tour","kind":"content_type","fields":[{"name":"artist","type":"reference","required":true,"ref":"band"},{"name":"description","type":"text","i18n":true},{"name":"dates","type":"array","of":[{"name":"date","type":"date"},{"name":"venue","type":"string"},{"name":"city","type":"string"},{"name":"country","type":"string"},{"name":"ticketPrice","type":"number"}]}],"list_columns":["title","status","updatedAt"],"demo":true},
  {"name":"video_embed","kind":"nestable","fields":[{"name":"provider","type":"string"},{"name":"videoId","type":"string","required":true},{"name":"title","type":"string","i18n":true}],"list_columns":[],"demo":false}
]$model$::jsonb) as c(name text, kind text, fields jsonb, list_columns jsonb, demo boolean)
    where not c.demo
       or exists (select 1 from resonans_app.documents d
                  where d.tenant_id = p.id and d.type in ('album', 'band', 'tour'))
    order by p.id, c.name, c.kind
    on conflict do nothing;
  get diagnostics n = row_count;
  raise notice 'components upgrade: % component row(s) created', n;

  if not coalesce(bypass, false) then
    foreach t in array touched loop
      execute format('alter table resonans_app.%I force row level security', t);
    end loop;
  end if;
end
$upgrade$;
