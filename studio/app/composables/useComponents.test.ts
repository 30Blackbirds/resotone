import { describe, expect, it, vi } from 'vitest'
import type { ModelComponent } from '~/utils/components'
import { ownZone } from '~/utils/zonedTime'
import { componentsClient } from './useComponents'

describe('the components client', () => {
  const request = vi.fn(async () => ({ components: ['c'], fieldTypes: [{ type: 'string' }, { type: 'asset' }], convertsTo: { string: ['text'] } }))
  const api = componentsClient(request as never)
  const c = { id: 'c 1', version: 3 } as ModelComponent

  it.each([
    ['list', () => api.list(), '/api/v1/components?include=usage', undefined],
    ['field types', () => api.fieldTypes(), '/api/v1/field-types', undefined],
    ['create', () => api.create('hero', 'nestable'), '/api/v1/components', { method: 'POST', body: { name: 'hero', kind: 'nestable' } }],
    ['rename', () => api.rename(c, 'intro'), '/api/v1/components/c%201', { method: 'PATCH', body: { name: 'intro', version: 3 } }],
    ['save', () => api.save(c, []), '/api/v1/components/c%201', { method: 'PUT', body: { version: 3, fields: [], timeZone: ownZone() } }],
    ['remove', () => api.remove('c1'), '/api/v1/components/c1', { method: 'DELETE' }],
    ['remove a field', () => api.removeField(c, 'a'), '/api/v1/components/c%201/fields/a?version=3', { method: 'DELETE' }],
    ['restore a field', () => api.restoreField(c, 'a'), '/api/v1/components/c%201/fields/a/restore?version=3', { method: 'POST' }],
    ['preview a type', () => api.previewType('c1', 'a', { name: 'a', type: 'text' }), '/api/v1/components/c1/fields/a/type-preview', { method: 'POST', body: { name: 'a', type: 'text', offset: 0, timeZone: ownZone() } }],
    ['preview more of a type', () => api.previewType('c1', 'a', { name: 'a', type: 'text' }, 50), '/api/v1/components/c1/fields/a/type-preview', { method: 'POST', body: { offset: 50 } }],
  ])('%s', async (_name, call, url, options) => {
    request.mockClear()
    await call()
    expect(request).toHaveBeenCalledTimes(1)
    const [u, o] = request.mock.calls[0] as unknown as [string, object | undefined]
    expect(u).toBe(url)
    if (options) expect(o).toMatchObject(options)
    else expect(o).toBeUndefined()
  })

  it('gives each type those its values can follow to', async () => {
    expect(await api.fieldTypes()).toEqual([{ type: 'string', convertsTo: ['text'] }, { type: 'asset', convertsTo: [] }])
  })
})
