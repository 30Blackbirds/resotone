// The script a site includes (internal/bridge), run on a page: the outlines
// and what a click selects (US-R112 AC-1, AC-4, AC-8).
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

const script = readFileSync(join(__dirname, '../../../../internal/bridge/resotone-bridge-v2.js'), 'utf8')
const STUDIO = 'https://studio.example'
const post = vi.fn()
let bridge: { destroy: () => void }

beforeEach(() => {
  document.body.innerHTML = `
    <nav>Menu</nav>
    <section data-resotone-key="grid" data-resotone-component="grid">
      <article data-resotone-key="card1" data-resotone-component="card"><h3 data-resotone-path="components.0.items.0.title">Title</h3></article>
    </section>`
  // The page is in a frame: its parent is Studio.
  const site = new Proxy(window, {
    get: (win, name) => {
      if (name === 'parent') return { postMessage: post }
      const value = Reflect.get(win, name)
      return typeof value === 'function' ? value.bind(win) : value
    },
  }) as Window & typeof globalThis & { ResotoneBridge: { init: (o: object) => typeof bridge } }
  new Function('window', script)(site)
  bridge = site.ResotoneBridge.init({ studioOrigin: STUDIO })
  post.mockClear()
})
afterEach(() => bridge.destroy())

const at = (selector: string, type: string) => document.querySelector(selector)!.dispatchEvent(new MouseEvent(type, { bubbles: true, cancelable: true }))
/** The outlines on the page: how strong each is, and the name on it. */
const outlines = () =>
  [...document.querySelectorAll<HTMLElement>('[data-resotone-overlay]')]
    .filter((x) => x.style.display !== 'none')
    .map((x) => ({ faint: x.style.opacity === '.5' || x.style.opacity === '0.5', name: (x.firstElementChild as HTMLElement).style.display === 'none' ? '' : x.textContent }))

it('outlines a component faintly under the mouse, and firmly with its name when clicked', () => {
  at('h3', 'mousemove')
  expect(outlines()).toEqual([{ faint: true, name: '' }])
  at('h3', 'click')
  expect(outlines()).toEqual([{ faint: false, name: 'card' }])
})

it('selects the innermost component, with the field that was clicked', () => {
  at('h3', 'click')
  expect(post).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ type: 'select', key: 'card1', path: 'components.0.items.0.title' }), STUDIO)
})

it('says nothing about a part of the site that is no component', () => {
  at('nav', 'click')
  expect(post).not.toHaveBeenCalled()
  expect(outlines()).toEqual([])
})
