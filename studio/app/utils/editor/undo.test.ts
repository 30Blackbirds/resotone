// Undo and redo of a page (US-R122): what one step takes back, for the page
// and for one field of it.
import { describe, expect, it } from 'vitest'
import { undoField, type FieldRef } from './fieldRef'
import { UndoStack } from './undo'
import type { Editable } from './dirty'
import { band, text } from '../../../test/fake'

const page = (body: Editable['body'] = {}): Editable => ({ title: band(0).name, slug: 'home', body })
const hero = (over: object = {}) => ({ _type: 'hero', _key: 'hero', headline: text(0), ...over })
const headline: FieldRef = { key: 'hero', name: 'headline' }
const id = (ref: FieldRef) => undoField(ref).id

describe('undo', () => {
  it('has nothing to give when nothing was changed (AC-2)', () => {
    const u = new UndoStack<{ n: number }>()
    expect([u.canUndo, u.canRedo]).toEqual([false, false])
    expect(u.undo({ n: 0 })).toBeUndefined()
    expect(u.redo({ n: 0 })).toBeUndefined()
  })

  it('takes back and brings back the last change, one step each (AC-1)', () => {
    const u = new UndoStack<{ n: number }>()
    u.record({ n: 0 })
    u.record({ n: 0 }) // the same state twice is one step
    u.record({ n: 1 })
    expect(u.undo({ n: 2 })).toEqual({ n: 1 })
    expect(u.undo({ n: 1 })).toEqual({ n: 0 })
    expect(u.redo({ n: 0 })).toEqual({ n: 1 })
    expect(u.redo({ n: 1 })).toEqual({ n: 2 })
  })

  it('brings nothing back after a new change (AC-3)', () => {
    const u = new UndoStack<{ n: number }>()
    u.record({ n: 0 })
    u.undo({ n: 1 })
    expect(u.canRedo).toBe(true)
    u.record({ n: 0 })
    expect(u.canRedo).toBe(false)
  })

  it('lets go of the oldest step over its limit', () => {
    const u = new UndoStack<{ n: number }>(2)
    for (const n of [0, 1, 2]) u.record({ n })
    expect(u.undo({ n: 3 })).toEqual({ n: 2 })
    expect(u.undo({ n: 2 })).toEqual({ n: 1 })
    expect(u.canUndo).toBe(false)
  })
})

describe('undo of one field (AC-9)', () => {
  it('takes back that field and leaves what was changed elsewhere since', () => {
    const u = new UndoStack<Editable>()
    u.record(page({ body: [hero()] }), id(headline))
    const typed = page({ body: [hero({ headline: text(1) })] })
    u.record(typed, id({ meta: 'title' }))
    const now = { ...typed, title: band(1).name }

    const next = u.undo(now, undoField(headline))!
    expect(next.body).toEqual({ body: [hero()] })
    expect(next.title).toBe(band(1).name)
    // The step about the title does not bring the headline back.
    expect(u.undo(next)).toEqual(page({ body: [hero()] }))
    expect(u.redo(page({ body: [hero()] }))).toEqual(next)
    expect(u.redo(next)).toEqual(now)
  })

  it('has nothing for a field that was not changed, nor past a discard or a restored version', () => {
    const u = new UndoStack<Editable>()
    u.record(page({ body: [hero()] }), id(headline))
    expect(u.undo(page(), undoField({ key: 'hero', name: 'lead' }))).toBeUndefined()
    u.record(page({ body: [hero({ headline: text(1) })] }), '*')
    expect(u.undo(page(), undoField(headline))).toBeUndefined()
    expect(u.canUndo).toBe(true)
  })

  it('finds the field where its component is now', () => {
    const from = page({ body: [hero(), { _type: 'grid', _key: 'grid' }] })
    const to = page({ body: [{ _type: 'grid', _key: 'grid', items: [hero({ headline: text(1) })] }] })
    undoField(headline).copy(from, to)
    expect(to.body).toEqual({ body: [{ _type: 'grid', _key: 'grid', items: [hero()] }] })
  })

  it('changes nothing when the component is gone', () => {
    const to = page({ body: [] })
    undoField(headline).copy(page({ body: [hero()] }), to)
    expect(to).toEqual(page({ body: [] }))
  })

  it.each<[string, Editable['body'], Editable['body'], Editable['body']]>([
    ['leaves the other language', { lead: { da: 'a', en: 'b' } }, { lead: { da: 'x', en: 'y' } }, { lead: { da: 'a', en: 'y' } }],
    ['stores no empty text', { lead: { en: 'b' } }, { lead: { da: 'x', en: 'y' } }, { lead: { en: 'y' } }],
    ['stores no empty field', {}, { lead: { da: 'x' } }, {}],
  ])('of a translated one %s', (_what, from, to, want) => {
    const now = page(to)
    undoField({ key: '', name: 'lead', locale: 'da' }).copy(page(from), now)
    expect(now.body).toEqual(want)
  })
})
