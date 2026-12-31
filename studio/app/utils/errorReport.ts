// What Studio's error reports carry, and what they never carry.
//
// Every report names the trace it belongs to (the `trace_id` tag), so an error
// leads to its trace. Before a report leaves the page it is scrubbed: no
// cookie, no Authorization header, no query string or fragment, and no
// email-shaped text and no API key anywhere in it. Studio's own data (titles, documents) is not in a report to
// begin with; this is the net under that.

const EMAIL = /[\w.+-]+@[\w-]+(\.[\w-]+)+/g
/** An API key or a webhook secret of Resotone's own, whole or cut short. */
const API_KEY = /(rsk|rk_pub|rk_prv|rws)_[\w-]{8,}/g
const DROPPED_HEADERS = new Set(['authorization', 'cookie', 'set-cookie'])
const DROPPED_KEYS = /^(email|password|token|cookie|authorization)$|\.email$/i
// Keys whose value is an address: a query string or fragment may hold search
// text or a mailed token, so only the path is kept.
const URL_KEYS = new Set(['url', 'to', 'from'])

const withoutQuery = (url: string): string => url.split(/[?#]/)[0] ?? ''

/** The parts of a Sentry event this file reads and writes. */
export interface ReportEvent {
  tags?: Record<string, unknown>
  request?: {
    url?: string
    query_string?: unknown
    cookies?: unknown
    headers?: Record<string, string>
    data?: unknown
  }
}

/** A copy of value with email-shaped text and API keys masked and known personal keys dropped. */
export function scrub(value: unknown): unknown {
  if (typeof value === 'string') return value.replace(API_KEY, '[key]').replace(EMAIL, '[email]')
  if (Array.isArray(value)) return value.map(scrub)
  if (value && typeof value === 'object') {
    const out: Record<string, unknown> = {}
    for (const [k, v] of Object.entries(value)) {
      if (DROPPED_KEYS.test(k)) continue
      out[k] = URL_KEYS.has(k) && typeof v === 'string' ? scrub(withoutQuery(v)) : scrub(v)
    }
    return out
  }
  return value
}

/** The event to send: scrubbed, with the trace id as the `trace_id` tag. */
export function prepareReport<E extends ReportEvent>(event: E, traceId: string | undefined): E {
  const req = event.request
  if (req) {
    delete req.cookies
    delete req.query_string
    delete req.data
    if (req.headers) {
      for (const h of Object.keys(req.headers)) {
        if (DROPPED_HEADERS.has(h.toLowerCase())) delete req.headers[h]
      }
    }
  }
  const out = scrub(event) as E
  if (traceId) (out as ReportEvent).tags = { ...out.tags, trace_id: traceId }
  return out
}
