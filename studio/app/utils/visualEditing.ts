// Visual editing — the Studio side of the bridge protocol (v1). Pure functions,
// kept apart from the component so the protocol rules can be read in one place.
//
// Paths: the preview marks elements with the path of the value in the DELIVERY
// ENVELOPE ("data.seoTitle", "components.2.heading"), because that is the shape
// the frontend renders. The form addresses the document BODY ("seoTitle",
// "body.2.heading"). The only difference is the root segment: `data.*` fields
// sit at the body root, and `components` is the doc-type's blocks field.

import { cloneJson } from '~/utils/cloneJson'

export const BRIDGE_VERSION = 1
// v2 (internal/bridge/resotone-bridge-v2.js) adds selection by component key,
// text typed on the page, a ping and ⌘K. Studio speaks whichever the site loads:
// it answers each bridge in the version that bridge announced.
export const BRIDGE_V2 = 2
const KEY_RE = /^[A-Za-z0-9_-]{1,64}$/
const MAX_TEXT = 20000
export const FROM_STUDIO = 'resotone-studio'
export const FROM_BRIDGE = 'resotone-bridge'

// Same grammar as the bridge: dot-separated [A-Za-z0-9_-] segments, max 20.
const PATH_RE = /^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+){0,19}$/

export function isValidPath(p: unknown): p is string {
  return typeof p === 'string' && PATH_RE.test(p)
}

export function envelopeToBodyPath(path: string, blocksField: string | undefined): string | null {
  if (!isValidPath(path)) return null
  const [root, ...rest] = path.split('.')
  if (root === 'data' && rest.length) return rest.join('.')
  if (root === 'components' && blocksField) return [blocksField, ...rest].join('.')
  return null
}

export function bodyToEnvelopePath(path: string, blocksField: string | undefined): string | null {
  if (!isValidPath(path)) return null
  const [root, ...rest] = path.split('.')
  if (blocksField && root === blocksField) return ['components', ...rest].join('.')
  return `data.${path}`
}

// fillPreviewUrl expands the tenant's template. Every value is URL-encoded, so
// a slug cannot inject query parameters or path segments.
export function fillPreviewUrl(
  template: string,
  v: { type: string; slug: string; token: string; locale: string },
): string {
  return template
    .replaceAll('{type}', encodeURIComponent(v.type))
    .replaceAll('{slug}', encodeURIComponent(v.slug))
    .replaceAll('{token}', encodeURIComponent(v.token))
    .replaceAll('{locale}', encodeURIComponent(v.locale))
}

export type BridgeMessage =
  | { type: 'ready'; href: string; version: number; capabilities: string[] }
  | { type: 'select'; path: string | null; key: string | null }
  | { type: 'text'; path: string; value: string }
  /** ⌘K was pressed with the cursor in the preview (US-R103). */
  | { type: 'palette' }
  | { type: 'pong'; id: number }

// parseBridgeMessage accepts a message ONLY from the preview iframe's window AND
// the configured preview origin; anything else is ignored (returns null).
export function parseBridgeMessage(
  e: { origin: string; source: unknown; data: unknown },
  expectedOrigin: string,
  expectedSource: unknown,
): BridgeMessage | null {
  // The fallback preview runs in an opaque origin, which the browser reports as
  // the string "null"; it is accepted ONLY together with the exact frame window.
  if (!expectedOrigin || e.origin !== expectedOrigin) return null
  if (!expectedSource || e.source !== expectedSource) return null
  const d = e.data as Record<string, unknown> | null
  if (!d || typeof d !== 'object' || d.source !== FROM_BRIDGE) return null
  if ((d.v === BRIDGE_VERSION || d.v === BRIDGE_V2) && d.type === 'palette') return { type: 'palette' }
  if (d.v === BRIDGE_VERSION) {
    if (d.type === 'ready') return { type: 'ready', href: String(d.href ?? ''), version: 1, capabilities: ['select'] }
    if (d.type === 'select' && isValidPath(d.path)) return { type: 'select', path: d.path, key: null }
    return null
  }
  if (d.v !== BRIDGE_V2) return null
  switch (d.type) {
    case 'ready': {
      const caps = Array.isArray(d.capabilities) ? d.capabilities.filter((c): c is string => typeof c === 'string') : []
      return { type: 'ready', href: String(d.href ?? ''), version: 2, capabilities: caps }
    }
    case 'select': {
      const path = isValidPath(d.path) ? d.path : null
      const key = typeof d.key === 'string' && KEY_RE.test(d.key) ? d.key : null
      return path || key ? { type: 'select', path, key } : null
    }
    case 'text':
      return isValidPath(d.path) && typeof d.value === 'string' && d.value.length <= MAX_TEXT
        ? { type: 'text', path: d.path, value: d.value }
        : null
    case 'pong':
      return typeof d.id === 'number' ? { type: 'pong', id: d.id } : null
  }
  return null
}

/** The body path of the component with this _key, searched through nested
 *  components; null when the body has none (a site element Studio does not
 *  know is ignored, US-R112). */
export function pathOfKey(body: unknown, key: string, prefix = ''): string | null {
  if (Array.isArray(body)) {
    for (let i = 0; i < body.length; i++) {
      const p = pathOfKey(body[i], key, prefix ? `${prefix}.${i}` : String(i))
      if (p) return p
    }
  } else if (body && typeof body === 'object') {
    const o = body as Record<string, unknown>
    if (o._key === key && prefix) return prefix
    for (const [k, v] of Object.entries(o)) {
      if (v && typeof v === 'object') {
        const p = pathOfKey(v, key, prefix ? `${prefix}.${k}` : k)
        if (p) return p
      }
    }
  }
  return null
}

/** A copy of the body with the text typed on the page set at a body path.
 *  A translated value ({da, en}) gets the text in `locale` only. An emptied
 *  text stores no value, as in the form (SchemaField). Returns null
 *  when the path does not lead to a text: the page cannot create fields. */
export function setText(body: Record<string, unknown>, path: string, value: string, locale: string): Record<string, unknown> | null {
  if (!isValidPath(path)) return null
  const segs = path.split('.')
  const out = cloneJson(body)
  let node: unknown = out
  for (const s of segs.slice(0, -1)) {
    if (!node || typeof node !== 'object') return null
    node = (node as Record<string, unknown>)[s]
  }
  if (!node || typeof node !== 'object') return null
  const last = segs.at(-1)!
  const parent = node as Record<string, unknown>
  const cur = parent[last]
  const put = (o: Record<string, unknown>, key: string) => {
    if (value || Array.isArray(o)) o[key] = value
    else delete o[key]
  }
  if (typeof cur === 'string' || cur === undefined || cur === null) put(parent, last)
  else if (typeof cur === 'object' && !Array.isArray(cur)) {
    put(cur as Record<string, unknown>, locale)
    if (!Object.keys(cur).length) delete parent[last]
  } else return null
  return out
}
