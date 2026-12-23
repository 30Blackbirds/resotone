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
}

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
    save: (c: Pick<ModelComponent, 'id' | 'version'>, fields: (Field & { renamedFrom?: string })[]) =>
      request<ModelComponent>(at(c.id), { method: 'PUT', body: { version: c.version, fields }, headers: json }),
    remove: (id: string) => request<void>(at(id), { method: 'DELETE' }),
    removeField: (c: Pick<ModelComponent, 'id' | 'version'>, field: string) =>
      request<{ component: ModelComponent; documentsWithValues: number }>(at(c.id, `/fields/${enc(field)}?version=${c.version}`), { method: 'DELETE' }),
    restoreField: (c: Pick<ModelComponent, 'id' | 'version'>, field: string) =>
      request<ModelComponent>(at(c.id, `/fields/${enc(field)}/restore?version=${c.version}`), { method: 'POST' }),
    previewType: (id: string, field: string, to: Field) =>
      request<TypePreview>(at(id, `/fields/${enc(field)}/type-preview`), { method: 'POST', body: to, headers: json }),
  }
}

export type ComponentsClient = ReturnType<typeof componentsClient>

export function useComponents(): ComponentsClient {
  return componentsClient(useResonans().request as Request)
}
