// The v2 bridge script (internal/bridge/resotone-bridge-v2.js) run in jsdom,
// as a site would load it inside Studio's preview iframe.
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { previewSnippets, type SiteContext } from './siteSnippets'
import { richText, text } from '../../test/fake'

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

  it('draws no frame for the mouse once it left the page', () => {
    handle = load().init({ studioOrigin: STUDIO })
    const [hover] = document.querySelectorAll<HTMLElement>('[data-resotone-overlay]')
    const h2 = document.querySelector('h2')!
    h2.dispatchEvent(new MouseEvent('mousemove', { bubbles: true }))
    h2.dispatchEvent(new MouseEvent('mouseout', { bubbles: true, relatedTarget: document.querySelector('a') }))
    expect(hover!.style.display).toBe('block')
    h2.dispatchEvent(new MouseEvent('mouseout', { bubbles: true }))
    expect(hover!.style.display).toBe('none')
    window.dispatchEvent(new Event('resize')) // the page is drawn or scrolled
    expect(hover!.style.display).toBe('none')
  })

  it('tells two components of one type apart by their keys (US-R370 AC-8)', () => {
    document.querySelector('section')!.insertAdjacentHTML('beforeend', '<article data-resotone-key="card2" data-resotone-component="card"><p>Tour</p></article>')
    handle = load().init({ studioOrigin: STUDIO })
    document.querySelector('p')!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    expect(posted.at(-1)!.msg).toMatchObject({ type: 'select', key: 'card2' })
    document.querySelector('h2')!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    expect(posted.at(-1)!.msg).toMatchObject({ type: 'select', key: 'card1' })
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
    handle = load().init({ studioOrigin: STUDIO })
    const h2 = document.querySelector('h2')!
    expect(h2.getAttribute('contenteditable')).toBeNull()
    fromStudio({ type: 'inline', enabled: true })
    expect(h2.getAttribute('contenteditable')).toBe('plaintext-only')

    h2.textContent = 'Concerts <b>2027</b>'
    h2.dispatchEvent(new Event('input', { bubbles: true }))
    expect(posted.at(-1)!.msg).toMatchObject({ type: 'text', path: 'components.0.items.0.title', value: 'Concerts <b>2027</b>' })
    expect(h2.querySelector('b')).toBeNull()

    h2.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))
    expect(posted.at(-1)!.msg).toMatchObject({ type: 'select', key: 'card1', path: 'components.0.items.0.title' })

    fromStudio({ type: 'inline', enabled: false })
    expect(h2.getAttribute('contenteditable')).toBeNull()
  })

  it.each(['a href="/x"', 'button', 'summary'])('US-R114: typing in a text inside <%s> does not do what a click on it does', (tag) => {
    const name = tag.split(' ')[0]!
    document.querySelector('article')!.insertAdjacentHTML('beforeend', `<${tag}><span data-resotone-path="components.0.items.0.label" data-resotone-text>${text(0)}</span></${name}>`)
    const words = document.querySelector<HTMLElement>('article span')!
    const around = words.parentElement!
    const site = vi.fn()
    around.addEventListener('click', site)
    words.tabIndex = 0 // jsdom gives no focus to contenteditable
    handle = load().init({ studioOrigin: STUDIO })
    fromStudio({ type: 'inline', enabled: true })
    const click = (on: HTMLElement, detail: number) => {
      const e = new MouseEvent('click', { bubbles: true, cancelable: true, detail })
      on.dispatchEvent(e)
      return e.defaultPrevented
    }

    words.focus()
    expect(click(words, 1)).toBe(true)
    expect(posted.at(-1)!.msg).toMatchObject({ type: 'select', key: 'card1', path: 'components.0.items.0.label' })

    // The click the browser makes of a space: it stays where the cursor is, so Studio is told nothing.
    const before = posted.length
    expect(click(around, 0)).toBe(true)
    expect(posted.length).toBe(before)
    expect(site).not.toHaveBeenCalled()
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

describe('a change made in Studio while somebody types on the page (US-R371 AC-8)', () => {
  const h2 = () => document.querySelector<HTMLElement>('h2')!
  const later = () => new Promise((r) => setTimeout(r, 5))
  const page = (title: unknown) => ({ components: [{ _key: 'grid1', items: [{ _key: 'card1', title }] }] })
  const onUpdate = vi.fn()
  /** Ready to type in, with the page as Studio has it. */
  async function typing() {
    onUpdate.mockReset()
    handle = load().init({ studioOrigin: STUDIO, onUpdate })
    fromStudio({ type: 'update', envelope: page(text(0)) })
    fromStudio({ type: 'inline', enabled: true })
    onUpdate.mockClear()
    h2().focus()
  }
  function type(words: string) {
    h2().textContent = words
    h2().dispatchEvent(new Event('input', { bubbles: true }))
  }

  it('waits until the text is left, and then only the newest is drawn', async () => {
    await typing()
    type(text(1))
    fromStudio({ type: 'update', envelope: page(text(1)) })
    fromStudio({ type: 'update', envelope: page(text(2)) })
    await later()
    expect(onUpdate).not.toHaveBeenCalled()
    expect(h2().textContent).toBe(text(1))
    h2().blur()
    await later()
    expect(onUpdate.mock.calls).toEqual([[page(text(2))]])
    fromStudio({ type: 'update', envelope: page(text(3)) })
    expect(onUpdate).toHaveBeenCalledTimes(2)
  })

  it('never draws an update from before the last letter', async () => {
    await typing()
    fromStudio({ type: 'update', envelope: page(text(2)) })
    type(text(1))
    h2().blur()
    await later()
    expect(onUpdate).not.toHaveBeenCalled()
    expect(h2().textContent).toBe(text(1))
    fromStudio({ type: 'update', envelope: page(text(1)) })
    expect(onUpdate).toHaveBeenCalledTimes(1)
  })

  it('takes the text back also from a site that sees no difference from what it drew last', async () => {
    await typing()
    type(text(1))
    fromStudio({ type: 'update', envelope: page(text(0)) })
    h2().blur()
    await later()
    expect(h2().textContent).toBe(text(0))
    // A field without a value is an empty text.
    fromStudio({ type: 'update', envelope: page(undefined) })
    expect(h2().textContent).toBe('')
  })

  it('writes a text back as text, never as markup', async () => {
    await typing()
    type(text(1))
    h2().blur()
    await later()
    fromStudio({ type: 'update', envelope: page('<b>x</b>') })
    expect(h2().children).toHaveLength(0)
    expect(h2().textContent).toBe('<b>x</b>')
  })

  it('waits for the click that left the text, so that it still hits what was clicked', async () => {
    await typing()
    const link = document.getElementById('link')!
    const mouse = (name: string, buttons: number) => link.dispatchEvent(new MouseEvent(name, { bubbles: true, cancelable: true, buttons }))
    fromStudio({ type: 'update', envelope: page(text(2)) })
    mouse('mousedown', 1)
    h2().blur()
    await later()
    expect(onUpdate).not.toHaveBeenCalled()
    mouse('mouseup', 0)
    mouse('click', 0)
    expect(posted.at(-1)!.msg).toMatchObject({ type: 'select', key: 'card1' })
    await later()
    expect(onUpdate).toHaveBeenCalledTimes(1)
  })

  it('waits while the cursor goes from one text to another', async () => {
    document.querySelector('article')!.insertAdjacentHTML('beforeend', '<p tabindex="0" data-resotone-path="components.0.items.0.lead" data-resotone-text></p>')
    await typing()
    fromStudio({ type: 'update', envelope: page(text(2)) })
    document.querySelector('p')!.focus()
    await later()
    expect(onUpdate).not.toHaveBeenCalled()
  })

  /** As Chromium does when Studio takes the focus out of the frame. */
  async function toStudio() {
    h2().blur()
    window.dispatchEvent(new Event('blur'))
    await later()
  }

  it('draws it when Studio has the focus, and gives the cursor back to the text when the page gets it', async () => {
    await typing()
    onUpdate.mockImplementation(() => h2().replaceWith(Object.assign(h2().cloneNode(), { textContent: text(2) })))
    fromStudio({ type: 'update', envelope: page(text(2)) })
    await toStudio()
    expect(onUpdate).toHaveBeenCalledTimes(1)
    window.dispatchEvent(new Event('focus'))
    expect(document.activeElement).toBe(h2())
    expect(window.getSelection()!.anchorOffset).toBeGreaterThan(0)
  })

  it('gives no cursor back to a text that was left before, nor when the page is clicked', async () => {
    await typing()
    h2().blur()
    await later()
    window.dispatchEvent(new Event('blur'))
    window.dispatchEvent(new Event('focus'))
    expect(document.activeElement).toBe(document.body)
    h2().focus()
    await toStudio()
    document.getElementById('link')!.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, buttons: 1 }))
    window.dispatchEvent(new Event('focus'))
    expect(document.activeElement).toBe(document.body)
  })

  it('draws it at once when the whole window is in the background', async () => {
    await typing()
    const focus = vi.spyOn(document, 'hasFocus').mockReturnValue(false)
    fromStudio({ type: 'update', envelope: page(text(2)) })
    expect(onUpdate).toHaveBeenCalledTimes(1)
    focus.mockRestore()
  })

  it('goes back to the draft for a text that is too long to send', async () => {
    await typing()
    const n = posted.length
    type('x'.repeat(20001))
    expect(posted).toHaveLength(n)
    h2().blur()
    await later()
    expect(h2().textContent).toBe(text(0))
  })

  it('leaves a rich text to the panel, whatever the site marks (AC-5)', async () => {
    onUpdate.mockReset()
    handle = load().init({ studioOrigin: STUDIO, onUpdate })
    fromStudio({ type: 'update', envelope: page(richText(text(0))) })
    fromStudio({ type: 'inline', enabled: true })
    expect(h2().hasAttribute('contenteditable')).toBe(false)
    const n = posted.length
    type(text(1))
    expect(posted).toHaveLength(n)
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
