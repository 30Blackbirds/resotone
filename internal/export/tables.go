package export

// section is one JSON file of the archive: the rows of a query, one object on
// each line of an array.
type section struct {
	path string
	// from is the rows, without what is read of them, for the count too.
	from string
	// fields is what is read of a row, as the arguments of json_build_object.
	// Every name is written here on purpose: a column that a later migration
	// adds is not in the archive until somebody has decided that it holds no
	// secret and names no person.
	fields string
	order  string
}

// sections are the archive's JSON files (docs/project-export.md). Left out,
// because they name people or hold what must stay in the project: comments,
// reviews, members, invitations, API keys, webhooks and their calls, preview
// addresses, what happened (activity), what the project uses, how far it is
// with Getting started, and who made a change.
var sections = []section{
	{
		path: "project.json",
		from: `resonans_app.projects p left join resonans_app.tenant_settings s on s.tenant_id = p.id where p.id = $1`,
		fields: `'id', p.id, 'name', p.name, 'slug', p.slug, 'createdAt', p.created_at,
			'languages', coalesce(s.locales, '[]'), 'defaultLanguage', coalesce(s.default_locale, ''), 'languageFallback', coalesce(s.language_fallback, false),
			'timeZone', coalesce(s.time_zone, ''), 'homeDocumentId', s.home_document_id, 'approvalRequired', coalesce(s.approval_required, false),
			'contentTypes', coalesce(s.enabled_types, '[]'), 'defaultContentType', coalesce(s.default_type, ''), 'specialSlugs', coalesce(s.special_slugs, false),
			'media', json_build_object('maxBytes', coalesce(s.max_upload_bytes, 0), 'types', coalesce(s.upload_types, '[]'), 'requireAlt', coalesce(s.require_alt, false))`,
		order: `p.id`,
	},
	{
		path:   "components.json",
		from:   `resonans_app.components c where c.tenant_id = $1`,
		fields: `'id', c.id, 'name', c.name, 'kind', c.kind, 'fields', c.fields, 'listColumns', c.list_columns, 'version', c.version, 'createdAt', c.created_at, 'updatedAt', c.updated_at`,
		order:  `c.name, c.id`,
	},
	{
		path: "lists.json",
		from: `resonans_app.lists l where l.tenant_id = $1`,
		fields: `'id', l.id, 'name', l.name, 'label', l.label, 'createdAt', l.created_at, 'updatedAt', l.updated_at,
			'entries', (select coalesce(json_agg(json_build_object('value', e.value, 'names', e.names) order by e.position, e.value), '[]')
				from resonans_app.list_entries e where e.tenant_id = l.tenant_id and e.list_id = l.id)`,
		order: `l.name, l.id`,
	},
	{
		path:   "tags.json",
		from:   `resonans_app.tags t where t.tenant_id = $1`,
		fields: `'id', t.id, 'name', t.name, 'label', t.label, 'createdAt', t.created_at, 'updatedAt', t.updated_at`,
		order:  `t.name, t.id`,
	},
	{
		path:   "folders.json",
		from:   `resonans_app.document_folders f where f.tenant_id = $1`,
		fields: `'id', f.id, 'parentId', f.parent_id, 'name', f.name, 'path', f.path, 'createdAt', f.created_at, 'updatedAt', f.updated_at`,
		order:  `f.path, f.id`,
	},
	{
		path: "documents.json",
		from: `resonans_app.documents d
			left join resonans_app.document_drafts w on w.tenant_id = d.tenant_id and w.document_id = d.id
			left join resonans_app.document_schedules p on p.tenant_id = d.tenant_id and p.document_id = d.id
			where d.tenant_id = $1`,
		fields: `'id', d.id, 'type', d.type, 'slug', d.slug, 'title', d.title, 'status', d.status, 'version', d.version, 'folderId', d.folder_id, 'tags', d.tags,
			'publishedAt', d.published_at, 'publishAt', p.publish_at, 'createdAt', d.created_at, 'updatedAt', d.updated_at, 'deletedAt', d.deleted_at, 'body', d.body,
			'draft', case when w.document_id is not null then json_build_object('title', w.title, 'slug', w.slug, 'updatedAt', w.updated_at, 'body', w.body) end,
			'earlierSlugs', (select coalesce(json_agg(json_build_object('slug', a.slug, 'replacedAt', a.replaced_at) order by a.replaced_at, a.slug), '[]')
				from resonans_app.document_addresses a where a.tenant_id = d.tenant_id and a.document_id = d.id)`,
		order: `d.id`,
	},
	{
		path: "document-versions.json",
		from: `resonans_app.document_versions v where v.tenant_id = $1`,
		fields: `'documentId', v.document_id, 'version', v.version, 'action', v.action, 'title', v.title, 'slug', v.slug, 'status', v.status,
			'createdAt', v.created_at, 'body', v.body`,
		order: `v.document_id, v.version, v.id`,
	},
	{
		path:   "media-folders.json",
		from:   `resonans_app.asset_folders f where f.tenant_id = $1`,
		fields: `'id', f.id, 'name', f.name, 'createdAt', f.created_at, 'updatedAt', f.updated_at`,
		order:  `f.name, f.id`,
	},
	{
		path: "media.json",
		from: mediaRows,
		fields: `'id', a.id, 'file', ` + mediaPath + `, 'filename', a.filename, 'kind', a.kind, 'type', a.mime, 'bytes', a.size_bytes,
			'width', a.width, 'height', a.height, 'pages', a.pages, 'focus', a.hotspot, 'folderId', a.folder_id, 'tags', a.tags,
			'alt', a.alt, 'altByLanguage', a.alt_texts, 'decorative', a.decorative, 'copyright', a.copyright,
			'createdAt', a.created_at, 'updatedAt', a.updated_at, 'deletedAt', a.deleted_at`,
		order: `a.id`,
	},
}

const (
	mediaRows = `resonans_app.assets a where a.tenant_id = $1`
	// mediaPath is where a file is in the archive: the last part of its
	// storage key, which the media service made safe and unique.
	mediaPath = `'media/' || regexp_replace(a.storage_key, '^.*/', '')`
)
