// W3C trace context for Studio's calls to its own API.
//
// Every call to the API starts a trace here and sends it as a `traceparent`
// header, so the API's server span joins the browser's trace. Studio records no
// browser spans of its own: the header is the whole of it, and it needs no
// tracing library in the page.
//
// 🔴 ONLY SAME-ORIGIN URLS GET THE HEADER. A third party never learns our trace
// ids, and a cross-origin API would answer a new header with a CORS preflight
// it may not allow. Studio's API is same-origin (through /proxy, or the API
// served beside it), so this costs nothing there.
//
// The last trace id sent is kept, so an error report can name the trace of the
// call that came before it (Sentry's `trace_id` tag, see plugins/sentry.client.ts).

const ZERO = /^0+$/

function randomHex(bytes: number): string {
  for (;;) {
    const buf = crypto.getRandomValues(new Uint8Array(bytes))
    const hex = Array.from(buf, (b) => b.toString(16).padStart(2, '0')).join('')
    // All zeros is an invalid id in W3C trace context.
    if (!ZERO.test(hex)) return hex
  }
}

export interface Traceparent {
  traceId: string
  spanId: string
  header: string
}

/** A new sampled trace: version 00, a 16-byte trace id, an 8-byte parent id, flags 01. */
export function newTraceparent(): Traceparent {
  const traceId = randomHex(16)
  const spanId = randomHex(8)
  return { traceId, spanId, header: `00-${traceId}-${spanId}-01` }
}

/** Whether a URL, relative or absolute, is on the page's own origin. */
export function isSameOrigin(url: string, origin: string = globalThis.location?.origin ?? ''): boolean {
  if (!origin) return false
  try {
    return new URL(url, origin).origin === origin
  } catch {
    return false
  }
}

let lastTraceId: string | undefined

/** The trace id of the last call that carried one. */
export function currentTraceId(): string | undefined {
  return lastTraceId
}

/**
 * The trace header for a call to `url`: `{ traceparent }` when the URL is
 * same-origin, otherwise nothing.
 */
export function traceHeaders(url: string, origin?: string): Record<string, string> {
  if (!isSameOrigin(url, origin)) return {}
  const tp = newTraceparent()
  lastTraceId = tp.traceId
  return { traceparent: tp.header }
}
