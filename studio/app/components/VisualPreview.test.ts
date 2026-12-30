// The site in the editor: "Edit text on the page" by what the site's bridge
// announced and who is looking (US-R114), and the screen sizes (US-R121).
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { plugins, resetNuxt, stubNuxt, stubShell } from '~/test/nuxt'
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
vi.stubGlobal('useWorkspace', () => ({ project: ref({ id: project }) }))
const previewToken = vi.fn(async (_type: string, _slug: string) => ({ token: 'short lived' }))
vi.stubGlobal('useResonans', () => ({ previewToken }))
vi.stubGlobal('useNames', () => ({ names: { choice: (_: unknown, v: string) => v } }))
await stubShell()
const VisualPreview = (await import('./VisualPreview.vue')).default

const SITE = 'https://site.example'
let w: VueWrapper
beforeEach(() => {
  resetNuxt()
  track.mockClear()
  project = 'p1'
})
afterEach(() => w.unmount())
async function open({ canEdit = true, site = true } = {}) {
  w = mount(VisualPreview, {
    attachTo: document.body,
    props: {
      settings: { previewUrl: site ? `${SITE}/{slug}?token={token}` : '', previewOrigin: site ? SITE : '', previewReady: site },
      type: 'page', slug: 'home', locale: 'da', envelope: null, selected: null, docFields: [], blockDefs: [], canEdit,
    } as never,
    global: { plugins: [plugins], stubs: { NuxtLink: true } },
  })
  await flushPromises()
}
/** The site's bridge says something. */
async function say(message: Record<string, unknown>) {
  const source = w.get('iframe').element.contentWindow
  dispatchEvent(new MessageEvent('message', { origin: SITE, source, data: { source: 'resotone-bridge', v: 2, ...message } }))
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

  it('stays on another page of the project, and is not that of another project (AC-3)', async () => {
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
