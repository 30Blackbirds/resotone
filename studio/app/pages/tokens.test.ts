// API keys: the read-only keys for the delivery API first, then the keys for
// scripts and agents, with who made each, also when they are no longer a
// member (US-R031). The keys stay when their creator goes.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, h, ref, Suspense } from 'vue'
import { beforeEach, expect, it, vi } from 'vitest'
import { plugins, stubNuxt } from '~/test/nuxt'
import { person, tour } from '../../test/fake'

stubNuxt()
const key = (id: string, more: object) => ({ id, name: id, createdAt: '2026-01-01T00:00:00Z', ...more })
const script = (id: string, more: object) => key(id, { role: 'editor', ...more })
const keys = ref<object[]>([])
const error = ref<unknown>(null)
const refresh = vi.fn()
vi.stubGlobal('useResonans', () => ({ listApiKeys: async () => keys.value }))
vi.stubGlobal('useAsyncData', async () => ({ data: keys, error, refresh }))
const Page = (await import('./tokens.vue')).default

let w: VueWrapper
async function open() {
  w = mount(defineComponent({ render: () => h(Suspense, null, { default: () => h(Page) }) }), {
    global: { plugins: [plugins], stubs: { SettingsTabs: true } },
  })
  await flushPromises()
}
beforeEach(() => {
  w?.unmount()
  keys.value = []
  error.value = null
})

it('says who made a key, or that they are a former member', async () => {
  keys.value = [script('k1', { creatorName: person(0).name }), script('k2', { creatorFormerMember: true }), script('k3', {})]
  await open()
  const [known, former, unknown] = w.findAll('.rz-row').map((r) => r.text())
  expect(known).toContain(`made by ${person(0).name}`)
  expect(former).toContain('made by a former member')
  expect(unknown).not.toContain('made by')
})

// US-R336 AC-1 and US-R337 AC-3
it('lists the working delivery keys first and the keys for scripts below', async () => {
  const [live, gone] = [tour(0).name, tour(1).name]
  keys.value = [
    script('build', {}),
    key('d1', { name: live, access: 'preview', masked: 'rk_prv_••••81c2' }),
    key('d2', { name: gone, access: 'published', masked: 'rk_pub_••••3f9a', revokedAt: '2026-02-01T00:00:00Z' }),
  ]
  await open()
  expect(w.findAll('h2').map((x) => x.text())).toEqual(['Read-only keys for the delivery API', 'Keys for scripts and agents'])
  const table = w.find('table').text()
  expect(table).toContain(live)
  expect(table).toContain('rk_prv_••••81c2')
  expect(w.text()).not.toContain(gone)
  expect(w.findAll('.rz-row')).toHaveLength(1)
})

// US-R337 AC-6
it('shows no keys and no buttons to a person who may not manage them', async () => {
  error.value = Object.assign(new Error('403'), { statusCode: 403 })
  await open()
  expect(w.text()).toContain('Only developers and administrators can manage keys.')
  expect(w.findAll('button')).toHaveLength(0)
})
