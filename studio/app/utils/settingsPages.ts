// The pages of Project settings (US-R321): which there are, and the lowest role
// that sees each and that may change it. The one table of it: the menu bar, the
// palette, the menu at the left and the pages all ask here. The server has the
// last word on every read and change.
import type { Translate } from '~/utils/shell'
import { atLeast, PROJECT_ROLES, type ProjectRole } from '~/utils/workspace'

export type SettingsPageId = 'project' | 'preview' | 'languages' | 'webhooks' | 'keys' | 'media' | 'members' | 'danger'

export const SETTINGS_ROLES: Readonly<Record<SettingsPageId, { read: ProjectRole; change: ProjectRole }>> = {
  project: { read: 'viewer', change: 'developer' },
  preview: { read: 'viewer', change: 'developer' },
  languages: { read: 'viewer', change: 'developer' },
  webhooks: { read: 'publisher', change: 'developer' },
  keys: { read: 'developer', change: 'developer' },
  media: { read: 'viewer', change: 'developer' },
  members: { read: 'admin', change: 'admin' },
  danger: { read: 'admin', change: 'admin' },
}

const all = Object.entries(SETTINGS_ROLES) as [SettingsPageId, { read: ProjectRole; change: ProjectRole }][]
/** The lowest role that sees any of them, and so has Project settings at all. */
export const SETTINGS_MIN_ROLE = PROJECT_ROLES.find((r) => all.some(([, { read }]) => atLeast(r, read)))!

export const maySee = (page: SettingsPageId, role: string | null | undefined) => atLeast(role, SETTINGS_ROLES[page].read)
export const mayChange = (page: SettingsPageId, role: string | null | undefined) => atLeast(role, SETTINGS_ROLES[page].change)

/** What a person who sees a page and may not change it is told. */
export const whoMayChange = (t: Translate, page: SettingsPageId) =>
  SETTINGS_ROLES[page].change === 'admin' ? t('Only an Admin can change these settings') : t('Only an Admin or a Developer can change these settings')

/** A setting that is on or off, for the one who only reads it. */
export const yesNo = (t: Translate, on: boolean) => (on ? t('Yes') : t('No'))

/** The menu, with the pages the role sees; a group without any is left out. */
export function settingsMenu(t: Translate, role: string | null | undefined): { label: string; pages: { id: SettingsPageId; label: string }[] }[] {
  const groups: { label: string; pages: { id: SettingsPageId; label: string }[] }[] = [
    { label: t('General'), pages: [{ id: 'project', label: t('Project') }] },
    {
      label: t('Configuration'),
      pages: [
        { id: 'preview', label: t('Preview') },
        { id: 'languages', label: t('Languages') },
        { id: 'webhooks', label: t('Webhooks') },
        { id: 'keys', label: t('API keys') },
        { id: 'media', label: t('Media') },
      ],
    },
    { label: t('Team'), pages: [{ id: 'members', label: t('Members and roles') }] },
    { label: t('Misc'), pages: [{ id: 'danger', label: t('Danger zone') }] },
  ]
  return groups.map((g) => ({ ...g, pages: g.pages.filter((p) => maySee(p.id, role)) })).filter((g) => g.pages.length)
}

/** What the pages were called in an address before they had a menu. */
const FORMER: Readonly<Record<string, SettingsPageId>> = { general: 'project', tokens: 'keys' }
const LAST = 'resotone.settingsPage'

/** The page an address names, else the one that was used last, else the first:
 *  always one the role sees, or null when there is none. */
export function pageToShow(named: unknown, role: string | null | undefined): SettingsPageId | null {
  const seen = all.map(([id]) => id).filter((id) => maySee(id, role))
  const wanted = [typeof named === 'string' ? (FORMER[named] ?? named) : null, localStorage.getItem(LAST)]
  return seen.find((id) => id === wanted[0]) ?? seen.find((id) => id === wanted[1]) ?? seen[0] ?? null
}
export const rememberPage = (page: SettingsPageId) => localStorage.setItem(LAST, page)

/** Where the addresses from before lead: each page of settings had its own. */
const at = (tab: SettingsPageId) => ({ path: '/content', query: { overlay: 'settings', tab } })
export const FORMER_ADDRESSES = [
  { path: '/settings', redirect: at('project') },
  { path: '/preview-addresses', redirect: at('preview') },
  { path: '/tokens', redirect: at('keys') },
  { path: '/webhooks', redirect: at('webhooks') },
  { path: '/members', redirect: at('members') },
  { path: '/profile', redirect: '/account' },
]
