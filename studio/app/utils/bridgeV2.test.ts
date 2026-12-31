// The v2 bridge script (internal/bridge/resotone-bridge-v2.js) run in jsdom,
// as a site would load it inside Studio's preview iframe.
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { previewSnippets, type SiteContext } from './siteSnippets'

const SRC = readFileSync(join(__dirname, '..', '..', '..', 'internal', 'bridge', 'resotone-bridge-v2.js'), 'utf8')
const STUDIO = 'https://studio.example'

interface Bridge {
  init: (o: Record<string, unknown>) => { active: boolean; reason?: string; destroy: () => void }
  attrs: (o: Record<string, unknown>) => Record<string, string>
}

let posted: { msg: Record<string, unknown>; origin: string }[]
let parent: { postMessage: (m: Record<string, unknown>, o: string) => void }
let handle: { destroy: () => void } | null

function load(): Bridge {
  new Function('window', SRC)(window)
  return (window as unknown as { ResotoneBridge: Bridge }).ResotoneBridge
}

function fromStudio(data: Record<string, unknown>, origin = STUDIO, source: unknown = parent) {
  window.dispatchEvent(new MessageEvent('message', { data: { source: 'resotone-studio', v: 2, ...data }, origin, source: source as Window }))
}

beforeEach(() => {
  posted = []
  parent = { postMessage: (msg, origin) => posted.push({ msg, origin }) }
  Object.defineProperty(window, 'parent', { value: parent, configurable: true })
  window.requestAnimationFrame = (f: FrameRequestCallback) => { f(0); return 0 }
  document.body.innerHTML = `
    <section data-resotone-key="grid1" data-resotone-component="grid">
      <article data-resotone-key="card1" data-resotone-component="card">
        <h2 data-resotone-path="components.0.items.0.title" data-resotone-text>Concerts</h2>
        <a href="/x" id="link">more</a>
      </article>
    </section>
    <p id="outside">plain</p>`
  handle = null
})
afterEach(() => {
  handle?.destroy()
  Object.defineProperty(window, 'parent', { value: window, configurable: true })
})

describe('bridge v2', () => {
  it('stays off outside an iframe and without an exact origin', () => {
    const b = load()
    expect(b.init({ studioOrigin: 'https://studio.example/path' }).active).toBe(false)
    Object.defineProperty(window, 'parent', { value: window, configurable: true })
    expect(b.init({ studioOrigin: STUDIO }).reason).toBe('not inside an iframe')
  })

  it('says ready with its capabilities, only to the Studio origin', () => {
    handle = load().init({ studioOrigin: STUDIO })
    expect(posted[0]).toEqual({ origin: STUDIO, msg: expect.objectContaining({ type: 'ready', v: 2, capabilities: ['select', 'inline', 'ping', 'palette'] }) })
  })

  it('selects the innermost component and does not follow the link', () => {
    handle = load().init({ studioOrigin: STUDIO })
    const click = new MouseEvent('click', { bubbles: true, cancelable: true })
    document.getElementById('link')!.dispatchEvent(click)
    expect(click.defaultPrevented).toBe(true)
    expect(posted.at(-1)!.msg).toMatchObject({ type: 'select', key: 'card1', path: null })
    const label = document.querySelectorAll('[data-resotone-overlay] span')[1]!
    expect(label.textContent).toBe('card')

    const plain = new MouseEvent('click', { bubbles: true, cancelable: true })
    document.getElementById('outside')!.dispatchEvent(plain)
    expect(plain.defaultPrevented).toBe(false)
  })

  it.each([{ metaKey: true }, { ctrlKey: true }])('US-R103 AC-13: passes on Cmd+K and Ctrl+K, and no other key: %o', (held) => {
    handle = load().init({ studioOrigin: STUDIO })
    const key = (init: KeyboardEventInit) => {
      const e = new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init })
      document.querySelector('h2')!.dispatchEvent(e)
      return e.defaultPrevented
    }
    const n = posted.length
    for (const other of [{ key: 'k' }, { key: 's', ...held }, { key: 'k', shiftKey: true, ...held }]) expect(key(other)).toBe(false)
    expect(posted).toHaveLength(n)
    expect(key({ key: 'k', ...held })).toBe(true)
    expect(posted.at(-1)).toEqual({ origin: STUDIO, msg: { source: 'resotone-bridge', v: 2, type: 'palette' } })
    handle.destroy()
    expect(key({ key: 'k', ...held })).toBe(false)
  })

  it('answers pings and ignores messages from elsewhere', () => {
    handle = load().init({ studioOrigin: STUDIO })
    fromStudio({ type: 'ping', id: 7 })
    expect(posted.at(-1)!.msg).toMatchObject({ type: 'pong', id: 7 })
    const n = posted.length
    fromStudio({ type: 'ping', id: 8 }, 'https://evil.example')
    fromStudio({ type: 'ping', id: 9 }, STUDIO, window)
    fromStudio({ type: 'ping', id: 'x' })
    window.dispatchEvent(new MessageEvent('message', { data: { source: 'resotone-studio', v: 1, type: 'ping', id: 1 }, origin: STUDIO, source: parent as unknown as Window }))
    expect(posted.length).toBe(n)
  })

  it('edits text on the page as plain text, and only when Studio turns it on', () => {
    const onUpdate = vi.fn()
    handle = load().init({ studioOrigin: STUDIO, onUpdate })
    const h2 = document.querySelector('h2')!
    expect(h2.getAttribute('contenteditable')).toBeNull()
    fromStudio({ type: 'inline', enabled: true })
    expect(h2.getAttribute('contenteditable')).toBe('plaintext-only')

    h2.textContent = 'Concerts <b>2027</b>'
    h2.dispatchEvent(new Event('input', { bubbles: true }))
    expect(posted.at(-1)!.msg).toMatchObject({ type: 'text', path: 'components.0.items.0.title', value: 'Concerts <b>2027</b>' })
    expect(h2.querySelector('b')).toBeNull()

    // A click in the text places the caret: it still selects, but is not cancelled.
    const click = new MouseEvent('click', { bubbles: true, cancelable: true })
    h2.dispatchEvent(click)
    expect(click.defaultPrevented).toBe(false)
    expect(posted.at(-1)!.msg).toMatchObject({ type: 'select', key: 'card1', path: 'components.0.items.0.title' })

    // No re-render while the person types in it.
    h2.focus()
    fromStudio({ type: 'update', envelope: { a: 1 } })
    expect(onUpdate).not.toHaveBeenCalled()
    h2.blur()
    fromStudio({ type: 'update', envelope: { a: 1 } })
    expect(onUpdate).toHaveBeenCalledTimes(1)

    fromStudio({ type: 'inline', enabled: false })
    expect(h2.getAttribute('contenteditable')).toBeNull()
  })

  it('pastes plain text only', () => {
    handle = load().init({ studioOrigin: STUDIO })
    fromStudio({ type: 'inline', enabled: true })
    const h2 = document.querySelector('h2')!
    h2.textContent = ''
    const range = document.createRange()
    range.selectNodeContents(h2)
    window.getSelection()!.removeAllRanges()
    window.getSelection()!.addRange(range)
    const paste = new Event('paste', { bubbles: true, cancelable: true }) as ClipboardEvent
    Object.defineProperty(paste, 'clipboardData', { value: { getData: (t: string) => (t === 'text/plain' ? 'Hello' : '<b>Hello</b>') } })
    h2.dispatchEvent(paste)
    expect(paste.defaultPrevented).toBe(true)
    expect(h2.innerHTML).toBe('Hello')
    expect(posted.at(-1)!.msg).toMatchObject({ type: 'text', value: 'Hello' })
  })

  it('selects what Studio selects, and spells the attributes', () => {
    const b = load()
    handle = b.init({ studioOrigin: STUDIO })
    fromStudio({ type: 'select', key: 'grid1' })
    expect(document.querySelectorAll('[data-resotone-overlay] span')[1]!.textContent).toBe('grid')
    fromStudio({ type: 'select', key: 'bad key!' })
    expect((document.querySelectorAll('[data-resotone-overlay]')[1] as HTMLElement).style.display).toBe('none')
    expect(b.attrs({ key: 'k', component: 'hero', path: 'data.title', text: true })).toEqual({
      'data-resotone-key': 'k', 'data-resotone-component': 'hero', 'data-resotone-path': 'data.title', 'data-resotone-text': '',
    })
    expect(b.attrs({})).toEqual({})
  })
})

describe('the page Getting started shows for a site of its own (US-R301)', () => {
  const site: SiteContext = { url: 'https://cms.example', studio: STUDIO, projectId: 'p1', locale: 'en', type: 'page', slug: 'home' }

  it('draws a change made in Studio, as text and never as markup', () => {
    const html = previewSnippets('other', site).at(-1)!.code
    const script = /<script>\n([\s\S]*?)<\/script>/.exec(html)![1]!
    document.body.innerHTML = '<main></main>'
    const ResotoneBridge = load()
    const init = vi.fn((o: Record<string, unknown>) => (handle = ResotoneBridge.init(o)))
    new Function('ResotoneBridge', script)({ init })
    fromStudio({ type: 'update', envelope: { data: { title: '<b>Tour</b>' }, components: [{ _key: 'c1', _type: 'hero', heading: '<i>x</i>' }] } })
    expect(document.querySelector('main h1')!.textContent).toBe('<b>Tour</b>')
    expect(document.querySelector('main [data-resotone-key="c1"]')!.getAttribute('data-resotone-component')).toBe('hero')
    expect(document.querySelectorAll('main b, main i')).toHaveLength(0)
    expect(init).toHaveBeenCalledWith(expect.objectContaining({ studioOrigin: STUDIO }))
  })
})
