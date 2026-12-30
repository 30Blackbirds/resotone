// Where a role is too low, the page names the organisation's owners and admins
// (US-R028 AC-2): a document whose save is refused, and the webhooks.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, Suspense, type Component } from 'vue'
import { answer, clearRequests, manageComponents, stubManage } from '~/test/manage'
import { plugins, resetNuxt, route, stubNuxt } from '~/test/nuxt'
import { album, band, organisation, person } from '../../test/fake'

stubNuxt()
const project = { id: 'p1', name: band(0).name, orgId: 'o1', role: 'editor' as const }
vi.stubGlobal('useWorkspace', () => ({
  org: ref({ id: 'o1', name: organisation(0).name }),
  project: ref(project),
  role: ref('editor'),
  me: ref(null),
}))
vi.stubGlobal('useAsyncData', async (_: unknown, get: () => Promise<unknown>) => {
  const [data, error] = await get().then((d) => [d, null], (e) => [null, e])
  return { data: ref(data), error: ref(error), refresh: vi.fn() }
})
vi.stubGlobal('useLeaveGuard', () => ({ release: vi.fn() }))
vi.stubGlobal('useEditorCommands', () => ({ register: vi.fn() }))
vi.stubGlobal('useShell', () => ({ pageTitle: ref('') }))
vi.stubGlobal('useDraftEditor', (await import('~/composables/useDraftEditor')).useDraftEditor)

const refused = (statusCode: number) => vi.fn(async () => Promise.reject(Object.assign(new Error('refused'), { statusCode, data: {} })))
const saveDraft = refused(403)
const listWebhooks = vi.fn()
await stubManage({
  schema: async () => ({ docTypes: [{ type: 'page', fields: [] }], blocks: [] }),
  previewAddresses: async () => null, homePage: async () => null,
  documentProblems: async () => [],
  locales: async () => [],
  timeZone: async () => '',
  bodyProblems: async () => [],
  editor: {
    members: async () => [],
    draft: async () => ({ id: 'd1', type: 'page', title: album(0).title, slug: 'd1', status: 'draft', version: 1, body: {} }),
    saveDraft,
  },
  listWebhooks,
  getSettings: async () => null,
})
const components = await manageComponents()
const NAMES = `Owners and admins: ${person(0).name}, ${person(1).name}`

let w: VueWrapper
async function open(page: Component) {
  w = mount(defineComponent({ render: () => h(Suspense, null, { default: () => h(page) }) }), {
    global: {
      plugins: [plugins],
      components,
      stubs: {
        ...Object.fromEntries(['SettingsTabs', 'NuxtLink', 'FieldForm', 'EditorPageTree', 'EditorStatusLamp', 'EditorPublishMenu', 'EditorConflictDialog'].map((c) => [c, true])),
        EditorRail: { name: 'EditorRail', emits: ['update:title'], render: () => null },
      },
    },
  })
  await flushPromises()
}
beforeEach(() => {
  w?.unmount()
  resetNuxt()
  clearRequests()
  Object.assign(route, { params: { id: 'd1' }, query: { view: 'form' } })
  const contacts = [person(0), person(1)].map((p, i) => ({ personId: `${i}`, displayName: p.name, role: i ? 'admin' : 'owner' }))
  answer('GET /api/v1/organisations/o1/contacts', { contacts })
})

it('a document names them when saving is refused, and not before', async () => {
  await open((await import('./[type]/[id].vue')).default)
  expect(w.text()).not.toContain('Owners and admins')
  w.getComponent({ name: 'EditorRail' }).vm.$emit('update:title', album(1).title)
  await flushPromises()
  await w.findAll('button').find((b) => b.text() === 'Save')!.trigger('click')
  await flushPromises()
  expect(saveDraft).toHaveBeenCalled()
  expect(w.text()).toContain('You no longer have edit access.')
  expect(w.text()).toContain(NAMES)
})

it('the webhooks page names them when it is for administrators only, and not to one', async () => {
  const Webhooks = (await import('./webhooks.vue')).default
  listWebhooks.mockImplementation(refused(403))
  await open(Webhooks)
  expect(w.text()).toContain('Only an administrator can manage them.')
  expect(w.text()).toContain(NAMES)
  w.unmount()
  listWebhooks.mockImplementation(async () => ({ webhooks: [], events: [], canStoreSecrets: true }))
  await open(Webhooks)
  expect(w.text()).toContain('No webhooks yet.')
  expect(w.text()).not.toContain('Owners and admins')
})
