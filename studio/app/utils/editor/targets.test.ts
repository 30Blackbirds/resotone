// Where a document's targets are, and what is said of each (US-R234, US-R236).
import { describe, expect, it } from 'vitest'
import type { Field } from '~/composables/useResonans'
import { t } from '~/test/nuxt'
import { band, richText, text } from '../../../test/fake'
import { pageId, treePage } from '../../../test/pages'
import { placeOf, targetIds, targetWords } from './targets'

const f = (name: string, type: Field['type'], more: Partial<Field> = {}): Field => ({ name, type, ...more })
const linked = (i: number) => [{ ...richText(text(0))[0]!, markDefs: [{ _type: 'link', _key: 'l', kind: 'page', target: pageId(i) }, { _type: 'link', _key: 'm', kind: 'url', target: 'https://example.com' }] }]

describe('the documents a document points to', () => {
  const model = {
    fields: [f('cta', 'link'), f('site', 'link'), f('band', 'reference'), f('more', 'reference', { multiple: true }), f('lead', 'richtext'), f('words', 'richtext', { i18n: true }), f('title', 'string'), f('body', 'blocks')],
    components: [{ name: 'grid', fields: [f('items', 'blocks')] }, { name: 'card', fields: [f('to', 'link')] }],
  }
  it('are in its links, references and texts, in every language and at every depth, each once', () => {
    const body = {
      cta: { kind: 'page', target: pageId(1) },
      site: { kind: 'url', target: 'https://example.com' },
      band: pageId(2),
      more: [pageId(3), pageId(1), ''],
      lead: linked(4),
      words: { en: linked(5), da: linked(6) },
      title: pageId(9),
      body: [{ _type: 'grid', _key: 'g', items: [{ _type: 'card', _key: 'c', to: { kind: 'page', target: pageId(7) } }] }],
    }
    expect(targetIds(body, model).sort()).toEqual([1, 2, 3, 4, 5, 6, 7].map(pageId))
  })
  it('are none in a document that is empty or of another shape', () => {
    expect(targetIds({}, model)).toEqual([])
    expect(targetIds({ cta: 'x', lead: 'words', words: 'words', more: [3] }, model)).toEqual([])
  })
})

describe('what is said of a target', () => {
  it('is its title, lamp, address and type', () => {
    const page = treePage(0, { type: 'tour_date', slug: 'tour/november' })
    expect(targetWords(t, page)).toEqual({ title: page.title, sub: '/tour/november · Tour date', status: 'published', note: undefined })
    expect(targetWords(t, treePage(0, { title: '', slug: 'a' })).title).toBe('a')
    expect(placeOf(treePage(0, { type: 'General', slug: '' }))).toBe('General')
  })
  it('is that it is not published, and not that of one with changes', () => {
    expect(targetWords(t, treePage(0, { status: 'draft' })).note).toBe('Not published yet. The site leaves this link out until it is.')
    expect(targetWords(t, treePage(0, { status: 'draft' }), ['page']).note).toBe('Not published yet. The site leaves it out until it is.')
    expect(targetWords(t, treePage(0, { status: 'changed' })).note).toBeUndefined()
  })
  it.each<[string, string[] | undefined, string, string]>([
    ['a page', undefined, 'Deleted page', 'Choose another page, or remove the link.'],
    ['the one type it can be', ['artist'], 'Deleted: Artist', 'Choose another, or remove this one.'],
    ['one of several types', ['artist', 'album'], 'Deleted document', 'Choose another, or remove this one.'],
  ])('is that %s is deleted', (_name, refs, title, error) => {
    expect(targetWords(t, 'gone', refs)).toEqual({ title, sub: 'It is in the bin or gone', error: `${error} The page cannot be published until then.` })
  })
  it('is never that it is deleted while that is not known', () => {
    for (const target of [undefined, 'unread'] as const) {
      const words = targetWords(t, target)
      expect(words.error).toBeUndefined()
      expect(words.title).not.toContain(band(0).name)
      expect(words.title).not.toMatch(/deleted/i)
    }
  })
})
