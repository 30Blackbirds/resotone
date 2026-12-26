import { describe, expect, it } from 'vitest'
import { lampFor, legend } from './status'
import { UndoStack } from './undo'
import {
  threads, resolvedCount, initials, mentionedIds, mentionQuery, suggestMembers, insertMention,
  relativeTime, componentLabel, componentKeys,
} from './comments'
import { apiError, describe as describeErr, conflictOf } from './errors'
import { toInstant, scheduleProblem, partsOf } from './schedule'
import { actionLabel, canRestore, nextBefore } from './history'
import { pretty, fileName } from './json'
import { isDirty, draftPatch, stable } from './dirty'
import { chosenAddress, chooseAddress, fillAddress } from './previewAddress'
import type { Comment, HistoryEntry } from './types'
import { person } from '../../../test/fake'
import { t } from '../../test/nuxt'

const day = (iso: string) => iso.slice(0, 10)

// Fake people (rockfaker, seed 42): Agnes Hedegaard and Rasmus Larsen.
const agnes = person(10)
const rasmus = person(11)

const c = (id: string, extra: Partial<Comment> = {}): Comment => ({
  id, documentId: 'd', componentKey: 'hero', text: id, author: 'u', authorName: 'U', mentions: [], createdAt: '2026-12-20T10:00:00Z', ...extra,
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
    expect(legend(t).map((l) => l.state)).toEqual(['draft', 'published', 'changed', 'scheduled', 'failed'])
  })
})

describe('undo', () => {
  it('undoes, redoes and forgets the future on a new change', () => {
    const u = new UndoStack<{ n: number }>(2)
    expect(u.undo({ n: 0 })).toBeUndefined()
    expect(u.redo({ n: 0 })).toBeUndefined()
    u.record({ n: 0 })
    u.record({ n: 0 }) // the same state twice is one step
    u.record({ n: 1 })
    u.record({ n: 2 }) // over the limit: the oldest goes
    expect(u.undo({ n: 3 })).toEqual({ n: 2 })
    expect(u.undo({ n: 2 })).toEqual({ n: 1 })
    expect(u.canUndo).toBe(false)
    expect(u.redo({ n: 1 })).toEqual({ n: 2 })
    expect(u.canRedo).toBe(true)
    u.record({ n: 9 })
    expect(u.canRedo).toBe(false)
    u.clear()
    expect(u.canUndo).toBe(false)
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
  it('finds mentions, longest name first', () => {
    // One member's name is the start of another's.
    const first = agnes.name.split(' ')[0]!
    const ms = [{ id: '1', name: first }, { id: '2', name: agnes.name }, { id: '3', name: '' }]
    expect(mentionedIds(`@${agnes.name} can you check?`, ms)).toEqual(['2'])
    expect(mentionedIds(`@${first.toLowerCase()} and @${agnes.name}`, ms).sort()).toEqual(['1', '2'])
    expect(mentionedIds('no one', ms)).toEqual([])
  })
  it('suggests and inserts mentions', () => {
    expect(mentionQuery('hi @Ag')).toBe('Ag')
    expect(mentionQuery('@')).toBe('')
    expect(mentionQuery('mail a@b')).toBeNull()
    expect(mentionQuery('hi')).toBeNull()
    const ms = [{ id: '1', name: agnes.name }, { id: '2', name: rasmus.name }]
    expect(suggestMembers('hede', ms)).toEqual([ms[0]])
    expect(suggestMembers('', ms)).toHaveLength(2)
    expect(insertMention('hi @Ag', ms[0]!)).toBe(`hi @${agnes.name} `)
  })
  it('says when, briefly', () => {
    const now = new Date('2026-12-20T12:00:00Z')
    expect(relativeTime(t, day, '2026-12-20T11:59:30Z', now)).toBe('just now')
    expect(relativeTime(t, day, '2026-12-20T11:55:00Z', now)).toBe('5 min ago')
    expect(relativeTime(t, day, '2026-12-20T09:00:00Z', now)).toBe('3 h ago')
    expect(relativeTime(t, day, '2026-12-19T12:00:00Z', now)).toBe('1 day ago')
    expect(relativeTime(t, day, '2026-12-17T12:00:00Z', now)).toBe('3 days ago')
    expect(relativeTime(t, day, '2026-11-01T12:00:00Z', now)).toBe('2026-11-01')
    expect(relativeTime(t, day, '2027-01-01T00:00:00Z', now)).toBe('just now')
  })
  it('marks a deleted component', () => {
    const keys = componentKeys({ body: [{ _key: 'hero', items: [{ _key: 'q1' }] }], x: 'y' })
    expect([...keys].sort()).toEqual(['hero', 'q1'])
    expect(componentLabel('q1', keys)).toEqual({ label: 'q1', deleted: false })
    expect(componentLabel('old', keys).deleted).toBe(true)
    expect(componentLabel('', keys).label).toBe('page')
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
  const now = new Date(2026, 11, 20, 12, 0)
  it('builds an instant and refuses past or impossible times', () => {
    const at = toInstant({ day: '24', month: '12', year: '2026' }, '09:30')
    expect(at?.getHours()).toBe(9)
    expect(scheduleProblem(t, at, now)).toBe('')
    expect(scheduleProblem(t, toInstant({ day: '1', month: '1', year: '2020' }, '10:00'), now)).toBe('Pick a time in the future')
    expect(toInstant({ day: '31', month: '2', year: '2027' }, '10:00')).toBeNull()
    expect(toInstant({ day: '1', month: '1', year: '2027' }, '25:00')).toBeNull()
    expect(toInstant({ day: '1', month: '1', year: '2027' }, 'soon')).toBeNull()
    expect(toInstant({ day: '', month: '1', year: '2027' }, '10:00')).toBeNull()
    expect(scheduleProblem(t, null, now)).toBe('Enter a date and a time')
    expect(partsOf(new Date(2027, 0, 2, 7, 5))).toEqual({ date: { day: '2', month: '1', year: '2027' }, time: '07:05' })
  })
})

describe('history', () => {
  it('labels, restores and pages', () => {
    expect(actionLabel(t, 'scheduled_publish')).toBe('Published on schedule')
    expect(actionLabel(t, 'odd')).toBe('odd')
    const e = (v: number): HistoryEntry => ({ version: v, action: 'saved', title: 't', createdAt: 'x' })
    expect(canRestore(e(3), 3)).toBe(false)
    expect(canRestore(e(2), 3)).toBe(true)
    expect(nextBefore([e(5), e(4)], 2)).toBe(4)
    expect(nextBefore([e(5)], 2)).toBeNull()
  })
})

describe('json view', () => {
  it('pretty-prints and names the file', () => {
    expect(pretty({ a: 1 })).toBe('{\n  "a": 1\n}')
    expect(fileName('night-songs', 'draft', 'da')).toBe('night-songs.draft.da.json')
    expect(fileName('', 'published', 'en')).toBe('document.published.en.json')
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
    expect(fillAddress(list[1]!.url, { path: '/' })).toBe('http://localhost:3000/api/preview?path=%2F')
    expect(fillAddress('https://s.example/p/{type}/{slug}?t={token}', { type: 'page', slug: 'a b', token: 'x.y' })).toBe('https://s.example/p/page/a%20b?t=x.y')
    expect(fillAddress('{path}{type}', {})).toBe('%2F')
  })
})
