-- The Reviewer role, the review of a page, and the project setting that asks
-- for an approval before a page is published (US-R164 to US-R167).
--
-- An approval is for the content that was looked at. documents.revision counts
-- the changes of what the editor edits: the draft, or the live row while there
-- is none. Triggers count it, not the server, so every way to change a page
-- ends an approval, the version before this one included. Publishing and
-- unpublishing move the same content and do not count.
--
-- Everything here is new or wider than before, so the version before this one
-- keeps running beside it. That version does not know the role "reviewer" and
-- reads it as no access.

-- `not valid` for the reason migrations/0041 gives: a least-privilege migrator
-- cannot scan the rows, and every one of them met the narrower rule. API keys
-- keep their own rule: an approval belongs to a person.
alter table resonans_app.project_members
  drop constraint if exists project_members_role_check;
alter table resonans_app.project_members
  add constraint project_members_role_check
  check (role in ('viewer', 'reviewer', 'editor', 'publisher', 'developer', 'admin'))
  not valid;

alter table resonans_app.org_invitation_grants
  drop constraint if exists org_invitation_grants_role_check;
alter table resonans_app.org_invitation_grants
  add constraint org_invitation_grants_role_check
  check (role in ('viewer', 'reviewer', 'editor', 'publisher', 'developer', 'admin'))
  not valid;

alter table resonans_app.tenant_settings
  add column if not exists approval_required boolean not null default false;

-- changed_by is who made the last change counted: a person's id, for an API key
-- the person who made it. Null when it is not known, as in the rows from before
-- this migration; the newest entry in History then says who.
alter table resonans_app.documents
  add column if not exists revision   integer not null default 0,
  add column if not exists changed_by text,
  add column if not exists changed_at timestamptz;

-- The one review a page has. sent_by and answered_by are ids, never names.
-- message is what the sender wrote; what a reviewer writes when sending a page
-- back is an ordinary comment, comment_id, so deleting that deletes it here.
create table if not exists resonans_app.document_reviews (
  tenant_id   uuid        not null,
  document_id uuid        not null,
  state       text        not null check (state in ('in_review', 'sent_back', 'approved')),
  sent_by     text        not null,
  sent_at     timestamptz not null default now(),
  -- The one person asked; null asks everyone who may approve.
  asked       uuid,
  message     text        not null default '' check (char_length(message) <= 5000),
  -- The answer, and the revision it is for.
  revision    integer,
  answered_by uuid,
  answered_at timestamptz,
  comment_id  uuid,
  primary key (tenant_id, document_id),
  constraint document_reviews_answer_check check (
    (state = 'in_review') = (answered_by is null)
    and (answered_by is null) = (answered_at is null)
    and (answered_by is null) = (revision is null))
);

alter table resonans_app.document_reviews enable row level security;
alter table resonans_app.document_reviews force row level security;

drop policy if exists document_reviews_tenant_isolation on resonans_app.document_reviews;
create policy document_reviews_tenant_isolation on resonans_app.document_reviews
  for all
  using      (tenant_id = current_setting('app.tenant_id', false)::uuid)
  with check (tenant_id = current_setting('app.tenant_id', false)::uuid);

create or replace function resonans_app.count_document_change() returns trigger
language plpgsql as $$
begin
  if tg_op = 'INSERT' then
    new.changed_by := nullif(current_setting('app.actor', true), '');
    new.changed_at := now();
    return new;
  end if;
  -- While there is a draft, the live row is not what the editor edits; its type is.
  if new.type is distinct from old.type
     or ((new.title, new.slug, new.body) is distinct from (old.title, old.slug, old.body)
         and not exists (select 1 from resonans_app.document_drafts
                         where tenant_id = new.tenant_id and document_id = new.id)) then
    new.revision   := old.revision + 1;
    new.changed_by := nullif(current_setting('app.actor', true), '');
    new.changed_at := now();
  end if;
  if (new.status = 'published' and old.status <> 'published')
     or (new.deleted_at is not null and old.deleted_at is null) then
    delete from resonans_app.document_reviews
      where tenant_id = new.tenant_id and document_id = new.id;
  end if;
  return new;
end $$;

drop trigger if exists documents_count_change on resonans_app.documents;
create trigger documents_count_change
  before insert or update of type, title, slug, body, status, deleted_at on resonans_app.documents
  for each row execute function resonans_app.count_document_change();

-- A draft that is made, changed or dropped. What it is compared with is what
-- was edited before: the draft, or the live row when there was none.
create or replace function resonans_app.count_draft_change() returns trigger
language plpgsql as $$
declare
  d resonans_app.documents%rowtype;
  r resonans_app.document_drafts%rowtype;
  same boolean;
begin
  if tg_op = 'DELETE' then r := old; else r := new; end if;
  select * into d from resonans_app.documents where tenant_id = r.tenant_id and id = r.document_id;
  if not found then
    return null;
  end if;
  if tg_op = 'UPDATE' then
    same := (new.title, new.slug, new.body) is not distinct from (old.title, old.slug, old.body);
  else
    same := (r.title, r.slug, r.body) is not distinct from (d.title, d.slug, d.body);
  end if;
  if not same then
    update resonans_app.documents set
      revision = revision + 1, changed_by = nullif(current_setting('app.actor', true), ''), changed_at = now()
      where tenant_id = r.tenant_id and id = r.document_id;
  end if;
  -- Nothing differs from the published page any more, so nothing is in review.
  if tg_op = 'DELETE' and d.status = 'published' then
    delete from resonans_app.document_reviews
      where tenant_id = r.tenant_id and document_id = r.document_id;
  end if;
  return null;
end $$;

drop trigger if exists document_drafts_count_change on resonans_app.document_drafts;
create trigger document_drafts_count_change
  after insert or update or delete on resonans_app.document_drafts
  for each row execute function resonans_app.count_draft_change();
