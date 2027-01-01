// One selection (US-R112) and one language (US-R120) on the page, in Layers and
// in the panel, with the page itself played by a stand-in for the preview.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, Suspense } from 'vue'
import { model, pageDocument, TITLE } from '~/test/componentPage'
import { plugins, readLanguages, resetNuxt, route, stubNuxt, stubShell } from '~/test/nuxt'
import type { Problem } from '~/utils/components'
import { album, band, person, richText, text } from '../../../test/fake'

stubNuxt()
const role = ref('editor')
const history = vi.fn(async () => [] as unknown[])
const comments = vi.fn(async () => [] as unknown[])
let problems: Problem[] = []
const saveDraft = vi.fn()
const previewEnvelope = vi.fn(async (): Promise<Record<string, unknown>> => ({}))
const publish = vi.fn()
vi.stubGlobal('useWorkspace', () => ({ role, me: ref({ person: { id: 'u1' } }), org: ref({ id: 'o1' }), project: ref({ id: 'p1' }), projectOpen: ref(true) }))
vi.stubGlobal('useAuth', () => ({ enabled: ref(true) }))
vi.stubGlobal('useInstallation', () => ({ info: ref({ defaultLocale: 'da' }) }))
vi.stubGlobal('useChoices', (await import('~/composables/useChoices')).useChoices)
vi.stubGlobal('useResonans', () => ({
  timeZone: async () => '', languages: async () => ({ ...readLanguages(), defaultLocale: 'da' }),
  bodyProblems: async () => [],
  request: vi.fn(),
  schema: async () => ({ docTypes: [{ type: 'page', fields: model.fields }], blocks: model.components }),
  previewAddresses: async () => null, homePage: async () => null,
  previewEnvelope,
  documentProblems: async () => problems,
  editor: { members: async () => [], comments, history, draft: async () => pageDocument(), saveDraft, publish, tree: async () => [] },
}))
vi.stubGlobal('useAsyncData', async (_key: unknown, load: () => Promise<unknown>) => ({ data: ref(await load()) }))
vi.stubGlobal('useDraftEditor', (await import('~/composables/useDraftEditor')).useDraftEditor)
vi.stubGlobal('useLeaveGuard', (await import('~/composables/useLeaveGuard')).useLeaveGuard)
await stubShell()
const Editor = (await import('./[id].vue')).default
const EditorRail = (await import('~/components/editor/EditorRail.vue')).default
const CommentsPanel = (await import('~/components/editor/CommentsPanel.vue')).default
const HistoryPanel = (await import('~/components/editor/HistoryPanel.vue')).default
const EditorPublishMenu = (await import('~/components/editor/PublishMenu.vue')).default
const none = defineComponent({ render: () => null })
const Preview = defineComponent({
  name: 'VisualPreview',
  props: ['envelope', 'selected', 'selectedKey', 'canEdit', 'fullscreen', 'locale'],
  emits: ['select', 'selectKey', 'text', 'update:fullscreen'],
  render: () => null,
})

let w: VueWrapper
beforeEach(async () => {
  resetNuxt()
  role.value = 'editor'
  problems = []
  saveDraft.mockReset()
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
        EditorRail, VisualPreview: Preview, EditorPageTree: none, EditorStatusLamp: none, EditorPublishMenu, EditorConflictDialog: none,
        EditorInfoPanel: none, EditorCommentsPanel: CommentsPanel, EditorHistoryPanel: HistoryPanel, EditorJsonPanel: none, MediaLibraryHost: none, OrganisationContacts: none,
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
  expect(w.get('.cp nav [aria-current]').text()).toBe('hero')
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

describe('what the page gets while somebody types on it (US-R371 AC-8)', () => {
  const wait = async (ms: number) => {
    await vi.advanceTimersByTimeAsync(ms)
    await flushPromises()
  }
  afterEach(() => {
    vi.useRealTimers()
    previewEnvelope.mockReset().mockResolvedValue({})
  })

  it.each([['taken', 'components.0.headline'], ['refused', 'data.title']])('is nothing from before the text, and always something after it (%s)', async (_, path) => {
    vi.useFakeTimers()
    let answer: (e: Record<string, unknown>) => void = () => {}
    previewEnvelope.mockImplementation(() => new Promise((r) => (answer = r)))
    await open()
    await wait(300)
    const old = answer
    preview().vm.$emit('text', path, text(1))
    old({ from: 'before' })
    await wait(0)
    expect(preview().props('envelope')).toBeNull()
    await wait(300)
    answer({ from: 'after' })
    await wait(0)
    expect(preview().props('envelope')).toEqual({ from: 'after' })
  })
})

it('shows Pages or Layers, or neither (US-R110 AC-6)', async () => {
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

it('goes by the key when the path of a click is no longer that of the component', async () => {
  await open()
  preview().vm.$emit('select', 'components.0.headline', 'card1')
  await flushPromises()
  expect(heading()).toBe('card')
})

const title = () => w.get<HTMLInputElement>('[data-field-path="body.1.items.0.title"] input')
async function language(tag: string) {
  await w.get('.ed__bar select').setValue(tag)
  await flushPromises()
}

it('switches the panel and the page to a language together, and keeps what is not saved (US-R120 AC-2, AC-5, AC-6)', async () => {
  await open()
  preview().vm.$emit('selectKey', 'card1')
  await flushPromises()
  await title().setValue(text(1))
  await language('en')
  expect(preview().props('locale')).toBe('en')
  expect(title().element.value).toBe('') // no translation yet (AC-4)
  await title().setValue(text(2))
  // Text typed on the page goes to the language on screen too.
  preview().vm.$emit('text', 'components.0.headline', text(3))
  // A line typed on the page has no formatting, so rich text is left to the panel.
  preview().vm.$emit('text', 'components.2.text', text(4))
  await language('da')
  expect(title().element.value).toBe(text(1))

  saveDraft.mockImplementation(async (_id: string, input: { body: object }) => ({ ...pageDocument(), ...input }))
  await click('Save')
  const { body } = saveDraft.mock.calls[0]![1].body
  expect(body[1].items[0].title).toEqual({ da: text(1), en: text(2) })
  expect(body[0].headline).toBe(text(3)) // not translated: one value
  expect(body[2].text).toEqual(richText(text(1)))
})

it('opens a broken rule in the language it is about (US-R113 AC-4)', async () => {
  Element.prototype.scrollIntoView = vi.fn()
  problems = [{ path: 'body[1].items[0].title.en', field: 'title', rule: 'maxLength', message: 'title is longer than 5 characters' }]
  await open()
  await w.findAll('button').find((b) => b.text().includes('longer than 5'))!.trigger('click')
  await flushPromises()
  expect(preview().props('locale')).toBe('en')
  expect(heading()).toBe('card')
})

describe('Publish that is refused (US-R132)', () => {
  const refused = { statusCode: 422, data: { code: 'rule_broken', error: 'x', problems: [] as Problem[] } }
  const field = () => document.activeElement!.closest<HTMLElement>('[data-field-path]')?.dataset.fieldPath
  let answer: () => void
  beforeEach(async () => {
    Element.prototype.scrollIntoView = vi.fn() // jsdom has none
    role.value = 'publisher'
    problems = ['body[0].headline', 'body[1].items[0].title'].map((path) => ({ path, field: path.split('.').pop()!, rule: 'required', message: 'x' }))
    refused.data.problems = problems
    publish.mockReset().mockImplementation(() => new Promise((_, no) => { answer = () => no(refused) }))
    await open()
    await click('Publish')
  })

  it('puts the cursor in the first field', async () => {
    answer()
    await vi.waitFor(() => expect(field()).toBe('body.0.headline'))
  })

  it('leaves the cursor in the field that was chosen while it waited for the answer', async () => {
    await w.findAll('button').filter((b) => b.text().endsWith('is required')).at(-1)!.trigger('click')
    await vi.waitFor(() => expect(field()).toBe('body.1.items.0.title'))
    answer()
    await flushPromises()
    await new Promise((done) => setTimeout(done, 50))
    expect(field()).toBe('body.1.items.0.title')
  })
})

it('opens Info when the slug is refused (US-R123 AC-4)', async () => {
  const why = `That slug is used by ${album(1).title}`
  saveDraft.mockRejectedValue({ statusCode: 409, data: { code: 'slug_taken', error: why, title: album(1).title } })
  await open()
  w.getComponent(EditorRail).vm.$emit('update:slug', 'tour')
  await flushPromises()
  await click('Save')
  expect(rail()).toBe('Info')
  expect(w.getComponent(EditorRail).props('slugError')).toBe(why)
})

it('has Undo and Redo ready only when there is something to undo or redo (US-R122 AC-1, AC-2, AC-7)', async () => {
  await open()
  const ready = () => ['Undo', 'Redo'].map((name) => !(button(name)!.element as HTMLButtonElement).disabled)
  expect(ready()).toEqual([false, false])
  preview().vm.$emit('text', 'components.0.headline', text(1))
  await flushPromises()
  expect(ready()).toEqual([true, false])
  await click('Undo')
  expect(ready()).toEqual([false, true])
  await click('Redo')
  expect(ready()).toEqual([true, false])
})

it('takes back the typing in the field with the cursor with ⌘Z (US-R122 AC-9)', async () => {
  await open()
  preview().vm.$emit('selectKey', 'hero')
  await flushPromises()
  const input = w.get<HTMLInputElement>('[data-field-path="body.0.headline"] input')
  await input.setValue(text(1))
  w.getComponent(EditorRail).vm.$emit('update:title', album(1).title)
  await flushPromises()
  input.element.focus()
  expect(useEditorCommands().run('undo')).toBe(true)
  await flushPromises()
  expect(input.element.value).toBe(band(0).name)
  expect(w.get('h1').text()).toBe(album(1).title)
})

describe('opened for a comment, from Activity (US-R128 AC-3, US-R344)', () => {
  const said = (id: string, componentKey: string) => ({
    id, documentId: 'd1', componentKey, text: text(3), author: 'u2', authorName: person(1).name, mentions: [], mentionNames: {}, createdAt: new Date().toISOString(),
  })
  beforeEach(() => {
    Element.prototype.scrollIntoView = vi.fn() // jsdom has none
    comments.mockResolvedValue([said('c1', 'card1'), said('c2', '')])
  })

  it('has Comments open, the component selected and the comment in focus', async () => {
    route.query = { comment: 'c1', on: 'card1' }
    await open()
    expect(rail()).toBe('Comments')
    expect(preview().props('selectedKey')).toBe('card1')
    expect(document.activeElement!.getAttribute('data-comment')).toBe('c1')
    // The address is the page's own again.
    expect(route.query).toEqual({})
  })

  it('works on the page that is open already, again and again', async () => {
    await open()
    preview().vm.$emit('selectKey', 'hero')
    await flushPromises()
    for (const _ of [1, 2]) {
      route.query = { comment: 'c2' }
      await flushPromises()
      expect(rail()).toBe('Comments')
      expect(preview().props('selectedKey') || '').toBe('')
      expect(document.activeElement!.getAttribute('data-comment')).toBe('c2')
      ;(document.activeElement as HTMLElement).blur()
    }
  })

  it('selects the page when the component is gone', async () => {
    route.query = { comment: 'c1', on: 'deleted' }
    await open()
    expect(rail()).toBe('Comments')
    expect(preview().props('selectedKey') || '').toBe('')
  })
})

describe('opened as it was after a change, from Activity (US-R343 AC-1)', () => {
  it('has History open at that version, and the address is the page\'s own again', async () => {
    Element.prototype.scrollIntoView = vi.fn() // jsdom has none
    const at = (h: number) => new Date(Date.UTC(2026, 11, 1, h)).toISOString()
    history.mockResolvedValue([3, 2, 1].map((version) => ({ version, action: 'saved', title: '', editor: 'u2', createdAt: at(version) })))
    route.query = { history: at(2) }
    await open()
    expect(rail()).toBe('History')
    expect(document.activeElement!.getAttribute('data-version')).toBe('2')
    expect(route.query).toEqual({})
  })
})
