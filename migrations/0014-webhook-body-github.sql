-- A third body mode for webhook targets: 'github_dispatch' wraps the payload
-- as {"event_type": ..., "client_payload": {...}}, the body GitHub's
-- repository_dispatch endpoint requires. Only the check constraint changes;
-- no row is touched, and the two existing modes keep their meaning.
alter table resonans_app.webhook_targets
  drop constraint if exists webhook_targets_body_mode_check;
alter table resonans_app.webhook_targets
  add constraint webhook_targets_body_mode_check
  check (body_mode in ('json', 'empty', 'github_dispatch'));
