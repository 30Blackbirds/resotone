// The view Changes on the page (US-R168): how it is opened and left, and that
// it only reads.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, Suspense } from 'vue'
import { model, pageBody, pageDocument } from '~/test/componentPage'
import { plugins, readLanguages, resetNuxt, route, stubNuxt, stubShell, track } from '~/test/nuxt'
import type { EditorDocument, HistoryEntry } from '~/utils/editor/types'
import { band, person, text, tour } from '../../../test/fake'

stubNuxt()
const role = ref('viewer')
const review = { state: 'in_review' as const, sentBy: 'u2', sentByName: person(0).name, sentAt: '2026-12-01T10:00:00Z', message: text(2) }
const draft = vi.fn<() => Promise<EditorDocument>>()
const version = vi.fn(async (_id: string, _v: number) => pageDocument())
const previewEnvelope = vi.fn(async () => ({}))
const written = vi.fn()
vi.stubGlobal('useWorkspace', () => ({ role, me: ref({ person: { id: 'u1' } }), org: ref({ id: 'o1' }), project: ref({ id: 'p1' }), projectOpen: ref(true) }))
vi.stubGlobal('useAuth', () => ({ enabled: ref(true) }))
vi.stubGlobal('useInstallation', () => ({ info: ref({ defaultLocale: 'da' }) }))
vi.stubGlobal('useAssetPictures', () => () => undefined)
vi.stubGlobal('useResonans', () => ({
  timeZone: async () => '', languages: async () => readLanguages(),
  bodyProblems: async () => [],
  request: vi.fn(),
  schema: async () => ({ docTypes: [{ type: 'page', fields: model.fields }], blocks: model.components }),
  previewAddresses: async () => null, homePage: async () => null,
  previewEnvelope,
  documentProblems: async () => [],
  getDocument: async () => pageDocument(),
  getAsset: async () => null,
  editor: {
    members: async () => [], comments: async () => [], draft, tree: async () => [], version,
    history: async () => [3, 2, 1].map((v): HistoryEntry => ({ version: v, action: 'saved', title: '', createdAt: '2026-12-01T10:00:00Z' })),
    saveDraft: written, publish: written, approve: written, restore: written,
  },
}))
vi.stubGlobal('useAsyncData', async (_key: unknown, load: () => Promise<unknown>) => ({ data: ref(await load()) }))
vi.stubGlobal('useDraftEditor', (await import('~/composables/useDraftEditor')).useDraftEditor)
vi.stubGlobal('useLeaveGuard', (await import('~/composables/useLeaveGuard')).useLeaveGuard)
await stubShell()
const Editor = (await import('./[id].vue')).default
const EditorRail = (await import('~/components/editor/EditorRail.vue')).default
const EditorHistoryPanel = (await import('~/components/editor/HistoryPanel.vue')).default
const none = defineComponent({ render: () => null })
const Preview = defineComponent({ name: 'VisualPreview', props: ['selectedKey', 'locale'], render: () => null })

const changed = () => {
  const body = structuredClone(pageBody()) as { body: Record<string, unknown>[] }
  body.body[0]!.headline = tour(1).name
  ;(body.body[1]!.items as Record<string, unknown>[])[0]!.title = { da: band(1).name, en: tour(0).name }
  return body
}
let w: VueWrapper
beforeEach(() => {
  resetNuxt()
  vi.clearAllMocks()
  role.value = 'viewer'
  Element.prototype.scrollIntoView = vi.fn() // jsdom has none
  draft.mockResolvedValue({ ...pageDocument(changed()), status: 'changed', version: 3, publishedAt: '2026-12-01T10:00:00Z', review })
  Object.assign(route, { path: '/page/d1', query: {}, params: { type: 'page', id: 'd1' } })
})
afterEach(() => w.unmount())
async function open() {
  w = mount(defineComponent(() => () => h(Suspense, () => h(Editor))), {
    attachTo: document.body,
    global: {
      plugins: [plugins],
      stubs: { NuxtLink: true, transition: true, AssetPicker: true },
      components: {
        EditorRail, VisualPreview: Preview, EditorHistoryPanel, EditorPageTree: none, EditorStatusLamp: none, EditorPublishMenu: none, EditorConflictDialog: none,
        EditorInfoPanel: none, EditorCommentsPanel: none, EditorJsonPanel: none, MediaLibraryHost: none, OrganisationContacts: none,
      },
    },
  })
  await flushPromises()
}
async function click(name: string, nth = 0) {
  await w.findAll('button').filter((b) => b.text() === name)[nth]!.trigger('click')
  await flushPromises()
}
const pressed = () => w.findAll('.ed__views button').filter((b) => b.attributes('aria-pressed') === 'true').map((b) => b.text())
const view = () => w.find('.cw')

it.each(['viewer', 'reviewer', 'editor', 'publisher'])('US-R168 AC-1: a %s has Changes beside Form and Visual', async (as) => {
  role.value = as
  await open()
  expect(w.findAll('.ed__views button').map((b) => b.text())).toEqual(['Form', 'Visual', 'Changes'])
  expect(pressed()).toEqual(['Visual'])
  await click('Changes')
  expect(pressed()).toEqual(['Changes'])
  expect(view().findAll('.cw__card')).toHaveLength(2)
  expect(w.find('.er').isVisible()).toBe(true)
  expect(track).toHaveBeenCalledWith('editor.compared', { with: 'published' })
  await click('Form')
  expect(view().exists()).toBe(false)
})

it('US-R168 AC-3: the note opens the changes, and has no link to them there', async () => {
  await open()
  await click('See what changed since it was published')
  expect(route.query).toEqual({ view: 'changes', version: undefined })
  expect(view().exists()).toBe(true)
  expect(w.get('.rn').text()).not.toContain('See what changed')
})

it('US-R168 AC-2: compares what is on screen, also before it is saved', async () => {
  role.value = 'editor'
  route.query = { view: 'changes' }
  await open()
  const input = w.get<HTMLInputElement>('[data-field-path="lead"] input')
  await input.setValue(text(4))
  await vi.waitFor(() => expect(view().get('.cw__card h2').text()).toBe('Page Info'))
  expect(view().get('ins').text()).toContain(text(4).split(' ')[0])
  w.getComponent(EditorRail).vm.$emit('update:title', band(2).name)
  await vi.waitFor(() => expect(view().findAll('dt').map((x) => x.text())).toContain('Title'))
  expect(written).not.toHaveBeenCalled()
})

it('US-R168 AC-8: Show on the page chooses the component, in a language it changed in', async () => {
  route.query = { view: 'changes' }
  await open()
  await click('Show on the page', 1)
  expect(pressed()).toEqual(['Visual'])
  await vi.waitFor(() => expect(w.getComponent(Preview).props('selectedKey')).toBe('card1'))
  expect(w.getComponent(Preview).props('locale')).toBe('en')
})

it('US-R168 AC-9, AC-12: Compare in History compares with that version, and it changes nothing', async () => {
  await open()
  await w.findAll('.er [role="tab"]').find((x) => x.text() === 'History')!.trigger('click')
  await flushPromises()
  await click('Compare')
  expect(route.query).toEqual({ view: 'changes', version: '2' })
  expect(version).toHaveBeenCalledExactlyOnceWith('d1', 2)
  expect(w.get('.hp__row--on').text()).toContain('Version 2')
  expect(track).toHaveBeenCalledWith('editor.compared', { with: 'version' })
  await click('Changes')
  expect(route.query.version).toBeUndefined()
  expect(written).not.toHaveBeenCalled()
})

it('US-R168 AC-1: the preview is not asked for while Changes is open', async () => {
  route.query = { view: 'changes' }
  await open()
  await new Promise((done) => setTimeout(done, 300))
  expect(previewEnvelope).not.toHaveBeenCalled()
})
