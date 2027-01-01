// @vitest-environment jsdom
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import fake from '../../../internal/testfake/rockfaker.seed-42.json' with { type: 'json' }
import { attrs, start } from './bridge.ts'

const SCRIPT = readFileSync(join(import.meta.dirname, '../../../internal/bridge/resotone-bridge-v2.js'), 'utf8')
const STUDIO = 'https://studio.example.com'
// A new address for each test: the script of one address is loaded once.
let src: string
let n = 0
let posted: { type: string }[]
let studio: { postMessage: (message: { type: string }, origin: string) => void }
let said: ReturnType<typeof vi.spyOn>

const tags = () => Array.from(document.querySelectorAll('script'))
const overlays = () => document.querySelectorAll('[data-resotone-overlay]').length
const settled = () => new Promise((done) => setTimeout(done))

/** The installation answers, as it does for a site. */
async function loaded(script = SCRIPT) {
  new Function('window', script)(window)
  for (const tag of tags()) tag.dispatchEvent(new Event('load'))
  await settled()
}

function change(title: string) {
  const envelope = { slug: 'midnat-havn', data: { title } }
  window.dispatchEvent(new MessageEvent('message', { data: { source: 'resotone-studio', v: 2, type: 'update', envelope }, origin: STUDIO, source: studio as Window }))
}

const inside = (frame: boolean) => Object.defineProperty(window, 'parent', { value: frame ? studio : window, configurable: true })

beforeEach(() => {
  src = `https://cms.example.com/${++n}.js`
  posted = []
  studio = { postMessage: (message, origin) => origin === STUDIO && posted.push(message) }
  inside(true)
  said = vi.spyOn(console, 'error').mockImplementation(() => {})
})
afterEach(() => {
  delete (window as { ResotoneBridge?: unknown }).ResotoneBridge
  document.head.replaceChildren()
  vi.restoreAllMocks()
})

describe('start', () => {
  const title = fake.albums[0]!.title
  const options = (onUpdate = vi.fn()) => ({ src, studioOrigin: STUDIO, onUpdate })

  it('loads the script of the installation and hands on what changes in Studio', async () => {
    const o = options()
    const stop = start(o)
    expect(tags().map((t) => t.src)).toEqual([src])
    await loaded()
    expect(tags()).toHaveLength(0)
    expect(posted.map((m) => m.type)).toEqual(['ready'])
    change(title)
    expect(o.onUpdate).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ data: { title } }))
    stop()
  })

  it('does nothing outside a frame', () => {
    inside(false)
    start(options())()
    expect(tags()).toHaveLength(0)
  })

  it('leaves nothing behind when it is stopped, also twice', async () => {
    const o = options()
    const stop = start(o)
    await loaded()
    expect(overlays()).toBe(2)
    stop()
    stop()
    change(title)
    expect(overlays()).toBe(0)
    expect(o.onUpdate).not.toHaveBeenCalled()
  })

  it('does not begin when it is stopped before the script is there', async () => {
    start(options())()
    await loaded()
    expect(posted).toEqual([])
  })

  it('works again after navigation, and loads the script once', async () => {
    start(options())()
    const o = options()
    const stop = start(o)
    expect(tags()).toHaveLength(1)
    await loaded()
    stop()
    const next = options()
    const stopNext = start(next)
    expect(tags()).toHaveLength(0)
    await settled()
    change(title)
    expect(o.onUpdate).not.toHaveBeenCalled()
    expect(next.onUpdate).toHaveBeenCalledOnce()
    stopNext()
  })

  it('ends the one before when the page forgot to stop it', async () => {
    const [first, second] = [options(), options()]
    const stopFirst = start(first)
    await loaded()
    const stop = start(second)
    await settled()
    stopFirst()
    expect(overlays()).toBe(2)
    change(title)
    expect(first.onUpdate).not.toHaveBeenCalled()
    expect(second.onUpdate).toHaveBeenCalledOnce()
    stop()
  })

  it('says that the script could not be loaded, and tries again next time', async () => {
    start(options())
    tags()[0]!.dispatchEvent(new Event('error'))
    await settled()
    expect(said).toHaveBeenCalledExactlyOnceWith(expect.stringContaining(`${src} could not be loaded`))
    const stop = start(options())
    await loaded()
    expect(posted).toHaveLength(1)
    stop()
  })

  it('says why the bridge does not start', async () => {
    start({ ...options(), studioOrigin: `${STUDIO}/edit` })
    await loaded()
    expect(said).toHaveBeenCalledExactlyOnceWith(expect.stringContaining('studioOrigin must be an exact origin'))
    start({ ...options(), src: `${src}?other` })
    delete (window as { ResotoneBridge?: unknown }).ResotoneBridge
    await loaded('')
    expect(said).toHaveBeenLastCalledWith(expect.stringContaining('is not the bridge'))
  })
})

describe('attrs', () => {
  const everything = { key: 'hero1', component: 'hero', path: 'components.0.heading', text: true }

  it('are the attributes of the bridge', async () => {
    await loaded()
    const real = (window as unknown as { ResotoneBridge: { attrs: typeof attrs } }).ResotoneBridge.attrs
    for (const o of [everything, {}, { key: 'hero1' }, { path: 'data.title', text: false }, { key: '', component: undefined }]) expect(attrs(o)).toEqual(real(o))
    // And all of them: attrs() of the bridge could leave one out.
    const names = [...SCRIPT.matchAll(/^ {2}var \w+ = '(data-resotone-\w+)'$/gm)].map((m) => m[1])
    expect(Object.keys(attrs(everything)).sort()).toEqual(names.sort())
  })
})
