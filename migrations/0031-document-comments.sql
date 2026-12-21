-- Comments on a document's components (M6, the editor; US-R124, US-R128).
--
-- A comment names the component it is about by its _key, not by a foreign
-- key: components live in the document body. A comment on a component that is
-- removed later stays, and the Studio marks it "component deleted".
--
-- A reply points at a top-level comment (parent_id). Replies are one level
-- deep: a reply to a reply is stored under the same top-level comment.
--
-- 🔴 PRIVACY. author is Resotone's user id or a token subject, never a name or
--    an address: a name is looked up when comments are read, so erasing a
--    user (users.Erase) also removes their name from every comment.

create table if not exists resonans_app.document_comments (
  tenant_id      uuid        not null,
  id             uuid        not null,
  document_id    uuid        not null,
  parent_id      uuid,
  component_key  text        not null default '',
  body           text        not null check (length(btrim(body)) > 0 and length(body) <= 5000),
  author         text        not null,
  mentions       uuid[]      not null default '{}',
  resolved_at    timestamptz,
  resolved_by    text,
  created_at     timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, parent_id) references resonans_app.document_comments (tenant_id, id) on delete cascade
);

create index if not exists document_comments_document
  on resonans_app.document_comments (tenant_id, document_id, created_at);
create index if not exists document_comments_mentions
  on resonans_app.document_comments using gin (mentions);

alter table resonans_app.document_comments enable row level security;
alter table resonans_app.document_comments force row level security;

drop policy if exists document_comments_tenant_isolation on resonans_app.document_comments;
create policy document_comments_tenant_isolation on resonans_app.document_comments
  for all
  using      (tenant_id = current_setting('app.tenant_id', false)::uuid)
  with check (tenant_id = current_setting('app.tenant_id', false)::uuid);
