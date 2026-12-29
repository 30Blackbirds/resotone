// The words and the formatting that differ between two texts (US-R168).
import { describe, expect, it } from 'vitest'
import type { Obj } from '~/utils/richText/portableText'
import { album, band, richText, text, venue } from '../../../test/fake'
import { compareRichText, compareWords, type Line, type Part } from './textChanges'

/** A text as it is told: -removed-, +added+, and *formatted*. */
const told = (parts: Part[]) => parts.map((p) => (p.kind === 'removed' ? `[-${p.text}-]` : p.kind === 'added' ? `{+${p.text}+}` : p.formatting ? `*${p.text}*` : p.text)).join('')

describe('US-R168 AC-5: word by word', () => {
  it.each([
    ['Doors open at 19', 'Doors open at 19', 'Doors open at 19'],
    ['Saturday 14 March, doors open at 19', 'Friday 13 March, doors open at 19', '[-Saturday 14-]{+Friday 13+} March, doors open at 19'],
    ['/campaign/midnight', '/campaign/midnight-harbour', '/campaign/[-midnight-]{+midnight-harbour+}'],
    ['at 14.30.', 'at 15.30.', 'at [-14.30-]{+15.30+}.'],
    ['one two', 'one new two', 'one {+new +}two'],
    ['one two three', 'one three', 'one [-two -]three'],
    ['', 'new', '{+new+}'],
    ['old', '', '[-old-]'],
    ['a\nb', 'a b', 'a[-\n-]{+ +}b'],
  ])('%j to %j', (before, now, want) => {
    expect(told(compareWords(before, now))).toBe(want)
  })

  it('gives back both texts whole', () => {
    const [before, now] = [`${text(0)} ${text(1)}\n${text(2)}`, `${text(1)} ${text(3)}\n${text(2)}`]
    const parts = compareWords(before, now)
    expect(parts.filter((p) => p.kind !== 'added').map((p) => p.text).join('')).toBe(before)
    expect(parts.filter((p) => p.kind !== 'removed').map((p) => p.text).join('')).toBe(now)
  })

  it('shows two long texts with little in common as one gone and one new', () => {
    const words = (of: string) => Array.from({ length: 3000 }, (_, i) => `${of}${i}`).join(' ')
    expect(compareWords(words('a'), words('b')).map((p) => p.kind)).toEqual(['removed', 'added'])
  })
})

const span = (words: string, ...marks: string[]) => ({ _type: 'span', _key: `s-${words}`, text: words, marks })
const block = (key: string, children: Obj[], more: Obj = {}): Obj => ({ _type: 'block', _key: key, style: 'normal', markDefs: [], children, ...more })
const name = (o: Obj) => `<${String(o._type)}>`
const lines = (before: unknown, now: unknown) => compareRichText(before, now, name)
const short = (all: Line[]) => all.map((l) => (l.kind ? `${l.kind}: ` : '') + told(l.parts))

describe('US-R168 AC-5: rich text', () => {
  it('tells only the paragraphs that changed', () => {
    const [a, b] = [richText(text(0), 'a'), richText(`${band(0).name} plays at 19`, 'b')]
    expect(short(lines([...a, ...b], [...a, ...richText(`${band(0).name} plays at 20`, 'b')]))).toEqual([`${band(0).name} plays at [-19-]{+20+}`])
    expect(short(lines(a, [...a, ...b]))).toEqual([`added: {+${band(0).name} plays at 19+}`])
    expect(short(lines([...a, ...b], b))).toEqual([`removed: [-${text(0)}-]`])
    expect(lines(undefined, undefined)).toEqual([])
  })

  it('takes a paragraph that says the same as the same, whatever its keys are', () => {
    const link = (key: string) => block('a', [span(venue(0).name, key)], { markDefs: [{ _type: 'link', _key: key, kind: 'url', target: 'https://example.org' }] })
    expect(lines(richText(text(0), 'a'), richText(text(0), 'z'))).toEqual([])
    expect(lines([link('l1')], [link('l2')])).toEqual([])
  })

  it('names formatting that was put on or taken off', () => {
    const plain = [block('a', [span('Doors open')])]
    const bold = [block('a', [span('Doors '), span('open', 'strong')])]
    expect(lines(plain, bold)).toEqual([{ parts: [{ text: 'Doors ' }, { text: 'open', formatting: [{ mark: 'strong', on: true }] }] }])
    expect(lines(bold, plain)[0]!.parts[1]).toEqual({ text: 'open', formatting: [{ mark: 'strong', on: false }] })
  })

  it('names a link that is new, changed or gone, also on new words', () => {
    const linked = (words: string, target?: string) => [block('a', [span('See '), span(words, ...(target ? ['l'] : []))], { markDefs: target ? [{ _type: 'link', _key: 'l', kind: 'page', target }] : [] })]
    const link = (target: string) => ({ mark: 'link', on: true, link: { _type: 'link', kind: 'page', target } })
    expect(lines(linked('more'), linked('more', 'p1'))[0]!.parts[1]!.formatting).toEqual([link('p1')])
    expect(lines(linked('more', 'p1'), linked('more', 'p2'))[0]!.parts[1]!.formatting).toEqual([link('p2')])
    expect(lines(linked('more', 'p1'), linked('more'))[0]!.parts[1]!.formatting).toEqual([{ mark: 'link', on: false }])
    expect(lines(linked('more'), linked(album(0).title, 'p1'))[0]!.parts.at(-1)).toEqual({ kind: 'added', text: album(0).title, formatting: [link('p1')] })
  })

  it('says how a paragraph is set when that changed', () => {
    const [before] = lines([block('a', [span('Doors')])], [block('a', [span('Doors')], { style: 'h2' })])
    expect(before).toEqual({ parts: [{ text: 'Doors' }], set: { before: { style: 'normal' }, now: { style: 'h2' } } })
    expect(lines([block('a', [span('Doors')])], [block('a', [span('Doors')], { listItem: 'bullet', level: 2 })])[0]!.set!.now).toEqual({ style: 'normal', list: 'bullet', level: 2 })
  })

  it('tells images and components in the text by name', () => {
    const image = (asset: string) => ({ _type: 'image', _key: 'i', asset })
    const named = (o: Obj) => String(o.asset)
    expect(short(compareRichText([], [image('quay')], named))).toEqual(['added: {+quay+}'])
    expect(short(compareRichText([image('quay')], [image('stage')], named))).toEqual(['[-quay-]{+stage+}'])
  })
})
