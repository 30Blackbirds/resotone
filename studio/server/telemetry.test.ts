// @vitest-environment node
// The editor server's telemetry, with an in-memory exporter and a real HTTP
// listener standing in for the API: a request through /proxy is one trace from
// the page's traceparent to the API call, the span names are route templates,
// and nothing personal reaches a span or a metric.
import { createServer, type IncomingHttpHeaders, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'
import { metrics, propagation, trace, SpanKind } from '@opentelemetry/api'
import { InMemoryMetricExporter, AggregationTemporality, MeterProvider, PeriodicExportingMetricReader } from '@opentelemetry/sdk-metrics'
import { InMemorySpanExporter, SimpleSpanProcessor, TracerProvider } from '@opentelemetry/sdk-trace'
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it } from 'vitest'
import { person } from '../test/fake'
import {
  apiFetch,
  endServerRequest,
  exportEnabled,
  routeOf,
  startServerRequest,
  usePropagator,
} from './utils/telemetry'

const TRACE_ID = '4bf92f3577b34da6a3ce929d0e0e4736'
const PAGE_SPAN = '00f067aa0ba902b7'
const traceparent = `00-${TRACE_ID}-${PAGE_SPAN}-01`
const TRACEPARENT = /^00-([0-9a-f]{32})-([0-9a-f]{16})-0[01]$/

let api: Server
let apiUrl: string
let seen: IncomingHttpHeaders[] = []

beforeAll(async () => {
  api = createServer((req, res) => {
    seen.push(req.headers)
    res.writeHead(req.url?.startsWith('/api/v1/broken') ? 503 : 200, { 'content-type': 'application/json' })
    res.end('{}')
  })
  await new Promise<void>((resolve) => api.listen(0, '127.0.0.1', resolve))
  apiUrl = `http://127.0.0.1:${(api.address() as AddressInfo).port}`
})
afterAll(() => new Promise<void>((resolve) => api.close(() => resolve())))

describe('routeOf', () => {
  it.each([
    ['/proxy/api/v1/documents/7f0c/draft?q=x', '/proxy/{path}'],
    ['/auth/invitation/a-mailed-token', '/auth/invitation/{token}'],
    ['/auth/invitation/a-mailed-token/decline', '/auth/invitation/{token}/decline'],
    ['/auth/account/password', '/auth/account/{action}'],
    ['/auth/me', '/auth/me'],
    ['/auth/callback?code=secret', '/auth/callback'],
  ])('%s is %s', (path, route) => expect(routeOf(path)).toBe(route))

  it.each(['/', '/_nuxt/entry.js', '/healthz', '/auth/unknown'])('%s has no span', (path) =>
    expect(routeOf(path)).toBeUndefined())
})

describe('exportEnabled', () => {
  it.each([
    [{}, false],
    [{ OTEL_EXPORTER_OTLP_ENDPOINT: 'http://collector:4318' }, true],
    [{ OTEL_EXPORTER_OTLP_TRACES_ENDPOINT: 'http://collector:4318/v1/traces' }, true],
    [{ OTEL_EXPORTER_OTLP_ENDPOINT: 'http://collector:4318', OTEL_SDK_DISABLED: 'true' }, false],
    [{ OTEL_EXPORTER_OTLP_ENDPOINT: 'http://collector:4318', OTEL_SDK_DISABLED: 'false' }, true],
  ])('%o → %s', (env, on) => expect(exportEnabled(env as NodeJS.ProcessEnv)).toBe(on))
})

describe('a request through /proxy', () => {
  const spans = new InMemorySpanExporter()
  const metricsOut = new InMemoryMetricExporter(AggregationTemporality.CUMULATIVE)
  let reader: PeriodicExportingMetricReader
  let provider: TracerProvider
  // SimpleSpanProcessor exports asynchronously: flush before reading.
  const finished = async () => {
    await provider.forceFlush()
    return spans.getFinishedSpans()
  }
  const ada = person(0)

  beforeEach(() => {
    seen = []
    spans.reset()
    metricsOut.reset()
    usePropagator()
    provider = new TracerProvider({ spanProcessors: [new SimpleSpanProcessor({ exporter: spans })] })
    trace.setGlobalTracerProvider(provider)
    reader = new PeriodicExportingMetricReader({ exporter: metricsOut, exportIntervalMillis: 60_000 })
    metrics.setGlobalMeterProvider(new MeterProvider({ readers: [reader] }))
  })
  afterEach(() => {
    trace.disable()
    metrics.disable()
    propagation.disable()
  })

  async function proxied(path: string, headers: Record<string, string> = { traceparent }) {
    const req = startServerRequest('GET', `/proxy${path}`, {
      ...headers,
      authorization: 'Bearer page-token',
      cookie: 'session=sealed',
    })
    const res = await apiFetch(
      `${apiUrl}${path}`,
      { method: 'GET', headers: { authorization: 'Bearer api-token' } },
      req?.ctx,
    )
    endServerRequest(req, res.status)
    return res
  }

  it('joins the page trace: server span, client span, traceparent on the API call', async () => {
    await proxied(`/api/v1/documents?q=${encodeURIComponent(ada.email)}`)

    const [client, server] = await finished()
    expect(server?.name).toBe('GET /proxy/{path}')
    expect(server?.kind).toBe(SpanKind.SERVER)
    expect(server?.spanContext().traceId).toBe(TRACE_ID)
    expect(server?.parentSpanContext?.spanId).toBe(PAGE_SPAN)
    expect(server?.attributes['http.response.status_code']).toBe(200)

    expect(client?.name).toBe('GET')
    expect(client?.kind).toBe(SpanKind.CLIENT)
    expect(client?.spanContext().traceId).toBe(TRACE_ID)
    expect(client?.parentSpanContext?.spanId).toBe(server?.spanContext().spanId)

    const sent = TRACEPARENT.exec(String(seen[0]?.traceparent))
    expect(sent?.[1]).toBe(TRACE_ID)
    expect(sent?.[2]).toBe(client?.spanContext().spanId)
    // The API call keeps its own headers.
    expect(seen[0]?.authorization).toBe('Bearer api-token')
  })

  it('starts a new trace when the page sent none', async () => {
    await proxied('/api/v1/documents', {})
    const [client, server] = await finished()
    expect(server?.parentSpanContext).toBeUndefined()
    expect(client?.spanContext().traceId).toBe(server?.spanContext().traceId)
    expect(TRACEPARENT.exec(String(seen[0]?.traceparent))?.[1]).toBe(server?.spanContext().traceId)
  })

  it('marks an API error on both spans', async () => {
    await proxied('/api/v1/broken')
    for (const s of await finished()) expect(s.status.code).toBe(2)
  })

  it('ends a server span once', async () => {
    const req = startServerRequest('GET', '/auth/me', {})
    endServerRequest(req, 401)
    endServerRequest(req, 200)
    const ended = await finished()
    expect(ended).toHaveLength(1)
    expect(ended[0]?.attributes['http.response.status_code']).toBe(401)
  })

  it('records request durations with low-cardinality labels', async () => {
    await proxied('/api/v1/documents')
    await reader.forceFlush()
    const names = metricsOut
      .getMetrics()
      .flatMap((r) => r.scopeMetrics.flatMap((s) => s.metrics.map((m) => m.descriptor.name)))
    expect(names).toEqual(expect.arrayContaining(['http.server.request.duration', 'http.client.request.duration']))
  })

  it('puts no personal data in a span or a metric', async () => {
    await proxied(`/api/v1/documents?q=${encodeURIComponent(ada.email)}&name=${encodeURIComponent(ada.name)}`)
    await reader.forceFlush()
    const exported = JSON.stringify({
      spans: (await finished()).map((s) => ({ name: s.name, attributes: s.attributes, events: s.events })),
      metrics: metricsOut.getMetrics().map((r) => r.scopeMetrics),
    })
    for (const leak of [ada.email, encodeURIComponent(ada.email), ada.name, 'Bearer', 'session=', '?q=', 'q=']) {
      expect(exported).not.toContain(leak)
    }
  })

  it('carries the page trace to the API even with nothing exporting', async () => {
    trace.disable()
    metrics.disable()
    await proxied('/api/v1/documents')
    expect(await finished()).toHaveLength(0)
    expect(TRACEPARENT.exec(String(seen[0]?.traceparent))?.[1]).toBe(TRACE_ID)
  })
})
