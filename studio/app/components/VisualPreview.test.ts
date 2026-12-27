// "Edit text on the page" (US-R114): what the box above the site offers, by
// what the site's bridge announced and who is looking.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { plugins, stubNuxt, stubShell } from '~/test/nuxt'
import { text } from '../../test/fake'

stubNuxt()
vi.stubGlobal('useAuth', () => ({}))
vi.stubGlobal('useWorkspace', () => ({}))
vi.stubGlobal('useResonans', () => ({ previewToken: async () => ({ token: 'test' }) }))
await stubShell()
const VisualPreview = (await import('./VisualPreview.vue')).default

const SITE = 'https://site.example'
let w: VueWrapper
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
