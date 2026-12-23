// The project's components (its content model) as the API serves them, and
// the publish problems a document can have. Kept out of the pages so the rules
// can be tested without a browser. What the Components screen does with a
// component being changed is in componentDraft.ts.
import type { Field, FieldType } from '~/composables/useResonans'

/** The languages content is written in. Fixed for now; a project's own
 *  languages are a later milestone. */
export const CONTENT_LOCALES = ['da', 'en'] as const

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

// problemText is one line for a problem: which field, and what is wrong. The
// path names the place inside a block ("body[2].heading"); a top-level field
// shows its label.
export function problemText(p: Problem, fields: Pick<ComponentField, 'name' | 'label'>[] = []): string {
  if (!p.path && !p.field) return p.message
  const top = p.path && !/[.[]/.test(p.path) ? fields.find((f) => f.name === p.path) : undefined
  const where = top ? fieldLabel(top) : p.path || defaultLabel(p.field ?? '')
  return `${where}: ${p.message}`
}
