// What is said after publishing when a build of the site follows (US-R372).
import { expect, it, vi } from 'vitest'
import { stubNuxt } from '~/test/nuxt'

stubNuxt()
const siteBuilds = vi.fn()
vi.stubGlobal('useResonans', () => ({ siteBuilds }))
const { useSiteNote } = await import('./useSiteNote')
const FOLLOWS = 'The site is built again now, so it can take some minutes before the change is there.'

it.each([
  ['a hook for every type', [{ events: ['published'], contentTypes: [] }], FOLLOWS],
  ['a hook for this type', [{ events: ['deleted'], contentTypes: [] }, { events: ['published'], contentTypes: ['page'] }], FOLLOWS],
  ['a hook for another type', [{ events: ['published'], contentTypes: ['post'] }], ''],
  ['a hook for other events', [{ events: ['unpublished'], contentTypes: [] }], ''],
  ['no hook', [], ''],
])('with %s', async (_, builds, note) => {
  siteBuilds.mockResolvedValueOnce(builds)
  expect(await useSiteNote()('page')).toBe(note)
})

it('says nothing when it cannot be known', async () => {
  siteBuilds.mockRejectedValueOnce(new Error('down'))
  expect(await useSiteNote()('page')).toBe('')
})
