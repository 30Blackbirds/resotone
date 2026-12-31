// A project with nothing in it opens here (US-R041 AC-7).
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, Suspense } from 'vue'
import { navigateTo, plugins, resetNuxt, route, stubNuxt } from '~/test/nuxt'
import { album } from '../../../test/fake'

stubNuxt()
let documents: unknown[] = []
vi.stubGlobal('definePageMeta', () => {})
const openDialog = vi.fn()
const openSection = vi.fn()
vi.stubGlobal('useShell', () => ({ openDialog, openSection }))
vi.stubGlobal('useRuntimeConfig', () => ({ public: {} }))
const activeId = ref('p1')
vi.stubGlobal('useSpaces', () => ({ activeId }))
vi.stubGlobal('useResonans', () => ({
  schema: async () => ({ docTypes: [{ type: 'page', fields: [] }], blocks: [] }),
  listDocuments: async () => documents,
}))
const refresh = vi.fn()
vi.stubGlobal('useAsyncData', async (_key: string, load: () => Promise<unknown>) => ({ data: ref(await load()), pending: ref(false), refresh }))
const role = ref('editor')
vi.stubGlobal('useWorkspace', () => ({ role }))
const Content = (await import('./index.vue')).default

const open = async () => {
  const w = mount(defineComponent(() => () => h(Suspense, () => h(Content))), { global: { plugins: [plugins], mocks: { navigateTo }, stubs: { NuxtLink: { template: '<a><slot /></a>' } } } })
  await flushPromises()
  return w
}
const button = (w: Awaited<ReturnType<typeof open>>, name: string) => w.findAll('button').filter((b) => b.text() === name)
enableAutoUnmount(afterEach)
beforeEach(() => {
  resetNuxt()
  openDialog.mockClear()
  refresh.mockClear()
  role.value = 'editor'
})

it('points to "New document" when there is no content', async () => {
  documents = []
  const w = await open()
  expect(w.text()).toContain('No content yet')
  for (const b of button(w, 'New document')) await b.trigger('click')
  expect(openDialog.mock.calls).toEqual([['new-document'], ['new-document']])
})

it('points to Getting started when there is no content, whatever the role (US-R041 AC-7)', async () => {
  documents = []
  role.value = 'viewer'
  await button(await open(), 'Getting started')[0]!.trigger('click')
  expect(openSection).toHaveBeenCalledWith('start')
})

it('says something else when only the filters leave nothing', async () => {
  documents = [{ id: 'd1', type: 'page', title: album(0).title, slug: 'x', status: 'draft' }]
  const w = await open()
  expect(w.text()).toContain(album(0).title)
  await w.get('input').setValue('zzzz')
  expect(w.text()).toContain('No content matches the filters.')
  expect(w.text()).not.toContain('No content yet')
})

it('leads to the one Bin, and offers a Viewer neither (US-R125, US-R111 AC-11)', async () => {
  documents = []
  await button(await open(), 'Bin')[0]!.trigger('click')
  expect(openDialog).toHaveBeenCalledWith('bin')
  role.value = 'viewer'
  expect((await open()).findAll('button').map((b) => b.text())).toEqual(['Getting started'])
})

it.each([['editor', 1], ['viewer', 0]])('opens the dialog at the old address /content/new, for an %s', async (as, times) => {
  role.value = as
  route.path = '/content/new'
  await open()
  expect(openDialog).toHaveBeenCalledTimes(times)
  expect(navigateTo).toHaveBeenCalledWith('/content', { replace: true })
})

it('reads the pages of another project that is opened here, and asks nothing when it is gone', async () => {
  const w = await open()
  activeId.value = 'p2'
  await flushPromises()
  expect(refresh).toHaveBeenCalledTimes(1)
  w.unmount()
  activeId.value = 'p1'
  await flushPromises()
  expect(refresh).toHaveBeenCalledTimes(1)
})
