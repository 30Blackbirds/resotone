// Getting started on screen (US-R300 to US-R306): its three views, marking and
// choosing, where its buttons lead, and what it says when something fails.
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { plugins, readLanguages, resetNuxt, route, stubNuxt, track } from '~/test/nuxt'
import type { ExamplePage, GettingStarted } from '~/utils/gettingStarted'
import { band } from '../../../test/fake'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), info: vi.fn() }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
stubNuxt()
const NAME = band(0).name
const role = ref('admin')
const openHome = vi.fn()
vi.stubGlobal('useWorkspace', () => ({ project: ref({ id: 'p1', name: NAME }), role, openHome }))
const shell = { openSection: vi.fn(), closeOverlay: vi.fn(), requestWebhook: vi.fn() }
vi.stubGlobal('useShell', () => shell)
const info = ref<object | null>(null)
vi.stubGlobal('useInstallation', () => ({ info, load: async () => {} }))
const home: ExamplePage = { page: { id: 'd1', type: 'page', title: 'Home', slug: 'home' }, locale: 'da' }
let stored: GettingStarted
let docTypes: { type: string; singleton?: boolean }[]
const api = {
  gettingStarted: vi.fn(async () => structuredClone(stored)),
  updateGettingStarted: vi.fn(async () => ({})),
  dismissGettingStarted: vi.fn(async () => {}),
  languages: vi.fn(async () => readLanguages(['da', 'en'])),
  examplePage: vi.fn(async () => home),
  schema: vi.fn(async () => ({ docTypes, blocks: [{ name: 'hero' }] })),
}
vi.stubGlobal('useResonans', () => api)
// As Nuxt's: it asks at once, and refresh() asks again.
vi.stubGlobal('useAsyncData', (_: string, ask: () => Promise<unknown>) => {
  const data = ref<unknown>(null)
  const error = ref<unknown>(null)
  const refresh = async () => {
    try {
      data.value = await ask()
      error.value = null
    } catch (e) {
      error.value = e
    }
  }
  void refresh()
  return { data, error, refresh }
})
vi.stubGlobal('useGettingStarted', (await import('~/composables/useGettingStarted')).useGettingStarted)
const Start = (await import('./StartSection.vue')).default

const writeText = vi.fn(async (_: string) => {})
Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
const make = () => mount(Start, { global: { plugins: [plugins] }, attachTo: document.body })
type Screen = ReturnType<typeof make>
async function open() {
  const w = make()
  await flushPromises()
  return w
}
const press = async (w: Screen, name: string) => {
  const b = w.findAll('button').find((x) => (x.attributes('aria-label') ?? x.text()) === name)
  if (!b) throw new Error(`no button ${name}: ${w.findAll('button').map((x) => x.text()).join(', ')}`)
  await b.trigger('click')
  await flushPromises()
}
const has = (w: Screen, name: string) => w.findAll('button').some((x) => x.text() === name)
const view = (w: Screen, name: string) => w.findAll('[role="tab"]').find((x) => x.text() === name)!.trigger('click')
const box = (w: Screen, step: string) => w.get<HTMLInputElement>(`input[aria-label="Done: ${step}"]`)
const progress = (w: Screen) => w.get('.st__head [role="status"]').text()

enableAutoUnmount(afterEach)
beforeEach(() => {
  resetNuxt()
  vi.clearAllMocks()
  role.value = 'admin'
  stored = { done: ['components'], source: '', framework: '', dismissed: false }
  docTypes = [{ type: 'page' }, { type: 'site', singleton: true }]
  info.value = { publicUrl: 'https://cms.example.com/', defaultLocale: 'en', links: { documentation: 'https://example.com/docs', sourceCode: 'https://example.com/code' } }
})

describe('step by step (US-R300)', () => {
  it('names the project, counts what is done and lights the lamps', async () => {
    const w = await open()
    expect(w.get('h2').text()).toBe(`Connect a site to ${NAME}`)
    expect(progress(w)).toBe('2 of 8 done')
    expect(w.findAll('.st__steps > li')).toHaveLength(8)
    expect(w.findAll('.gt-stepper__dot').map((l) => l.text())).toEqual(['Done', 'Done', ...Array(6).fill('Not done')])
    expect(box(w, 'Create the project').element.disabled).toBe(true)
    expect(track).toHaveBeenCalledWith('getting_started.opened')
  })

  it('counts a tick, and takes it back when it could not be saved', async () => {
    const w = await open()
    await box(w, 'Write the first page').setValue(true)
    await flushPromises()
    expect(progress(w)).toBe('3 of 8 done')
    expect(track).toHaveBeenCalledWith('getting_started.step_toggled', { step: 'page', view: 'steps' })
    api.updateGettingStarted.mockRejectedValueOnce(new Error('down'))
    await box(w, 'Invite your team').setValue(true)
    await flushPromises()
    expect(progress(w)).toBe('3 of 8 done')
    expect(box(w, 'Invite your team').element.checked).toBe(false)
    expect(toast.error).toHaveBeenCalledWith('Could not save, try again')
  })

  it('lets a Viewer read, and not tick', async () => {
    role.value = 'viewer'
    const w = await open()
    expect(w.findAll<HTMLInputElement>('input[type="checkbox"]').every((i) => i.element.disabled)).toBe(true)
    await view(w, 'With an agent')
    expect(has(w, 'Done, mark steps 4 to 6')).toBe(false)
  })

  it('leads to where each step is done (US-R301)', async () => {
    const w = await open()
    await press(w, 'Open Components')
    expect(shell.openSection).toHaveBeenLastCalledWith('components')
    await press(w, 'Set the preview URL')
    expect(shell.openSection).toHaveBeenLastCalledWith('settings', { tab: 'preview' })
    await press(w, 'Invite people')
    expect(shell.openSection).toHaveBeenLastCalledWith('settings', { tab: 'members' })
    await press(w, 'Add a webhook')
    expect(shell.requestWebhook).toHaveBeenCalled()
    role.value = 'publisher'
    await flushPromises()
    await press(w, 'Open Webhooks')
    expect(shell.openSection).toHaveBeenLastCalledWith('settings', { tab: 'webhooks' })
    expect(shell.requestWebhook).toHaveBeenCalledTimes(1)
    await press(w, 'Open the editor')
    expect(openHome).toHaveBeenCalled()
    route.path = '/page/d1'
    await press(w, 'Open the editor')
    expect(shell.closeOverlay).toHaveBeenCalled()
  })

  it('copies exactly what it shows, with real addresses and no key (US-R301)', async () => {
    const w = await open()
    await press(w, 'Copy .env')
    const text = writeText.mock.calls[0]![0]
    expect(text).toBe(w.findAll('.st__code').find((c) => c.text().includes('.env'))!.get('pre').text())
    expect(text).toContain('RESOTONE_URL=https://cms.example.com\nRESOTONE_PROJECT=p1')
    expect(text).toContain('RESOTONE_TOKEN=rk_pub_…')
    expect(track).toHaveBeenCalledWith('getting_started.code_copied', { step: 'app' })
    expect(w.text()).toContain('Copied')
  })

  it('says so when the clipboard is refused', async () => {
    writeText.mockRejectedValueOnce(new Error('no'))
    const w = await open()
    await press(w, 'Copy .env')
    expect(w.text()).toContain('Could not copy, select the text')
    expect(track).not.toHaveBeenCalledWith('getting_started.code_copied', expect.anything())
  })

  it('uses the first content type and "home" when nothing is published', async () => {
    api.examplePage.mockResolvedValueOnce({ page: null, locale: 'da' })
    docTypes = [{ type: 'site', singleton: true }, { type: 'release' }]
    expect((await open()).text()).toContain("path === '/' ? '/home' : path, { type: 'release' }")
  })
})

describe('the kind of site and the framework (US-R302)', () => {
  it('change the steps and are kept', async () => {
    const w = await open()
    expect(w.text()).toContain('Create a Nuxt app')
    await press(w, 'Astro')
    await w.get('select').setValue('existing')
    await flushPromises()
    expect(w.text()).toContain('Connect your Astro site')
    expect(api.updateGettingStarted.mock.calls).toEqual([[{ framework: 'astro' }], [{ source: 'existing' }]])
    expect(track).toHaveBeenCalledWith('getting_started.framework_chosen', { framework: 'astro' })
    expect(track).toHaveBeenCalledWith('getting_started.source_chosen', { source: 'existing' })
    expect(w.findAll('.st__guide').map((a) => [a.text(), a.attributes('href')])).toEqual([
      ['Guide to @resotone/client', 'https://github.com/30blackbirds/resotone/blob/main/docs/client.md#astro'],
      ['Astro guide', 'https://docs.astro.build'],
    ])
    await press(w, 'Other')
    expect(w.find('.st__guide').exists()).toBe(false)
    expect(w.text()).toContain('curl "$RESOTONE_URL/delivery/v1/page/home?locale=da"')
  })
})

describe('with an agent (US-R303)', () => {
  it('has the prompt of this project, and marks the steps its button names', async () => {
    const w = await open()
    await view(w, 'With an agent')
    expect(w.get('.st__prompt pre').text()).toContain(`Project: ${NAME} (p1)`)
    expect(w.get('.st__prompt pre').text()).toContain('Content types: page. Components: hero')
    await press(w, 'Copy Prompt')
    expect(track).toHaveBeenCalledWith('getting_started.prompt_copied')
    await press(w, 'Done, mark steps 4 to 6')
    expect(api.updateGettingStarted).toHaveBeenCalledWith({ done: { app: true, content: true, preview: true } })
    expect(toast.success).toHaveBeenCalledWith('Marked as done')
    expect(progress(w)).toBe('5 of 8 done')
  })

  it('asks for a content type first when there is none', async () => {
    docTypes = [{ type: 'site', singleton: true }]
    const w = await open()
    await view(w, 'With an agent')
    expect(w.text()).toContain('Define a content type first')
    await press(w, 'Open Components')
    expect(shell.openSection).toHaveBeenCalledWith('components')
  })
})

it('gives an editor three steps and no choices (US-R304)', async () => {
  const w = await open()
  await view(w, 'For editors')
  expect(w.findAll('.st__steps > li')).toHaveLength(3)
  expect(progress(w)).toBe('0 of 3 done')
  expect(w.find('select').exists()).toBe(false)
  await press(w, 'Open Media')
  expect(shell.openSection).toHaveBeenCalledWith('media')
  await box(w, 'Add images').setValue(true)
  expect(track).toHaveBeenCalledWith('getting_started.step_toggled', { step: 'images', view: 'editors' })
})

describe('Dismiss (US-R306)', () => {
  it('closes it and says where it is', async () => {
    const w = await open()
    await press(w, 'Dismiss')
    expect(api.dismissGettingStarted).toHaveBeenCalledWith(true)
    expect(shell.closeOverlay).toHaveBeenCalled()
    expect(toast.info).toHaveBeenCalledWith('Getting started is in the Help menu')
  })

  it('keeps it open when that could not be saved', async () => {
    api.dismissGettingStarted.mockRejectedValueOnce(new Error('down'))
    await press(await open(), 'Dismiss')
    expect(shell.closeOverlay).not.toHaveBeenCalled()
    expect(toast.error).toHaveBeenCalledWith('Could not save, try again')
  })

  it('is undone by opening it again', async () => {
    stored.dismissed = true
    await open()
    expect(api.dismissGettingStarted).toHaveBeenCalledWith(false)
    expect(track).toHaveBeenCalledWith('getting_started.reopened')
  })
})

describe('while it is read', () => {
  it('shows its shape, then the steps', async () => {
    const w = make()
    expect(w.get('[aria-busy="true"]').text()).toContain('Loading…')
    await flushPromises()
    expect(w.find('[aria-busy="true"]').exists()).toBe(false)
  })

  it.each(['schema', 'gettingStarted'] as const)('says when %s could not be read, and tries again', async (call) => {
    api[call].mockRejectedValueOnce(new Error('down'))
    const w = await open()
    expect(w.get('[role="alert"]').text()).toContain('Could not read the project, try again')
    await press(w, 'Try again')
    expect(w.find('[role="alert"]').exists()).toBe(false)
    expect(w.findAll('.st__steps > li')).toHaveLength(8)
  })
})

it('links to the real addresses of the installation, and to nothing it does not have', async () => {
  const w = await open()
  expect(w.findAll('.st__tiles a').map((a) => a.attributes('href'))).toEqual(['https://example.com/docs', 'https://cms.example.com/docs/v1/', 'https://example.com/code'])
})
