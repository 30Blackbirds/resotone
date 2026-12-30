-- Work on a whole project that takes longer than a request: the export
-- (US-R318) and the copy to a new project (US-R319). A server claims a job for a short while (lease_until) and renews
-- the claim while it works, so a job whose server died is taken up by another,
-- and at most one server works on it.
--
-- requested_by      a person's id, never a name: the one who may fetch the file
-- attempts          how many servers have started on it
-- claim             the claim that holds it now: another one's writes are refused
-- lease_until       until when the claim holds; for a job that waits, until when
--                   it keeps the project from being deleted
-- done, total       how far it is, in things of its own kind
-- storage_key       the file it makes, set before the file is; null when there is
--                   none, or none any more
-- size_bytes        the size of the finished file
-- expires_at        when the finished file is deleted
-- error_code        why it failed, a word and never a message
-- target_id         the project a copy makes; tenant_id is the one it copies
-- input             what the person asked for, to ask for it again
-- missing           how many files of the project the storage did not have
--
-- projects.copying_from is the project a new one is being copied from, and null
-- once it is ready. Until then nobody may open, change or fetch it.
--
-- Everything here is new, so the version before this one keeps running beside
-- it. It cannot start a copy, but it would open a project that is being copied:
-- duplicate no project before every server runs this version. That version deletes a project without asking here; the job then fails
-- nothing and its file is deleted with the others when the project is purged.
create table if not exists resonans_app.project_jobs (
  id            uuid        primary key default gen_random_uuid(),
  tenant_id     uuid        not null,
  kind          text        not null check (kind in ('export', 'copy')),
  state         text        not null default 'queued' check (state in ('queued', 'running', 'done', 'failed')),
  requested_by  uuid        not null,
  created_at    timestamptz not null default now(),
  finished_at   timestamptz,
  attempts      integer     not null default 0,
  claim         uuid,
  lease_until   timestamptz not null,
  done          bigint      not null default 0,
  total         bigint      not null default 0,
  storage_key   text        check (storage_key <> ''),
  size_bytes    bigint      not null default 0,
  expires_at    timestamptz,
  error_code    text        not null default '',
  target_id     uuid,
  input         jsonb       not null default '{}',
  missing       bigint      not null default 0,
  constraint project_jobs_finished_check check ((state in ('done', 'failed')) = (finished_at is not null)),
  constraint project_jobs_claim_check check ((state = 'running') = (claim is not null)),
  constraint project_jobs_target_check check ((kind = 'copy') = (target_id is not null))
);

alter table resonans_app.projects add column if not exists copying_from uuid;

-- One at a time of a kind in a project, whichever server is asked.
create unique index if not exists project_jobs_active_idx
  on resonans_app.project_jobs (tenant_id, kind) where state in ('queued', 'running');
create index if not exists project_jobs_tenant_idx
  on resonans_app.project_jobs (tenant_id, kind, requested_by, created_at desc);
create index if not exists project_jobs_expiry_idx
  on resonans_app.project_jobs (expires_at) where storage_key is not null;

alter table resonans_app.project_jobs enable row level security;
alter table resonans_app.project_jobs force row level security;

drop policy if exists project_jobs_tenant_isolation on resonans_app.project_jobs;
create policy project_jobs_tenant_isolation on resonans_app.project_jobs
  for all
  using      (tenant_id = current_setting('app.tenant_id', false)::uuid)
  with check (tenant_id = current_setting('app.tenant_id', false)::uuid);

-- The runner has no project to start from. Like the one of planned publishes
-- (0030) it may only SELECT, only in a transaction that set app.job_runner, and
-- it reads project ids only.
drop policy if exists project_jobs_runner_scan on resonans_app.project_jobs;
create policy project_jobs_runner_scan on resonans_app.project_jobs
  for select
  using (current_setting('app.job_runner', true) = 'on');
