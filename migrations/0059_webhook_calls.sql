-- Webhook calls (US-R330 to US-R335, US-R372): one call a minute for a build
-- hook, a call made by hand, and the last call of a webhook. The version
-- before this one names none of the new columns and keeps running beside it.
--
-- webhook_targets.last_call      how the last call went, null before the first
--                                and after the address was changed. The log is
--                                emptied after a while; this is not.
-- webhook_targets.bundled_at     when the changes of a build hook were last
--                                gathered into a call: the minute is counted
--                                here, whichever process sends
-- webhook_targets.manual_at      when a person last asked for a call
-- webhook_deliveries.bundled     waits for the build hook's minute to end
-- webhook_deliveries.changes     how many changes the call tells of
-- webhook_events.status          the document's status after the change
alter table resonans_app.webhook_targets
  add column if not exists last_call jsonb,
  add column if not exists bundled_at timestamptz,
  add column if not exists manual_at timestamptz;
alter table resonans_app.webhook_deliveries
  add column if not exists bundled boolean not null default false,
  add column if not exists changes integer not null default 1;
alter table resonans_app.webhook_events
  add column if not exists status text not null default '';

-- 'run' is a build a person starts by hand.
alter table resonans_app.webhook_events
  drop constraint if exists webhook_events_event_type_check;
alter table resonans_app.webhook_events
  add constraint webhook_events_event_type_check
  check (event_type in ('published', 'unpublished', 'deleted', 'draft_saved', 'test', 'run'));

-- The last call so far, from the log. Rows are read across tenants: a migrator
-- that only owns the tables is bound by their row level security, so for that
-- role it is unforced until the end of this transaction, as in 0017.
do $backfill$
declare
  bypass boolean;
begin
  select rolsuper or rolbypassrls into bypass from pg_roles where rolname = current_user;
  if not coalesce(bypass, false) then
    alter table resonans_app.webhook_targets no force row level security;
    alter table resonans_app.webhook_deliveries no force row level security;
  end if;
  update resonans_app.webhook_targets t
  set last_call = jsonb_build_object('at', d.updated_at, 'state', d.state, 'status', d.last_status,
                                     'error', d.last_error, 'attempts', d.attempts)
  from (
    select distinct on (target_id) target_id, updated_at, state, last_status, last_error, attempts
    from resonans_app.webhook_deliveries
    where last_duration_ms is not null
    order by target_id, updated_at desc
  ) d
  where d.target_id = t.id and t.last_call is null;
  if not coalesce(bypass, false) then
    alter table resonans_app.webhook_targets force row level security;
    alter table resonans_app.webhook_deliveries force row level security;
  end if;
end
$backfill$;
