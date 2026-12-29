// What differs between two versions of a page (US-R168): the page's own fields,
// and each component that was changed, added, removed or moved. Pure functions
// on two bodies; the words inside a text are compared in textChanges.ts, when
// they are shown.
//
// Components are matched by their `_key`, wherever they are, so one that moved
// is not one removed and one added.
import type { BlockType, Field } from '~/composables/useResonans'
import { CONTENT_LOCALES } from '~/utils/components'
import { filledIn } from '~/utils/fieldLayout'
import { isObject } from '~/utils/isObject'
import { hasText, isPortableText } from '~/utils/richText/portableText'
import { assetIdOf, ownAltOf } from './assetValue'
import { componentsIn, componentTitle, fieldsOf, holdsComponents, placesOf, withKeys, type Body, type Component, type Model, type Place } from './componentTree'
import { stable } from './dirty'

/** A page as it was, or as it is on screen. */
export interface Side {
  title: string
  /** The whole address; none for a version from before it was kept. */
  slug?: string
  body: Body
}

/** One field, in one language when it is translated, before and now. */
export interface Row {
  field: Field
  language?: string
  /** The alt text a place gives its image, beside the image itself. */
  alt?: boolean
  before: unknown
  now: unknown
}

/** Where a component was and is: its number in its list, or what it is in. */
export type Moved = { from: number; to: number } | { out: Place; into: Place }

export interface Change {
  /** The component's key; '' is the page itself. */
  key: string
  /** The component's name, as stored; '' is the page itself. */
  type: string
  /** What names the component, as its title field; '' without one. */
  title: string
  /** Added or removed as a whole. */
  whole?: 'added' | 'removed'
  moved?: Moved
  rows: Row[]
}

export interface Comparison {
  /** In page order, the page itself first. */
  changes: Change[]
  /** How many things changed: each field, each component added or removed, and
   *  each that moved. */
  count: number
}

export interface CompareOptions {
  model: Model
  /** The language content has when it does not say, and the one shown first. */
  main: string
  /** The project's languages, in order. */
  languages: readonly string[]
  /** The language components are named in. */
  locale: string
}

// --- what the model no longer has -----------------------------------------------

const OWN = new Set(['_type', '_key'])
const TEXTS = new Set<Field['type']>(['string', 'text', 'richtext'])

const isComponent = (v: unknown): v is Component => isObject(v) && typeof v._type === 'string'

/** Whether a text is stored by language: {da: …, en: …}. */
const isByLanguage = (v: unknown, languages: readonly string[]): v is Record<string, unknown> =>
  isObject(v) && Object.keys(v).length > 0 && Object.entries(v).every(([k, x]) => languages.includes(k) && (typeof x === 'string' || isPortableText(x)))

const UUID = /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i

/** A field that is stored but no longer in the model, read from its value. It
 *  is called what it was stored as. */
export function storedField(name: string, value: unknown, languages: readonly string[] = []): Field {
  const field = (type: Field['type'], more: Partial<Field> = {}): Field => ({ name, label: name, type, ...more })
  if (isByLanguage(value, languages)) return field(Object.values(value).some(isPortableText) ? 'richtext' : 'text', { i18n: true })
  if (isPortableText(value)) return field('richtext')
  if (Array.isArray(value)) return field(value.length && value.every(isComponent) ? 'blocks' : 'array')
  if (isComponent(value)) return field('component', { component: value._type })
  if (isObject(value)) return field(typeof value.asset === 'string' ? 'asset' : typeof value.kind === 'string' && typeof value.target === 'string' ? 'link' : 'array')
  if (typeof value === 'boolean' || typeof value === 'number') return field(typeof value as 'boolean' | 'number')
  return field(UUID.test(String(value)) ? 'reference' : 'text')
}

/** The model with every component and field the two bodies hold. */
export function modelOf(model: Model, bodies: Body[], languages: readonly string[]): Model {
  const fields = [...model.fields]
  const components = new Map<string, BlockType>(model.components.map((c) => [c.name, { ...c, fields: [...c.fields] }]))
  const visit = (values: Body, into: Field[]) => {
    for (const [name, value] of Object.entries(values)) {
      if (OWN.has(name) || value === undefined || value === null) continue
      let field = into.find((f) => f.name === name)
      if (!field) into.push((field = storedField(name, value, languages)))
      if (!holdsComponents(field)) continue
      for (const c of componentsIn(field, value)) {
        if (!components.has(c._type)) components.set(c._type, { name: c._type, fields: [] })
        visit(c, components.get(c._type)!.fields)
      }
    }
  }
  for (const body of bodies) visit(body, fields)
  return { fields, components: [...components.values()] }
}

// --- one field --------------------------------------------------------------------

const isEmpty = (field: Field, v: unknown) => !filledIn({ ...field, i18n: false }, v) || (Array.isArray(v) && isPortableText(v) && !hasText(v))

/** What a value says: a link that opens no new tab may or may not say so. */
const sayingOf = (field: Field, v: unknown) => (field.type === 'link' && isObject(v) ? { ...v, newTab: !!v.newTab } : v)

function differs(field: Field, before: unknown, now: unknown): boolean {
  if (isEmpty(field, before) && isEmpty(field, now)) return false
  return stable(sayingOf(field, before)) !== stable(sayingOf(field, now))
}

/** The rows of a text by language: the main language, the project's others, and
 *  any the project no longer has. A text from before it was translated is in
 *  the main language. */
function byLanguage(field: Field, before: unknown, now: unknown, { main, languages }: CompareOptions, more: Partial<Row> = {}): Row[] {
  const split = (v: unknown): Record<string, unknown> => (isObject(v) ? v : isEmpty(field, v) ? {} : { [main]: v })
  const [b, n] = [split(before), split(now)]
  return [...new Set([main, ...languages, ...Object.keys(b), ...Object.keys(n)])]
    .filter((l) => differs(field, b[l], n[l]))
    .map((language) => ({ field, language, before: b[language], now: n[language], ...more }))
}

const filesOf = (v: unknown): unknown[] => (Array.isArray(v) ? v : v ? [v] : [])

function assetRows(field: Field, before: unknown, now: unknown, options: CompareOptions): Row[] {
  const ids = (v: unknown) => filesOf(v).map(assetIdOf).filter(Boolean)
  const rows: Row[] = differs(field, ids(before), ids(now)) ? [{ field, before: ids(before), now: ids(now) }] : []
  // An alt text of its own, in every language or in each; a line for each file.
  const alts = (v: unknown) => {
    const out: Record<string, string> = {}
    for (const alt of filesOf(v).map(ownAltOf)) {
      for (const [language, words] of typeof alt === 'string' ? [['', alt] as const] : Object.entries(alt ?? {})) out[language] = out[language] ? `${out[language]}\n${words}` : words
    }
    return out
  }
  const text: Field = { ...field, type: 'text' }
  return [...rows, ...byLanguage(text, alts(before), alts(now), options, { alt: true }).map((r) => (r.language ? r : { ...r, language: undefined }))]
}

function fieldRows(field: Field, before: unknown, now: unknown, options: CompareOptions): Row[] {
  if (before === now) return []
  if (holdsComponents(field)) {
    // Components have groups of their own. What the field held before it held
    // components is a value like any other.
    const plain = [before, now].map((v) => (typeof v === 'object' ? undefined : v))
    return fieldRows({ ...field, type: 'text' }, plain[0], plain[1], options)
  }
  if (field.type === 'asset') return assetRows(field, before, now, options)
  if (TEXTS.has(field.type) && (field.i18n || [before, now].some(isObject))) return byLanguage(field, before, now, options)
  return differs(field, before, now) ? [{ field, before, now }] : []
}

const rowsOf = (fields: Field[], before: Body, now: Body, options: CompareOptions): Row[] =>
  fields.flatMap((f) => fieldRows(f, before[f.name], now[f.name], options))

// --- order ------------------------------------------------------------------------

/** Which items of a list are out of order: those not in its longest rising run,
 *  so of three where the last came first, one moved and not two. */
export function outOfOrder(order: number[]): Set<number> {
  const ends: number[] = [] // ends[n]: where the lowest run of length n + 1 ends
  const previous: number[] = []
  order.forEach((value, i) => {
    let [low, high] = [0, ends.length]
    while (low < high) {
      const middle = (low + high) >> 1
      if (order[ends[middle]!]! < value) low = middle + 1
      else high = middle
    }
    previous[i] = low ? ends[low - 1]! : -1
    ends[low] = i
  })
  const moved = new Set(order.keys())
  for (let i = ends.at(-1) ?? -1; i >= 0; i = previous[i]!) moved.delete(i)
  return moved
}

/** The list a component is in: whose field it is, and which. */
const listOf = (p: Place) => `${p.parent?.key ?? ''} ${p.slot.field.name}`

/** What moved among the components both versions have. An added or removed
 *  neighbour moves nothing. */
function movedOf(before: Map<string, Place>, now: Place[]): Map<string, Moved> {
  const out = new Map<string, Moved>()
  const lists = new Map<string, Place[]>()
  for (const place of now) {
    const was = before.get(place.key)
    if (!was) continue
    if (listOf(was) !== listOf(place)) out.set(place.key, { out: was, into: place })
    else lists.set(listOf(place), [...(lists.get(listOf(place)) ?? []), place])
  }
  for (const list of lists.values()) {
    for (const i of outOfOrder(list.map((p) => before.get(p.key)!.index))) {
      const place = list[i]!
      out.set(place.key, { from: before.get(place.key)!.index + 1, to: place.index + 1 })
    }
  }
  return out
}

// --- the page ---------------------------------------------------------------------

/** The title and the address, as fields of the page. */
const TITLE: Field = { name: '_title', type: 'string' }
const ADDRESS: Field = { name: '_address', type: 'string' }
export const isTitle = (f: Field) => f === TITLE
export const isAddress = (f: Field) => f === ADDRESS

export function comparePages(before: Side, now: Side, options: CompareOptions): Comparison {
  const languages = [...new Set([...options.languages, options.main, ...CONTENT_LOCALES])]
  const model = modelOf(options.model, [before.body, now.body], languages)
  const [was, is] = [withKeys(before.body, model), withKeys(now.body, model)]
  const nowPlaces = placesOf(is, model)
  const types = new Map(nowPlaces.map((p) => [p.key, p.component._type]))
  const wasPlaces = placesOf(was, model)
  // A key that names another kind of component now is another component.
  const kept = new Map(wasPlaces.filter((p) => types.get(p.key) === p.component._type).map((p) => [p.key, p]))
  const moved = movedOf(kept, nowPlaces)

  const change = ({ key, component }: Place, more: Omit<Change, 'key' | 'type' | 'title'>): Change => ({
    key, type: component._type, title: componentTitle(component, model.components, options.locale), ...more,
  })
  const fields = (p: Place) => fieldsOf(p.component._type, model.components)

  // What is gone is told where it was: after the nearest one before it that is
  // still there.
  const removed = new Map<string, Change[]>()
  let last = ''
  for (const p of wasPlaces) {
    if (kept.has(p.key)) last = p.key
    else removed.set(last, [...(removed.get(last) ?? []), change(p, { whole: 'removed', rows: rowsOf(fields(p), p.component, {}, options) })])
  }

  const page = [
    ...(before.title === now.title ? [] : [{ field: TITLE, before: before.title, now: now.title }]),
    ...(before.slug === undefined || before.slug === now.slug ? [] : [{ field: ADDRESS, before: `/${before.slug}`, now: `/${now.slug}` }]),
    ...rowsOf(model.fields, was, is, options),
  ]
  const changes: Change[] = page.length ? [{ key: '', type: '', title: '', rows: page }] : []
  changes.push(...(removed.get('') ?? []))
  for (const p of nowPlaces) {
    const old = kept.get(p.key)
    if (!old) changes.push(change(p, { whole: 'added', rows: rowsOf(fields(p), {}, p.component, options) }))
    else {
      const rows = rowsOf(fields(p), old.component, p.component, options)
      if (rows.length || moved.has(p.key)) changes.push(change(p, { rows, moved: moved.get(p.key) }))
    }
    changes.push(...(removed.get(p.key) ?? []))
  }
  return { changes, count: changes.reduce((n, c) => n + (c.whole ? 1 : c.rows.length + (c.moved ? 1 : 0)), 0) }
}
