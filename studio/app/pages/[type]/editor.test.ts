// A save that is refused because the person's access changed (US-R057): the
// page keeps what was typed, says why, and offers the projects.
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, Suspense } from 'vue'
import { navigateTo, plugins, readLanguages, resetNuxt, route, stubNuxt, stubShell } from '~/test/nuxt'
import { album, text } from '../../../test/fake'

vi.mock('~/components/editor/FieldForm.vue', () => ({
  __esModule: true,
  default: defineComponent({
    props: ['values'],
    emits: ['update'],
    setup: (props, { emit }) => () =>
      h('input', { name: 'lead', value: props.values.lead, onInput: (e: Event) => emit('update', 'lead', (e.target as HTMLInputElement).value) }),
  }),
}))
stubNuxt()
const page = { id: 'd1', type: 'page', title: album(0).title, slug: 'home', status: 'draft', version: 1, body: { lead: text(0) } }
const saveDraft = vi.fn()
vi.stubGlobal('useWorkspace', () => ({ role: ref('editor'), me: ref(null), org: ref({ id: 'o1' }), project: ref({ id: 'p1' }) }))
vi.stubGlobal('useAuth', () => ({ enabled: ref(true) }))
vi.stubGlobal('useResonans', () => ({
  timeZone: async () => '', languages: async () => readLanguages(),
  bodyProblems: async () => [],
  schema: async () => ({ docTypes: [{ type: 'page', fields: [{ name: 'lead', type: 'string' }] }], blocks: [] }),
  previewAddresses: async () => null, homePage: async () => null,
  previewEnvelope: async () => ({}),
  documentProblems: async () => [],
  editor: { members: async () => [], draft: async () => structuredClone(page), saveDraft },
}))
vi.stubGlobal('useAsyncData', async (_key: unknown, load: () => Promise<unknown>) => ({ data: ref(await load()) }))
vi.stubGlobal('useDraftEditor', (await import('~/composables/useDraftEditor')).useDraftEditor)
vi.stubGlobal('useLeaveGuard', (await import('~/composables/useLeaveGuard')).useLeaveGuard)
vi.stubGlobal('useMediaOverlay', () => ({}))
await stubShell()
const Editor = (await import('./[id].vue')).default
const none = defineComponent({ render: () => null })

beforeEach(() => {
  resetNuxt()
  route.path = '/page/d1'
  route.query = { view: 'form' }
  Object.assign(route, { params: { type: 'page', id: 'd1' } })
})

it.each([
  [403, 'You no longer have edit access.'],
  [404, 'This project or page no longer exists.'],
])('keeps the text after a %s, says why, and offers the projects', async (statusCode, why) => {
  saveDraft.mockRejectedValue({ statusCode })
  const w = mount(defineComponent(() => () => h(Suspense, () => h(Editor))), {
    global: {
      plugins: [plugins],
      mocks: { navigateTo },
      stubs: { NuxtLink: true },
      components: {
        EditorPageTree: none, EditorStatusLamp: none, EditorPublishMenu: none, EditorRail: defineComponent({ setup: (_, { slots }) => () => slots.edit?.() }), EditorConflictDialog: none,
        VisualPreview: none, MediaLibraryHost: none, OrganisationContacts: none,
      },
    },
  })
  await flushPromises()
  const button = (name: string) => w.findAll('button').find((b) => b.text() === name)
  await w.get('[name="lead"]').setValue(text(1))
  await button('Save')!.trigger('click')
  await flushPromises()
  expect(w.text()).toContain(why)
  expect(w.get<HTMLInputElement>('[name="lead"]').element.value).toBe(text(1))
  expect(navigateTo).not.toHaveBeenCalled()
  await button('Choose a project')!.trigger('click')
  expect(navigateTo).toHaveBeenCalledWith('/')
  w.unmount()
})
