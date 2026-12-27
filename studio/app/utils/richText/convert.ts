// Portable Text to and from the editor's document. The editor has one node for
// every text block (its style, list and level are attributes), so nothing is
// rearranged on the way in or out.
//
// 🔴 Nothing may be lost here. A block that was not changed comes back as the
// very value it was read from (Origins); in one that was, everything Studio
// does not know is carried along: other properties, marks and objects.
import type { JSONContent } from '@tiptap/core'
import type { Mark, Node } from '@tiptap/pm/model'
import { randomKey } from '~/utils/editor/componentTree'
import { isObject } from '~/utils/isObject'
import { NORMAL, type Obj } from './portableText'

/** The marks with a name of their own in the editor. */
export const DECORATORS: Record<string, string> = { strong: 'strong', em: 'em', underline: 'underline', 'strike-through': 'strike', code: 'code' }
const DECORATOR_OF = Object.fromEntries(Object.entries(DECORATORS).map(([pt, node]) => [node, pt]))

/** Each block as it was read, by its key, with the node it became. */
export type Origins = Map<string, { value: Obj; node: Node }>

export interface EditorDoc {
  json: JSONContent
  /** The key each node was given, in order. */
  keys: string[]
}

const isText = (v: unknown): v is string => typeof v === 'string'
const optional = (v: unknown, is: (v: unknown) => boolean) => v === undefined || v === null || is(v)

/** Whether a block can be edited. One that cannot is shown as a box. */
function isEditable(b: Obj): boolean {
  return (
    b._type === 'block' &&
    Array.isArray(b.children) &&
    b.children.every(isObject) &&
    optional(b.style, isText) &&
    optional(b.listItem, isText) &&
    optional(b.level, (n) => typeof n === 'number') &&
    optional(b.markDefs, (d) => Array.isArray(d) && d.every((x) => isObject(x) && isText(x._key)))
  )
}

const isSpan = (c: Obj) => c._type === 'span' && isText(c.text) && optional(c.marks, (m) => Array.isArray(m) && m.every(isText))

type MarkJSON = NonNullable<JSONContent['marks']>[number]

function marksToEditor(names: string[], defs: Obj[]): MarkJSON[] {
  const out: MarkJSON[] = []
  for (const name of new Set(names)) {
    const def = defs.find((d) => d._key === name)
    if (def) {
      // A text has one link at a time here; a second one is kept as it is.
      const isLink = def._type === 'link' && !out.some((m) => m.type === 'link')
      out.push({ type: isLink ? 'link' : 'annotation', attrs: { value: def } })
    } else out.push(DECORATORS[name] ? { type: DECORATORS[name] } : { type: 'decorator', attrs: { name } })
  }
  return out
}

function blockToEditor(b: Obj, key: string): JSONContent {
  const { _type, _key, style, listItem, level, markDefs, children, ...rest } = b
  const content: JSONContent[] = []
  for (const c of children as Obj[]) {
    if (!isSpan(c)) {
      content.push({ type: 'inlineObject', attrs: { value: c } })
      continue
    }
    const marks = marksToEditor((c.marks as string[] | null) ?? [], (markDefs as Obj[] | null) ?? [])
    ;(c.text as string).split('\n').forEach((line, i) => {
      if (i) content.push({ type: 'hardBreak', marks })
      if (line) content.push({ type: 'text', text: line, marks })
    })
  }
  return {
    type: 'block',
    attrs: { key, style: style ?? NORMAL, listItem: listItem ?? null, level: level ?? 1, extra: Object.keys(rest).length ? rest : null },
    content,
  }
}

/** A stored text as the editor's document. A value without a key, or with one
 *  that is taken, is known by a new one until it is changed. */
export function toEditor(value: readonly unknown[]): EditorDoc {
  const keys: string[] = []
  const content = value.map((v) => {
    const own = isObject(v) && isText(v._key) && !keys.includes(v._key) ? v._key : randomKey()
    keys.push(own)
    return isObject(v) && isEditable(v) ? blockToEditor(v, own) : { type: 'object', attrs: { key: own, value: v } }
  })
  return { json: { type: 'doc', content: content.length ? content : [{ type: 'block' }] }, keys }
}

/** Ties what was read to the nodes it became. */
export function originsOf(value: readonly unknown[], doc: Node): Origins {
  const origins: Origins = new Map()
  doc.forEach((node, _, i) => {
    if (i < value.length) origins.set(node.attrs.key as string, { value: value[i] as Obj, node })
  })
  return origins
}

/** The mark definitions of a block that is being written. Two different ones
 *  can meet with one key when blocks are joined. */
function definitions() {
  const byKey = new Map<string, { text: string; def: Obj }>()
  return {
    key(def: Obj): string {
      const text = JSON.stringify({ ...def, _key: '' })
      const base = def._key as string
      let key = base
      for (let n = 2; byKey.has(key) && byKey.get(key)!.text !== text; n++) key = `${base.slice(0, 60)}-${n}`
      byKey.set(key, { text, def: key === base ? def : { ...def, _key: key } })
      return key
    },
    all: () => [...byKey.values()].map((d) => d.def),
  }
}

const sameMarks = (a: unknown, b: unknown) => {
  const [x, y] = [a, b].map((m) => (Array.isArray(m) ? [...m].sort() : []))
  return x!.length === y!.length && x!.every((m, i) => m === y![i])
}
const sameChild = (a: Obj | undefined, b: Obj | undefined) =>
  !!a && !!b && a._type === b._type && (a._type === 'span' ? a.text === b.text && sameMarks(a.marks, b.marks) : a._key === b._key)

/** Gives the children the keys they had: those before and after the change by
 *  what they say, the changed ones in order. */
function keepChildren(now: Obj[], before: Obj[]): Obj[] {
  let start = 0
  while (sameChild(now[start], before[start])) start++
  let end = 0
  while (end < Math.min(now.length, before.length) - start && sameChild(now.at(-1 - end), before.at(-1 - end))) end++
  const freed = before.slice(start, before.length - end).filter((c) => c._type === 'span')
  const used = new Set<unknown>()
  return now.map((c, i) => {
    let out = c
    if (i < start) out = before[i]!
    else if (i >= now.length - end) out = before[before.length - now.length + i]!
    else if (c._type === 'span') {
      const old = freed.shift()
      out = old ? { ...old, ...c, _key: old._key } : c
    }
    if (!isText(out._key) || used.has(out._key)) out = { ...out, _key: randomKey() }
    used.add(out._key)
    return out
  })
}

function blockFromEditor(node: Node, before: Obj | undefined): Obj {
  const defs = definitions()
  const nameOf = (m: Mark): string => {
    if (m.type.name === 'link' || m.type.name === 'annotation') return defs.key(m.attrs.value as Obj)
    return m.type.name === 'decorator' ? (m.attrs.name as string) : DECORATOR_OF[m.type.name]!
  }
  const children: Obj[] = []
  let span: (Obj & { text: string }) | undefined
  node.forEach((n) => {
    if (n.type.name === 'inlineObject') {
      children.push(n.attrs.value as Obj)
      span = undefined
      return
    }
    const text = n.isText ? n.text! : '\n'
    const marks = n.marks.map(nameOf)
    if (span && sameMarks(span.marks, marks)) span.text += text
    else children.push((span = { _type: 'span', text, marks }))
  })
  if (!children.length) children.push({ _type: 'span', text: '', marks: [] })
  const { key, style, listItem, level, extra } = node.attrs
  return {
    ...(extra as Obj | null),
    _type: 'block',
    _key: key as string,
    style: style as string,
    ...(listItem ? { listItem, level } : {}),
    markDefs: defs.all(),
    children: keepChildren(children, (before?.children as Obj[] | undefined) ?? []),
  }
}

/** The editor's document as it is stored; undefined when there is nothing in
 *  it. `origins` is what was read, `last` what was written before this. */
export function fromEditor(doc: Node, origins: Origins, last: readonly unknown[] = []): unknown[] | undefined {
  const only = doc.childCount === 1 ? doc.firstChild! : null
  if (only?.type.name === 'block' && !only.childCount && only.attrs.style === NORMAL && !only.attrs.listItem) return undefined
  const written = new Map(last.filter(isObject).map((v) => [v._key, v]))
  const out: unknown[] = []
  doc.forEach((node) => {
    const key = node.attrs.key as string
    const origin = origins.get(key)
    if (origin?.node.eq(node)) out.push(origin.value)
    else if (node.type.name === 'object') out.push({ ...(node.attrs.value as Obj), _key: key })
    else out.push(blockFromEditor(node, written.get(key) ?? origin?.value))
  })
  return out
}
