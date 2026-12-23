// The project's components (its content model) as the API serves them, and
// the publish problems a document can have. Kept out of the pages so the rules
// can be tested without a browser. The Components screens are a later
// milestone; this is what the editor needs now.
import type { InjectionKey, Ref } from 'vue'
import type { Translate } from '~/utils/shell'

/** Whether the empty required fields are marked: once a saved draft has any
 *  (US-R132). SchemaField looks at the value on screen, so a mark goes when its
 *  field is filled in and stays with a component that moves. */
export const MARK_EMPTY: InjectionKey<Ref<boolean>> = Symbol('mark-empty')

export type ComponentKind = 'content_type' | 'global' | 'nestable' | 'universal'

export interface ComponentField {
  name: string
  type: string
  label?: string
  help?: string
  required?: boolean
  i18n?: boolean
  removed?: boolean
  [setting: string]: unknown
}

export interface ModelComponent {
  id: string
  name: string
  kind: ComponentKind
  fields: ComponentField[]
  listColumns?: string[]
  version: number
}

export interface FieldTypeInfo {
  type: string
  label: string
  translatable: boolean
  translatedByDefault: boolean
  offered: boolean
}

// A rule of the component that a document breaks. It blocks publishing, not
// saving.
export interface Problem {
  path?: string
  field?: string
  rule: string
  message: string
}

// defaultLabel turns a technical name into the label a field shows until one
// is set: "cover_image" and "coverImage" both become "Cover image".
export function defaultLabel(name: string): string {
  const words = name
    .replace(/_+/g, ' ')
    .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
    .trim()
    .toLowerCase()
  return words ? words.charAt(0).toUpperCase() + words.slice(1) : ''
}

// fieldLabel is the label a field shows: its own, or the default one.
export function fieldLabel(f: Pick<ComponentField, 'name' | 'label'>): string {
  return f.label?.trim() || defaultLabel(f.name)
}

// activeFields leaves out removed fields: their values are kept, but they are
// not on the form.
export function activeFields(c: Pick<ModelComponent, 'fields'>): ComponentField[] {
  return c.fields.filter((f) => !f.removed)
}

/** Whether a required field counts as empty: the server's rule, ruleCheck.empty
 *  in internal/schema/rules.go. A translated text is judged by the default
 *  locale, or by all of them until that is known. */
export function isEmptyValue(f: Pick<ComponentField, 'type' | 'i18n'>, v: unknown, defaultLocale?: string): boolean {
  if (v === undefined || v === null) return true
  if (typeof v === 'string') return !v.trim()
  if (Array.isArray(v)) return !v.length
  if (typeof v !== 'object') return false
  if (f.type === 'link') return isEmptyValue({ type: 'string' }, (v as { target?: unknown }).target)
  if (!f.i18n || !['string', 'text', 'richtext'].includes(f.type)) return false
  const texts = v as Record<string, unknown>
  return (defaultLocale ? [texts[defaultLocale]] : Object.values(texts)).every((x) => isEmptyValue({ type: 'string' }, x))
}

// problemsFrom reads the problems out of a refused publish (422 with
// {error, problems}). Any other error has none.
export function problemsFrom(e: unknown): Problem[] {
  const err = e as { statusCode?: number; status?: number; data?: { problems?: unknown } }
  const status = err?.statusCode ?? err?.status
  const list = err?.data?.problems
  if (status !== 422 || !Array.isArray(list)) return []
  return list.filter(
    (p): p is Problem => !!p && typeof p === 'object' && typeof (p as Problem).message === 'string',
  )
}

type LabelledField = Pick<ComponentField, 'name' | 'label'>

/** A document as problemText reads it: its type's fields, the components they
 *  hold, and the values, which say which component is where. */
export interface ProblemContext {
  fields: LabelledField[]
  components?: { name: string; fields: LabelledField[] }[]
  body?: unknown
}

/** The label of the field a problem is about, followed into components by the
 *  _type of each. */
function problemLabel(p: Problem, { fields, components = [], body }: ProblemContext): string {
  let here = fields
  let value = body
  let found: LabelledField | undefined
  for (const seg of (p.path ?? '').split(/[.[\]]+/).filter(Boolean)) {
    value = (value as Record<string, unknown> | undefined)?.[seg]
    if (/^\d+$/.test(seg)) here = components.find((c) => c.name === (value as { _type?: string } | undefined)?._type)?.fields ?? []
    else found = here.find((f) => f.name === seg) ?? found
  }
  return found && found.name === p.field ? fieldLabel(found) : defaultLabel(p.field ?? '')
}

// problemText is one line for a problem: which field, and what is wrong. An
// empty required field is named by its label (US-R132). For other rules the
// path names the place inside a block ("body[2].heading"); a top-level field
// shows its label.
export function problemText(t: Translate, p: Problem, context: ProblemContext = { fields: [] }): string {
  if (!p.path && !p.field) return p.message
  if (p.rule === 'required') return t('{field} is required', { field: problemLabel(p, context) })
  const { fields } = context
  const top = p.path && !/[.[]/.test(p.path) ? fields.find((f) => f.name === p.path) : undefined
  const where = top ? fieldLabel(top) : p.path || defaultLabel(p.field ?? '')
  return `${where}: ${p.message}`
}
