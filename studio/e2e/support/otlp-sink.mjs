// A stand-in OTLP/HTTP receiver for the browser tests. The stack's API and
// Studio export to it (OTEL_EXPORTER_OTLP_ENDPOINT, set in playwright.config.ts),
// and a scenario asks it whether a trace arrived.
//
// It does not decode protobuf. A span's trace id and parent span id are raw
// bytes in the export body, so "did the API record a span in this trace, under
// that parent" is a byte search over what it received. That is enough for a
// test, and needs no protobuf library.
//
//   POST /v1/traces | /v1/metrics | /v1/logs   stored (traces) or dropped
//   GET  /healthz                              200
//   GET  /spans?trace=<32 hex>[&parent=<16 hex>][&service=<name>][&not=<text>]
//        → { "found": true|false, "exports": <bodies received> }
//
// One body is one process's export, so `service` with `not` picks a process:
// service=resotone&not=resotone-studio is the API and not the editor.
//
// Usage: node e2e/support/otlp-sink.mjs <port>
import { createServer } from 'node:http'

const port = Number(process.argv[2] ?? process.env.E2E_OTLP_PORT)
if (!port) throw new Error('usage: otlp-sink.mjs <port>')

/** Trace export bodies, newest last. Bounded so a long run cannot fill memory. */
const traces = []
const MAX = 5000

/** Whether one body holds all the byte strings. */
const holds = (body, needles) => needles.every((n) => body.includes(n))

createServer((req, res) => {
  const url = new URL(req.url ?? '/', 'http://sink')
  if (req.method === 'POST' && url.pathname.startsWith('/v1/')) {
    const chunks = []
    req.on('data', (c) => chunks.push(c))
    req.on('end', () => {
      if (url.pathname === '/v1/traces') {
        traces.push(Buffer.concat(chunks))
        if (traces.length > MAX) traces.shift()
      }
      // An empty protobuf message is a valid success answer.
      res.writeHead(200, { 'content-type': req.headers['content-type'] ?? 'application/x-protobuf' })
      res.end()
    })
    return
  }
  if (req.method === 'GET' && url.pathname === '/healthz') {
    res.writeHead(200).end('ok')
    return
  }
  if (req.method === 'GET' && url.pathname === '/spans') {
    const needles = []
    const trace = url.searchParams.get('trace') ?? ''
    if (!/^[0-9a-f]{32}$/.test(trace)) {
      res.writeHead(400).end('trace must be 32 hex digits')
      return
    }
    needles.push(Buffer.from(trace, 'hex'))
    const parent = url.searchParams.get('parent')
    if (parent) needles.push(Buffer.from(parent, 'hex'))
    const service = url.searchParams.get('service')
    if (service) needles.push(Buffer.from(service))
    const not = url.searchParams.get('not')
    const found = traces.some((body) => holds(body, needles) && !(not && body.includes(Buffer.from(not))))
    res.writeHead(200, { 'content-type': 'application/json' }).end(JSON.stringify({ found, exports: traces.length }))
    return
  }
  res.writeHead(404).end()
}).listen(port, '127.0.0.1')
