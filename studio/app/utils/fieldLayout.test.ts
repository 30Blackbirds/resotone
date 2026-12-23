import { describe, expect, it } from 'vitest'
import type { Field } from '~/composables/useResonans'
import { band, text } from '../../test/fake'
import { canBeTitle, documentTitle, filledIn, groupFields, titleField, titleText, visibleFields } from './fieldLayout'

const f = (name: string, over: Partial<Field> = {}): Field => ({ name, type: 'string', ...over })
const names = (fields: Field[]) => fields.map((x) => x.name)

describe('groups (US-R238)', () => {
  it('come in the order of the first field that uses each, and keep the order inside', () => {
    const groups = groupFields([f('a', { group: 'SEO' }), f('b'), f('c', { group: 'SEO' }), f('d', { group: 'Press' })])
    expect(groups.map((g) => [g.name, names(g.fields)])).toEqual([
      ['SEO', ['a', 'c']],
      ['Content', ['b']],
      ['Press', ['d']],
    ])
  })
  it('are gone when no field uses them', () => {
    expect(groupFields([f('a')]).map((g) => g.name)).toEqual(['Content'])
  })
})

describe('fields shown only when another is filled in (US-R241)', () => {
  const fields = [f('image', { type: 'asset' }), f('caption', { showWhen: 'image' }), f('credit', { showWhen: 'caption' })]
  it('follow the whole chain', () => {
    expect(names(visibleFields(fields, {}))).toEqual(['image'])
    expect(names(visibleFields(fields, { image: 'a1' }))).toEqual(['image', 'caption'])
    expect(names(visibleFields(fields, { image: 'a1', caption: text(0) }))).toEqual(['image', 'caption', 'credit'])
    expect(names(visibleFields(fields, { caption: text(0) }))).toEqual(['image'])
  })
  it('are shown when the other field is gone', () => {
    expect(names(visibleFields([f('caption', { showWhen: 'gone' })], {}))).toEqual(['caption'])
  })
  it.each([
    ['text', f('x'), ' ', false],
    ['an answered No', f('x', { type: 'boolean' }), false, true],
    ['zero', f('x', { type: 'number' }), 0, true],
    ['an empty list', f('x', { type: 'blocks' }), [], false],
    ['a link with no target', f('x', { type: 'link' }), { kind: 'url', target: '' }, false],
    ['an image with alt text', f('x', { type: 'asset' }), { asset: 'a1', alt: '' }, true],
    ['nothing', f('x'), undefined, false],
  ])('%s', (_name, field, value, want) => {
    expect(filledIn(field, value)).toBe(want)
  })
  it('read a translated value in the project language, as publishing does', () => {
    const field = f('x', { i18n: true })
    expect(filledIn(field, { da: 'Hej', en: '' }, 'en')).toBe(false)
    expect(filledIn(field, { da: 'Hej', en: '' })).toBe(true)
  })
})

describe('the title (US-R240)', () => {
  it('is the chosen field, else the first when its type reads as text', () => {
    expect(titleField([f('a'), f('b', { useAsTitle: true })])?.name).toBe('b')
    expect(titleField([f('a'), f('b')])?.name).toBe('a')
    expect(titleField([f('image', { type: 'asset' }), f('b')])).toBeUndefined()
  })
  it('can be Text, Textarea, Number, Date and Option only', () => {
    const all = ['string', 'text', 'number', 'date', 'enum', 'richtext', 'asset', 'boolean', 'blocks', 'link', 'reference'] as const
    expect(all.filter(canBeTitle)).toEqual(['string', 'text', 'number', 'date', 'enum'])
  })
  it('is one line, in the language asked for or the first there is', () => {
    expect(titleText(f('a'), ' one\n two ')).toBe('one two')
    expect(titleText(f('a', { i18n: true }), { da: 'Hej', en: 'Hi' }, 'en')).toBe('Hi')
    expect(titleText(f('a', { i18n: true }), { da: 'Hej', en: '' }, 'en')).toBe('Hej')
    expect(titleText(f('a', { type: 'enum', multiple: true }), ['rock', 'jazz'])).toBe('rock, jazz')
    expect(titleText(f('a', { type: 'number' }), 0)).toBe('0')
  })
  it('names a document when chosen, which else keeps its own title', () => {
    const d = { title: 'page-1', body: { name: band(0).name } }
    expect(documentTitle(d, [f('name', { useAsTitle: true })])).toBe(band(0).name)
    expect(documentTitle(d, [f('name')])).toBe('page-1')
    expect(documentTitle({ title: 'page-1' }, [f('name', { useAsTitle: true })])).toBe('page-1')
    expect(documentTitle(d)).toBe('page-1')
  })
})
