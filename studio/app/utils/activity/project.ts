// What Activity of a project has of its own: which kinds of rows a role sees,
// where each row leads, and the summary beside them.
import type { LocationQueryRaw, RouteLocationRaw } from 'vue-router'
import { maySee, type SettingsPageId } from '~/utils/settingsPages'
import type { SectionId, Translate } from '~/utils/shell'
import type { ActivityEntry } from './entries'

/** The pages Waiting counts, as the page tree can show them alone. */
export const PAGES_SHOWN = ['changed', 'scheduled'] as const
export type PagesShown = (typeof PAGES_SHOWN)[number]
export const isPagesShown = (v: unknown): v is PagesShown => PAGES_SHOWN.includes(v as PagesShown)

export interface ActivitySummary {
  timeZone: string
  publishes: {
    days: { date: string; count: number }[]
    total: number
    /** The four weeks before; null when entries are not kept that long. */
    before: number | null
  }
  counts: { documents: number; media: number; components: number; lists: number; members: number }
}

/** Whether a role opens a page of the settings. In development mode there is
 *  no role, and everything is offered. */
export const opens = (page: SettingsPageId, role: string | null) => !role || maySee(page, role)

/** The kinds a role has rows of (internal/activity/actions.go). */
export const activityKinds = (t: Translate, role: string | null) => [
  { value: 'pages', label: t('Pages') },
  { value: 'comments', label: t('Comments') },
  { value: 'media', label: t('Media') },
  { value: 'components', label: t('Components and lists') },
  ...(opens('webhooks', role) ? [{ value: 'webhooks', label: t('Webhooks') }] : []),
  ...(opens('members', role) ? [{ value: 'people', label: t('People and roles') }] : []),
  { value: 'settings', label: t('Settings and keys') },
]

const section = (overlay: SectionId, at: LocationQueryRaw = {}): RouteLocationRaw => ({ query: { overlay, ...at } })

/** The page of Project settings a change of the project was made on. */
const SETTINGS_OF: Readonly<Record<string, SettingsPageId>> = {
  'project.languages_changed': 'languages',
  'project.media_rules_changed': 'media',
  'project.preview_addresses_set': 'preview',
  'project.exported': 'danger',
  'project.duplicated': 'danger',
}
const settingsOf = (e: ActivityEntry): SettingsPageId | undefined => {
  switch (e.target.type) {
    case 'webhook':
      return 'webhooks'
    case 'api_key':
      return 'keys'
    case 'person':
    case 'invitation':
      return 'members'
    case 'project':
      // A file of these rows: there is nowhere else to see it.
      if (e.action === 'activity.exported') return undefined
      return SETTINGS_OF[e.action] ?? 'project'
  }
}

/** Where a row leads (US-R343); nowhere when the thing is gone, or when the
 *  role may not open it. */
export function placeOf(e: ActivityEntry, role: string | null): RouteLocationRaw | undefined {
  const { type, id, name, subtype, exists } = e.target
  const page = settingsOf(e)
  // An invitation has no page of its own: it is in the list of members.
  if (page) return (exists || type === 'invitation') && opens(page, role) ? section('settings', { tab: page }) : undefined
  if (!exists) return undefined
  switch (type) {
    case 'document':
      if (e.kind === 'comments' && e.action !== 'comment.deleted') return { path: `/${subtype}/${id}`, query: { comment: e.details.comment } }
      return { path: `/${subtype}/${id}`, query: { history: e.at } }
    case 'asset':
      return section('media', e.count > 1 ? {} : { field: id })
    case 'media_folder':
      return section('media', { tab: id })
    case 'component':
      return section('components', { tab: name, field: e.action === 'field.deleted' ? undefined : (e.details.field ?? e.details.to) })
    case 'global':
      return section('global', { tab: name })
    case 'list':
      return section('lists', { tab: name })
    case 'tag':
      return section('tags')
  }
}
