// Every action the server writes has a sentence, in every language of Studio
// (US-R340 AC-3, US-R342 AC-5). The list is read from the server's own source.
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'
import { translate } from '~/composables/useT'
import { activity } from '~/test/activity'
import { t } from '~/test/nuxt'
import { said, SENTENCES } from './said'

const source = readFileSync(join(__dirname, '../../../../internal/activity/actions.go'), 'utf8')
const actions = [...new Set([...source.matchAll(/"([a-z]+\.[a-z_]+)"/g)].map((m) => m[1]!))]
const daT = (key: string, params?: Record<string, string | number>) => translate('da', key, params)
const details = { count: 3, role: 'editor', field: 'venue', from: 'place', to: 'venue', type: 'image', required: true, status: 502, direction: 'in' }

describe('what a row says', () => {
  it('is known for every action of the server, and for no other', () => {
    expect(actions.length).toBeGreaterThan(100)
    expect(Object.keys(SENTENCES).sort()).toEqual([...actions].sort())
  })

  it.each(actions)('%s: is a whole sentence, also in Danish', (action) => {
    for (const count of [1, 6]) {
      const [en, da] = [t, daT].map((x) => said(x, activity(action, { count, details })).text)
      expect(da).not.toBe(en)
      // Only what the row itself puts in is left open.
      for (const text of [en!, da!]) expect(text.replaceAll(/\{(who|thing)\}/g, '')).not.toMatch(/[{}]|undefined/)
    }
  })

  it.each([
    ['document.draft_saved', { count: 1 }, '{who} saved {thing}'],
    ['document.draft_saved', { count: 6 }, '{who} saved {thing} 6 times'],
    ['media.uploaded', { count: 4, details: { type: 'image' } }, '{who} uploaded 4 files'],
    ['media.uploaded', { details: { type: 'audio' } }, '{who} uploaded an audio file'],
    ['media.replaced', {}, '{who} replaced a file'],
    ['list.entries_added', { details: { count: 1 } }, '{who} added an entry to the list {thing}'],
    ['list.imported', { details: { count: 2 } }, '{who} imported 2 entries into the list {thing}'],
    ['project.approval_required_set', { details: { required: false } }, '{who} turned off approval before publishing'],
    ['project.moved', { details: { direction: 'out' } }, '{who} moved the project {thing} to another organisation'],
    ['member.role_changed', { details: { role: 'editor' } }, '{who} changed the role of {thing} to Editor'],
    ['organisation.member_role_changed', { details: { role: 'admin' } }, '{who} changed the role of {thing} to Admin'],
    ['organisation.member_role_changed', { details: { role: 'admin', from: 'member' } }, '{who} changed the role of {thing} from Member to Admin'],
    ['member.added', { target: { id: 'u1' }, details: { role: 'editor' } }, '{who} joined as Editor'],
    ['organisation.member_added', { target: { id: 'u1' }, details: { role: 'member' } }, '{who} joined as Member'],
    ['organisation.member_added', { target: { id: 'u2' }, details: { role: 'member' } }, '{who} added {thing} as Member'],
    ['something.new', {}, '{who} changed {thing}'],
  ])('%s with %j: %s', (action, over, text) => {
    expect(said(t, activity(action, over)).text).toBe(text)
  })

  it('says what a failed call answered, when the role is told, and after which pages (US-R336)', () => {
    const failed = (details: object, pages: object[] = [], subtype = 'empty') =>
      said(t, activity('webhook.failed', { actor: { type: 'system', person: null }, details, pages: pages as never, target: { subtype } })).text
    expect(failed({ status: 502, count: 3 }, [{ id: 'd1', title: 'x' }])).toBe('Build hook {thing} failed with 502 after publishing {page} and 2 more')
    expect(failed({ status: 0, count: 1 }, [{ id: 'd1', title: 'x' }])).toBe('Build hook {thing} failed with no answer after publishing {page}')
    expect(failed({})).toBe('Build hook {thing} failed')
    expect(failed({ status: 500 }, [], 'json')).toBe('Webhook {thing} failed with 500')
    expect(failed({ status: 0 }, [], 'json')).toBe('Webhook {thing} failed with no answer')
    expect(failed({}, [], 'json')).toBe('Webhook {thing} failed')
  })

  it.each([
    ['invitation.renewed', {}, '{who} sent an invitation again', ''],
    ['invitation.renewed', { details: { role: 'owner', from: 'member' } }, '{who} sent an invitation again, now as Owner', 'someone as Owner'],
    ['invitation.created', { details: { role: 'admin' } }, '{who} invited {thing}', 'someone as Admin'],
    ['member.invited', { details: { role: 'editor' } }, '{who} invited {thing}', 'someone as Editor'],
    ['invitation.accepted', { inviter: 'I' }, '{who} accepted an invitation from {thing}', 'I'],
    ['invitation.declined', { inviter: 'I' }, '{who} declined an invitation from {thing}', 'I'],
    ['invitation.declined', {}, '{who} declined an invitation', ''],
  ])('%s with %j: says the role an invitation gives, and who it is from (US-R348)', (action, { details = {}, ...target }: { details?: object; inviter?: string }, text, thing) => {
    expect(said(t, activity(action, { details, target: { type: 'invitation', title: '', ...target } }))).toMatchObject({ text, thing })
  })

  it('names who did it, also when it was no person, and what has no title', () => {
    const by = (type: 'person' | 'api_key' | 'schedule' | 'system') => said(t, activity('document.published', { actor: { type, person: null } }))
    expect(by('person')).toMatchObject({ who: 'Someone', text: '{who} published {thing}' })
    expect(by('system').who).toBe('The server')
    expect(by('schedule').text).toBe('{who} published {thing} by schedule')
    expect(by('api_key').text).toBe('{who} published {thing} with an API key')
    expect(said(t, activity('document.created', { target: { title: '' } })).thing).toBe('Untitled')
    expect(said(t, activity('member.disabled', { target: { type: 'person', title: '' } })).thing).toBe('someone')
  })
})
