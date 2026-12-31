package duplicate

// table is one table whose rows are copied as they are, but for the ids.
type table struct {
	name string
	// columns is what a row is made with. Every name is written here on
	// purpose, as in the export: a column that a later migration adds is not
	// copied until somebody has decided that it may be.
	columns string
	// read is the same columns of the project $1.
	read string
	// from is the rows to read, in an order in which each can be written.
	from string
	// content is set for what is copied only with the content.
	content bool
}

// settingsColumns are the project settings that shape content.
const settingsColumns = `tenant_id, home_document_id, enabled_types, locales, approval_required, time_zone, default_type, special_slugs,
	default_locale, language_fallback, max_upload_bytes, upload_types, require_alt`

// tables are the copied tables, each after the ones it points at. The
// components and lists are copied by Model, and the documents are in
// documents. Left out for good: members, invitations, API keys, webhooks,
// preview addresses, activity, usage, comments, reviews, schedules, earlier
// addresses, versions and jobs.
var tables = []table{
	{
		name:    "tenant_settings",
		columns: settingsColumns,
		read:    settingsColumns,
		from:    `resonans_app.tenant_settings where tenant_id = $1`,
	},
	{
		// Its id is in no other row.
		name:    "tags",
		columns: `tenant_id, name, label, created_at, updated_at`,
		read:    `tenant_id, name, label, created_at, updated_at`,
		from:    `resonans_app.tags where tenant_id = $1 order by name`,
	},
	{
		name:    "document_folders",
		columns: `id, tenant_id, parent_id, name, path, created_at, updated_at`,
		read:    `id, tenant_id, parent_id, name, path, created_at, updated_at`,
		from:    `resonans_app.document_folders where tenant_id = $1 order by path`,
		content: true,
	},
	{
		name:    "asset_folders",
		columns: `id, tenant_id, name, created_at, updated_at`,
		read:    `id, tenant_id, name, created_at, updated_at`,
		from:    `resonans_app.asset_folders where tenant_id = $1 order by name`,
		content: true,
	},
	{
		name: "assets",
		columns: `id, tenant_id, folder_id, kind, storage_key, filename, mime, size_bytes, width, height, hotspot, alt, alt_texts, decorative,
			copyright, tags, search_text, content_hash, pages, variants_failed, created_at, updated_at`,
		read: `id, tenant_id, folder_id, kind, storage_key, filename, mime, size_bytes, width, height, hotspot, alt, alt_texts, decorative,
			copyright, tags, search_text, content_hash, pages, variants_failed, created_at, updated_at`,
		from:    `resonans_app.assets where tenant_id = $1 and deleted_at is null order by id`,
		content: true,
	},
}

// documents are the pages, navigations and global settings: what the editor
// shows now, each as a draft. The address of a draft is taken only while no
// other page has it; then the live one is, which is always free.
var documents = table{
	name:    "documents",
	columns: `id, tenant_id, dataset, type, slug, title, body, status, tags, folder_id, created_at, updated_at`,
	read: `d.id, d.tenant_id, d.dataset, d.type,
		case when w.slug is null or w.slug = d.slug or exists (
			select 1 from resonans_app.documents o left join resonans_app.document_drafts ow on ow.tenant_id = o.tenant_id and ow.document_id = o.id
			where o.tenant_id = d.tenant_id and o.dataset = d.dataset and o.type = d.type and o.deleted_at is null and o.id <> d.id
			  and (o.slug = w.slug or ow.slug = w.slug)) then d.slug else w.slug end as slug,
		coalesce(w.title, d.title) as title, coalesce(w.body, d.body) as body, 'draft' as status, d.tags, d.folder_id,
		d.created_at, coalesce(w.updated_at, d.updated_at) as updated_at`,
	from: `resonans_app.documents d left join resonans_app.document_drafts w on w.tenant_id = d.tenant_id and w.document_id = d.id
		where d.tenant_id = $1 and d.deleted_at is null and ($2 or d.type = any($3)) order by d.id`,
}
