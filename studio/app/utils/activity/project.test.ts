// Where a row of a project's Activity leads (US-R343), and which kinds of rows
// a role is offered (US-R341 AC-3).
import { describe, expect, it } from 'vitest'
import { activity } from '~/test/activity'
import { t } from '~/test/nuxt'
import type { ActivityEntry } from './entries'
import { activityKinds, placeOf } from './project'

type Over = NonNullable<Parameters<typeof activity>[1]>
const AT = activity().at
const to = (action: string, over: Over, role: string | null = 'admin') => placeOf(activity(action, over), role)
const overlay = (o: string, more: object = {}) => ({ query: { overlay: o, ...more } })
const target = (type: string, more: Partial<ActivityEntry['target']> = {}) => ({ target: { type, id: 'x1', ...more } })

describe('a row leads to', () => {
  it.each<[string, string, Over, object]>([
    ['the page as it was then', 'document.published', {}, { path: '/page/d1', query: { history: AT } }],
    ['the comment in its thread', 'comment.replied', { kind: 'comments', details: { comment: 'c1' } }, { path: '/page/d1', query: { comment: 'c1' } }],
    ['the page, when the comment is gone', 'comment.deleted', { kind: 'comments', details: { comment: 'c1' } }, { path: '/page/d1', query: { history: AT } }],
    ['the file', 'media.uploaded', target('asset'), overlay('media', { field: 'x1' })],
    ['Media, for several files', 'media.uploaded', { count: 3, ...target('asset') }, overlay('media')],
    ['the folder of files', 'media.folder_created', target('media_folder'), overlay('media', { tab: 'x1' })],
    ['the component', 'component.updated', target('component', { name: 'release' }), overlay('components', { tab: 'release' })],
    ['the field', 'field.added', { details: { field: 'venue' }, ...target('component', { name: 'release' }) }, overlay('components', { tab: 'release', field: 'venue' })],
    ['the field by its new name', 'field.renamed', { details: { from: 'place', to: 'venue' }, ...target('component', { name: 'release' }) }, overlay('components', { tab: 'release', field: 'venue' })],
    ['the component, when the field is gone', 'field.deleted', { details: { field: 'venue' }, ...target('component', { name: 'release' }) }, overlay('components', { tab: 'release' })],
    ['the global', 'global.published', target('global', { name: 'footer' }), overlay('global', { tab: 'footer' })],
    ['the list', 'list.created', target('list', { name: 'venues' }), overlay('lists', { tab: 'venues' })],
    ['Tags', 'tag.created', target('tag', { name: 'live' }), overlay('tags')],
    ['Webhooks', 'webhook.failed', target('webhook'), overlay('settings', { tab: 'webhooks' })],
    ['API keys', 'apikey.created', target('api_key'), overlay('settings', { tab: 'keys' })],
    ['Members', 'member.role_changed', target('person'), overlay('settings', { tab: 'members' })],
    ['Members, also for an invitation that was used', 'member.invited', target('invitation', { exists: false }), overlay('settings', { tab: 'members' })],
    ['Project', 'project.updated', target('project'), overlay('settings', { tab: 'project' })],
    ['Languages', 'project.languages_changed', target('project'), overlay('settings', { tab: 'languages' })],
    ['Media rules', 'project.media_rules_changed', target('project'), overlay('settings', { tab: 'media' })],
    ['Preview', 'project.preview_addresses_set', target('project'), overlay('settings', { tab: 'preview' })],
    ['the danger zone', 'project.exported', target('project'), overlay('settings', { tab: 'danger' })],
  ])('%s (AC-1, AC-2)', (_, action, over, place) => {
    expect(JSON.parse(JSON.stringify(to(action, over)))).toEqual(place)
  })

  it('nowhere when the thing is gone (AC-3)', () => {
    for (const type of ['document', 'asset', 'component', 'list', 'webhook', 'api_key', 'person']) expect(to('x.y', target(type, { exists: false })), type).toBeUndefined()
  })

  it('nowhere when the role may not open it (AC-4)', () => {
    expect(to('webhook.created', target('webhook'), 'editor')).toBeUndefined()
    expect(to('webhook.created', target('webhook'), 'publisher')).toBeDefined()
    expect(to('apikey.created', target('api_key'), 'publisher')).toBeUndefined()
    expect(to('project.exported', target('project'), 'developer')).toBeUndefined()
    expect(to('project.languages_changed', target('project'), 'viewer')).toBeDefined()
    expect(to('apikey.created', target('api_key'), null)).toBeDefined() // development mode
  })

  it('nowhere for an export of Activity itself', () => {
    expect(to('activity.exported', target('project'))).toBeUndefined()
  })

  it('nowhere for a folder of pages, which has no page of its own', () => {
    expect(to('folder.created', target('folder'))).toBeUndefined()
  })
})

it('offers the kinds a role has rows of', () => {
  const kinds = (role: string | null) => activityKinds(t, role).map((k) => k.value)
  const all = ['pages', 'comments', 'media', 'components', 'webhooks', 'people', 'settings']
  expect(kinds('admin')).toEqual(all)
  expect(kinds(null)).toEqual(all)
  expect(kinds('publisher')).toEqual(all.filter((k) => k !== 'people'))
  expect(kinds('viewer')).toEqual(all.filter((k) => k !== 'people' && k !== 'webhooks'))
})
