// What the rich text editor can hold, and how it behaves. It can hold every
// text there is; what a field allows decides which formatting can be made, by
// the toolbar, by a shortcut and by pasting.
import { type Editor, Extension, Mark, Node, type NodeViewRenderer } from '@tiptap/core'
import { splitBlockAs } from '@tiptap/pm/commands'
import type { Attrs, Node as PMNode } from '@tiptap/pm/model'
import { type EditorState, Plugin, TextSelection, type Transaction } from '@tiptap/pm/state'
import { randomKey } from '~/utils/editor/componentTree'
import { addressOf, CODE, isSafeAddress, NORMAL, type Obj, QUOTE } from './portableText'

export type Format = 'headings' | 'boldItalic' | 'links' | 'lists' | 'quotes' | 'images' | 'components'
export type Allows = (format: Format) => boolean

/** The deepest list Tab makes. A stored one may be deeper. */
const MAX_LEVEL = 6
const isHeading = (style: unknown) => typeof style === 'string' && /^h\d$/.test(style)

// --- copying what has no HTML form ------------------------------------------------

/** Values the clipboard refers to by a name of our own. Pasted HTML can only
 *  name what was copied in this window, never bring an object with it. */
const copied = new Map<string, Obj>()
const names = new WeakMap<Obj, string>()
function nameFor(value: Obj, mine: Set<string>): string {
  let name = names.get(value)
  if (!name) {
    name = randomKey()
    names.set(value, name)
    copied.set(name, value)
  }
  mine.add(name)
  return name
}

// --- the blocks -------------------------------------------------------------------

/** An attribute of our own: pasted HTML has no say in it but by our rules. */
const attr = <T>(value: T) => ({ default: value, rendered: false, parseHTML: () => null })

const BLOCK = { style: NORMAL, listItem: null as string | null, level: 1 }
type BlockAttrs = typeof BLOCK

const tagOf = (style: string) => (/^h[1-6]$/.test(style) ? style : style === QUOTE ? 'blockquote' : style === CODE ? 'pre' : 'p')

/** What a pasted element is: the nearest heading, quote or list around it,
 *  among those the field allows. */
function pastedBlock(el: HTMLElement, allows: Allows): BlockAttrs {
  const heading = el.closest('h1,h2,h3,h4,h5,h6')
  if (heading && allows('headings')) return { ...BLOCK, style: heading.localName }
  if (el.closest('blockquote') && allows('quotes')) return { ...BLOCK, style: QUOTE }
  const item = el.closest('li')
  if (item && allows('lists')) {
    let level = 0
    for (let at = item.parentElement; at; at = at.parentElement) if (at.matches('ul,ol')) level++
    return { ...BLOCK, listItem: item.closest('ul,ol')?.localName === 'ol' ? 'number' : 'bullet', level: Math.min(Math.max(level, 1), MAX_LEVEL) }
  }
  return BLOCK
}

/** Makes pasted HTML flat: a paragraph in a list item or a quote is that item
 *  or quote. The document it is read into runs nothing and loads nothing. */
export function flattenPasted(html: string): string {
  const doc = new DOMParser().parseFromString(html, 'text/html')
  if (doc.querySelector('[data-pm-slice]')) return html
  const blocks = 'p,div,h1,h2,h3,h4,h5,h6,pre'
  for (const el of doc.querySelectorAll('blockquote')) {
    if (!el.querySelector(blocks)) continue
    // Text beside the paragraphs needs one of its own.
    for (const n of [...el.childNodes]) {
      if (n.nodeType !== 3 || !n.textContent?.trim()) continue
      const p = doc.createElement('p')
      n.replaceWith(p)
      p.append(n)
    }
  }
  for (const li of doc.querySelectorAll('li')) {
    for (const p of [...li.children].filter((c) => c.matches(blocks))) {
      if (p.previousSibling?.textContent?.trim()) p.before(doc.createElement('br'))
      p.replaceWith(...p.childNodes)
    }
  }
  // A row of a table is a line, so its words do not run together.
  for (const row of doc.querySelectorAll('tr')) {
    const p = doc.createElement('p')
    for (const cell of [...row.children]) p.append(...(p.hasChildNodes() ? [' '] : []), ...cell.childNodes)
    row.replaceWith(p)
  }
  return doc.body.innerHTML
}

const blockNode = (allows: Allows) =>
  Node.create({
    name: 'block',
    group: 'flow',
    content: 'inline*',
    defining: true,
    addAttributes: () => ({
      key: attr(null),
      style: attr(NORMAL),
      listItem: attr(null),
      level: attr(1),
      extra: attr(null),
    }),
    parseHTML: () => [
      {
        // Copied here: what it was is written on it.
        tag: '[data-rt-block]',
        priority: 60,
        getAttrs: (el) => {
          const { rtBlock: style = NORMAL, list, level } = (el as HTMLElement).dataset
          const ok = isHeading(style) ? allows('headings') : style !== QUOTE || allows('quotes')
          return { style: ok ? style : NORMAL, listItem: (allows('lists') && list) || null, level: Number(level) || 1 }
        },
      },
      // A quote or a list item with paragraphs in it is read by those.
      ...['p', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'li', 'blockquote'].map((tag) => ({
        tag,
        getAttrs: (el: string | HTMLElement) => (tag === 'blockquote' && (el as HTMLElement).querySelector('p,div,h1,h2,h3,h4,h5,h6,pre,li') ? false : { ...pastedBlock(el as HTMLElement, allows) }) as Attrs | false,
      })),
      { tag: 'pre', preserveWhitespace: 'full' as const, getAttrs: () => ({ style: CODE }) },
    ],
    renderHTML({ node }) {
      const { style, listItem, level } = node.attrs
      const list = listItem ? { 'data-list': listItem, 'data-level': level, style: `--level: ${level}` } : {}
      return [tagOf(style), { 'data-rt-block': style, ...list }, 0]
    },
  })

const hardBreak = Node.create({
  name: 'hardBreak',
  group: 'inline',
  inline: true,
  selectable: false,
  parseHTML: () => [{ tag: 'br' }],
  renderHTML: () => ['br'],
  renderText: () => '\n',
})

/** An image in the text, or something Studio cannot edit: a box. */
const objectNode = (allows: Allows, mine: Set<string>, view: NodeViewRenderer) =>
  Node.create({
    name: 'object',
    group: 'flow',
    atom: true,
    selectable: true,
    addAttributes: () => ({ key: attr(null), value: attr(null) }),
    parseHTML: () => [
      {
        tag: 'div[data-rt-object]',
        priority: 60,
        getAttrs: (el) => {
          const name = (el as HTMLElement).dataset.rtObject!
          const value = copied.get(name)
          return value && (mine.has(name) || (value._type === 'image' && allows('images'))) ? { value } : false
        },
      },
    ],
    renderHTML: ({ node }) => ['div', { 'data-rt-object': nameFor(node.attrs.value, mine) }],
    addNodeView: () => view,
  })

const inlineObject = (mine: Set<string>) =>
  Node.create({
    name: 'inlineObject',
    group: 'inline',
    inline: true,
    atom: true,
    addAttributes: () => ({ value: attr(null) }),
    parseHTML: () => [{ tag: 'span[data-rt-inline]', getAttrs: (el) => ownValue(el, 'rtInline', mine) }],
    renderHTML: ({ node }) => ['span', { 'data-rt-inline': nameFor(node.attrs.value, mine), class: 'rt__chip' }, String(node.attrs.value?._type ?? '?')],
  })

function ownValue(el: string | HTMLElement, attr: string, mine: Set<string>): { value: Obj } | false {
  const name = (el as HTMLElement).dataset[attr]!
  const value = mine.has(name) ? copied.get(name) : undefined
  return value ? { value } : false
}

// --- the marks -------------------------------------------------------------------

/** A mark with a tag. `format` is the setting that allows it; one without can
 *  only be pasted where the field has no such setting. */
const decorator = (name: string, tag: string, also: string[], can: boolean, style?: { css: string; is: (v: string) => boolean }) =>
  Mark.create({
    name,
    parseHTML: () =>
      !can
        ? []
        : [
            // Google Docs wraps what it copies in a <b> that is not bold.
            ...[tag, ...also].map((t) => ({ tag: t, getAttrs: (el: string | HTMLElement) => (style && (el as HTMLElement).style.getPropertyValue(style.css) && !style.is((el as HTMLElement).style.getPropertyValue(style.css)) ? false : null) as false | null })),
            ...(style ? [{ style: style.css, getAttrs: (v: string | HTMLElement) => (style.is(v as string) ? null : false) as false | null }] : []),
          ],
    renderHTML: () => [tag, 0],
  })

const linkMark = (allows: Allows) =>
  Mark.create({
    name: 'link',
    inclusive: false,
    addAttributes: () => ({ value: attr(null) }),
    parseHTML: () =>
      allows('links')
        ? [
            {
              tag: 'a',
              getAttrs: (el) => {
                const { dataset } = el as HTMLElement
                const known = dataset.rtLink && copied.get(dataset.rtLink)
                if (known) return { value: { ...known, _key: randomKey() } }
                const href = (el as HTMLElement).getAttribute('href')?.trim()
                return isSafeAddress(href) ? { value: newLink({ kind: 'url', target: href }) } : false
              },
            },
          ]
        : [],
    renderHTML({ mark }) {
      const value = mark.attrs.value as Obj
      const href = addressOf(value)
      return ['a', { 'data-rt-link': nameFor(value, new Set()), ...(href ? { href, target: '_blank', rel: 'noopener noreferrer' } : {}) }, 0]
    },
  })

export const newLink = (link: Obj): Obj => ({ _type: 'link', _key: randomKey(), ...link })

/** A mark Studio does not know. Any number of them can be on one text. */
const annotation = (mine: Set<string>) =>
  Mark.create({
    name: 'annotation',
    excludes: '',
    addAttributes: () => ({ value: attr(null) }),
    parseHTML: () => [{ tag: 'span[data-rt-mark]', getAttrs: (el) => ownValue(el, 'rtMark', mine) }],
    renderHTML: ({ mark }) => ['span', { 'data-rt-mark': nameFor(mark.attrs.value, mine), class: 'rt__unknown', title: String(mark.attrs.value?._type ?? '') }, 0],
  })
const otherDecorator = Mark.create({
  name: 'decorator',
  excludes: '',
  addAttributes: () => ({ name: attr('') }),
  renderHTML: ({ mark }) => ['span', { class: 'rt__unknown', title: mark.attrs.name }, 0],
})

// --- behaviour --------------------------------------------------------------------

/** Gives new and copied blocks a key of their own, and a text of only images a
 *  line to write on: a list without a block is not a rich text. */
function tidy(state: EditorState): Transaction | null {
  const tr = state.tr
  const seen = new Set<unknown>()
  let hasBlock = false
  state.doc.forEach((node, pos) => {
    hasBlock ||= node.type.name === 'block'
    const key = node.attrs.key
    if (!key || seen.has(key)) tr.setNodeAttribute(pos, 'key', randomKey())
    seen.add(key)
  })
  if (!hasBlock) tr.insert(tr.doc.content.size, state.schema.nodes.block!.create({ key: randomKey() }))
  return tr.docChanged ? tr : null
}

/** Set on a change that shows a value, rather than one a person made. */
export const SHOWN = 'preventUpdate'

const blockAt = (state: EditorState) => {
  const { $from, empty } = state.selection
  return $from.parent.type.name === 'block' ? { block: $from.parent, pos: $from.before(), empty, atStart: $from.parentOffset === 0 } : null
}

const behaviour = (allows: Allows) =>
  Extension.create({
    name: 'behaviour',
    priority: 1000,
    addKeyboardShortcuts() {
      const { editor } = this
      // A shortcut for what is not allowed does nothing, and does not reach
      // the browser, which has formatting of its own.
      const mark = (name: string) => () => (allows('boldItalic') ? editor.commands.toggleMark(name) : true)
      const move = (by: number) => () => {
        const at = blockAt(editor.state)
        if (!at?.block.attrs.listItem || !allows('lists')) return false
        const above = editor.state.doc.resolve(at.pos).nodeBefore
        const deepest = above?.attrs.listItem ? Math.min((above.attrs.level as number) + 1, MAX_LEVEL) : 1
        const level = (at.block.attrs.level as number) + by
        // Tab leaves the text when there is no further to go.
        return level < 1 || (by > 0 && level > deepest) ? false : setBlocks(editor, () => ({ level }))
      }
      return {
        'Mod-b': mark('strong'),
        'Mod-B': mark('strong'),
        'Mod-i': mark('em'),
        'Mod-I': mark('em'),
        'Mod-u': () => true,
        Tab: move(1),
        'Shift-Tab': move(-1),
        'Shift-Enter': () => editor.commands.insertContent({ type: 'hardBreak' }),
        Backspace: () => {
          const at = blockAt(editor.state)
          if (!at?.empty || !at.atStart) return false
          return plain(at.block) ? false : setBlocks(editor, (a) => (a.listItem ? { listItem: null, level: 1 } : { style: NORMAL }))
        },
        Enter: () => {
          const at = blockAt(editor.state)
          if (!at) return false
          const { style, listItem, level } = at.block.attrs as BlockAttrs
          if (at.empty && !at.block.childCount && !plain(at.block)) return setBlocks(editor, () => (listItem && level > 1 ? { level: level - 1 } : BLOCK))
          if (style === CODE) return editor.commands.insertContent({ type: 'hardBreak' })
          if (at.empty && at.atStart && at.block.childCount) {
            // The words keep their block, and with it its key.
            editor.view.dispatch(editor.state.tr.insert(at.pos, at.block.type.create({ ...BLOCK, listItem, level })).scrollIntoView())
            return true
          }
          return splitBlockAs((node, atEnd) => ({
            type: node.type,
            attrs: { ...node.attrs, key: null, extra: null, style: atEnd && isHeading(style) ? NORMAL : style },
          }))(editor.state, editor.view.dispatch)
        },
      }
    },
    addProseMirrorPlugins: () => [
      new Plugin({
        appendTransaction: (trs, _, state) => (trs.some((tr) => tr.docChanged && !tr.getMeta(SHOWN)) ? tidy(state) : null),
        props: {
          transformPastedHTML: flattenPasted,
          // The page has the one history (US-R122); the browser's own, from
          // its Edit menu, would run beside it.
          handleDOMEvents: {
            beforeinput: (_, e) => {
              if (!/^history(Undo|Redo)$/.test(e.inputType)) return false
              e.preventDefault()
              return true
            },
          },
        },
      }),
    ],
  })

const plain = (b: PMNode) => b.attrs.style === NORMAL && !b.attrs.listItem

/** Everything the editor is made of. */
export function extensions(allows: Allows, anything: boolean, view: NodeViewRenderer) {
  const mine = new Set<string>()
  const bold = allows('boldItalic')
  return [
    Node.create({ name: 'doc', topNode: true, content: 'flow+' }),
    blockNode(allows),
    Node.create({ name: 'text', group: 'inline' }),
    hardBreak,
    objectNode(allows, mine, view),
    inlineObject(mine),
    linkMark(allows),
    decorator('strong', 'strong', ['b'], bold, { css: 'font-weight', is: (v) => /^(bold(er)?|[6-9]\d\d)$/.test(v) }),
    decorator('em', 'em', ['i'], bold, { css: 'font-style', is: (v) => v === 'italic' }),
    decorator('underline', 'u', [], anything),
    decorator('strike', 's', ['del', 'strike'], anything),
    decorator('code', 'code', [], anything),
    annotation(mine),
    otherDecorator,
    behaviour(allows),
  ]
}

// --- what the toolbar does ----------------------------------------------------------

/** The text blocks the selection touches. */
export function selectedBlocks(state: EditorState): { node: PMNode; pos: number }[] {
  const { from, to } = state.selection
  const out: { node: PMNode; pos: number }[] = []
  state.doc.nodesBetween(from, to, (node, pos) => {
    if (node.type.name === 'block') out.push({ node, pos })
    return false
  })
  return out
}

function setBlocks(editor: Editor, change: (a: BlockAttrs) => Partial<BlockAttrs>): boolean {
  const { tr } = editor.state
  for (const { node, pos } of selectedBlocks(editor.state)) tr.setNodeMarkup(pos, undefined, { ...node.attrs, ...change(node.attrs as BlockAttrs) })
  editor.view.dispatch(tr.scrollIntoView())
  return true
}

/** A heading, a quote or ordinary text. */
export const setStyle = (editor: Editor, style: string) => setBlocks(editor, () => ({ ...BLOCK, style }))

export const isList = (editor: Editor, kind: string) => {
  const blocks = selectedBlocks(editor.state)
  return blocks.length > 0 && blocks.every(({ node }) => node.attrs.listItem === kind)
}
export function toggleList(editor: Editor, kind: string) {
  const on = isList(editor, kind)
  return setBlocks(editor, (a) => (on ? BLOCK : { style: NORMAL, listItem: kind, level: a.level }))
}

/** Puts an object after the block with the cursor, and the cursor after it. */
export function insertObject(editor: Editor, value: Obj) {
  const { state } = editor
  const { $to } = state.selection
  const at = $to.depth ? $to.after(1) : $to.pos
  const tr = state.tr.insert(at, state.schema.nodes.object!.create({ key: value._key, value }))
  const next = at + 1
  if (tr.doc.resolve(next).nodeAfter?.type.name !== 'block') tr.insert(next, state.schema.nodes.block!.create())
  editor.view.dispatch(tr.setSelection(TextSelection.create(tr.doc, next + 1)).scrollIntoView())
}

/** The formatting in a text that the field does not allow. */
const refused = {
  style: (style: string, allows: Allows) => (isHeading(style) && !allows('headings')) || (style === QUOTE && !allows('quotes')),
  mark: (name: string, allows: Allows) => (['strong', 'em'].includes(name) && !allows('boldItalic')) || (name === 'link' && !allows('links')),
}

/** Takes away the formatting the field does not allow; the words stay. Returns
 *  the change, which is empty when there is none. */
export function withoutRefused(state: EditorState, allows: Allows): Transaction {
  const tr = state.tr
  state.doc.descendants((node, pos) => {
    if (node.type.name === 'block') {
      const change: Partial<BlockAttrs> = {}
      if (refused.style(node.attrs.style, allows)) change.style = NORMAL
      if (node.attrs.listItem && !allows('lists')) Object.assign(change, { listItem: null, level: 1 })
      if (Object.keys(change).length) tr.setNodeMarkup(pos, undefined, { ...node.attrs, ...change })
    }
    for (const m of node.marks) if (refused.mark(m.type.name, allows)) tr.removeMark(pos, pos + node.nodeSize, m)
  })
  return tr
}
