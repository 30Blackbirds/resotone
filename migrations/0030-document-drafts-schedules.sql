-- Drafts that do not go live, scheduled publishes, and a history that says
-- what happened (M6, the editor).
--
-- 🔴 WHY A DRAFT TABLE. Until now a document had one body: an edit of a
--    published document was served at once. The editor saves drafts that
--    visitors must not see (US-R130), so a published document's pending edit
--    lives here, beside the live row, until it is published or discarded. The
--    documents row stays exactly what the delivery API serves, so no read path
--    of the delivery API changes.
--
--    A document that is not live (never published, or unpublished) has no row
--    here: its draft IS the documents row. A row here therefore means
--    "published, and changed since" — the coral lamp.
--
-- 🔴 SLUG IN THE DRAFT. A slug change goes live on the next publish (US-R123),
--    so the pending slug is part of the draft. Uniqueness against other
--    documents is checked by the store in the same transaction, because a
--    partial index cannot span two tables.

create table if not exists resonans_app.document_drafts (
  tenant_id    uuid        not null,
  document_id  uuid        not null,
  title        text        not null,
  slug         text        not null,
  body         jsonb       not null,
  -- Resotone's user id or the token subject of the last save. Never a name.
  editor       text        not null default '',
  updated_at   timestamptz not null default now(),
  primary key (tenant_id, document_id)
);

alter table resonans_app.document_drafts enable row level security;
alter table resonans_app.document_drafts force row level security;

drop policy if exists document_drafts_tenant_isolation on resonans_app.document_drafts;
create policy document_drafts_tenant_isolation on resonans_app.document_drafts
  for all
  using      (tenant_id = current_setting('app.tenant_id', false)::uuid)
  with check (tenant_id = current_setting('app.tenant_id', false)::uuid);

-- One pending scheduled publish per document; scheduling again replaces it
-- (US-R133). The runner claims a due row in the document's own tenant
-- transaction and deletes it in the same transaction that publishes, so a
-- schedule runs once even with several Resotone processes.
create table if not exists resonans_app.document_schedules (
  tenant_id    uuid        not null,
  document_id  uuid        not null,
  publish_at   timestamptz not null,
  editor       text        not null default '',
  created_at   timestamptz not null default now(),
  -- Why the last run did not publish (a required field emptied meanwhile).
  -- A failed schedule stays, so the person is told, until it is cancelled or
  -- replaced. Never document content.
  last_error   text        not null default '',
  failed_at    timestamptz,
  primary key (tenant_id, document_id)
);

create index if not exists document_schedules_due_idx
  on resonans_app.document_schedules (publish_at) where failed_at is null;

alter table resonans_app.document_schedules enable row level security;
alter table resonans_app.document_schedules force row level security;

drop policy if exists document_schedules_tenant_isolation on resonans_app.document_schedules;
create policy document_schedules_tenant_isolation on resonans_app.document_schedules
  for all
  using      (tenant_id = current_setting('app.tenant_id', false)::uuid)
  with check (tenant_id = current_setting('app.tenant_id', false)::uuid);

-- The runner has no tenant to start from. Like the webhook dispatcher (0012),
-- it may only SELECT, only in a transaction that set app.schedule_runner, and
-- it reads tenant ids only; every content read and write happens afterwards in
-- the tenant's own transaction under the policy above.
drop policy if exists document_schedules_runner_scan on resonans_app.document_schedules;
create policy document_schedules_runner_scan on resonans_app.document_schedules
  for select
  using (current_setting('app.schedule_runner', true) = 'on');

-- History entries say what happened and who did it (US-R137). Existing rows
-- were all written by a publish.
alter table resonans_app.document_versions
  add column if not exists action text not null default 'published',
  add column if not exists editor text not null default '',
  add column if not exists slug   text not null default '';

alter table resonans_app.document_versions
  drop constraint if exists document_versions_action_check;
alter table resonans_app.document_versions
  add constraint document_versions_action_check
  check (action in ('created', 'saved', 'published', 'unpublished', 'discarded', 'restored', 'scheduled_publish'));
