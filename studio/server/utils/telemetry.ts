// OpenTelemetry for the editor's server (Nitro): one server span per request to
// its own routes (/proxy and /auth), one client span per call to the Resotone
// API, and the W3C trace context carried across both, so a call from the page
// through /proxy to the API is one trace.
//
// Configured only by the standard OTEL_* variables. Export is on when
// OTEL_EXPORTER_OTLP_ENDPOINT (or a per-signal endpoint) is set, off when not,
// and OTEL_SDK_DISABLED=true turns it off either way. service.name defaults to
// `resotone-studio`; OTEL_SERVICE_NAME and OTEL_RESOURCE_ATTRIBUTES win.
//
// 🔴 THE TRACE CONTEXT IS CARRIED EVEN WITH EXPORT OFF. The propagator is set
// either way, so the page's traceparent reaches the API through /proxy and the
// API's span still joins the page's trace when only the API exports.
//
// No personal data: span names and attributes are the method, a route template
// (never a path with a token in it), the API's host and the status code. No
// URL, no query string, no header.
import {
  context,
  metrics,
  propagation,
  SpanKind,
  SpanStatusCode,
  trace,
  type Attributes,
  type Context,
  type Span,
} from '@opentelemetry/api'
import { W3CTraceContextPropagator } from '@opentelemetry/core'

export const SERVICE_NAME = 'resotone-studio'
const SCOPE = 'resotone-studio'

const tracer = () => trace.getTracer(SCOPE)
const meter = () => metrics.getMeter(SCOPE)

/** Whether the standard variables ask for export. */
export function exportEnabled(env: NodeJS.ProcessEnv = process.env): boolean {
  if (env.OTEL_SDK_DISABLED?.trim().toLowerCase() === 'true') return false
  return ['', '_TRACES', '_METRICS', '_LOGS'].some((s) => !!env[`OTEL_EXPORTER_OTLP${s}_ENDPOINT`])
}

/** Sets the W3C trace-context propagator, whether or not anything exports. */
export function usePropagator(): void {
  propagation.setGlobalPropagator(new W3CTraceContextPropagator())
}

// The editor server's own routes, as templates. A path that matches none gets
// no span: the page's static files are not worth one each.
const ROUTES: [RegExp, string][] = [
  [/^\/proxy\//, '/proxy/{path}'],
  [/^\/auth\/invitation\/[^/]+\/decline$/, '/auth/invitation/{token}/decline'],
  [/^\/auth\/invitation\/[^/]+$/, '/auth/invitation/{token}'],
  [/^\/auth\/account\/[^/]+$/, '/auth/account/{action}'],
  [/^\/auth\/(login|callback|logout|me|theme)$/, '/auth/$1'],
]

/** The route template for a request path, or undefined for one without a span. */
export function routeOf(path: string): string | undefined {
  const bare = path.split(/[?#]/)[0] ?? ''
  for (const [re, template] of ROUTES) {
    const m = re.exec(bare)
    if (m) return template.replace('$1', m[1] ?? '')
  }
  return undefined
}

/** A request in flight: its span, the context its calls run in, and when it started. */
export interface ServerRequest {
  span: Span
  ctx: Context
  route: string
  method: string
  started: number
  ended?: boolean
}

/**
 * Starts the server span for a request to one of the editor's routes, as a
 * child of the caller's traceparent when it sent one.
 */
export function startServerRequest(
  method: string,
  path: string,
  headers: Record<string, string | undefined>,
): ServerRequest | undefined {
  const route = routeOf(path)
  if (!route) return undefined
  const parent = propagation.extract(context.active(), headers)
  const span = tracer().startSpan(
    `${method} ${route}`,
    { kind: SpanKind.SERVER, attributes: { 'http.request.method': method, 'http.route': route } },
    parent,
  )
  return { span, ctx: trace.setSpan(parent, span), route, method, started: performance.now() }
}

/** Ends a request's server span once, with its status, and records its duration. */
export function endServerRequest(req: ServerRequest | undefined, status: number): void {
  if (!req || req.ended) return
  req.ended = true
  req.span.setAttribute('http.response.status_code', status)
  if (status >= 500) req.span.setStatus({ code: SpanStatusCode.ERROR })
  req.span.end()
  record('http.server.request.duration', req.started, {
    'http.request.method': req.method,
    'http.route': req.route,
    'http.response.status_code': status,
  })
}

/**
 * fetch for calls to the Resotone API, inside the request `parent` (the
 * request's context, or the active one): a client span, and its traceparent
 * on the call.
 */
export async function apiFetch(
  url: string | URL,
  init: RequestInit & { headers?: Record<string, string> } = {},
  parent: Context = context.active(),
): Promise<Response> {
  const method = (init.method ?? 'GET').toUpperCase()
  const target = new URL(url)
  const attributes: Attributes = {
    'http.request.method': method,
    'server.address': target.hostname,
    'server.port': Number(target.port) || (target.protocol === 'https:' ? 443 : 80),
  }
  const span = tracer().startSpan(method, { kind: SpanKind.CLIENT, attributes }, parent)
  const headers: Record<string, string> = { ...init.headers }
  propagation.inject(trace.setSpan(parent, span), headers)
  const started = performance.now()
  let status: number | undefined
  try {
    const res = await fetch(url, { ...init, headers })
    status = res.status
    return res
  } catch (e) {
    span.setStatus({ code: SpanStatusCode.ERROR })
    span.setAttribute('error.type', e instanceof Error ? e.name : 'Error')
    throw e
  } finally {
    if (status !== undefined) {
      span.setAttribute('http.response.status_code', status)
      if (status >= 500) span.setStatus({ code: SpanStatusCode.ERROR })
    }
    span.end()
    record('http.client.request.duration', started, {
      ...attributes,
      ...(status === undefined ? { 'error.type': 'fetch' } : { 'http.response.status_code': status }),
    })
  }
}

function record(name: string, started: number, attributes: Attributes): void {
  meter()
    .createHistogram(name, { unit: 's' })
    .record((performance.now() - started) / 1000, attributes)
}

declare module 'h3' {
  interface H3EventContext {
    /** The request's server span, when its route has one. */
    otel?: ServerRequest
  }
}
