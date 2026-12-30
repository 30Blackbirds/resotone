// Global settings in its window over a page (US-R106, US-R155): the shortcuts
// act on the global on screen exactly as its buttons do, never on the page
// behind it.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { computed, defineComponent, h, ref } from 'vue'
import { plugins, resetNuxt, route, stubNuxt, stubShell } from '~/test/nuxt'
import type { EditorDocument } from '~/utils/editor/types'
import type { Global } from '~/utils/globals'
import { band, person, text } from '../../../test/fake'

const toast = vi.hoisted(() => Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn(), info: vi.fn(), dismiss: vi.fn() }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
const track = vi.hoisted(() => vi.fn())
vi.mock('~/utils/telemetry', () => ({ track }))
vi.mock('~/components/editor/HistoryPanel.vue', () => ({ __esModule: true, default: defineComponent({ render: () => null }) }))
// One text field is enough to change something.
vi.mock('~/components/editor/FieldForm.vue', () => ({
  __esModule: true,
  default: defineComponent({
    props: ['values'],
    emits: ['update'],
    setup: (props, { emit }) => () =>
      h('input', { name: 'tagline', value: props.values.tagline, onInput: (e: Event) => emit('update', 'tagline', (e.target as HTMLInputElement).value) }),
  }),
}))

stubNuxt()
const role = ref<string | null>('publisher')
vi.stubGlobal('useWorkspace', () => ({ role, project: ref({ id: 'p1' }), projectOpen: ref(true) }))
vi.stubGlobal('useAuth', () => ({ enabled: ref(true) }))
vi.stubGlobal('useInstallation', () => ({ info: ref({ defaultLocale: 'da' }) }))
vi.stubGlobal('useResonans', () => ({ editor: { members: async () => [{ id: 'u2', name: person(1).name }] }, schema: async () => ({ blocks: [{ name: 'column', fields: [{ name: 'heading', type: 'string', useAsTitle: true }] }] }), documentProblems: async () => [], timeZone: async () => '', locales: async () => [], bodyProblems: async () => [] }))
vi.stubGlobal('useDraftEditor', (await import('~/composables/useDraftEditor')).useDraftEditor)
vi.stubGlobal('useMediaOverlay', (await import('~/composables/useMediaOverlay')).useMediaOverlay)

let version = 1
const document_ = (body: Record<string, unknown>) =>
  ({ id: 'd-site', type: 'site', slug: 'site', title: 'site', status: 'changed', version, body }) as unknown as EditorDocument
const api = {
  draft: vi.fn(async () => document_({ tagline: text(0) })),
  saveDraft: vi.fn(async (_id: string, input: { body?: Record<string, unknown> }) => (version++, document_(input.body ?? {}))),
  publish: vi.fn(async () => ({ document: document_({ tagline: text(1) }), alreadyPublished: false })),
}
const component = (name: string, navigation = false) =>
  ({ component: { id: `c-${name}`, name, kind: 'global', fields: [{ name: 'tagline', type: 'string' }] }, document: document_({}), navigation }) as unknown as Global
let globals: Global[]
vi.stubGlobal('useGlobals', () => ({
  list: async () => [...globals],
  draftApi: () => api,
  history: async () => [],
  addNavigation: async (name: string) => void globals.push(component(name)),
}))

const { useEditorCommands, useShellKeys } = await stubShell()
const ShellOverlay = (await import('./ShellOverlay.vue')).default
// The window loads its section when it opens. Loaded here, the first test does
// not wait for it to compile.
await import('./GlobalSection.vue')

const page = { save: vi.fn(), publish: vi.fn(), undo: vi.fn(), redo: vi.fn() }
// Studio with a page in the editor and the window over it.
const Studio = defineComponent({
  setup() {
    useShellKeys(computed(() => true))
    useEditorCommands().register(page)
    return () => h(ShellOverlay)
  },
})
let w: VueWrapper
async function openGlobal() {
  route.query = { overlay: 'global' }
  w = mount(Studio, { global: { plugins: [plugins], stubs: { transition: true } }, attachTo: document.body })
  await vi.waitFor(() => expect(document.querySelector('[name="tagline"]')).not.toBeNull())
  await flushPromises()
}
const button = (name: string) => [...document.querySelectorAll('button')].find((b) => b.textContent?.trim() === name)
async function press(name: string) {
  button(name)!.click()
  await flushPromises()
}
async function type(value: string, name = 'tagline') {
  const el = document.querySelector<HTMLInputElement>(`[name="${name}"]`)!
  el.value = value
  el.dispatchEvent(new Event('input'))
  await flushPromises()
}
async function key(k: string, shiftKey = false) {
  const e = new KeyboardEvent('keydown', { key: k, ctrlKey: true, shiftKey, bubbles: true, cancelable: true })
  document.dispatchEvent(e)
  await flushPromises()
  return e
}
const save = () => key('s')
const publish = () => key('P', true)

beforeEach(() => {
  resetNuxt()
  document.body.innerHTML = ''
  vi.clearAllMocks()
  version = 1
  role.value = 'publisher'
  globals = [component('site')]
})
afterEach(() => {
  w.unmount()
  for (const f of Object.values(page)) expect(f).not.toHaveBeenCalled()
})

describe('the shortcuts with Global settings open', () => {
  it('saves the global, not the page behind it', async () => {
    await openGlobal()
    await type(text(2))
    expect((await save()).defaultPrevented).toBe(true)
    expect(api.saveDraft).toHaveBeenCalledWith('site', expect.objectContaining({ body: { tagline: text(2) } }))
  })

  it('publishes the global, not the page behind it', async () => {
    await openGlobal()
    await publish()
    expect(api.publish).toHaveBeenCalledOnce()
  })

  it('undoes and redoes a change of the global, with the keys and the buttons (US-R122)', async () => {
    await openGlobal()
    const value = () => document.querySelector<HTMLInputElement>('[name="tagline"]')!.value
    expect([button('Undo')!.disabled, button('Redo')!.disabled]).toEqual([true, true])
    await type(text(2))
    expect((await key('z')).defaultPrevented).toBe(true)
    expect(value()).toBe(text(0))
    await key('z', true)
    expect(value()).toBe(text(2))
    await press('Undo')
    expect(value()).toBe(text(0))
    await press('Redo')
    expect(value()).toBe(text(2))
  })

  it('leaves undo and redo of the page behind alone', async () => {
    await openGlobal()
    await key('z')
    await key('z', true)
  })

  it('does nothing where the button is disabled', async () => {
    await openGlobal()
    expect(button('Save')!.disabled).toBe(true)
    expect((await save()).defaultPrevented).toBe(true)
    expect(api.saveDraft).not.toHaveBeenCalled()
    // While a save is on its way neither button can be pressed.
    api.saveDraft.mockReturnValueOnce(new Promise(() => {}))
    await type(text(2))
    await save()
    await save()
    await publish()
    expect(api.saveDraft).toHaveBeenCalledOnce()
    expect(api.publish).not.toHaveBeenCalled()
  })

  it.each([
    ['editor', 1],
    ['viewer', 0],
  ])('follows the role: %s', async (as, saves) => {
    role.value = as
    await openGlobal()
    await type(text(2))
    await publish()
    // US-R106 AC-2: the key says why nothing happens.
    expect(toast.info).toHaveBeenCalledExactlyOnceWith('You cannot publish')
    await save()
    expect(api.publish).not.toHaveBeenCalled()
    expect(api.saveDraft).toHaveBeenCalledTimes(saves)
  })

  it('does nothing behind a dialog of the window', async () => {
    role.value = 'admin'
    await openGlobal()
    await type(text(2))
    await press('Add navigation')
    expect((await save()).defaultPrevented).toBe(true)
    await publish()
    expect(api.saveDraft).not.toHaveBeenCalled()
    expect(api.publish).not.toHaveBeenCalled()
  })
})

describe('adding a navigation with unsaved changes', () => {
  it('asks before the changes are left', async () => {
    role.value = 'admin'
    await openGlobal()
    await type(text(2))
    await press('Add navigation')
    await type(band(0).name.toLowerCase().replace(/[^a-z]+/g, '_'), 'name')
    await press('Add')
    expect(document.body.textContent).toContain('Leave without saving?')
    await press('Stay')
    expect(document.querySelector<HTMLInputElement>('[name="tagline"]')!.value).toBe(text(2))
  })
})

describe('two people in the same settings (US-R155 AC-8)', () => {
  const conflict = { statusCode: 409, data: { code: 'version_conflict', version: 7, editor: 'u2' } }
  async function meet() {
    await openGlobal()
    await type(text(2))
    api.saveDraft.mockRejectedValueOnce(conflict)
    api.draft.mockResolvedValueOnce(document_({ tagline: text(3) }))
    await save()
    expect(document.body.textContent).toContain(`${person(1).name} saved a newer version.`)
    expect(document.body.textContent).toContain('This changed while you edited it')
  }
  const tagline = () => document.querySelector<HTMLInputElement>('[name="tagline"]')!.value

  it('takes theirs with Reload', async () => {
    await meet()
    await press('Reload')
    expect(tagline()).toBe(text(3))
    expect(button('Save')!.disabled).toBe(true)
    expect(document.body.textContent).not.toContain('Someone else saved')
  })

  it('keeps mine on top of theirs, to be saved', async () => {
    await meet()
    await press('Keep mine')
    expect(tagline()).toBe(text(2))
    await save()
    expect(api.saveDraft).toHaveBeenLastCalledWith('site', expect.objectContaining({ body: { tagline: text(2) } }))
  })
})

describe('a renamed navigation (US-R154 AC-4)', () => {
  it('is a change to publish, under its old name until then', async () => {
    globals[0]!.component.liveName = 'header'
    globals[0]!.document.status = 'published'
    api.draft.mockResolvedValueOnce({ ...document_({}), status: 'published' })
    await openGlobal()
    expect(document.querySelector('[role="tab"]')!.textContent).toContain('Changed')
    expect(document.body.textContent).toContain('The site still finds this as "header".')
    // There are no changes to discard: the name is not part of the draft.
    expect(button('Discard changes')).toBeUndefined()
    api.publish.mockResolvedValueOnce({ document: { ...document_({}), status: 'published' }, alreadyPublished: false })
    await press('Publish')
    expect(track).toHaveBeenCalledWith('global.published', { component: 'site' })
    expect(document.body.textContent).not.toContain('The site still finds this')
    expect(document.querySelector('[role="tab"]')!.textContent).toContain('Published')
  })
})

describe('who adds a navigation (US-R153 AC-5)', () => {
  it.each([
    ['admin', true],
    ['developer', true],
    ['publisher', false],
    ['editor', false],
    ['viewer', false],
  ])('%s: %s', async (as, may) => {
    role.value = as
    await openGlobal()
    expect(!!button('Add navigation')).toBe(may)
  })

  it('takes a name with dashes, and says which signs a name may have (AC-8)', async () => {
    role.value = 'developer'
    await openGlobal()
    await press('Add navigation')
    await type('foot menu', 'name')
    await press('Add')
    expect(document.body.textContent).toContain('Start with a letter; then letters, digits, - and _ only.')
    await type('foot-menu', 'name')
    await press('Add')
    expect(globals.map((g) => g.component.name)).toContain('foot-menu')
  })
})

describe('components in a global (US-R115, US-R116)', () => {
  const columns = [band(1), band(2)].map((b, i) => ({ _type: 'column', _key: `c${i}`, heading: b.name }))
  const labelled = (name: string) => document.querySelector<HTMLButtonElement>(`button[aria-label="${name}"]`)
  async function openColumns() {
    globals[0]!.component.fields.push({ name: 'columns', type: 'blocks', allow: ['column'], maxItems: 3 })
    api.draft.mockResolvedValueOnce(document_({ tagline: text(0), columns }))
    await openGlobal()
    await press(`column · ${band(1).name}`)
  }

  it('are edited with the panel of a page: chosen, duplicated, deleted, undone and saved', async () => {
    await openColumns()
    expect(document.querySelector('h4')!.textContent).toBe('column')
    labelled('Duplicate')!.click()
    await flushPromises()
    expect(document.body.textContent).toContain('At most 3 components')
    labelled('Delete')!.click()
    await flushPromises()
    const [said, { action }] = toast.mock.lastCall!
    expect(said).toBe('Deleted column')
    action.onClick()
    await flushPromises()
    labelled('Delete')!.click()
    await flushPromises()
    await press(`column · ${band(2).name}`)
    labelled('Delete')!.click()
    await flushPromises()
    toast.mock.lastCall![1].action.onClick()
    await flushPromises()
    labelled('Move up')!.click()
    await flushPromises()
    await save()
    expect(api.saveDraft).toHaveBeenCalledWith('site', expect.objectContaining({ body: { tagline: text(0), columns: [columns[1], columns[0]] } }))
  })

  it('are only read by a Viewer', async () => {
    role.value = 'viewer'
    await openColumns()
    expect(document.querySelector('h4')!.textContent).toBe('column')
    for (const name of ['Move up', 'Duplicate', 'Delete']) expect(labelled(name)).toBeNull()
    expect(button('Add component')).toBeUndefined()
  })
})

describe('the tabs', () => {
  const tabs = () => [...document.querySelectorAll<HTMLElement>('[role="tab"]')]
  const tab = (name: string) => tabs().find((x) => x.textContent!.toLowerCase().includes(name))!
  const open = () => tabs().find((x) => x.getAttribute('aria-selected') === 'true')!
  const asked = () => document.body.textContent!.includes('Leave without saving?')
  async function click(name: string) {
    tab(name).click()
    await flushPromises()
  }
  const arrow = async (k: string) => {
    open().focus()
    open().dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true }))
    await flushPromises()
  }
  beforeEach(async () => {
    globals = [component('site'), component('footer')]
    await openGlobal()
  })

  it('open at once with nothing unsaved, and name the panel', async () => {
    await click('footer')
    expect(asked()).toBe(false)
    expect(route.query.tab).toBe('footer')
    expect(open()).toBe(tab('footer'))
    const panel = document.querySelector('[role="tabpanel"]')!
    expect(panel.getAttribute('aria-labelledby')).toBe(open().id)
    expect(open().getAttribute('aria-controls')).toBe(panel.id)
  })

  it('keep what is not saved when the open tab is clicked again', async () => {
    await type(text(2))
    await click('site')
    expect(asked()).toBe(false)
    expect(api.draft).toHaveBeenCalledOnce()
    expect(document.querySelector<HTMLInputElement>('[name="tagline"]')!.value).toBe(text(2))
  })

  it('open with the arrow keys', async () => {
    await arrow('ArrowDown')
    expect(open()).toBe(tab('footer'))
  })

  it.each([
    ['a click', () => click('footer')],
    ['an arrow key', () => arrow('ArrowDown')],
  ])('ask before unsaved changes are left, after %s', async (_how, go) => {
    await type(text(2))
    await go()
    expect(asked()).toBe(true)
    expect(open()).toBe(tab('site'))
    await press('Stay')
    expect(asked()).toBe(false)
    expect(open()).toBe(tab('site'))
    expect(document.querySelector<HTMLInputElement>('[name="tagline"]')!.value).toBe(text(2))
    // The answer was for that time only.
    await go()
    expect(asked()).toBe(true)
    await press('Leave')
    expect(asked()).toBe(false)
    expect(open()).toBe(tab('footer'))
    expect(document.querySelector<HTMLInputElement>('[name="tagline"]')!.value).toBe(text(0))
  })
})
