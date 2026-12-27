// The way from what is stored to the editor and back (US-R118, US-R235):
// nothing is lost, and nothing changes that nobody changed.
import { Editor } from '@tiptap/core'
import { afterEach, describe, expect, it } from 'vitest'
import { band, text } from '../../../test/fake'
import { fromEditor, type Origins, originsOf, toEditor } from './convert'
import { addressOf, hasText, isPortableText, isSafeAddress, type Obj, plainText } from './portableText'
import { extensions, flattenPasted, type Format, insertObject, setStyle, toggleList, withoutRefused } from './schema'
import { richTree } from './tree'

const span = (t: string, marks: string[] = [], key = 's0') => ({ _type: 'span', _key: key, text: t, marks })
const block = (key: string, children: unknown[], more: Obj = {}) => ({ _type: 'block', _key: key, style: 'normal', markDefs: [], children, ...more })
const image = { _type: 'image', _key: 'img', asset: 'a1', alt: { en: band(0).name }, crop: { top: 0.1 } }
const page = { _type: 'link', _key: 'l0', kind: 'page', target: 'p1', newTab: true }

/** Everything Studio knows, and one of everything it does not. */
const full = [
  block('h', [span(band(0).name)], { style: 'h2' }),
  block('p', [span('plain '), span('bold', ['strong'], 's1'), span(' both\nnext line', ['em', 'strong'], 's2'), span('', [], 's3')]),
  block('m', [span('u', ['underline']), span('s', ['strike-through'], 's1'), span('c', ['code'], 's2'), span('?', ['highlight', 'sparkle'], 's3')]),
  block('l', [span('to a page', ['l0', 'strong']), span('noted', ['n0', 'l0'], 's1')], { markDefs: [page, { _type: 'note', _key: 'n0', text: text(1), deep: { a: [1] } }] }),
  block('b1', [span('one')], { listItem: 'bullet', level: 1 }),
  block('b2', [span('deep')], { listItem: 'number', level: 3 }),
  block('q', [span('said')], { style: 'blockquote' }),
  block('c', [span('a {\n\n  b\n}')], { style: 'code' }),
  block('x', [span('lead'), { _type: 'ticker', _key: 'i0', of: ['x'] }, span('end', [], 's9')], { style: 'lead', custom: { keep: true } }),
  image,
  { _type: 'quiz', _key: 'z', questions: [{ q: text(2) }] },
  { _type: 'block', _key: 'odd', children: 'not a list' },
  { _type: 'block', _key: 'bare', children: [{ _type: 'span', _key: 'k', text: 'bare' }] },
]

let e: Editor
afterEach(() => e?.destroy())
let origins: Origins
let last: unknown[] | undefined
function open(value: unknown[], formats?: Format[]) {
  const allows = (f: Format) => !formats || formats.includes(f)
  e = new Editor({ extensions: extensions(allows, !formats, () => ({ dom: document.createElement('div') })), content: toEditor(value).json, enableContentCheck: true, onContentError: ({ error }) => { throw error } })
  origins = originsOf(value, e.state.doc)
  last = value
}
const read = () => (last = fromEditor(e.state.doc, origins, last)) as Obj[] | undefined
/** Where these words are in the document. */
function at(words: string): { from: number; to: number } {
  let found = { from: -1, to: -1 }
  e.state.doc.descendants((n, pos) => {
    const i = n.text?.indexOf(words) ?? -1
    if (i >= 0 && found.from < 0) found = { from: pos + i, to: pos + i + words.length }
  })
  if (found.from < 0) throw new Error(`"${words}" is not in the text`)
  return found
}
const press = (key: string, more: KeyboardEventInit = {}) => e.view.someProp('handleKeyDown', (f) => f(e.view, new KeyboardEvent('keydown', { key, ...more })))
const paste = (html: string) => e.view.pasteHTML(html, new Event('paste') as ClipboardEvent)

describe('there and back', () => {
  it('gives the very same value when nothing is changed, known or not', () => {
    open(full)
    e.state.doc.check()
    expect(read()).toEqual(full)
    expect(read()![9]).toBe(image)
  })

  it('keeps every word and everything unknown in a block that is changed', () => {
    open(full)
    for (let i = e.state.doc.childCount - 1, pos = e.state.doc.content.size; i >= 0; i--) {
      const node = e.state.doc.child(i)
      pos -= node.nodeSize
      if (node.type.name === 'block') e.view.dispatch(e.state.tr.insertText('!', pos + 1))
    }
    const now = read()!
    const isText = (b: unknown): b is Obj => (b as Obj)._type === 'block' && Array.isArray((b as Obj).children)
    expect(now.filter(isText).map((b) => plainText([b]))).toEqual(full.filter(isText).map((b) => `!${plainText([b])}`))
    expect(now[3]!.markDefs).toEqual((full[3] as Obj).markDefs)
    const marksOf = (b: number, words: string) => (now[b]!.children as Obj[]).find((c) => c.text === words)!.marks
    expect(marksOf(3, 'noted')).toEqual(expect.arrayContaining(['n0', 'l0']))
    expect(marksOf(2, '?')).toEqual(expect.arrayContaining(['highlight', 'sparkle']))
    expect(now[8]).toMatchObject({ style: 'lead', custom: { keep: true } })
    expect(now[8]!.children).toContainEqual({ _type: 'ticker', _key: 'i0', of: ['x'] })
    expect(now.map((b) => b._key)).toEqual(full.map((b) => b._key))
  })

  it('changes only the block that is typed in, and keeps the keys of its spans', () => {
    open(full)
    e.commands.insertContentAt(at('bold').to, '!')
    const now = read()!
    expect(now[1]).toEqual({ ...full[1], children: [span('plain '), span('bold!', ['strong'], 's1'), expect.objectContaining({ _key: 's2', text: ' both\nnext line' })] })
    expect(now.filter((_, i) => i !== 1)).toEqual(full.filter((_, i) => i !== 1))
    const { from } = at('bold!')
    e.view.dispatch(e.state.tr.delete(from + 4, from + 5))
    expect(read()).toEqual(full)
  })

  it('has no value when it is emptied', () => {
    open([block('p', [span('x')])])
    e.view.dispatch(e.state.tr.delete(1, 2))
    expect(read()).toBeUndefined()
    open([])
    expect(read()).toBeUndefined()
  })

  it('gives two links that meet in one block a key each', () => {
    open([block('a', [span('one', ['l0'])], { markDefs: [page] }), block('b', [span('two', ['l0'])], { markDefs: [{ ...page, target: 'p2' }] })])
    e.commands.setTextSelection(at('two').from)
    e.commands.joinBackward()
    const [b] = read()!
    expect((b!.markDefs as Obj[]).map((d) => [d._key, d.target])).toEqual([['l0', 'p1'], ['l0-2', 'p2']])
    expect((b!.children as Obj[]).map((c) => c.marks)).toEqual([['l0'], ['l0-2']])
  })
})

describe('writing', () => {
  it('gives a new paragraph its own key, and ends a heading', () => {
    open([block('h', [span('Title')], { style: 'h2' })])
    e.commands.setTextSelection(at('Title').to)
    press('Enter')
    e.commands.insertContent('more')
    const [h, p] = read()!
    expect([h!._key, h!.style, p!.style, plainText([p])]).toEqual(['h', 'h2', 'normal', 'more'])
    expect(p!._key).toMatch(/^[0-9a-f]{12}$/)
    expect(read()![1]!._key).toBe(p!._key)
  })

  it('keeps the key with the words when Enter is pressed before them', () => {
    open([block('p', [span('words')])])
    e.commands.setTextSelection(1)
    press('Enter')
    expect(read()!.map((b) => [plainText([b]), b._key === 'p'])).toEqual([['', false], ['words', true]])
  })

  it('makes, nests and leaves a list', () => {
    open([block('a', [span('one')]), block('b', [span('two')])])
    e.commands.selectAll()
    toggleList(e, 'bullet')
    e.commands.setTextSelection(at('two').to)
    press('Tab')
    expect(read()!.map((b) => [b.listItem, b.level])).toEqual([['bullet', 1], ['bullet', 2]])
    expect(press('Tab')).toBeFalsy() // no deeper: Tab goes on to the next control
    press('Enter')
    press('Enter')
    press('Enter')
    expect(read()!.map((b) => b.listItem)).toEqual(['bullet', 'bullet', undefined])
    expect(press('Tab')).toBeFalsy()
  })

  it('makes bold and italic by shortcut, and nothing where they are not allowed', () => {
    const mod = /Mac/.test(navigator.platform) ? { metaKey: true } : { ctrlKey: true }
    for (const formats of [undefined, ['lists']] as (Format[] | undefined)[]) {
      open([block('p', [span('words')])], formats)
      e.commands.selectAll()
      expect(press('b', mod)).toBe(true)
      expect(press('i', mod)).toBe(true)
      expect((read()![0]!.children as Obj[])[0]!.marks).toEqual(formats ? [] : ['strong', 'em'])
    }
  })

  it('puts an image after the paragraph, with a line to write on', () => {
    open([block('p', [span('words')])], ['images'])
    e.commands.setTextSelection(3)
    insertObject(e, { _type: 'image', _key: 'i', asset: 'a1' })
    e.commands.insertContent('after')
    expect(read()!.map((b) => (b._type === 'image' ? b : plainText([b])))).toEqual(['words', { _type: 'image', _key: 'i', asset: 'a1' }, 'after'])
  })

  it('takes away only the formatting that is not allowed', () => {
    open(full, ['boldItalic'])
    e.view.dispatch(withoutRefused(e.state, (f) => f === 'boldItalic'))
    const now = read()!
    expect(plainText(now)).toBe(plainText(full))
    expect(now.map((b) => b.style).filter(Boolean)).toEqual(expect.not.arrayContaining(['h2', 'blockquote']))
    expect(now.some((b) => b.listItem)).toBe(false)
    expect((now[1]!.children as Obj[])[1]!.marks).toEqual(['strong'])
    expect(now[9]).toEqual(image)
    setStyle(e, 'h2')
    expect(withoutRefused(e.state, () => true).docChanged).toBe(false)
  })
})

describe('pasting (US-R118)', () => {
  const page = `<h2 onclick="x()">Head</h2><p style="color:red">a <b>b</b> <i>i</i> <u>u</u><br>line <a href="https://example.com" onclick="x()">link</a> <a href="javascript:alert(1)">bad</a> <a href="/rel">rel</a></p>
    <ul><li><p>one</p><ul><li>two</li></ul></li></ul><ol><li>three</li></ol><blockquote><p>said</p></blockquote><table><tr><td>x</td><td>y</td></tr></table><img src="x" onerror="alert(1)"><script>alert(1)</script><style>p{}</style><iframe src="//x"></iframe>`
  const shape = () => read()!.filter((b) => plainText([b])).map((b) => [b.style, b.listItem, b.level, plainText([b])])

  it('keeps the formatting the field allows', () => {
    open([block('p', [])])
    paste(page)
    expect(shape()).toEqual([
      ['h2', undefined, undefined, 'Head'],
      ['normal', undefined, undefined, 'a b i u\nline link bad rel'],
      ['normal', 'bullet', 1, 'one'],
      ['normal', 'bullet', 2, 'two'],
      ['normal', 'number', 1, 'three'],
      ['blockquote', undefined, undefined, 'said'],
      ['normal', undefined, undefined, 'x y'],
    ])
    const p = read()!.find((b) => plainText([b]).startsWith('a b'))!
    expect((p.markDefs as Obj[]).map((d) => [d.kind, d.target])).toEqual([['url', 'https://example.com']])
    expect((p.children as Obj[]).filter((c) => (c.marks as string[]).length).map((c) => c.text)).toEqual(['b', 'i', 'u', 'link'])
    expect(JSON.stringify(read())).not.toMatch(/alert|onerror|onclick|script/)
  })

  it('keeps the words alone where nothing else is allowed', () => {
    open([block('p', [])], ['boldItalic'])
    paste(page)
    expect(shape().map(([style, list]) => [style, list])).toEqual(Array(7).fill(['normal', undefined]))
    const marks = read()!.flatMap((b) => (b.children as Obj[]).flatMap((c) => c.marks as string[]))
    expect(new Set(marks)).toEqual(new Set(['strong', 'em']))
  })

  it('moves an unknown object within the text, and takes none from outside', () => {
    open(full)
    const html = e.view.serializeForClipboard(e.state.doc.slice(0, e.state.doc.content.size)).dom.innerHTML
    expect(html).toContain('data-rt-object')
    e.commands.selectAll()
    paste(html)
    const now = read()!
    expect(plainText(now)).toBe(plainText(full))
    expect(now.filter((b) => b._type === 'quiz' || b._type === 'image').map(({ _key, ...v }) => v)).toEqual([image, full[10]!].map(({ _key, ...v }) => v))
    open([block('p', [span('x')])], ['images'])
    e.commands.selectAll()
    paste(html)
    expect(read()!.map((b) => b._type)).toEqual(expect.arrayContaining(['image']))
    expect(read()!.some((b) => b._type === 'quiz')).toBe(false)
    paste('<div data-rt-object="made-up">z</div>')
    expect(JSON.stringify(read())).not.toContain('made-up')
  })

  it('reads a paste without running or fetching anything', () => {
    flattenPasted('<img src=x onerror="globalThis.ran = 1"><script>globalThis.ran = 1</script>')
    expect((globalThis as Obj).ran).toBeUndefined()
  })
})

describe('Portable Text', () => {
  it('knows a safe address', () => {
    for (const ok of ['https://a.b', 'http://a', 'mailto:a@b.c', 'HTTPS://A']) expect(isSafeAddress(ok)).toBe(true)
    for (const bad of ['javascript:alert(1)', ' https://a', 'java\nscript:x', 'data:text/html,x', '//a.b', '/x', '', null, 5]) expect(isSafeAddress(bad)).toBe(false)
    expect(addressOf({ kind: 'url', target: 'javascript:x' })).toBe('')
    expect(addressOf({ kind: 'email', target: 'a@b.c' })).toBe('mailto:a@b.c')
    expect(addressOf({ kind: 'page', target: 'https://a.b' })).toBe('')
    expect(addressOf({ href: 'https://a.b' })).toBe('https://a.b')
  })

  it('knows whether there is anything in a text', () => {
    expect([[], [block('a', [])], [block('a', [span(' \n')])]].map(hasText)).toEqual([false, false, false])
    expect([[block('a', [span('x')])], [image], [block('a', [{ _type: 'ticker' }])]].map(hasText)).toEqual([true, true, true])
    expect([full, [image], [], 'x'].map(isPortableText)).toEqual([true, false, false, false])
  })

  it('is elements with an address only where that is safe', () => {
    const bad = block('b', [span('<img onerror=x>', ['l', 'strong'])], { markDefs: [{ _type: 'link', _key: 'l', kind: 'url', target: 'javascript:x' }] })
    expect(richTree([bad])).toEqual([['p', {}, ['a', {}, ['strong', {}, '<img onerror=x>']]]])
    expect(richTree([{ _type: 'image', asset: { url: 'javascript:x' } }, { _type: 'image', asset: { url: 'https://a/b.png', alt: 'x' } }])).toEqual([
      ['p', {}, ['i', {}, 'image']],
      ['img', { src: 'https://a/b.png', alt: 'x' }],
    ])
    expect(richTree(full).map((n) => n[0])).toEqual(['h2', 'p', 'p', 'p', 'ul', 'ol', 'blockquote', 'pre', 'p', 'p', 'p', 'p', 'p'])
    expect(richTree('<p>old</p>')).toEqual([])
  })
})
