-- The public asset route asks, for every request, whether a file outside the
-- bin has the storage key in the address. This index answers that without
-- reading the project's other files. It holds live files only, like the
-- question.
create index if not exists assets_tenant_live_key_idx
  on resonans_app.assets (tenant_id, storage_key)
  where deleted_at is null;
