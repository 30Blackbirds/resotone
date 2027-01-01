// The browser's part of a preview page. Nothing in it is secret. The bridge
// itself is loaded from the installation, so it always fits the Studio there.
import type { Page } from './types.ts'

export interface StartOptions<Data = Record<string, unknown>> {
  /** From `bridge()` of the client, as is `studioOrigin`. */
  src: string
  studioOrigin: string
  /** Gets the page, with every change that is made in Studio. */
  onUpdate: (page: Page<Data>) => void
}

/** What the script puts on the window (internal/bridge/resotone-bridge-v2.js). */
interface Script {
  init(options: { studioOrigin: string; onUpdate: (page: never) => void }): { active: boolean; reason?: string; destroy(): void }
}
const script = () => (window as Window & { ResotoneBridge?: Script }).ResotoneBridge

let loading: { src: string; done: Promise<void> } | undefined

/** Loads the script once, however often the preview is started. */
function load(src: string): Promise<void> {
  if (loading?.src === src) return loading.done
  const done = new Promise<void>((resolve, reject) => {
    const tag = document.createElement('script')
    tag.src = src
    tag.onload = () => {
      tag.remove()
      resolve()
    }
    tag.onerror = () => {
      tag.remove()
      loading = undefined // the next start tries again
      reject(new Error(`${src} could not be loaded`))
    }
    document.head.append(tag)
  })
  loading = { src, done }
  return done
}

let running: (() => void) | undefined

/**
 * Connects the page to the Studio it is shown in, and returns what disconnects
 * it. Call that when the page is left. Outside a frame it does nothing, and
 * starting again ends the one before.
 */
export function start<Data = Record<string, unknown>>({ src, studioOrigin, onUpdate }: StartOptions<Data>): () => void {
  if (typeof window === 'undefined' || window.parent === window) return () => {}
  running?.()
  let stopped = false
  let bridge: ReturnType<Script['init']> | undefined
  const stop = () => {
    stopped = true
    bridge?.destroy()
    bridge = undefined
  }
  running = stop
  load(src)
    .then(() => {
      if (stopped) return
      bridge = script()?.init({ studioOrigin, onUpdate })
      if (!bridge?.active) throw new Error(bridge?.reason ?? `${src} is not the bridge`)
    })
    .catch((error: Error) => console.error(`Resotone: the preview is not connected to Studio. ${error.message}`))
  return stop
}

/**
 * The attributes that tell Studio what an element shows. Spread them on the
 * element, in a preview only. This works on the server too.
 */
export function attrs(of: {
  /** The component's `_key`. */
  key?: string | undefined
  /** The component's `_type`. */
  component?: string | undefined
  /** Where the value is in the page, such as `data.title` or `components.2.heading`. */
  path?: string | undefined
  /** True when the element shows a plain text and nothing else, so it can be typed in. */
  text?: boolean | undefined
}): Record<string, string> {
  return {
    ...(of.key && { 'data-resotone-key': of.key }),
    ...(of.component && { 'data-resotone-component': of.component }),
    ...(of.path && { 'data-resotone-path': of.path }),
    ...(of.text && { 'data-resotone-text': '' }),
  }
}
