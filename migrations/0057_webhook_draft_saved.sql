-- A fourth webhook event (US-R130): 'draft_saved', a page saved as a draft.
-- Only the check constraints change; no target gets an event it did not ask
-- for, and no row is touched.
alter table resonans_app.webhook_targets
  drop constraint if exists webhook_targets_events_check;
alter table resonans_app.webhook_targets
  add constraint webhook_targets_events_check check (
    cardinality(events) > 0
    and events <@ array['published', 'unpublished', 'deleted', 'draft_saved']::text[]);

alter table resonans_app.webhook_events
  drop constraint if exists webhook_events_event_type_check;
alter table resonans_app.webhook_events
  add constraint webhook_events_event_type_check
  check (event_type in ('published', 'unpublished', 'deleted', 'draft_saved', 'test'));

-- A publish asks for the unsent ones of its document.
create index if not exists webhook_events_draft_saved_idx
  on resonans_app.webhook_events (tenant_id, document_id) where event_type = 'draft_saved';
