// A page as data: tags, attributes and text, for a document that builds its
// elements itself. Text is always text here, so no string is read as markup.
import { isObject } from '~/utils/isObject'
import { DECORATORS } from './convert'
import { addressOf, CODE, type Obj, QUOTE } from './portableText'

/** [tag, attributes, ...children]; a string is text. */
export type Tree = string | [tag: string, attrs: Record<string, string>, ...children: Tree[]]

const TAGS: Record<string, string> = { strong: 'strong', em: 'em', underline: 'u', strike: 's', code: 'code' }

function inline(child: unknown, defs: Obj[]): Tree {
  if (!isObject(child)) return ''
  if (typeof child.text !== 'string') return ['i', {}, String(child._type ?? '')]
  const marks = Array.isArray(child.marks) ? child.marks : []
  return marks.reduceRight<Tree>((inner, name) => {
    const tag = TAGS[DECORATORS[name as string] ?? '']
    if (tag) return [tag, {}, inner]
    const def = defs.find((d) => d._key === name)
    if (def?._type !== 'link') return inner
    const href = addressOf(def)
    return ['a', (href ? { href } : {}) as Record<string, string>, inner]
  }, child.text)
}

/** A rich text as elements. An image is delivered with its address. */
export function richTree(value: unknown): Tree[] {
  if (!Array.isArray(value)) return []
  return value.filter(isObject).map((b): Tree => {
    if (b._type !== 'block' || !Array.isArray(b.children)) {
      const url = isObject(b.asset) ? b.asset.url : undefined
      if (b._type === 'image' && typeof url === 'string' && /^https?:\/\//i.test(url)) return ['img', { src: url, alt: String((b.asset as Obj).alt ?? '') }]
      return ['p', {}, ['i', {}, String(b._type ?? '')]]
    }
    const defs = Array.isArray(b.markDefs) ? b.markDefs.filter(isObject) : []
    const words = b.children.map((c) => inline(c, defs))
    const style = String(b.style ?? '')
    if (b.listItem) return [b.listItem === 'number' ? 'ol' : 'ul', { 'data-level': String(b.level ?? 1) }, ['li', {}, ...words]]
    return [/^h[1-6]$/.test(style) ? style : style === QUOTE ? 'blockquote' : style === CODE ? 'pre' : 'p', {}, ...words]
  })
}
