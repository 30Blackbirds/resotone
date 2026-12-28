// What differs between two versions of a page (US-R168).
import { describe, expect, it } from 'vitest'
import type { BlockType, Field } from '~/composables/useResonans'
import { album, band, richText, text, tour, venue } from '../../../test/fake'
import { comparePages, isAddress, isTitle, outOfOrder, type Side } from './compare'
import type { Body, Component } from './componentTree'

const fields: Field[] = [
  { name: 'lead', type: 'string', i18n: true },
  { name: 'body', type: 'blocks' },
]
const components: BlockType[] = [
  { name: 'card', fields: [{ name: 'heading', type: 'string' }, { name: 'text', type: 'richtext' }, { name: 'image', type: 'asset' }, { name: 'more', type: 'link' }] },
  { name: 'row', fields: [{ name: 'name', type: 'string' }, { name: 'cards', type: 'blocks' }] },
]
const options = { model: { fields, components }, main: 'da', languages: ['da', 'en'], locale: 'en' }
const card = (i: number, more: Body = {}): Component => ({ _type: 'card', _key: `c${i}`, heading: band(i).name, ...more })
const row = (key: string, cards: Component[]): Component => ({ _type: 'row', _key: key, name: venue(0).name, cards })
const page = (body: Component[], more: Partial<Side> & { own?: Body } = {}): Side => ({ title: album(0).title, slug: 'tour/home', body: { body, ...more.own }, ...more })
const compare = (before: Side, now: Side) => comparePages(before, now, options)
/** Each group in short: "changed c1 heading". */
const told = (before: Side, now: Side) =>
  compare(before, now).changes.map((c) => [c.whole ?? (c.rows.length ? 'changed' : ''), c.moved ? 'moved' : '', c.key || 'page', ...c.rows.map((r) => r.field.name + (r.language ? `:${r.language}` : ''))].filter(Boolean).join(' '))

describe('US-R168 AC-4: changes in page order', () => {
  it('has none for the same page, whatever order its keys are stored in', () => {
    const now = page([{ heading: band(1).name, _key: 'c1', _type: 'card' }])
    expect(compare(page([card(1)]), now)).toEqual({ changes: [], count: 0 })
  })

  it('puts title, address and the other page fields first, then each component where it is', () => {
    const before = page([card(1), card(2), card(3), card(4)], { own: { lead: { da: text(0) } } })
    const now = page([card(1, { heading: tour(0).name }), card(5), card(3), card(4)], { title: album(1).title, slug: 'tour/new', own: { lead: { da: text(1) } } })
    const { changes, count } = compare(before, now)
    expect(told(before, now)).toEqual(['changed page _title _address lead:da', 'changed c1 heading', 'removed c2 heading', 'added c5 heading'])
    expect(isTitle(changes[0]!.rows[0]!.field) && isAddress(changes[0]!.rows[1]!.field)).toBe(true)
    expect(changes[0]!.rows[1]).toMatchObject({ before: '/tour/home', now: '/tour/new' })
    expect(count).toBe(6)
  })

  it('tells what was removed where it was, also from the top', () => {
    expect(told(page([card(1), card(2), card(3)]), page([card(2)]))).toEqual(['removed c1 heading', 'removed c3 heading'])
  })

  it('says nothing of an address the version does not know', () => {
    expect(told(page([], { slug: undefined }), page([]))).toEqual([])
    expect(told(page([], { slug: 'old' }), page([]))).toEqual(['changed page _address'])
  })

  it('names a component by its title field as it is now, and one that is gone as it was', () => {
    const { changes } = compare(page([card(1), card(2)]), page([card(1, { heading: tour(1).name })]))
    expect(changes.map((c) => c.title)).toEqual([tour(1).name, band(2).name])
  })
})

describe('US-R168 AC-4: moved', () => {
  it('is only what changed place among those in both', () => {
    expect(told(page([card(1), card(2), card(3)]), page([card(3), card(1), card(2)]))).toEqual(['moved c3'])
    expect(compare(page([card(1), card(2), card(3)]), page([card(3), card(1), card(2)])).changes[0]!.moved).toEqual({ from: 3, to: 1 })
  })

  it('is not what an added or a removed neighbour pushed', () => {
    expect(told(page([card(1), card(2)]), page([card(5), card(1), card(2)]))).toEqual(['added c5 heading'])
    expect(told(page([card(1), card(2), card(3)]), page([card(2), card(3)]))).toEqual(['removed c1 heading'])
  })

  it('can be changed too, and both count', () => {
    const before = page([card(1), card(2), card(3)])
    const now = page([card(3, { heading: tour(0).name }), card(1), card(2)])
    expect(told(before, now)).toEqual(['changed moved c3 heading'])
    expect(compare(before, now).count).toBe(2)
  })

  it('says what it is in when that is another component', () => {
    const { changes } = compare(page([row('r1', [card(1)]), row('r2', [])]), page([row('r1', []), row('r2', [card(1)])]))
    expect(changes).toHaveLength(1)
    expect(changes[0]).toMatchObject({ key: 'c1', rows: [], moved: { out: { parent: { key: 'r1' } }, into: { parent: { key: 'r2' } } } })
  })

  it.each([[[0, 1, 2], []], [[2, 0, 1], [0]], [[1, 2, 0], [2]], [[3, 2, 1, 0], [0, 1, 2]], [[], []]])('takes the fewest that explain the order: %j', (order, moved) => {
    expect([...outOfOrder(order)]).toEqual(moved)
  })
})

describe('US-R168 AC-4: components inside components', () => {
  it('are matched by key, and the one around them is not changed', () => {
    expect(told(page([row('r1', [card(1), card(2)])]), page([row('r1', [card(1), card(2, { heading: tour(0).name }), card(3)])]))).toEqual(['changed c2 heading', 'added c3 heading'])
  })

  it('are another component when the key has another kind now', () => {
    expect(told(page([card(1)]), page([{ _type: 'row', _key: 'c1', name: venue(1).name }]))).toEqual(['removed c1 heading', 'added c1 name'])
  })
})

describe('US-R168 AC-6, AC-7: fields', () => {
  it('says which language changed, the main one first, also one the project no longer has', () => {
    const lead = (o: unknown) => page([], { own: { lead: o } })
    expect(told(lead({ en: text(0), da: text(1), de: text(2) }), lead({ en: text(1), da: text(0) }))).toEqual(['changed page lead:da lead:en lead:de'])
  })

  it('reads a text from before it was translated as the main language', () => {
    const lead = (o: unknown) => page([], { own: { lead: o } })
    expect(told(lead(text(0)), lead({ da: text(0), en: text(1) }))).toEqual(['changed page lead:en'])
  })

  it('counts empty as empty, and a link that opens no new tab as one that does not say', () => {
    const before = card(1, { text: [], image: '', more: { kind: 'url', target: 'https://example.org' } })
    const now = card(1, { text: undefined, more: { kind: 'url', target: 'https://example.org', newTab: false } })
    expect(told(page([before]), page([now]))).toEqual([])
    expect(told(page([before]), page([{ ...now, more: { kind: 'url', target: 'https://example.org', newTab: true } }]))).toEqual(['changed c1 more'])
  })

  it('tells a file from its alt text', () => {
    const image = (asset: string, alt?: unknown) => page([card(1, { image: alt ? { asset, alt } : asset })])
    expect(told(image('a1'), image('a2'))).toEqual(['changed c1 image'])
    const { changes } = compare(image('a1', { da: text(0) }), image('a1', { da: text(1) }))
    expect(changes[0]!.rows).toMatchObject([{ alt: true, language: 'da', before: text(0), now: text(1) }])
    expect(compare(image('a1', text(0)), image('a1')).changes[0]!.rows).toMatchObject([{ alt: true, before: text(0), language: undefined }])
  })
})

describe('US-R168 AC-11: what is no longer in the model', () => {
  it('is compared like the rest, under the name it was stored with', () => {
    const quote = (words: string): Component => ({ _type: 'old_quote', _key: 'q', words, on: true, long: richText(words) })
    const { changes } = compare(page([quote(text(0))]), page([quote(text(1))]))
    expect(changes).toMatchObject([{ key: 'q', type: 'old_quote', rows: [{ field: { label: 'words', type: 'text' } }, { field: { label: 'long', type: 'richtext' } }] }])
  })

  it('is found in a field that is gone, and its languages too', () => {
    const own = (more: Body) => page([card(1, more)], { own: { extra: [card(2, more)] } })
    expect(told(own({ byline: { da: text(0) } }), own({ byline: { da: text(1) } }))).toEqual(['changed c1 byline:da', 'changed c2 byline:da'])
  })
})

it('US-R168 AC-12: reads two pages without changing them', () => {
  const [before, now] = [page([card(1), row('r', [card(2)])]), page([row('r', []), card(2)])]
  const copies = structuredClone([before, now])
  compare(before, now)
  expect([before, now]).toEqual(copies)
})
