// The components of a document as a tree (US-R112 to US-R117): where each one
// is, and adding, moving, copying and removing one. Pure functions on a body:
// a change gives a new body and leaves the old one as it was, which is what
// undo keeps. A component is known by its `_key`, never by its place, so a
// selection and the comments on it follow a component that moves.
import type { BlockType, Field } from '~/composables/useResonans'
import { cloneJson } from '~/utils/cloneJson'
import { isObject } from '~/utils/isObject'
import { isPortableText } from '~/utils/richText/portableText'
import { titleField, titleText } from '~/utils/fieldLayout'

export type Body = Record<string, unknown>
export type Component = Record<string, unknown> & { _type: string }

/** The content model a body follows: its own fields, and the components. */
export interface Model {
  fields: Field[]
  components: BlockType[]
}

/** A field that holds components: a list of them, or a single one. */
export interface Slot {
  field: Field
  /** Where the field is in the body: "body", "body.1.items". */
  path: string
}

/** A component and where it is. */
export interface Place {
  key: string
  path: string
  component: Component
  slot: Slot
  index: number
  /** How many components its field holds. */
  siblings: number
  /** The component it is inside; none at the top of the document. */
  parent?: Place
}

const join = (path: string, name: string | number) => (path ? `${path}.${name}` : String(name))

export const holdsComponents = (f: Pick<Field, 'type'>): boolean => f.type === 'blocks' || f.type === 'component'

/** The fields of a component; none when the project has no such component. */
export const fieldsOf = (type: string, components: BlockType[]): Field[] =>
  components.find((c) => c.name === type)?.fields ?? []

/** The components a field may hold: those its settings allow and the project
 *  still has. */
export function allowedIn(field: Field, components: BlockType[]): string[] {
  const names = field.type === 'component' ? [field.component ?? ''] : (field.allow ?? [])
  return names.filter((n) => components.some((c) => c.name === n))
}

/** What a field holds, as components. A single component may be stored without
 *  its type, which the field knows. */
export function componentsIn(field: Field, value: unknown): Component[] {
  if (field.type === 'component') return isObject(value) ? [{ _type: field.component ?? '', ...value }] : []
  return Array.isArray(value) ? (value.filter(isObject) as Component[]) : []
}

const componentPath = (slot: Slot, index: number) => (slot.field.type === 'component' ? slot.path : join(slot.path, index))
const keyOf = (c: Record<string, unknown>) => (typeof c._key === 'string' ? c._key : '')

/** Every component of a body, each before the ones inside it. */
export function placesOf(body: Body, { fields, components }: Model): Place[] {
  const out: Place[] = []
  const walk = (own: Field[], values: Body, path: string, parent?: Place) => {
    for (const field of own.filter(holdsComponents)) {
      const slot = { field, path: join(path, field.name) }
      const inside = componentsIn(field, values[field.name])
      inside.forEach((component, index) => {
        const place: Place = { key: keyOf(component), path: componentPath(slot, index), component, slot, index, siblings: inside.length, parent }
        out.push(place)
        walk(fieldsOf(component._type, components), component, place.path, place)
      })
    }
  }
  walk(fields, body, '')
  return out
}

/** The components around one, outermost first, ending with itself. */
export function pathTo(place: Place | undefined): Place[] {
  return place ? [...pathTo(place.parent), place] : []
}

/** The innermost component on a body path: "body.1.items.0.heading" is the card. */
export function placeAt(places: Place[], path: string): Place | undefined {
  return places.filter((p) => path === p.path || path.startsWith(`${p.path}.`)).at(-1)
}

export const countInside = (places: Place[], place: Place): number => places.filter((p) => p.path.startsWith(`${place.path}.`)).length

/** The value that names a component (US-R240), or ''. */
export const componentTitle = (c: Component, components: BlockType[], locale = ''): string => {
  const f = titleField(fieldsOf(c._type, components))
  return f ? titleText(f, c[f.name], locale) : ''
}

/** A component in a list: "card · Concerts", or its name alone. */
export function componentLine(c: Component, components: BlockType[], locale = ''): string {
  return [c._type, componentTitle(c, components, locale)].filter(Boolean).join(' · ')
}

// --- limits -------------------------------------------------------------------

/** A field's Fewest or Most, when a change would pass it. */
export interface Limit {
  rule: 'fewest' | 'most'
  n: number
}

/** A single component is always exactly one (US-R233). */
const limitsOf = (f: Field) => (f.type === 'component' ? { fewest: 1, most: 1 } : { fewest: f.minItems ?? 0, most: f.maxItems ?? Infinity })

/** Why a field that holds `count` components cannot take one more. */
export function whyNotAdd(field: Field, count: number): Limit | null {
  const n = limitsOf(field).most
  return count >= n ? { rule: 'most', n } : null
}

/** Why a field that holds `count` components cannot lose one. */
export function whyNotRemove(field: Field, count: number): Limit | null {
  const n = limitsOf(field).fewest
  return count <= n ? { rule: 'fewest', n } : null
}

// --- changes --------------------------------------------------------------------

/** A copy of the body with the value at a path set; undefined takes it away.
 *  Only what is on the path is copied. */
export function setAt(body: Body, path: string, value: unknown): Body {
  const put = (node: unknown, [seg, ...rest]: string[]): unknown => {
    const out = (Array.isArray(node) ? [...node] : { ...(isObject(node) ? node : {}) }) as Record<string, unknown>
    const next = rest.length ? put(out[seg!], rest) : value
    if (next === undefined && !Array.isArray(out)) delete out[seg!]
    else out[seg!] = next
    return out
  }
  return put(body, path.split('.')) as Body
}

/** The value at a path; undefined when there is none. */
export function valueAt(body: Body, path: string): unknown {
  return path.split('.').reduce<unknown>((node, seg) => (node as Record<string, unknown> | null | undefined)?.[seg], body)
}

/** What a text field holds once a text is typed in it. A translated field gets
 *  it in one language and keeps the others. An emptied text is no value, so it
 *  does not stand in the way of another type for the field later (US-R219). */
export function withText(value: unknown, text: string, language?: string): unknown {
  if (!language) return text || undefined
  const texts: Record<string, unknown> = { ...(isObject(value) ? value : {}) }
  if (text) texts[language] = text
  else delete texts[language]
  return Object.keys(texts).length ? texts : undefined
}

function changeList(body: Body, slot: Slot, change: (list: Component[]) => void): Body {
  const list = componentsIn(slot.field, valueAt(body, slot.path))
  change(list)
  return setAt(body, slot.path, slot.field.type === 'component' ? list[0] : list)
}

export const insertAt = (body: Body, slot: Slot, index: number, component: Component): Body =>
  changeList(body, slot, (list) => void list.splice(index, 0, component))

export const removePlace = (body: Body, { slot, index }: Place): Body => changeList(body, slot, (list) => void list.splice(index, 1))

/** One place up or down in its own list; the same body at either end. */
export function movePlace(body: Body, { slot, index, siblings }: Place, by: -1 | 1): Body {
  const to = index + by
  if (to < 0 || to >= siblings) return body
  return changeList(body, slot, (list) => void list.splice(to, 0, ...list.splice(index, 1)))
}

// --- keys -----------------------------------------------------------------------

/** 12 hex characters, as the server gives list items. randomUUID would need a
 *  secure context, which a Studio on an internal address may not have. */
export const randomKey = (): string =>
  Array.from(crypto.getRandomValues(new Uint8Array(6)), (b) => b.toString(16).padStart(2, '0')).join('')

/** A new component with the default values of its fields and the one component
 *  of each Component field, as a new document has its own (US-R222, US-R233).
 *  One that would hold itself, directly or through others, is left out. */
export const newComponent = (type: string, components: Model['components'], key = randomKey(), within: string[] = []): Component => ({
  _type: type,
  _key: key,
  ...Object.fromEntries(
    fieldsOf(type, components).flatMap((f): [string, unknown][] => {
      if (f.default !== undefined && f.default !== null) return [[f.name, cloneJson(f.default)]]
      const inside = [...within, type]
      if (f.type !== 'component' || !f.component || inside.includes(f.component)) return []
      return [[f.name, newComponent(f.component, components, randomKey(), inside)]]
    }),
  ),
})

/** A deep copy in which everything that has a key gets a new one: the
 *  component, those inside it and the items of its lists. Two components with
 *  one key would share their comments and be selected together. */
export function copyComponent<T>(value: T, key: () => string = randomKey): T {
  if (Array.isArray(value)) return (isPortableText(value) ? cloneJson(value) : value.map((v) => copyComponent(v, key))) as T
  if (!isObject(value)) return value
  return Object.fromEntries(Object.entries(value).map(([k, v]) => [k, k === '_key' ? key() : copyComponent(v, key)])) as T
}

/** A short key made of a value's content (FNV-1a, twice for 64 bits). */
function contentKey(value: unknown): string {
  const text = JSON.stringify(value)
  const hash = (seed: number) => {
    let h = seed
    for (let i = 0; i < text.length; i++) h = Math.imul(h ^ text.charCodeAt(i), 0x01000193)
    return (h >>> 0).toString(16).padStart(8, '0')
  }
  return hash(0x811c9dc5) + hash(0x01234567)
}

/** The body with a key on every component. Content written through the API, or
 *  before Studio gave components keys, has none, and of two with the same key
 *  only the first keeps it. The key comes from the content, so opening the same
 *  document again gives the same keys until it is saved with them. */
export function withKeys(body: Body, model: Model): Body {
  const taken = new Set(placesOf(body, model).map((p) => p.key))
  const seen = new Set<string>()
  let out = body
  for (const { key, path, component } of placesOf(body, model)) {
    if (key && !seen.has(key)) {
      seen.add(key)
      continue
    }
    const base = contentKey(component)
    let own = base
    for (let n = 2; taken.has(own); n++) own = `${base}-${n}`
    taken.add(own)
    seen.add(own)
    out = setAt(out, `${path}._key`, own)
  }
  return out
}
