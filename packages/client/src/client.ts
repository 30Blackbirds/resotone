import type { Page } from './types.ts'

/** The settings of the site. They are checked when they are used, so a site can be built without them. */
export interface ClientOptions {
  /** Where the installation is, such as `https://cms.example.com`. */
  url: string | undefined
  /** An API key with access **Published**. */
  key: string | undefined
  /** An API key with access **Drafts and published**. Only `draft` uses it. */
  previewKey?: string | undefined
  /** Where Studio is. Only the preview page needs it. */
  studio?: string | undefined
  /** The language to ask for. Without one it is the default language of the project. */
  locale?: string | undefined
  /** How many milliseconds an answer may take. 10 seconds when left out. */
  timeout?: number | undefined
}

export interface ReadOptions {
  /** The language, in the place of the client's. */
  locale?: string | null | undefined
  /** Stops the request. The promise is then rejected with the signal's reason. */
  signal?: AbortSignal | undefined
}

export interface PageOptions extends ReadOptions {
  /** The content type: `page` when left out. */
  type?: string | undefined
}

export interface DraftOptions extends ReadOptions {
  type: string
  slug: string | readonly string[]
  /** The `{token}` of the preview address, which Studio fills in. */
  token: string | null | undefined
}

export interface Client {
  /**
   * The published page with this slug, or null. Its parts can also be a list: `['releases', 'midnat-havn']`.
   * A page that has moved is found at its old slug, and its `slug` is the new one.
   */
  page<Data = Record<string, unknown>>(slug: string | readonly string[], options?: PageOptions): Promise<Page<Data> | null>
  /** The draft that Studio asks for, or null without a token that opens it. */
  draft<Data = Record<string, unknown>>(options: DraftOptions): Promise<Page<Data> | null>
  /** The published global settings or navigation with this name, or null. */
  single<Data = Record<string, unknown>>(name: string, options?: ReadOptions): Promise<Page<Data> | null>
  /** The headers of a preview page: only Studio may show it in a frame, and nobody keeps a copy. */
  previewHeaders(): Record<string, string>
  /** What `start` of `@resotone/client/bridge` needs. It holds no secret. */
  bridge(): { src: string; studioOrigin: string }
}

/** Resotone refused the request, failed or did not answer. The text never holds a key or a token. */
export class ResotoneError extends Error {
  override name = 'ResotoneError'
  /** The HTTP status, or undefined when there was no answer. */
  readonly status: number | undefined

  constructor(message: string, status?: number) {
    super(`Resotone ${message}`)
    this.status = status
  }
}

// Letters, digits, "_" and "-" are all that a part of an address can have.
const PART = /^[\p{L}\p{M}\p{Nd}_-]+$/u

/** The parts of an address as one path, or null when no page can have it. */
function pathOf(type: string, slug: string | readonly string[] = ''): string | null {
  const parts = [slug].flat().join('/').split('/').filter(Boolean)
  return parts.length > 0 && [type, ...parts].every((part) => PART.test(part)) ? [type, ...parts].join('/') : null
}

/** A setting as a web address. The errors do not repeat it: it can hold a password. */
function address(name: string, value: string | undefined): URL {
  if (!value) throw new Error(`Resotone: ${name} is not set`)
  const url = URL.parse(value)
  if (!url || !/^https?:$/.test(url.protocol) || url.username || url.password || url.search || url.hash) {
    throw new Error(`Resotone: ${name} must be an address like https://cms.example.com`)
  }
  return url
}

/** A setting as a key. fetch would repeat one it cannot send in its error. */
function keyOf(name: string, value: string | undefined): string {
  if (!value) throw new Error(`Resotone: ${name} is not set`)
  if (!/^[\x21-\x7e]+$/.test(value)) throw new Error(`Resotone: ${name} has a space or another character that no key has`)
  return value
}

/** The refusal of a token, and not of the site's key. */
const isTokenRefusal = (body: unknown) => (body as { code?: unknown } | undefined)?.code === 'invalid_preview_token'

export function createClient(options: ClientOptions): Client {
  const { timeout = 10_000 } = options

  const installation = () => {
    const { origin, pathname } = address('url', options.url)
    return origin + pathname.split('/').filter(Boolean).map((part) => `/${part}`).join('')
  }
  const studioOrigin = () => {
    const { origin, pathname } = address('studio', options.studio)
    if (pathname !== '/') throw new Error('Resotone: studio must be an address without a path')
    return origin
  }

  /** The page on this path, or with a token its draft, read with the setting `as`. null when there is none. */
  async function read<Data>(path: string | null, as: 'key' | 'previewKey', { locale, signal }: ReadOptions, token?: string): Promise<Page<Data> | null> {
    if (!path) return null
    const key = keyOf(as, options[as])
    const query = new URLSearchParams()
    const language = locale || options.locale
    if (language) query.set('locale', language)
    if (token) query.set('token', token)
    const url = `${installation()}/delivery/v1/${token ? 'preview/' : ''}${path}${query.size ? `?${query}` : ''}`
    const late = AbortSignal.timeout(timeout)

    let status: number | undefined
    let body: unknown
    try {
      const answer = await fetch(url, {
        headers: { Authorization: `Bearer ${key}` },
        signal: signal ? AbortSignal.any([signal, late]) : late,
      })
      status = answer.status
      body = await answer.json()
    } catch {
      signal?.throwIfAborted()
      if (late.aborted) throw new ResotoneError(`did not answer within ${timeout} ms`)
      if (status === undefined) throw new ResotoneError('could not be reached')
      if (status === 200) throw new ResotoneError('gave an answer that is not JSON. Is url the address of the installation?', status)
      // A refusal from something in between, such as a proxy, can have any body.
    }
    if (status === 200) return body as Page<Data>
    if (status === 404 || (token && isTokenRefusal(body))) return null
    throw new ResotoneError(`answered ${status} for ${path}${status === 401 || status === 403 ? `. Check ${as}` : ''}`, status)
  }

  return {
    page: async (slug, { type = 'page', ...rest } = {}) => read(pathOf(type, slug), 'key', rest),
    draft: async ({ type, slug, token, ...rest }) => (token ? read(pathOf(type, slug), 'previewKey', rest, token) : null),
    single: async (name, rest = {}) => read(pathOf('singleton', name), 'key', rest),
    previewHeaders: () => ({
      'Content-Security-Policy': `frame-ancestors ${studioOrigin()}`,
      'Cache-Control': 'no-store',
      'Referrer-Policy': 'no-referrer',
    }),
    bridge: () => ({ src: `${installation()}/bridge/v2/resotone-bridge.js`, studioOrigin: studioOrigin() }),
  }
}
