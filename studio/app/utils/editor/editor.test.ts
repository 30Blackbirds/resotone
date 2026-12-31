import { describe, expect, it } from 'vitest'
import { lampFor, legend } from './status'
import {
  threads, resolvedCount, initials, mentionedIds, stored, textParts, written,
} from './comments'
import { apiError, describe as describeErr, conflictOf } from './errors'
import { toInstant, scheduleProblem, partsOf } from './schedule'
import { actionLabel, canRestore, nextBefore } from './history'
import { fileName, ordered, pretty } from './json'
import { isDirty, draftPatch, stable } from './dirty'
import { addressProblems, chosenAddress, chooseAddress, fillAddress, namesPage, siteOf, sitePath } from './previewAddress'
import type { Comment, HistoryEntry } from './types'
import { person } from '../../../test/fake'
import { t } from '../../test/nuxt'


// Fake people (rockfaker, seed 42): Agnes Hedegaard and Rasmus Larsen.
const agnes = person(10)
const rasmus = person(11)

const c = (id: string, extra: Partial<Comment> = {}): Comment => ({
  id, documentId: 'd', componentKey: 'hero', text: id, author: 'u', authorName: 'U', mentions: [], mentionNames: {}, createdAt: '2026-12-20T10:00:00Z', ...extra,
})

describe('status lamp', () => {
  it('maps each status and lets a schedule win', () => {
    expect(lampFor(t, 'draft')).toEqual({ state: 'draft', label: 'Draft' })
    expect(lampFor(t, 'published').state).toBe('published')
    expect(lampFor(t, 'changed').state).toBe('changed')
    expect(lampFor(t, 'changed').label).toBe('Changed')
    expect(lampFor(t, 'published', '2027-01-01T00:00:00Z').label).toBe('Scheduled')
    expect(lampFor(t, 'published', '2027-01-01T00:00:00Z').state).toBe('scheduled')
    expect(lampFor(t, 'draft', { failedAt: 'x' })).toEqual({ state: 'failed', label: 'Schedule failed' })
    expect(lampFor(t, 'draft', null).label).toBe('Draft')
    expect(legend(t).map((l) => l.state)).toEqual(['published', 'draft', 'changed', 'scheduled', 'failed'])
  })
})

describe('comments', () => {
  const list = [c('a'), c('b', { parentId: 'a' }), c('x', { resolvedAt: 't' }), c('orphan', { parentId: 'gone' })]
  it('threads replies and hides resolved', () => {
    const open = threads(list)
    expect(open.map((t) => t.comment.id)).toEqual(['a', 'orphan'])
    expect(open[0]!.replies.map((r) => r.id)).toEqual(['b'])
    expect(threads(list, true)).toHaveLength(3)
    expect(resolvedCount(list)).toBe(1)
  })
  it('makes initials', () => {
    expect(initials(agnes.name)).toBe('AH')
    expect(initials('anna')).toBe('A')
    expect(initials('  ')).toBe('?')
    expect(initials('Anna Maria Holm')).toBe('AH')
  })
  const [id1, id2, id3] = ['11111111-1111-4111-8111-111111111111', '22222222-2222-4222-8222-222222222222', '33333333-3333-4333-8333-333333333333'] as const
  it('stores a mention by id, longest name first', () => {
    // One member's name is the start of another's.
    const first = agnes.name.split(' ')[0]!
    const ms = [{ id: id1, name: first }, { id: id2, name: agnes.name }, { id: id3, name: '' }]
    expect(stored(`@${agnes.name} can you check?`, ms)).toBe(`@[${id2}] can you check?`)
    expect(stored(`(@${first.toLowerCase()}, @${agnes.name})`, ms)).toBe(`(@[${id1}], @[${id2}])`)
    for (const none of ['no one', `mail@${first}`, `@${first}x`, '@', '@@']) expect(stored(none, ms)).toBe(none)
  })
  it('stores the one that was picked when two have the same name', () => {
    const twins = [{ id: id1, name: agnes.name }, { id: id2, name: agnes.name }]
    const twice = `@${agnes.name} @${agnes.name}`
    expect(stored(twice, twins, [id2, id1])).toBe(`@[${id2}] @[${id1}]`)
    expect(stored(twice, twins)).toBe(`@[${id1}] @[${id1}]`)
  })
  it('reads the ids of a stored text, and writes the names back', () => {
    const text = `@[${id1}] and @[${id2.toUpperCase()}], not @[x] <b>`
    expect(textParts(text)).toEqual([{ id: id1 }, { text: ' and ' }, { id: id2 }, { text: ', not @[x] <b>' }])
    expect(mentionedIds(text)).toEqual([id1, id2])
    expect(mentionedIds('no one')).toEqual([])
    expect(written(text, (id) => (id === id1 ? agnes.name : 'Someone'))).toBe(`@${agnes.name} and @Someone, not @[x] <b>`)
  })
})

describe('errors', () => {
  it('reads the API error and says what happened', () => {
    const conflict = apiError({ statusCode: 409, data: { code: 'version_conflict', error: 'x', version: 4, editor: 'u2', updatedAt: 't' } })
    expect(describeErr(t, 'save', conflict)).toBe('Someone else saved this page while you edited it')
    expect(conflictOf(conflict)).toEqual({ version: 4, editor: 'u2', updatedAt: 't' })
    expect(conflictOf(apiError({ statusCode: 500 }))).toBeNull()

    const req = apiError({ statusCode: 422, data: { code: 'rule_broken', error: '2 problem(s) need fixing before publishing', problems: [{ path: 'a', rule: 'required', message: 'Fill this in' }] } })
    expect(describeErr(t, 'publish', req)).toBe('Fix this before publishing')

    expect(describeErr(t, 'save', apiError(new Error('fetch failed')))).toBe('Could not save, your changes are kept')
    expect(describeErr(t, 'publish', apiError(new Error('fetch failed')))).toBe('No connection, try again')
    expect(describeErr(t, 'publish', apiError({ status: 403 }))).toBe('You do not have permission to do this')
    expect(describeErr(t, 'save', apiError({ status: 500 }))).toBe('Could not save, your changes are kept')
    expect(describeErr(t, 'publish', apiError({ status: 500 }))).toBe('Could not publish, try again')
    expect(describeErr(t, 'comment', apiError({ status: 500 }))).toBe('Could not send the comment, try again')
    expect(describeErr(t, 'other', apiError({ status: 500, data: { error: 'boom' } }))).toBe('Something went wrong. Try again.')
    expect(apiError(null)).toEqual({ status: 0, code: '', data: {} })
  })
})

describe('schedule', () => {
  const now = new Date('2026-12-20T12:00:00Z')
  // Nowhere near the time zone of the machine this runs on, or a test is lucky.
  const zone = 'Asia/Tokyo'
  const on = (day: string, month: string, year: string, time: string) => toInstant({ day, month, year }, time, zone)
  it('builds an instant and refuses past or impossible times', () => {
    const at = on('24', '12', '2026', '09:30')
    expect(at?.toISOString()).toBe('2026-12-24T00:30:00.000Z')
    expect(scheduleProblem(t, at, now)).toBe('')
    expect(on('4', '1', '2027', '9:05')?.toISOString()).toBe('2027-01-04T00:05:00.000Z')
    expect(scheduleProblem(t, on('1', '1', '2020', '10:00'), now)).toBe('Pick a time in the future')
    expect(on('31', '2', '2027', '10:00')).toBeNull()
    expect(on('1', '1', '2027', '25:00')).toBeNull()
    expect(on('1', '1', '2027', 'soon')).toBeNull()
    expect(on('', '1', '2027', '10:00')).toBeNull()
    expect(scheduleProblem(t, null, now)).toBe('Enter a date and a time')
    expect(partsOf(new Date('2027-01-01T22:05:00Z'), zone)).toEqual({ date: { day: '2', month: '1', year: '2027' }, time: '07:05' })
  })
})

describe('history', () => {
  it('labels, restores and pages', () => {
    expect(actionLabel(t, 'scheduled_publish')).toBe('Published on schedule')
    expect(actionLabel(t, 'saved')).toBe('Edited')
    expect(actionLabel(t, 'odd')).toBe('odd')
    const e = (v: number): HistoryEntry => ({ version: v, action: 'saved', title: 't', createdAt: 'x' })
    expect(canRestore(e(3), 3)).toBe(false)
    expect(canRestore(e(2), 3)).toBe(true)
    expect(nextBefore([e(5), e(4)], 2)).toBe(4)
    expect(nextBefore([e(5)], 2)).toBeNull()
  })
})

describe('json view', () => {
  it('says what the document is before its content (US-R138 AC-1)', () => {
    const given = { version: 2, updatedAt: 'x', data: {}, status: 'draft', locale: 'da', slug: 's', type: 'page', id: '1' }
    expect(Object.keys(ordered(given))).toEqual(['id', 'type', 'slug', 'locale', 'status', 'updatedAt', 'version', 'data'])
    expect(ordered(given)).toEqual(given)
  })

  it('pretty-prints and names the file', () => {
    expect(pretty({ a: 1 })).toBe('{\n  "a": 1\n}')
    expect(fileName('releases/night-songs', 'da', 'draft')).toBe('releases-night-songs.da.draft.json')
    expect(fileName('', 'en', 'published')).toBe('document.en.published.json')
  })
})

describe('dirty', () => {
  const saved = { title: 'T', slug: 's', body: { a: 1, b: { c: 2 } } }
  it('ignores key order and sends only what changed', () => {
    expect(isDirty(null, saved)).toBe(false)
    expect(isDirty(saved, { title: 'T', slug: 's', body: { b: { c: 2 }, a: 1 } })).toBe(false)
    expect(isDirty(saved, { ...saved, title: 'U' })).toBe(true)
    expect(draftPatch(saved, { ...saved, slug: 'x', body: { a: 2 } })).toEqual({ slug: 'x', body: { a: 2 } })
    expect(draftPatch(saved, { ...saved, title: 'U' })).toEqual({ title: 'U' })
    expect(stable([{ b: 1, a: 2 }])).toBe('[{"a":2,"b":1}]')
  })
})

describe('preview address', () => {
  it('remembers the person\'s choice per project and fills the template', () => {
    const mem = new Map<string, string>()
    const store = { getItem: (k: string) => mem.get(k) ?? null, setItem: (k: string, v: string) => void mem.set(k, v) } as Storage
    const list = [{ name: 'Production', url: 'https://site.example/api/preview?path={path}' }, { name: 'Local', url: 'http://localhost:3000/api/preview?path={path}' }]
    expect(chosenAddress([], 'p', store)).toBeNull()
    expect(chosenAddress(list, 'p', store)?.name).toBe('Production')
    chooseAddress('Local', 'p', store)
    expect(chosenAddress(list, 'p', store)?.name).toBe('Local')
    expect(chosenAddress(list, 'other', store)?.name).toBe('Production')
    expect(chosenAddress(list.slice(0, 1), 'p', store)?.name).toBe('Production') // the chosen one was removed
  })

  const page = { type: 'page', slug: 'releases/a b', locale: 'da', token: 'x.y&z' }
  it.each([
    ['https://s.example/p/{type}/{slug}?t={token}&l={locale}', 'https://s.example/p/page/releases/a%20b?t=x.y%26z&l=da'],
    ['https://s.example/api/preview?path={path}&t={token}', 'https://s.example/api/preview?path=%2Freleases%2Fa%20b&t=x.y%26z'],
    ['https://s.example/{path}?t={token}', 'https://s.example/releases/a%20b?t=x.y%26z'],
    ['https://s.example/draft{path}?t={token}', 'https://s.example/draft/releases/a%20b?t=x.y%26z'],
    ['https://s.example/', 'https://s.example/'], // the token goes only where it is asked for
  ])('fills %s in, and a slug adds nothing to it (US-R312)', (url, filled) => {
    expect(fillAddress(url, { ...page, path: sitePath(page.slug, false) })).toBe(filled)
  })
  it('has "/" as the path of the front page', () => {
    const at = (url: string) => fillAddress(url, { ...page, path: sitePath('home', true) })
    expect(at('https://s.example/{path}?t=1')).toBe('https://s.example/?t=1')
    expect(at('https://s.example/p?path={path}')).toBe('https://s.example/p?path=%2F')
  })

  it.each([
    ['https://s.example/{path}?token={token}', { host: 's.example', href: 'https://s.example/' }],
    ['http://localhost:4000/p?path={path}', { host: 'localhost:4000', href: 'http://localhost:4000/' }],
    ['javascript:alert(1)', null],
    ['', null],
    [undefined, null],
  ])('has the front page of %s as the site (US-R340 AC-6)', (url, site) => {
    expect(siteOf(url)).toEqual(site)
  })

  it.each([['?path={path}', true], ['/{slug}', true], ['/{type}', false], ['/', false]])('knows whether %s names the page (US-R311)', (rest, names) => {
    expect(namesPage(`https://s.example${rest}`)).toBe(names)
  })

  it('says what is wrong with each address (US-R311)', () => {
    const all = ['https://s.example/{slug}?t={token}', 'http://localhost:3000/?t={token}', 'http://s.example/?t={token}', 'https://s.example/{slug}', ''].map((url, i) => ({ name: ['Production', 'Local', ' production', '', 'Other'][i]!, url }))
    expect(addressProblems(all)).toEqual([
      { name: '', url: '' },
      { name: '', url: '' },
      { name: 'name_taken', url: 'not_https' },
      { name: 'name_required', url: 'no_token' },
      { name: '', url: 'not_https' },
    ])
  })
})
