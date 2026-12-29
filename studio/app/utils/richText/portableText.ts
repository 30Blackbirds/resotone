// Rich text as it is stored: Portable Text, an array of blocks. What Studio
// has no meaning for (a style, a mark, an object of another tool) is kept.
import { isObject } from '~/utils/isObject'

export type Obj = Record<string, unknown>

/** The styles with a meaning here; h1 to h6 too. Any other is kept. */
export const NORMAL = 'normal'
export const QUOTE = 'blockquote'
export const CODE = 'code'

/** An address a link may have: absolute, and with a scheme that runs nothing.
 *  The API has the same rule (internal/schema/richtext.go) and decides. */
export const isSafeAddress = (v: unknown): v is string => typeof v === 'string' && /^(?:https?:\/\/|mailto:)[^\s\u0000-\u001f\u007f]+$/i.test(v)

/** An address as people type it, with the scheme it needs: "example.com" is a
 *  site and "a@example.com" a mailbox. Anything else stays as it is. */
export function asAddress(typed: string): string {
  const text = typed.trim()
  if (/^[^\s:/@]+\.[^\s:@]+$/.test(text)) return `https://${text}`
  return /^[^\s:/@]+@[^\s:/@]+$/.test(text) ? `mailto:${text}` : text
}

/** The address a link opens; '' for a page or a file, which is an id. */
export function addressOf(link: Obj): string {
  const v = link.kind === undefined ? link.href : link.kind === 'email' ? `mailto:${String(link.target)}` : link.kind === 'url' ? link.target : ''
  return isSafeAddress(v) ? v : ''
}

const isBlock = (v: unknown): v is Obj & { children: unknown[] } => isObject(v) && v._type === 'block' && Array.isArray(v.children)

/** Whether an array is a rich text. Its keys tie marks to their text inside it
 *  and say nothing outside it. */
export const isPortableText = (v: unknown): boolean => Array.isArray(v) && v.some(isBlock)

/** The words of a text, a line for each block. */
export function plainText(v: unknown): string {
  if (!Array.isArray(v)) return ''
  return v
    .filter(isBlock)
    .map((b) => b.children.map((c) => (isObject(c) && typeof c.text === 'string' ? c.text : '')).join(''))
    .join('\n')
}

/** Whether a text holds anything: words, an image or another object. */
export const hasText = (v: unknown[]): boolean =>
  v.some((b) => (isBlock(b) ? b.children.some((c) => isObject(c) && (typeof c.text === 'string' ? !!c.text.trim() : c._type !== 'span')) : isObject(b)))
