// The site in the editor: "Edit text on the page" by what the site's bridge
// announced and who is looking (US-R114), the screen sizes (US-R121), and the
// address it is shown from: which one, none, or one with no answer (US-R312).
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { plugins, resetNuxt, route, stubNuxt, stubShell } from '~/test/nuxt'
import { ref } from 'vue'
import { text } from '../../test/fake'

const { track } = vi.hoisted(() => ({ track: vi.fn() }))
vi.mock('~/utils/telemetry', () => ({ track }))
stubNuxt()
let project = 'p1'
// The test DOM has no layout: a test says how much room there is.
let roomIs: (width: number) => void
vi.stubGlobal('ResizeObserver', class {
  constructor(tell: (e: { contentRect: { width: number } }[]) => void) {
    roomIs = (width) => tell([{ contentRect: { width } }])
  }
  observe() {}
  disconnect() {}
})
vi.stubGlobal('useAuth', () => ({}))
let role: string | null = 'admin'
vi.stubGlobal('useWorkspace', () => ({ projectOpen: ref(true), project: ref({ id: project }), role: ref(role) }))
const previewToken = vi.fn(async (_type: string, _slug: string) => ({ token: 'short lived' }))
vi.stubGlobal('useResonans', () => ({ previewToken }))
vi.stubGlobal('useNames', () => ({ names: { choice: (_: unknown, v: string) => v } }))
await stubShell()
const asked = vi.fn(async (_url: string, _init?: RequestInit): Promise<unknown> => ({}))
vi.stubGlobal('fetch', asked)
const VisualPreview = (await import('./VisualPreview.vue')).default

const SITE = 'https://site.example'
let w: VueWrapper
beforeEach(() => {
  resetNuxt()
  track.mockClear()
  project = 'p1'
  role = 'admin'
  localStorage.clear()
  asked.mockReset().mockResolvedValue({})
  previewToken.mockClear()
})
afterEach(() => {
  w.unmount()
  vi.useRealTimers()
})
const address = (name: string, origin: string) => ({ name, origin, url: `${origin}/{slug}?token={token}` })
const MAIN = address('Production', SITE)
const LOCAL = address('Local', 'http://localhost:4100')
interface Opened { canEdit?: boolean; site?: boolean; all?: (typeof MAIN)[]; tokensReady?: boolean; home?: boolean }
async function open({ canEdit = true, site = true, all = site ? [MAIN] : [], tokensReady = true, home = false }: Opened = {}) {
  w = mount(VisualPreview, {
    attachTo: document.body,
    props: {
      preview: { addresses: all, tokensReady }, home,
      type: 'page', slug: 'home', locale: 'da', envelope: null, selected: null, docFields: [], blockDefs: [], canEdit,
    } as never,
    global: { plugins: [plugins], stubs: { NuxtLink: true } },
  })
  await flushPromises()
}
/** The site's bridge says something. */
async function say(message: Record<string, unknown>, origin = SITE) {
  const source = w.get('iframe').element.contentWindow
  dispatchEvent(new MessageEvent('message', { origin, source, data: { source: 'resotone-bridge', v: 2, ...message } }))
  await flushPromises()
}
const ready = (...capabilities: string[]) => say({ type: 'ready', href: SITE, capabilities })
const box = () => w.get<HTMLInputElement>('input[type="checkbox"]').element
const HINT = 'This site does not support editing on the page'
const typed = { type: 'text', path: 'components.0.headline', value: text(0) }

describe('the address of the site', () => {
  it('has the short-lived token of this page in it and no key (US-R375 AC-3)', async () => {
    await open()
    expect(previewToken).toHaveBeenLastCalledWith('page', 'home')
    const src = new URL(w.get('iframe').attributes('src')!)
    expect(src.origin + src.pathname).toBe(`${SITE}/home`)
    expect([...src.searchParams]).toEqual([['token', 'short lived']])
    expect(src.href).not.toMatch(/rk_|key/i)
  })

  it.each([['the site', true], ['the generic preview', false]])('%s is named after the page, and says it is the draft (US-R136 AC-3)', async (_, site) => {
    await open({ site })
    expect(w.get('iframe').attributes('title')).toContain('/home, draft')
  })

  it.each([['the site', true, 'site.example/home'], ['no site', false, '/home']])('is over %s with "draft", and without the token (US-R136 AC-3)', async (_, site, address) => {
    await open({ site })
    expect(w.get('h3').text()).toBe(address)
    expect(w.get('.gt-card__titlebar').text()).toContain('draft')
    expect(w.text()).not.toMatch(/token|short lived/)
  })
})

describe('"Edit text on the page"', () => {
  it('is off until it is ticked; what is typed on the page counts only then (AC-1)', async () => {
    await open()
    await ready('select', 'inline')
    expect(w.text()).toContain('Edit text on the page')
    expect(box().checked).toBe(false)
    expect(box().disabled).toBe(false)
    expect(w.text()).not.toContain(HINT)
    await say(typed)
    expect(w.emitted('text')).toBeUndefined()

    const post = vi.spyOn(w.get('iframe').element.contentWindow!, 'postMessage')
    await w.get('input[type="checkbox"]').setValue(true)
    expect(post).toHaveBeenCalledWith(expect.objectContaining({ type: 'inline', enabled: true }), SITE)
    await say(typed)
    expect(w.emitted('text')).toEqual([[typed.path, typed.value]])
  })

  it.each([
    ['a bridge without it', async () => { await open(); await ready('select') }],
    ['no bridge', async () => { await open(); await w.get('iframe').trigger('load') }],
    ['no site', () => open({ site: false })],
  ])('is off for good, and says so, with %s (AC-4)', async (_what, begin) => {
    await begin()
    expect(box().disabled).toBe(true)
    expect(box().checked).toBe(false)
    expect(w.text()).toContain(HINT)
  })

  it('is off with the old bridge, and says that the site needs the newer one (US-R371 AC-3)', async () => {
    await open()
    await say({ v: 1, type: 'ready' })
    expect(w.text()).toContain('Connected')
    expect(box().disabled).toBe(true)
    expect(w.text()).toContain('The site needs the newer bridge for this')
    expect(w.text()).not.toContain(HINT)
    expect(track).toHaveBeenCalledWith('bridge.connected', { version: 1 })
  })

  it('cannot be switched on by a Viewer (AC-6)', async () => {
    await open({ canEdit: false })
    await ready('select', 'inline')
    expect(box().disabled).toBe(true)
    await say(typed)
    expect(w.emitted('text')).toBeUndefined()
  })
})

it('sends the page the key of the selected component, and none for the document (US-R112)', async () => {
  await open()
  await ready('select')
  const post = vi.spyOn(w.get('iframe').element.contentWindow!, 'postMessage')
  for (const selectedKey of ['hero', '']) await w.setProps({ selectedKey } as never)
  expect(post.mock.calls.map(([m]) => m)).toEqual([expect.objectContaining({ type: 'select', key: 'hero' }), expect.objectContaining({ type: 'select', key: null })])
})

describe('a click on the page', () => {
  const click = { type: 'select', path: 'components.0.headline', key: 'hero' }
  it('says which field it was in, so the field gets the cursor (US-R112)', async () => {
    await open()
    await ready('select', 'inline')
    await say(click)
    expect(w.emitted('select')).toEqual([[click.path, 'hero']])
    expect(w.emitted('selectKey')).toBeUndefined()
  })
  it('only selects the component while text is edited on the page, where the cursor is', async () => {
    await open()
    await ready('select', 'inline')
    await w.get('input[type="checkbox"]').setValue(true)
    await say(click)
    expect(w.emitted('selectKey')).toEqual([['hero']])
    expect(w.emitted('select')).toBeUndefined()
  })
})

describe('the search, opened with the cursor on the page (US-R103)', () => {
  const closed = async (meanwhile = () => {}) => {
    useShell().palette.value = false
    await flushPromises()
    meanwhile()
    await new Promise((done) => setTimeout(done))
  }
  const nothing = () => (document.activeElement as HTMLElement).blur()

  // As Firefox: the page did not get the focus, and the box has it or is gone.
  it.each([['is still there', () => {}], ['is gone', nothing]])('gives the cursor back to the page when it closes and its box %s', async (_, box) => {
    await open()
    await say({ type: 'palette' })
    expect(useShell().palette.value).toBe(true)
    w.get('button').element.focus() // for the box, which the palette has
    await closed(box)
    expect(document.activeElement).toBe(w.get('iframe').element)
  })

  it('takes the cursor from nothing else, and not when it was opened in Studio', async () => {
    await open()
    await say({ type: 'palette' })
    const other = w.get('button').element
    await closed(() => other.focus())
    expect(document.activeElement).toBe(other)

    useShell().openPalette()
    await flushPromises()
    nothing()
    await closed()
    expect(document.activeElement).toBe(document.body)
  })
})

describe('the screen size (US-R121)', () => {
  const size = (name: string) => w.get<HTMLButtonElement>(`button[aria-label="${name}"]`)
  const chosen = () => ['Desktop', 'Tablet', 'Mobile'].filter((n) => size(n).attributes('aria-pressed') === 'true')
  const site = () => w.get('iframe').element.style

  it('is Desktop until another is chosen, and the chosen one is marked (AC-1)', async () => {
    await open()
    expect(chosen()).toEqual(['Desktop'])
    expect(site().width).toBe('')
    await size('Tablet').trigger('click')
    expect(chosen()).toEqual(['Tablet'])
    expect(track).toHaveBeenCalledWith('editor.breakpoint_changed', { breakpoint: 'tablet' })
  })

  it.each([['Tablet', '768px'], ['Mobile', '390px']])('gives the site the width of %s to lay out in (AC-2)', async (name, width) => {
    await open()
    roomIs(1000)
    await size(name).trigger('click')
    expect(site().width).toBe(width)
    expect(site().transform).toBe('')
  })

  it('stays on another page of the project, and is not that of another project (AC-1, AC-5)', async () => {
    await open()
    await size('Mobile').trigger('click')
    w.unmount()
    await open()
    expect(chosen()).toEqual(['Mobile'])
    w.unmount()
    project = 'p2'
    await open()
    expect(chosen()).toEqual(['Desktop'])
  })

  it('can be chosen by a Viewer (AC-4)', async () => {
    await open({ canEdit: false })
    await size('Mobile').trigger('click')
    expect(site().width).toBe('390px')
  })

  it('draws the site smaller where there is less room, and keeps the width it lays out in (AC-5)', async () => {
    await open()
    await size('Tablet').trigger('click')
    roomIs(386) // the window's own lines take two
    await flushPromises()
    expect(site().width).toBe('768px')
    expect(site().transform).toBe('scale(0.5)')
    expect(site().height).toBe('200%')
    expect(w.get<HTMLElement>('.pv__window').element.style.width).toBe('384px')
  })
})

const picker = () => w.find<HTMLSelectElement>('select[name="preview-address"]')
const frame = () => new URL(w.get('iframe').attributes('src')!)

describe('the choice of address (US-R312)', () => {
  it('is not offered when there is only one (AC-3)', async () => {
    await open()
    expect(picker().exists()).toBe(false)
  })

  it('offers each by its name, the first being shown until another is picked (AC-1, US-R311 AC-7)', async () => {
    await open({ all: [MAIN, LOCAL] })
    expect(picker().attributes('aria-label')).toBe('Preview address')
    expect(picker().findAll('option').map((o) => o.text()).filter(Boolean)).toEqual(expect.arrayContaining(['Production', 'Local']))
    expect(picker().element.value).toBe('Production')
    expect(frame().origin).toBe(SITE)
  })

  it('shows the page from the picked one with a new token, and names it over the site without the token (AC-2)', async () => {
    await open({ all: [MAIN, LOCAL] })
    await ready('select')
    await picker().setValue('Local')
    await flushPromises()
    expect(previewToken).toHaveBeenCalledTimes(2)
    expect(frame().origin + frame().pathname).toBe('http://localhost:4100/home')
    expect(w.get('h3').text()).toBe('localhost:4100/home')
    expect(w.text()).not.toMatch(/token|short lived/)
    expect(track).toHaveBeenCalledWith('preview.address_picked', { addresses: 2 })
  })

  it('talks only to the picked one: what the old one says counts for nothing', async () => {
    await open({ all: [MAIN, LOCAL] })
    await ready('select')
    const old = w.get('iframe').element.contentWindow
    await picker().setValue('Local')
    await flushPromises()
    expect(w.text()).toContain('Waiting for preview…')
    const data = { source: 'resotone-bridge', v: 2, type: 'ready', capabilities: ['select'] }
    for (const [origin, source] of [[SITE, old], [SITE, w.get('iframe').element.contentWindow], [LOCAL.origin, old]] as const) dispatchEvent(new MessageEvent('message', { origin, source, data }))
    await flushPromises()
    expect(w.text()).toContain('Waiting for preview…')
    const post = vi.spyOn(w.get('iframe').element.contentWindow!, 'postMessage')
    await say({ type: 'ready', capabilities: ['select'] }, LOCAL.origin)
    expect(w.text()).toContain('Connected')
    expect(post.mock.calls.map(([, to]) => to)).toEqual([LOCAL.origin])
  })

  it('stays for the project in this browser, and is not that of another project (AC-1, AC-5)', async () => {
    await open({ all: [MAIN, LOCAL] })
    await picker().setValue('Local')
    w.unmount()
    await open({ all: [MAIN, LOCAL] })
    expect(picker().element.value).toBe('Local')
    w.unmount()
    project = 'p2'
    await open({ all: [MAIN, LOCAL] })
    expect(picker().element.value).toBe('Production')
  })

  it('is the first again when the picked one was removed', async () => {
    await open({ all: [MAIN, LOCAL] })
    await picker().setValue('Local')
    await flushPromises()
    await w.setProps({ preview: { addresses: [MAIN], tokensReady: true } } as never)
    await flushPromises()
    expect(frame().origin).toBe(SITE)
    expect(picker().exists()).toBe(false)
  })

  it('drops a token that comes after another address was picked', async () => {
    await open({ all: [MAIN, LOCAL] })
    let late: (v: { token: string }) => void = () => {}
    previewToken.mockImplementationOnce(() => new Promise((r) => (late = r)))
    await w.get('button[aria-label="Reload"]').trigger('click')
    await picker().setValue('Local')
    await flushPromises()
    late({ token: 'for the old one' })
    await flushPromises()
    expect(frame().origin).toBe(LOCAL.origin)
  })

  it.each([[true, '/'], [false, '/home']])('gives an address that asks for {path} the path of the page (front page: %s)', async (home, path) => {
    await open({ home, all: [{ ...MAIN, url: `${SITE}/api/preview?path={path}&token={token}` }] })
    expect(frame().searchParams.get('path')).toBe(path)
  })

  it('can be made by a Viewer, who sees the draft and no error (US-R367 AC-4)', async () => {
    role = 'viewer'
    await open({ canEdit: false, all: [MAIN, LOCAL] })
    await ready('select')
    expect(w.text()).toContain('Connected')
    expect(w.find('.pv__note').exists()).toBe(false)
    await picker().setValue('Local')
    await flushPromises()
    expect(frame().origin).toBe(LOCAL.origin)
  })
})

describe('no address (US-R311 AC-8, US-R367 AC-5)', () => {
  const link = () => w.findAll('button').find((b) => b.text() === 'Set a preview address')
  it.each(['admin', 'developer'])('is said, with the way to Project settings for a person who is %s', async (who) => {
    role = who
    await open({ site: false })
    expect(w.text()).toContain('No preview address is set. You are seeing the structure, not your real site.')
    await link()!.trigger('click')
    await flushPromises()
    expect(route.query).toMatchObject({ overlay: 'settings', tab: 'preview' })
  })
  it.each(['publisher', 'editor', 'viewer'])('is said, with who can set one, to a person who is %s', async (who) => {
    role = who
    await open({ site: false })
    expect(w.text()).toContain('An Admin or a Developer can set one.')
    expect(link()).toBeUndefined()
  })
  it.each(['admin', 'viewer'])('has the way to Getting started for a person who is %s', async (who) => {
    role = who
    await open({ site: false })
    await w.findAll('button').find((b) => b.text() === 'Getting started')!.trigger('click')
    await flushPromises()
    expect(route.query).toMatchObject({ overlay: 'start' })
  })
  it('is not what is said when the server cannot sign tokens, or when the addresses could not be read', async () => {
    await open({ tokensReady: false })
    expect(w.text()).toContain('Generic preview')
    expect(w.text()).not.toContain('No preview address is set')
    await w.setProps({ preview: null } as never)
    expect(w.text()).toContain('Generic preview')
    expect(w.text()).not.toContain('No preview address is set')
  })
})

describe('a site without a bridge (US-R370 AC-7)', () => {
  const NO_BRIDGE = 'The site has no bridge, click selection is off'
  async function wait(ms: number) {
    await vi.advanceTimersByTimeAsync(ms)
    await flushPromises()
  }
  async function drawn() {
    vi.useFakeTimers()
    await open()
    await w.get('iframe').trigger('load')
  }

  it('is said once it has had 10 seconds, and taken back when the bridge answers later', async () => {
    await drawn()
    await wait(9000)
    expect(w.text()).toContain('Waiting for preview…')
    await wait(1000)
    expect(w.text()).toContain(NO_BRIDGE)
    expect(w.text()).not.toContain('Waiting for preview…')
    expect(track.mock.calls).toEqual([['bridge.missing']])
    await ready('select')
    expect(w.text()).not.toContain(NO_BRIDGE)
    expect(w.text()).toContain('Connected')
    expect(track).toHaveBeenLastCalledWith('bridge.connected', { version: 2 })
  })

  it('is not said while the page is still loading', async () => {
    vi.useFakeTimers()
    await open()
    await wait(20_000)
    expect(w.text()).toContain('Waiting for preview…')
    await w.get('iframe').trigger('load')
    expect(w.text()).toContain(NO_BRIDGE)
  })

  it('is asked again after Reload', async () => {
    await drawn()
    await wait(10_000)
    await w.get('button[aria-label="Reload"]').trigger('click')
    await wait(0)
    expect(w.text()).toContain('Waiting for preview…')
  })

  it('is not said of a site that does not answer, nor of the generic preview', async () => {
    asked.mockRejectedValue(new TypeError('Failed to fetch'))
    await drawn()
    await wait(20_000)
    expect(w.text()).not.toContain(NO_BRIDGE)
    w.unmount()
    await open({ site: false })
    await wait(20_000)
    expect(w.text()).not.toContain(NO_BRIDGE)
  })
})

describe('a site that does not answer (US-R312 AC-4, US-R367 AC-6)', () => {
  const TITLE = 'The site did not answer at'
  const button = (name: string) => w.findAll('button').find((b) => b.text() === name)
  const wait = async (ms: number) => {
    await vi.advanceTimersByTimeAsync(ms)
    await flushPromises()
  }
  async function silent(all = [MAIN, LOCAL]) {
    vi.useFakeTimers()
    asked.mockRejectedValue(new TypeError('Failed to fetch'))
    await open({ all })
    await wait(10_000)
  }

  it('is said with the name of the address and what was tried, and the panel is left alone', async () => {
    await silent()
    expect(w.get('.pv__silent').text()).toContain(`${TITLE} Production`)
    expect(w.get('.pv__silent').text()).toContain(SITE)
    expect(w.get('.pv__silent').attributes('role')).toBe('status')
    expect(w.text()).toContain('No answer')
    expect(track).toHaveBeenCalledWith('preview.load_failed', { addresses: 2 })
  })

  it('is asked for nothing but its front page: no token, no path, no cookies', async () => {
    await silent()
    const [url, init] = asked.mock.calls[0]!
    expect(url).toBe(`${SITE}/`)
    expect(init).toMatchObject({ mode: 'no-cors', credentials: 'omit', referrerPolicy: 'no-referrer' })
    expect(init).not.toHaveProperty('headers')
  })

  it('is not said before 10 seconds, nor of a site that answers and has no bridge', async () => {
    vi.useFakeTimers()
    await open()
    await wait(9000)
    expect(asked).not.toHaveBeenCalled()
    await wait(60_000)
    expect(asked).toHaveBeenCalledTimes(1)
    expect(w.text()).not.toContain(TITLE)
  })

  it('goes away when the bridge speaks late', async () => {
    await silent()
    await ready('select')
    expect(w.text()).not.toContain(TITLE)
    expect(w.text()).toContain('Connected')
  })

  it('goes away when the site answers, and the page is loaded again', async () => {
    await silent()
    asked.mockResolvedValue({})
    await wait(5000)
    expect(w.text()).not.toContain(TITLE)
    expect(previewToken).toHaveBeenCalledTimes(2)
  })

  it('offers the other address, and none when there is only one', async () => {
    await silent()
    await button('Show Local')!.trigger('click')
    await wait(0)
    expect(frame().origin).toBe(LOCAL.origin)
    expect(w.text()).not.toContain(TITLE)
    w.unmount()
    localStorage.clear()
    await silent([MAIN])
    expect(w.text()).toContain(TITLE)
    expect(w.text()).not.toMatch(/Show /)
  })

  it('can be hidden for that address', async () => {
    await silent()
    await button('Hide this message')!.trigger('click')
    expect(w.text()).not.toContain(TITLE)
    await w.get('button[aria-label="Reload"]').trigger('click')
    await wait(20_000)
    expect(w.text()).not.toContain(TITLE)
    await picker().setValue('Local')
    await wait(10_000)
    expect(w.text()).toContain(`${TITLE} Local`)
  })
})
