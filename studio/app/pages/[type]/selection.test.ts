// One selection on the page, in Layers and in the panel (US-R112), with the
// page itself played by a stand-in for the preview.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, Suspense } from 'vue'
import { model, pageDocument, TITLE } from '~/test/componentPage'
import { plugins, resetNuxt, route, stubNuxt, stubShell } from '~/test/nuxt'
import { band, text } from '../../../test/fake'

stubNuxt()
const role = ref('editor')
vi.stubGlobal('useWorkspace', () => ({ role, me: ref(null), org: ref({ id: 'o1' }) }))
vi.stubGlobal('useAuth', () => ({ enabled: ref(true) }))
vi.stubGlobal('useInstallation', () => ({ info: ref({ defaultLocale: 'da' }) }))
vi.stubGlobal('useChoices', (await import('~/composables/useChoices')).useChoices)
vi.stubGlobal('useResonans', () => ({
  request: vi.fn(),
  schema: async () => ({ docTypes: [{ type: 'page', fields: model.fields }], blocks: model.components }),
  getPreviewSettings: async () => null,
  previewEnvelope: async () => ({}),
  documentProblems: async () => [],
  editor: { members: async () => [], draft: async () => pageDocument(), tree: async () => [] },
}))
vi.stubGlobal('useAsyncData', async (_key: unknown, load: () => Promise<unknown>) => ({ data: ref(await load()) }))
vi.stubGlobal('useDraftEditor', (await import('~/composables/useDraftEditor')).useDraftEditor)
vi.stubGlobal('useLeaveGuard', (await import('~/composables/useLeaveGuard')).useLeaveGuard)
await stubShell()
const Editor = (await import('./[id].vue')).default
const EditorRail = (await import('~/components/editor/EditorRail.vue')).default
const RichTextField = (await import('~/components/RichTextField.vue')).default
const none = defineComponent({ render: () => null })
const Preview = defineComponent({
  name: 'VisualPreview',
  props: ['selected', 'selectedKey', 'canEdit', 'fullscreen'],
  emits: ['select', 'selectKey', 'text', 'update:fullscreen', 'update:locale'],
  render: () => null,
})

let w: VueWrapper
beforeEach(async () => {
  resetNuxt()
  role.value = 'editor'
  Object.assign(route, { path: '/page/d1', params: { type: 'page', id: 'd1' } })
})
afterEach(() => w.unmount())
async function open() {
  w = mount(defineComponent(() => () => h(Suspense, () => h(Editor))), {
    attachTo: document.body,
    global: {
      plugins: [plugins],
      stubs: { NuxtLink: true, transition: true, AssetPicker: true },
      components: {
        EditorRail, RichTextField, VisualPreview: Preview, EditorPageTree: none, EditorStatusLamp: none, EditorPublishMenu: none, EditorConflictDialog: none,
        EditorInfoPanel: none, EditorCommentsPanel: none, EditorHistoryPanel: none, EditorJsonPanel: none, MediaLibraryHost: none, OrganisationContacts: none,
      },
    },
  })
  await flushPromises()
}
const preview = () => w.getComponent(Preview)
const button = (name: string) => w.findAll('button').find((b) => (b.attributes('aria-label') ?? b.text()) === name)
const rail = () => w.get('.er [role="tab"][aria-selected="true"]').text()
const heading = () => w.get('.cp h2').text()
const layer = () => w.get('[role="treeitem"][aria-selected="true"] [class*="__label"]').text()
async function click(name: string) {
  await button(name)!.trigger('click')
  await flushPromises()
}

it('selects on the page, in Layers and in the panel at once, whichever was clicked (AC-2, AC-3, AC-4)', async () => {
  await open()
  await click('Layers')
  await w.findAll('.er [role="tab"]').find((x) => x.text() === 'Info')!.trigger('click')
  await flushPromises()
  preview().vm.$emit('selectKey', 'card1')
  await flushPromises()
  expect(rail()).toBe('Edit')
  expect(heading()).toBe('card')
  expect(layer()).toBe(`card · ${band(1).name}`)

  await w.findAll('[role="treeitem"]').find((x) => x.get('[class*="__label"]').text() === `hero · ${band(0).name}`)!.get('[class*="__row"]').trigger('click')
  await flushPromises()
  expect(preview().props('selectedKey')).toBe('hero')
  expect(heading()).toBe('hero')
  expect(w.get('.cp [aria-current="true"]').text()).toBe('hero')
})

it('ignores a part of the site that is no component of the page (AC-8)', async () => {
  await open()
  preview().vm.$emit('selectKey', 'hero')
  preview().vm.$emit('selectKey', 'site-menu')
  await flushPromises()
  expect(preview().props('selectedKey')).toBe('hero')
  expect(heading()).toBe('hero')
})

it('puts the cursor in the field of the text clicked on the page', async () => {
  Element.prototype.scrollIntoView = vi.fn() // jsdom has none
  await open()
  preview().vm.$emit('select', 'components.0.headline')
  await flushPromises()
  await vi.waitFor(() => expect(document.activeElement!.closest<HTMLElement>('[data-field-path]')?.dataset.fieldPath).toBe('body.0.headline'))
  expect(preview().props('selected')).toBe('components.0.headline')
})

it('shows what is typed on the page in the panel, as one undo step (US-R114)', async () => {
  await open()
  preview().vm.$emit('selectKey', 'hero')
  for (const n of [1, 2]) preview().vm.$emit('text', 'components.0.headline', text(n))
  await flushPromises()
  const headline = () => w.get<HTMLInputElement>('[data-field-path="body.0.headline"] input').element.value
  expect(headline()).toBe(text(2))
  await click('Undo')
  expect(headline()).toBe(band(0).name)
})

it('shows Pages or Layers, or neither', async () => {
  await open()
  expect(button('Pages')!.attributes('aria-pressed')).toBe('true')
  await click('Layers')
  expect(button('Pages')!.attributes('aria-pressed')).toBe('false')
  expect(w.find('[role="tree"]').isVisible()).toBe(true)
  await click('Layers')
  expect(button('Layers')!.attributes('aria-pressed')).toBe('false')
  expect(w.find('[role="tree"]').exists()).toBe(false)
})

it('gives a Viewer no way to change the page (US-R113 AC-9, US-R114 AC-6)', async () => {
  role.value = 'viewer'
  await open()
  preview().vm.$emit('selectKey', 'hero')
  preview().vm.$emit('text', 'components.0.headline', text(1))
  await flushPromises()
  expect(heading()).toBe('hero')
  expect(preview().props('canEdit')).toBe(false)
  const headline = w.get<HTMLInputElement>('[data-field-path="body.0.headline"] input').element
  expect(headline.value).toBe(band(0).name)
  expect(headline.matches(':disabled')).toBe(true)
  for (const name of ['Undo', 'Redo', 'Duplicate', 'Save', 'Add component']) expect(button(name)).toBeUndefined()
  expect(w.get('h1').text()).toBe(TITLE)
})
