// The project's components as the Components screen changes them (US-R200 to
// US-R243), on one request function so a test can pass its own.
import type { Field } from './useResonans'
import type { Request } from './useLists'
import type { ComponentKind, FieldTypeInfo, ModelComponent } from '~/utils/components'

const enc = encodeURIComponent

/** What a new type would do to the stored values of a field. */
export interface TypePreview {
  values: number
  convert: number
  lost: number
  /** The files a switch from several files to one takes out of the field;
   *  missing when there are none (US-R228). */
  dropped?: Dropped
}

export interface FileRef {
  id: string
  /** Missing when the file is gone from Media. */
  name?: string
}

/** What a switch to one file takes out. `confirm` stands for exactly this, and
 *  a save sends it back. */
export interface Dropped {
  files: number
  documents: number
  places: number
  first: {
    documentId: string
    type: string
    title: string
    path: string
    published: boolean
    draft: boolean
    bin: boolean
    kept: FileRef
    files: FileRef[]
    more?: number
  }[]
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

/** What a save lets go, by the field's saved name. */
export interface Confirmed {
  dropped?: Record<string, string>
  removed?: Record<string, string>
}

/** A field as a save sends it. */
export type FieldInput = Field & { renamedFrom?: string; confirmDropped?: string; confirmRemoved?: string }

export function componentsClient(request: Request) {
  const json = { 'Content-Type': 'application/json' }
  const at = (id: string, rest = '') => `/api/v1/components/${enc(id)}${rest}`
  return {
    /** Every component with where it is used. */
    list: () => request<{ components: ModelComponent[] }>('/api/v1/components?include=usage').then((r) => r.components),
    fieldTypes: () => request<{ fieldTypes: FieldTypeInfo[] }>('/api/v1/field-types').then((r) => r.fieldTypes),
    create: (name: string, kind: ComponentKind) =>
      request<ModelComponent>('/api/v1/components', { method: 'POST', body: { name, kind }, headers: json }),
    rename: (c: Pick<ModelComponent, 'id' | 'version'>, name: string) =>
      request<ModelComponent>(at(c.id), { method: 'PATCH', body: { name, version: c.version }, headers: json }),
    save: (c: Pick<ModelComponent, 'id' | 'version'>, fields: FieldInput[]) =>
      request<ModelComponent>(at(c.id), { method: 'PUT', body: { version: c.version, fields }, headers: json }),
    remove: (id: string) => request<void>(at(id), { method: 'DELETE' }),
    removeField: (c: Pick<ModelComponent, 'id' | 'version'>, field: string) =>
      request<{ component: ModelComponent; documentsWithValues: number }>(at(c.id, `/fields/${enc(field)}?version=${c.version}`), { method: 'DELETE' }),
    restoreField: (c: Pick<ModelComponent, 'id' | 'version'>, field: string) =>
      request<ModelComponent>(at(c.id, `/fields/${enc(field)}/restore?version=${c.version}`), { method: 'POST' }),
    /** Which values of an Option field documents hold. */
    choicesInUse: (id: string, field: string) => request<{ choices: ChoiceUse[] }>(at(id, `/fields/${enc(field)}/choices`)).then((r) => r.choices),
    previewType: (id: string, field: string, to: Field) =>
      request<TypePreview>(at(id, `/fields/${enc(field)}/type-preview`), { method: 'POST', body: to, headers: json }),
  }
}

export type ComponentsClient = ReturnType<typeof componentsClient>

export function useComponents(): ComponentsClient {
  return componentsClient(useResonans().request as Request)
}
