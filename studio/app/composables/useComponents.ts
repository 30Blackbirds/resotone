// The project's components as the Components screen changes them (US-R200 to
// US-R243), on one request function so a test can pass its own.
import type { Field } from './useResonans'
import type { Request } from './useLists'
import type { ComponentKind, FieldTypeInfo, ModelComponent, Problem } from '~/utils/components'
import { ownZone } from '~/utils/zonedTime'

const enc = encodeURIComponent

/** What another type, Translated or one instead of several does to the stored
 *  values of a field (US-R219, US-R220, US-R228). */
export interface TypePreview {
  values: number
  /** Values that follow whole, and those that are removed or lose a part. */
  convert: number
  lost: number
  /** How many of the lost ones the site shows. */
  live: number
  /** Which language's value stays when Translated is turned off. */
  languages?: LanguageLoss[]
  /** The clock dates are read on, when the change needs one. */
  timeZone?: string
  /** What is lost; missing when nothing is. */
  dropped?: Dropped
}

export interface DocumentRef {
  documentId: string
  type: string
  title: string
  slug: string
}

export interface LanguageLoss {
  locale: string
  kept: number
  lost: number
  live: number
  /** The first document that keeps this language. */
  first?: DocumentRef
}

/** A value, or a piece of one. */
export interface Part {
  kind: 'text' | 'boolean' | 'file' | 'document' | 'component' | 'items' | 'formatting'
  locale?: string
  text?: string
  id?: string
  /** A file's or document's; missing when it is gone. */
  name?: string
  count?: number
}

/** One value that loses something. */
export interface DroppedFrom extends DocumentRef {
  path: string
  published: boolean
  draft: boolean
  bin: boolean
  kept: Part[]
  lost: Part[]
  more?: number
}

/** What is lost, live ones first. `confirm` stands for exactly this, and a save
 *  sends it back. */
export interface Dropped {
  files?: number
  documents: number
  places: number
  first: DroppedFrom[]
  confirm: string
}

/** The documents that get a component in a Component field (US-R233). */
export interface Filled {
  field: string
  component: string
  documents: number
  live: number
  places: number
  /** What an editor has to fill in before one of them can be published. */
  missing?: Problem[]
  confirm: string
}

/** How many documents hold a choice, those in the bin too, and how many of them
 *  visitors see it on (US-R231). */
export interface ChoiceUse {
  value: string
  documents: number
  live: number
}

/** The choices documents use that a save takes away from a field, by its saved
 *  name. `confirm` stands for exactly this, and a save sends it back. */
export interface RemovedChoices {
  field: string
  choices: ChoiceUse[]
  confirm: string
}

/** What a save may do to documents: values that go and choices that are removed,
 *  by the field's saved name, and components that are filled in, by its new one. */
export interface Confirmed {
  dropped?: Record<string, string>
  filled?: Record<string, string>
  removed?: Record<string, string>
}

/** A field as a save sends it. */
export type FieldInput = Field & { renamedFrom?: string; confirmDropped?: string; confirmFilled?: string; confirmRemoved?: string }

export function componentsClient(request: Request) {
  const json = { 'Content-Type': 'application/json' }
  const at = (id: string, rest = '') => `/api/v1/components/${enc(id)}${rest}`
  return {
    /** Every component with where it is used. */
    list: () => request<{ components: ModelComponent[] }>('/api/v1/components?include=usage').then((r) => r.components),
    fieldTypes: () =>
      request<{ fieldTypes: Omit<FieldTypeInfo, 'convertsTo'>[]; convertsTo: Record<string, FieldTypeInfo['convertsTo']> }>('/api/v1/field-types').then((r) =>
        r.fieldTypes.map((f): FieldTypeInfo => ({ ...f, convertsTo: r.convertsTo[f.type] ?? [] })),
      ),
    create: (name: string, kind: ComponentKind) =>
      request<ModelComponent>('/api/v1/components', { method: 'POST', body: { name, kind }, headers: json }),
    rename: (c: Pick<ModelComponent, 'id' | 'version'>, name: string) =>
      request<ModelComponent>(at(c.id), { method: 'PATCH', body: { name, version: c.version }, headers: json }),
    save: (c: Pick<ModelComponent, 'id' | 'version'>, fields: FieldInput[]) =>
      request<ModelComponent>(at(c.id), { method: 'PUT', body: { version: c.version, fields, timeZone: ownZone() }, headers: json }),
    remove: (id: string) => request<void>(at(id), { method: 'DELETE' }),
    removeField: (c: Pick<ModelComponent, 'id' | 'version'>, field: string) =>
      request<{ component: ModelComponent; documentsWithValues: number }>(at(c.id, `/fields/${enc(field)}?version=${c.version}`), { method: 'DELETE' }),
    restoreField: (c: Pick<ModelComponent, 'id' | 'version'>, field: string) =>
      request<ModelComponent>(at(c.id, `/fields/${enc(field)}/restore?version=${c.version}`), { method: 'POST' }),
    /** Which values of an Option field documents hold. */
    choicesInUse: (id: string, field: string) => request<{ choices: ChoiceUse[] }>(at(id, `/fields/${enc(field)}/choices`)).then((r) => r.choices),
    /** What a change of the field does to stored values. `offset` leaves out the
     *  first of the values that lose something. */
    previewType: (id: string, field: string, to: Field, offset = 0) =>
      request<TypePreview>(at(id, `/fields/${enc(field)}/type-preview`), { method: 'POST', body: { ...to, offset, timeZone: ownZone() }, headers: json }),
  }
}

export type ComponentsClient = ReturnType<typeof componentsClient>

export function useComponents(): ComponentsClient {
  return componentsClient(useResonans().request as Request)
}
