import { describe, expect, it } from 'vitest'
import type { Field } from '~/composables/useResonans'
import { album, venue } from '../../../test/fake'
import type { Row } from './compare'
import type { Place } from './componentTree'
import { formattingWords, movedWords, rowLabel, settingWords, wordsFor } from './valueWords'

const t = (s: string, vars: Record<string, string | number> = {}) => s.replace(/\{(\w+)\}/g, (_, k: string) => String(vars[k]))
const [page, file] = [album(0).title, `${venue(0).name}.jpg`]
const { valueWords, linkWords, objectName } = wordsFor(t, {
  page: (id) => (id === 'p1' ? page : '?'),
  file: (id) => (id === 'a1' ? file : '?'),
  choice: ({ list }, value) => (list ? `${value} of ${list}` : value),
  date: (iso, time) => `${time ? 'time' : 'day'} ${iso.slice(0, 10)}`,
})
const f = (type: Field['type'], more: Partial<Field> = {}): Field => ({ name: 'x', type, ...more })

describe('US-R168 AC-6: a value in words', () => {
  it.each<[string, Field, unknown, string]>([
    ['nothing', f('string'), null, ''],
    ['yes', f('boolean'), true, 'Yes'],
    ['no', f('boolean'), false, 'No'],
    ['zero', f('number'), 0, '0'],
    ['a page', f('reference'), 'p1', page],
    ['several pages, a line each', f('reference'), ['p1', 'p1'], `${page}\n${page}`],
    ['a file', f('asset'), 'a1', file],
    ['a choice of a list', f('enum', { list: 'rooms' }), 'v1', 'v1 of rooms'],
    ['a day', f('date'), '2027-03-14', 'day 2027-03-14'],
    ['a time', f('datetime'), '2027-03-14T19:00:00Z', 'time 2027-03-14'],
    ['a day that is none', f('date'), 'soon', 'soon'],
    ['a video of a field that is gone', f('array'), { provider: 'youtube', url: 'https://example.com/v' }, 'https://example.com/v'],
    ['an object, by its fields', f('array'), [{ _key: 'k', wide: true, note: '' }], 'Wide: Yes'],
  ])('%s', (_, field, value, words) => expect(valueWords(field, value)).toBe(words))

  it('says where a link goes, and that it opens a new tab', () => {
    expect(linkWords({ kind: 'page', target: 'p1' })).toBe(page)
    expect(linkWords({ kind: 'asset', target: 'a1' })).toBe(file)
    expect(linkWords({ href: 'https://example.com', newTab: true })).toBe('https://example.com, in a new tab')
  })

  it('names an image and a component in a rich text', () => {
    expect(objectName({ _type: 'image', _key: 'k', asset: 'a1' })).toBe(`Image · ${file}`)
    expect(objectName({ _type: 'quote', _key: 'k', by: page })).toBe(`quote · By: ${page}`)
  })
})

it('US-R168 AC-5: names formatting, also one Studio does not know', () => {
  const words = (mark: string, on: boolean, link?: Record<string, unknown>) => formattingWords(t, { mark, on, link }, linkWords)
  expect([words('strong', true), words('em', false), words('link', false)]).toEqual(['now bold', 'no longer italic', 'no longer a link'])
  expect(words('link', true, { kind: 'page', target: 'p1' })).toBe(`links to ${page}`)
  expect([words('small', true), words('small', false)]).toEqual(['now small', 'no longer small'])
})

it('US-R168 AC-5: names how a paragraph is set', () => {
  expect(settingWords(t, { style: 'h2' })).toBe('Heading 2')
  expect(settingWords(t, { style: 'normal', list: 'bullet' })).toBe('Bulleted list')
  expect(settingWords(t, { style: 'normal', list: 'number', level: 2 })).toBe('Numbered list, level 2')
  expect(settingWords(t, { style: 'lead' })).toBe('lead')
})

it('US-R168 AC-7: a row says its field, its alt text and its language', () => {
  const row: Row = { field: f('text', { label: 'Photo' }), alt: true, language: 'da', before: '', now: '' }
  expect(rowLabel(t, row, (x) => x.label!, () => 'Danish')).toBe('Photo · Alt text · Danish')
})

it('US-R168 AC-4: says where a component was and is', () => {
  const at = (parent?: string) => ({ ...(parent && { parent: { component: { _type: parent } } }) }) as Place
  expect(movedWords(t, { from: 2, to: 3 }, page)).toBe('Was number 2, is now number 3.')
  expect(movedWords(t, { out: at('grid'), into: at() }, page)).toBe(`Was in grid, is now in ${page}.`)
})
