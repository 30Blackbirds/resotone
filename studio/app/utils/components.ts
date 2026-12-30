// The project's components (its content model) as the API serves them, and
// the publish problems a document can have. Kept out of the pages so the rules
// can be tested without a browser. What the Components screen does with a
// component being changed is in componentDraft.ts.
import type { InjectionKey, Ref } from 'vue'
import type { Field, FieldType } from '~/composables/useResonans'
import { apiText } from '~/utils/errorText'
import type { Translate } from '~/utils/shell'

/** The languages content is written in. Fixed for now; a project's own
 *  languages are a later milestone. */
export const CONTENT_LOCALES = ['da', 'en'] as const

/** Whether the empty required fields are marked: once a saved draft has any
 *  (US-R132). SchemaField looks at the value on screen, so a mark goes when its
 *  field is filled in and stays with a component that moves. */
export const MARK_EMPTY: InjectionKey<Ref<boolean>> = Symbol('mark-empty')

export type ComponentKind = 'content_type' | 'global' | 'nestable' | 'universal'

export interface ComponentField extends Field {
  /** Deleted from the form; its stored values are kept. */
  removed?: boolean
}

export interface ModelComponent {
  id: string
  name: string
  kind: ComponentKind
  fields: ComponentField[]
  listColumns?: string[]
  version: number
  /** Where it is used; only in the list that asks for it. */
  usage?: ComponentUsage
}

export interface ComponentUsage {
  /** "component.field" names whose settings name it. */
  fields: string[]
  documents: number
  unused: boolean
}

export interface FieldTypeInfo {
  type: FieldType
  label: string
  translatable: boolean
  translatedByDefault: boolean
  offered: boolean
  /** The types its values can follow to; to any other they are all lost. */
  convertsTo: FieldType[]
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

type NamedField = Pick<ComponentField, 'name' | 'label'> & Partial<Pick<ComponentField, 'type' | 'component' | 'i18n'>>

/** A document as problemText reads it: its type's fields, the components they
 *  hold, and the values, which say which component is where. */
export interface ProblemContext {
  fields: NamedField[]
  components?: { name: string; fields: NamedField[] }[]
  body?: unknown
}

/** The innermost field or block on a path ("body.2.heading", "body[2].heading"):
 *  its own path, which the form marks it with, the last field on the way, and
 *  the language the path ends with when that field is translated.
 *  A list is followed by the _type of each block, a single component by its
 *  field. */
export function fieldAt(path: string, { fields, components = [], body }: ProblemContext): { path: string; field?: NamedField; language?: string } {
  const inside = (name?: string) => components.find((c) => c.name === name)?.fields
  let here: NamedField[] | undefined = fields
  let value = body
  let field: NamedField | undefined
  const own: string[] = []
  const segments = path.split(/[.[\]]+/).filter(Boolean)
  for (const seg of segments) {
    value = (value as Record<string, unknown> | null | undefined)?.[seg]
    if (/^\d+$/.test(seg)) {
      const type = (value as { _type?: string } | null | undefined)?._type
      if (!type) break
      here = inside(type)
    } else {
      const f: NamedField | undefined = here?.find((x) => x.name === seg)
      if (!f) break
      field = f
      here = f.type === 'component' ? inside(f.component) : undefined
    }
    own.push(seg)
  }
  return { path: own.join('.'), field, language: field?.i18n ? segments[own.length] : undefined }
}

function problemLabel(p: Problem, context: ProblemContext): string {
  const { field } = fieldAt(p.path ?? '', context)
  return field && field.name === p.field ? fieldLabel(field) : defaultLabel(p.field ?? '')
}

/** A value as Go quotes it (%q), without the quotes. */
function unquoted(s: string): string {
  try {
    return JSON.parse(s) as string
  } catch {
    return s.slice(1, -1) // an escape JSON does not have
  }
}

// problemText is one line for a problem: which field, and what is wrong. An
// empty required field is named by its label (US-R132). For other rules the
// path names the place inside a block ("body[2].heading"); a top-level field
// shows its label.
export function problemText(t: Translate, p: Problem, context: ProblemContext = { fields: [] }): string {
  const gone = p.rule === 'choice' && / has ("(?:[^"\\]|\\.)*"), which is not one of the choices$/.exec(p.message)?.[1]
  const says = gone ? t('{value} is no longer a choice', { value: unquoted(gone) }) : apiText(t, p.message) ?? t('Something in the form is not right. Check it and try again.')
  if (!p.path && !p.field) return says
  // The sentence names the item of a navigation itself.
  if (context.fields.some((f) => f.type === 'navigation' && f.name === p.field)) return says
  if (p.rule === 'required') return t('{field} is required', { field: problemLabel(p, context) })
  const { fields } = context
  const top = p.path && !/[.[]/.test(p.path) ? fields.find((f) => f.name === p.path) : undefined
  const where = top ? fieldLabel(top) : p.path || defaultLabel(p.field ?? '')
  return `${where}: ${says}`
}
