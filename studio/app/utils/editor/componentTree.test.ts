// The tree operations of the editor (US-R112 to US-R117), on their own.
import { describe, expect, it } from 'vitest'
import type { Field } from '~/composables/useResonans'
import { model, pageBody } from '~/test/componentPage'
import { band, richText, text } from '../../../test/fake'
import {
  allowedIn, componentLine, copyComponent, countInside, insertAt, movePlace, newComponent, pathTo, placeAt, placesOf, randomKey, removePlace,
  setAt, valueAt, whyNotAdd, whyNotRemove, withKeys, type Component, type Model,
} from './componentTree'

const places = (body = pageBody()) => placesOf(body, model)
const place = (key: string, body = pageBody()) => places(body).find((p) => p.key === key)!
const keys = (body: Record<string, unknown>) => places(body).map((p) => p.key)

/** The body as it was, to see that a change left it alone. */
function unchanged(change: (body: ReturnType<typeof pageBody>) => unknown) {
  const body = pageBody()
  const result = change(body)
  expect(body).toEqual(pageBody())
  return result as ReturnType<typeof pageBody>
}

describe('where the components are', () => {
  it('lists every component before the ones inside it, also one the project no longer has', () => {
    expect(places().map((p) => [p.key, p.path, p.index, p.siblings, p.parent?.key])).toEqual([
      ['hero', 'body.0', 0, 4, undefined],
      ['buy', 'body.0.buttons.0', 0, 1, 'hero'],
      ['grid', 'body.1', 1, 4, undefined],
      ['card1', 'body.1.items.0', 0, 2, 'grid'],
      ['card2', 'body.1.items.1', 1, 2, 'grid'],
      ['prose', 'body.2', 2, 4, undefined],
      ['gone', 'body.3', 3, 4, undefined],
    ])
  })

  it('finds a single component under its field, with the type the field knows', () => {
    const footer = places({ footer: { _key: 'f', title: { da: text(0) } } })[0]!
    expect(footer).toMatchObject({ key: 'f', path: 'footer', index: 0, siblings: 1, component: { _type: 'card' } })
  })

  it('finds the innermost component on a path, and those around it', () => {
    expect(placeAt(places(), 'body.1.items.1.title')?.key).toBe('card2')
    expect(placeAt(places(), 'body.1.items')?.key).toBe('grid')
    expect(placeAt(places(), 'body.10')).toBeUndefined()
    expect(placeAt(places(), 'lead')).toBeUndefined()
    expect(pathTo(place('card2')).map((p) => p.key)).toEqual(['grid', 'card2'])
    expect(countInside(places(), place('grid'))).toBe(2)
    expect(countInside(places(), place('prose'))).toBe(0)
  })

  it('names a component by its title field in the language, else by its name alone', () => {
    const line = (key: string) => componentLine(place(key).component, model.components, 'da')
    expect(line('card1')).toBe(`card · ${band(1).name}`)
    expect(line('prose')).toBe('prose')
    expect(line('gone')).toBe('gone')
  })
})

describe('what a field may hold', () => {
  const items: Field = { name: 'items', type: 'blocks', allow: ['card', 'gone'], minItems: 1, maxItems: 3 }
  const single: Field = { name: 'footer', type: 'component', component: 'card' }

  it('is what its settings allow and the project has', () => {
    expect(allowedIn(items, model.components)).toEqual(['card'])
    expect(allowedIn(single, model.components)).toEqual(['card'])
    expect(allowedIn({ name: 'x', type: 'blocks' }, model.components)).toEqual([])
  })

  it.each([
    ['one below Most', items, 2, null, null],
    ['at Most', items, 3, { rule: 'most', n: 3 }, null],
    ['past Most', items, 4, { rule: 'most', n: 3 }, null],
    ['at Fewest', items, 1, null, { rule: 'fewest', n: 1 }],
    ['no limits', { name: 'x', type: 'blocks' } as Field, 0, null, null],
    ['an empty single component', single, 0, null, { rule: 'fewest', n: 1 }],
    ['a single component', single, 1, { rule: 'most', n: 1 }, { rule: 'fewest', n: 1 }],
  ])('%s', (_name, field, count, add, remove) => {
    expect(whyNotAdd(field, count)).toEqual(add)
    // An empty list has nothing to remove, whatever its limits say.
    if (count) expect(whyNotRemove(field, count)).toEqual(remove)
  })
})

describe('changes', () => {
  it('sets a value and copies only what is on the path', () => {
    const before = pageBody()
    const next = setAt(before, 'body.1.items.0.link', text(2))
    expect(valueAt(next, 'body.1.items.0.link')).toBe(text(2))
    expect(valueAt(before, 'body.1.items.0.link')).toBeUndefined()
    expect(valueAt(next, 'body.0')).toBe(valueAt(before, 'body.0'))
  })

  it('takes an undefined value away', () => {
    expect(unchanged((b) => setAt(b, 'lead', undefined))).not.toHaveProperty('lead')
  })

  it('adds to a list, to a list that is not there yet, and to a single component field', () => {
    const slot = place('card1').slot
    expect(keys(unchanged((b) => insertAt(b, slot, 1, newComponent('card', [], 'new'))))).toEqual(['hero', 'buy', 'grid', 'card1', 'new', 'card2', 'prose', 'gone'])
    const [, body, footer] = model.fields
    expect(insertAt({}, { field: body!, path: 'body' }, 0, newComponent('hero', [], 'new'))).toEqual({ body: [{ _type: 'hero', _key: 'new' }] })
    expect(insertAt({}, { field: footer!, path: 'footer' }, 0, newComponent('card', [], 'new'))).toEqual({ footer: { _type: 'card', _key: 'new' } })
  })

  it('removes a component with what is inside it', () => {
    expect(keys(unchanged((b) => removePlace(b, place('grid', b))))).toEqual(['hero', 'buy', 'prose', 'gone'])
  })

  it('moves one place, and not past either end', () => {
    expect(keys(unchanged((b) => movePlace(b, place('card2', b), -1))).slice(3, 5)).toEqual(['card2', 'card1'])
    expect(keys(unchanged((b) => movePlace(b, place('hero', b), 1)))).toEqual(['grid', 'card1', 'card2', 'hero', 'buy', 'prose', 'gone'])
    const body = pageBody()
    expect(movePlace(body, place('hero', body), -1)).toBe(body)
    expect(movePlace(body, place('gone', body), 1)).toBe(body)
  })
})

describe('keys', () => {
  it('are 12 hex characters, and not the same twice', () => {
    expect(randomKey()).toMatch(/^[0-9a-f]{12}$/)
    expect(new Set(Array.from({ length: 50 }, randomKey)).size).toBe(50)
  })

  it('are new at every depth of a copy, with every value kept (US-R116 AC-2)', () => {
    let n = 0
    const original = { ...place('grid').component, tracks: [{ _key: 'row', name: text(3) }] } as Component
    const copy = copyComponent(original, () => `new${n++}`)
    const without = (v: unknown) => JSON.parse(JSON.stringify(v), (k, x) => (k === '_key' ? undefined : x))
    expect(without(copy)).toEqual(without(original))
    expect(JSON.stringify(copy).match(/"_key":"[^"]*"/g)).toHaveLength(4)
    for (const old of ['grid', 'card1', 'card2', 'row']) expect(JSON.stringify(copy)).not.toContain(`"_key":"${old}"`)
    ;(copy.items as Component[])[0]!.title = 'changed'
    expect((original.items as Component[])[0]!.title).toEqual({ da: band(1).name })
  })

  it('of Portable Text stay in a copy: they tie its links to their words', () => {
    const value = [{ _type: 'block', _key: 'b', markDefs: [{ _key: 'l', _type: 'link' }], children: [{ _type: 'span', _key: 's', marks: ['l'], text: text(0) }] }]
    const copy = copyComponent({ _type: 'prose', _key: 'p', text: value }, () => 'new')
    expect(copy).toEqual({ _type: 'prose', _key: 'new', text: value })
    expect(copy.text).not.toBe(value)
  })

  it('are given to components without one, or with one already used, the same way each time', () => {
    const body = { body: [{ _type: 'hero' }, { _type: 'hero' }, { _type: 'grid', _key: 'a', items: [{ _type: 'card', _key: 'a' }] }] }
    const found = keys(withKeys(body, model))
    expect(found[2]).toBe('a')
    expect(new Set(found).size).toBe(4)
    expect(found.every((k) => /^[A-Za-z0-9_-]{1,64}$/.test(k))).toBe(true)
    expect(keys(withKeys(structuredClone(body), model))).toEqual(found)
    const whole = pageBody()
    expect(withKeys(whole, model)).toBe(whole)
  })
})

describe('a new component', () => {
  it('says nothing of the form of a text: there is one', () => {
    expect(newComponent('rich_text', [], 'k')).toEqual({ _type: 'rich_text', _key: 'k' })
  })

  it('has the default values of its fields, each a copy of its own, and nothing for the rest (US-R222)', () => {
    const intro = richText(text(0))
    const components: Model['components'] = [
      {
        name: 'ticket',
        fields: [
          { name: 'price', type: 'number', default: 0 },
          { name: 'seated', type: 'boolean', default: false },
          { name: 'intro', type: 'richtext', default: intro },
          { name: 'note', type: 'string' },
          { name: 'old', type: 'string', default: null },
          // It can hold itself: nothing is made inside it.
          { name: 'extra', type: 'component', component: 'ticket' },
        ],
      },
    ]
    const made = newComponent('ticket', components, 'k')
    expect(made).toEqual({ _type: 'ticket', _key: 'k', price: 0, seated: false, intro })
    expect(made.intro).not.toBe(intro)
  })

  it('holds the one component of each Component field, and stops at one that would hold itself (US-R233)', () => {
    const one = (name: string, component: string, more: object = {}) => ({ name, type: 'component' as const, component, ...more })
    const components: Model['components'] = [
      { name: 'ticket', fields: [one('venue', 'venue'), one('again', 'ticket'), one('unset', '')] },
      { name: 'venue', fields: [{ name: 'open', type: 'boolean', default: true }, one('ticket', 'ticket'), one('map', 'map')] },
      { name: 'map', fields: [] },
    ]
    const key = expect.stringMatching(/^[A-Za-z0-9_-]{1,64}$/)
    expect(newComponent('ticket', components, 'k')).toEqual({
      _type: 'ticket', _key: 'k', venue: { _type: 'venue', _key: key, open: true, map: { _type: 'map', _key: key } },
    })
  })
})
