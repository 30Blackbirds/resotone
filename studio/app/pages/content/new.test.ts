// "Create new" in a project without content types (US-R111).
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, Suspense } from 'vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'

stubNuxt()
const role = ref('admin')
const openSection = vi.fn()
vi.stubGlobal('useRuntimeConfig', () => ({ public: {} }))
vi.stubGlobal('useSpaces', () => ({ activeId: ref('p1') }))
vi.stubGlobal('useWorkspace', () => ({ role }))
vi.stubGlobal('useShell', () => ({ openSection }))
vi.stubGlobal('useResonans', () => ({ schema: async () => ({ docTypes: [], blocks: [] }) }))
vi.stubGlobal('useAsyncData', async (_key: string, load: () => Promise<unknown>) => ({ data: ref(await load()) }))
const New = (await import('./new.vue')).default

const make = async () => {
  const w = mount(defineComponent(() => () => h(Suspense, () => h(New))), { global: { plugins: [plugins], stubs: { NuxtLink: true } } })
  await flushPromises()
  return w
}

beforeEach(resetNuxt)

describe('no content types yet', () => {
  it('points an administrator to Components', async () => {
    role.value = 'admin'
    const w = await make()
    expect(w.text()).toContain('This project has no content types yet')
    await w.findAll('button').find((b) => b.text() === 'Open Components')!.trigger('click')
    expect(openSection).toHaveBeenCalledWith('components')
  })

  it('tells others to ask an administrator', async () => {
    role.value = 'editor'
    const w = await make()
    expect(w.text()).toContain('Ask an administrator')
    expect(w.findAll('button')).toHaveLength(0)
  })
})
