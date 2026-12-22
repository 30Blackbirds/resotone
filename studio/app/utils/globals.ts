// Global settings (US-R150–R156): the shapes the API answers with, and the
// pure rules of a navigation's items, so they can be tested without Nuxt.
import type { Field } from '~/composables/useResonans'
import type { EditorDocument } from '~/utils/editor/types'

export interface GlobalComponent {
  id: string
  name: string
  kind: 'global'
  fields: (Field & { removed?: boolean })[]
  version: number
}

/** One tab of Global settings: a global component and its one document. The
 *  document has no id and version 0 until the first save. */
export interface Global {
  component: GlobalComponent
  navigation: boolean
  document: EditorDocument
}

export type LinkKind = 'page' | 'url'

/** One item of a navigation, as stored: a page by its document id, or a web
 *  address. */
export interface NavItem {
  _key: string
  label: string
  link: { kind: LinkKind; target: string; newTab?: boolean }
}

/** The name of a navigation, as of any component: a letter, then letters,
 *  digits or underscores, at most 64 (the API checks the same). */
const NAME = /^[A-Za-z][A-Za-z0-9_]{0,63}$/

/** Why a navigation name cannot be used, or '' when it can. Names compare
 *  without case, as the server does. */
export function navigationNameProblem(name: string, taken: string[], current = ''): '' | 'empty' | 'shape' | 'taken' {
  const n = name.trim()
  if (!n) return 'empty'
  if (!NAME.test(n)) return 'shape'
  const lower = n.toLowerCase()
  if (taken.some((x) => x.toLowerCase() === lower && x.toLowerCase() !== current.toLowerCase())) return 'taken'
  return ''
}

/** A web address a navigation may link to: http or https, with a host. */
export function validAddress(s: string): boolean {
  try {
    const u = new URL(s.trim())
    return (u.protocol === 'http:' || u.protocol === 'https:') && !!u.hostname
  } catch {
    return false
  }
}

/** A key no other item has. */
export function newKey(items: NavItem[], random: () => string = () => Math.random().toString(36).slice(2, 10)): string {
  const used = new Set(items.map((i) => i._key))
  let k = random()
  while (used.has(k)) k = random()
  return k
}

/** The items with the one at `from` moved to `to`; the same list when either
 *  is out of range. */
export function moveItem<T>(items: T[], from: number, to: number): T[] {
  if (from === to || from < 0 || to < 0 || from >= items.length || to >= items.length) return items
  const out = items.slice()
  const [it] = out.splice(from, 1)
  out.splice(to, 0, it!)
  return out
}

/** The navigation field of a component (its first), if it has one. */
export function navigationField(c: GlobalComponent): string | undefined {
  return c.fields.find((f) => !f.removed && (f.type as string) === 'navigation')?.name
}

/** The fields an editor fills in: the active ones, without a navigation's
 *  items, which have their own table. */
export function formFields(c: GlobalComponent): Field[] {
  return c.fields.filter((f) => !f.removed && (f.type as string) !== 'navigation')
}

/** The items of a navigation field's value; anything else is no items. */
export function itemsOf(v: unknown): NavItem[] {
  return Array.isArray(v) ? (v as NavItem[]) : []
}

/** A page a navigation item can link to. */
export interface PageChoice {
  id: string
  title: string
  slug: string
  status: string
}

/** What an item links to, for the table: a page with its slug, an address
 *  marked external, or a page that is gone or not published. */
export type LinkView =
  | { kind: 'page'; title: string; slug: string; published: boolean }
  | { kind: 'missing' }
  | { kind: 'url'; url: string }

export function linkView(item: NavItem, pages: PageChoice[]): LinkView {
  if (item.link.kind === 'url') return { kind: 'url', url: item.link.target }
  const p = pages.find((x) => x.id === item.link.target)
  if (!p) return { kind: 'missing' }
  return { kind: 'page', title: p.title, slug: p.slug, published: p.status !== 'draft' }
}

/** The tab a link to Global settings opens: the asked one when it exists,
 *  else the first. */
export function pickTab(globals: Global[], asked: unknown): string {
  if (typeof asked === 'string' && globals.some((g) => g.component.name === asked)) return asked
  return globals[0]?.component.name ?? ''
}
