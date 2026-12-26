// A project with nothing in it opens here (US-R041 AC-7).
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, Suspense } from 'vue'
import { navigateTo, plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { album } from '../../../test/fake'

stubNuxt()
let documents: unknown[] = []
vi.stubGlobal('resolveComponent', () => 'a')
vi.stubGlobal('useRuntimeConfig', () => ({ public: {} }))
vi.stubGlobal('useSpaces', () => ({ activeId: ref('p1') }))
vi.stubGlobal('useResonans', () => ({
  schema: async () => ({ docTypes: [{ type: 'page', fields: [] }], blocks: [] }),
  listDocuments: async () => documents,
  listDeletedDocuments: async () => [],
}))
vi.stubGlobal('useAsyncData', async (_key: string, load: () => Promise<unknown>) => ({ data: ref(await load()), pending: ref(false), refresh: vi.fn() }))
const Content = (await import('./index.vue')).default

const open = async () => {
  const w = mount(defineComponent(() => () => h(Suspense, () => h(Content))), { global: { plugins: [plugins], mocks: { navigateTo }, stubs: { NuxtLink: true } } })
  await flushPromises()
  return w
}
beforeEach(resetNuxt)

it('points to "New document" when there is no content', async () => {
  documents = []
  const w = await open()
  expect(w.text()).toContain('No content yet')
  await w.findAll('button').find((b) => b.text() === 'New document')!.trigger('click')
  expect(navigateTo).toHaveBeenCalledWith('/content/new')
})

it('says something else when only the filters leave nothing', async () => {
  documents = [{ id: 'd1', type: 'page', title: album(0).title, slug: 'x', status: 'draft' }]
  const w = await open()
  expect(w.text()).toContain(album(0).title)
  await w.get('input').setValue('zzzz')
  expect(w.text()).toContain('No content matches the filters.')
  expect(w.text()).not.toContain('No content yet')
})
