// Which call each Global settings action makes (US-R150–R156), and that a
// global fits useDraftEditor: saved, published, discarded and restored by its
// component's name. Names come from rockfaker (seed 42).
import { describe, expect, it, vi } from 'vitest'
import { band } from '../../test/fake'
import { ownZone } from '~/utils/zonedTime'

vi.stubGlobal('useRuntimeConfig', () => ({ public: {} }))
const { globalsClient } = await import('./useGlobals')

const name = band(0).name.normalize('NFKD').replace(/[^A-Za-z0-9]/g, '')
const other = band(1).name.normalize('NFKD').replace(/[^A-Za-z0-9]/g, '')

function fakeRequest(answer: unknown) {
  const calls: { path: string; opts: Record<string, unknown> }[] = []
  const request = vi.fn(async (path: string, opts: Record<string, unknown> = {}) => {
    calls.push({ path, opts })
    return answer
  })
  return { request: request as unknown as <R>(p: string, o?: Record<string, unknown>) => Promise<R>, calls }
}

describe('globals client', () => {
  it('lists the globals', async () => {
    const f = fakeRequest({ globals: [{ component: { name } }] })
    expect(await globalsClient(f.request).list()).toEqual([{ component: { name } }])
    expect(f.calls[0]!.path).toBe('/api/v1/globals')
  })

  it('adds a navigation, renames one and removes one', async () => {
    const f = fakeRequest({})
    const c = globalsClient(f.request)
    await c.addNavigation(name)
    await c.rename(name, other)
    await c.removeNavigation(other)
    expect(f.calls.map((x) => [x.path, x.opts.method, x.opts.body])).toEqual([
      ['/api/v1/globals', 'POST', { name, kind: 'navigation' }],
      [`/api/v1/globals/${name}`, 'PATCH', { name: other }],
      [`/api/v1/globals/${other}`, 'DELETE', undefined],
    ])
  })

  it('reads the history a page at a time', async () => {
    const f = fakeRequest({ versions: [{ version: 3 }] })
    const c = globalsClient(f.request)
    expect(await c.history(name)).toEqual([{ version: 3 }])
    await c.history(name, 3, 10)
    expect(f.calls.map((x) => x.path)).toEqual([
      `/api/v1/globals/${name}/versions?limit=30`,
      `/api/v1/globals/${name}/versions?limit=10&before=3`,
    ])
  })
})

describe('a global in the draft editor', () => {
  it('reads the document of the global', async () => {
    const doc = { version: 0, body: {} }
    const f = fakeRequest({ component: { name }, document: doc })
    expect(await globalsClient(f.request).draftApi().draft(name)).toBe(doc)
    expect(f.calls[0]!.path).toBe(`/api/v1/globals/${name}`)
  })

  it('saves the body on its version, publishes, discards and restores, each naming the version it is based on (US-R141 AC-4)', async () => {
    const f = fakeRequest({})
    const d = globalsClient(f.request).draftApi()
    await d.saveDraft(name, { body: { siteName: other }, baseVersion: 0 })
    await d.publish(name, 2)
    await d.publish(name)
    await d.discard(name, 3)
    await d.restore(name, 1, 4)
    expect(f.calls.map((x) => [x.path, x.opts.method, x.opts.body])).toEqual([
      [`/api/v1/globals/${name}/draft`, 'PUT', { body: { siteName: other }, baseVersion: 0 }],
      [`/api/v1/globals/${name}/publish`, 'POST', { baseVersion: 2 }],
      [`/api/v1/globals/${name}/publish`, 'POST', {}],
      [`/api/v1/globals/${name}/discard`, 'POST', { baseVersion: 3 }],
      [`/api/v1/globals/${name}/versions/1/restore`, 'POST', { timeZone: ownZone(), baseVersion: 4 }],
    ])
  })

  it('is never unpublished or scheduled', async () => {
    const d = globalsClient(fakeRequest({}).request).draftApi()
    await expect(d.unpublish(name)).rejects.toThrow()
    await expect(d.schedule(name, '2027-01-01T00:00:00Z')).rejects.toThrow()
    await expect(d.cancelSchedule(name)).rejects.toThrow()
  })
})
