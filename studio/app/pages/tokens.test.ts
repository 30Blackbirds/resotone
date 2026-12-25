// Access tokens: who made each key, also when they are no longer a member
// (US-R031). The keys stay when their creator goes.
import { mount } from '@vue/test-utils'
import { defineComponent, h, ref, Suspense } from 'vue'
import { expect, it, vi } from 'vitest'
import { plugins, stubNuxt } from '~/test/nuxt'
import { person } from '../../test/fake'

stubNuxt()
const key = (id: string, more: object) => ({ id, name: id, role: 'editor', createdAt: '2026-01-01T00:00:00Z', ...more })
const keys = [key('k1', { creatorName: person(0).name }), key('k2', { creatorFormerMember: true }), key('k3', {})]
vi.stubGlobal('useResonans', () => ({ listApiKeys: async () => keys }))
vi.stubGlobal('useAsyncData', async (_: string, get: () => Promise<unknown>) => ({ data: ref(await get()), error: ref(null), refresh: vi.fn() }))
const Page = (await import('./tokens.vue')).default

it('says who made a key, or that they are a former member', async () => {
  const w = mount(defineComponent({ render: () => h(Suspense, null, { default: () => h(Page) }) }), { global: { plugins: [plugins] } })
  await vi.waitFor(() => expect(w.findAll('.rz-row')).toHaveLength(3))
  const [known, former, unknown] = w.findAll('.rz-row').map((r) => r.text())
  expect(known).toContain(`made by ${person(0).name}`)
  expect(former).toContain('made by a former member')
  expect(unknown).not.toContain('made by')
})
