// Who sees which page of Project settings, and where addresses lead (US-R321).
import { beforeEach, describe, expect, it } from 'vitest'
import { t } from '~/test/nuxt'
import { FORMER_ADDRESSES, mayChange, maySee, pageToShow, rememberPage, SETTINGS_MIN_ROLE, SETTINGS_ROLES, settingsMenu, whoMayChange } from './settingsPages'

beforeEach(() => localStorage.clear())
const menu = (role: string | null) => settingsMenu(t, role).map((g) => `${g.label}: ${g.pages.map((p) => p.label).join(', ')}`)

it('is a menu in groups, with the pages the role sees', () => {
  expect(menu('admin')).toEqual(['General: Project', 'Configuration: Preview, Languages, Webhooks, API keys, Media', 'Team: Members and roles', 'Misc: Danger zone'])
  expect(menu('developer')).toEqual(['General: Project', 'Configuration: Preview, Languages, Webhooks, API keys, Media'])
  expect(menu('publisher')).toEqual(['General: Project', 'Configuration: Preview, Languages, Webhooks, Media'])
  for (const role of ['editor', 'reviewer', 'viewer']) expect(menu(role)).toEqual(['General: Project', 'Configuration: Preview, Languages, Media'])
  expect(menu(null)).toEqual([])
})

it('is one table: the menu bar opens from the lowest role that sees a page', () => {
  expect(SETTINGS_MIN_ROLE).toBe('viewer')
  for (const id of Object.keys(SETTINGS_ROLES) as (keyof typeof SETTINGS_ROLES)[]) expect(mayChange(id, 'publisher')).toBe(false)
  expect(maySee('members', 'developer')).toBe(false)
  expect(mayChange('webhooks', 'developer')).toBe(true)
  // A page that can be changed can be seen.
  for (const id of Object.keys(SETTINGS_ROLES) as (keyof typeof SETTINGS_ROLES)[]) expect(maySee(id, SETTINGS_ROLES[id].change)).toBe(true)
  expect(whoMayChange(t, 'danger')).toBe('Only an Admin can change these settings')
  expect(whoMayChange(t, 'media')).toBe('Only an Admin or a Developer can change these settings')
})

describe('the page to show', () => {
  it('is the one in the address, by its name now or before', () => {
    expect(pageToShow('media', 'admin')).toBe('media')
    expect(pageToShow('general', 'admin')).toBe('project')
    expect(pageToShow('tokens', 'admin')).toBe('keys')
  })
  it('is else the one used last, else the first', () => {
    expect(pageToShow(undefined, 'admin')).toBe('project')
    rememberPage('webhooks')
    expect(pageToShow(undefined, 'admin')).toBe('webhooks')
    expect(pageToShow('nothing', 'admin')).toBe('webhooks')
  })
  it('is never one the role does not see', () => {
    rememberPage('members')
    expect(pageToShow('danger', 'developer')).toBe('project')
    expect(pageToShow('webhooks', 'editor')).toBe('project')
    expect(pageToShow('project', null)).toBeNull()
  })
})

it('leads the addresses from before to their page', () => {
  expect(Object.fromEntries(FORMER_ADDRESSES.map((a) => [a.path, typeof a.redirect === 'string' ? a.redirect : a.redirect.query.tab]))).toEqual({
    '/settings': 'project', '/preview-addresses': 'preview', '/tokens': 'keys', '/webhooks': 'webhooks', '/members': 'members', '/profile': '/account',
  })
})
