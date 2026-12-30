import { Readable } from 'node:stream'
import type { ReadableStream } from 'node:stream/web'

// The editor's only way to the Resotone API when sign-in is on: /proxy/api/v1/…
// is forwarded to the API with the session's bearer token added here.
//
// 🔴 WHAT IS FORWARDED IS A LIST, NOT "EVERYTHING BUT".
//    The browser's cookies (our sealed session), any Authorization it sends,
//    and X-Dev-Tenant never reach the API. Only the headers below do. A header
//    added to this list is a decision; a header that slips through a deny-list
//    is an accident.
// x-resotone-project names the project a request is for; the API answers 404
// unless the signed-in person has a role in it, so forwarding it grants nothing.
const FORWARD_REQUEST = ['accept', 'content-type', 'if-none-match', 'if-match', 'x-resotone-project']
const FORWARD_RESPONSE = ['content-type', 'content-disposition', 'cache-control', 'etag', 'location', 'retry-after']

// A link that saves a file is followed by the browser itself, which sends no
// header of ours: it names the project in the address instead.
const PROJECT_IN_LINK = 'project'

export default defineEventHandler(async (event) => {
  const s = editorSettings()
  if (!s) throw createError({ statusCode: 404 })
  assertSameOrigin(event, s)

  const path = getRouterParam(event, 'path') ?? ''
  // The editor API only. Not /delivery, not /_assets, not ../anything.
  if (!/^api\/v1\/[\w\-./{}%]*$/.test(path) || path.includes('..')) {
    throw createError({ statusCode: 404 })
  }

  const token = await accessToken(event, s)
  if (!token) throw createError({ statusCode: 401 })

  const headers: Record<string, string> = { authorization: `Bearer ${token}` }
  for (const h of FORWARD_REQUEST) {
    const v = getRequestHeader(event, h)
    if (v) headers[h] = v
  }

  const target = new URL(`${s.apiUrl}/${path}`)
  // URL parsing resolves `%2e%2e` as `..`, which the check on the raw path above
  // cannot see. The server normalises a request's path before routing today, but
  // this guard should not rest on that, so it checks where the request would go.
  if (!target.pathname.startsWith('/api/v1/')) throw createError({ statusCode: 404 })
  target.search = new URL(getRequestURL(event)).search
  const linked = target.searchParams.get(PROJECT_IN_LINK)
  if (linked && event.method === 'GET') headers['x-resotone-project'] ??= linked
  const raw = event.method === 'GET' || event.method === 'HEAD' ? undefined : await readRawBody(event, false)
  const body = raw ? new Uint8Array(raw) : undefined

  // apiFetch adds the request's traceparent: the API's span joins the page's trace.
  const res = await apiFetch(target, { method: event.method, headers, body, redirect: 'manual' }, event.context?.otel?.ctx)
  setResponseStatus(event, res.status, res.statusText)
  for (const h of FORWARD_RESPONSE) {
    const v = res.headers.get(h)
    if (v) setResponseHeader(event, h, v)
  }
  // A file to save can be larger than the memory here: it is passed on as it
  // comes, no faster than the browser takes it.
  if (res.body && res.headers.get('content-disposition')?.startsWith('attachment')) {
    const size = res.headers.get('content-length')
    if (size && !res.headers.has('content-encoding')) setResponseHeader(event, 'content-length', Number(size))
    const file = Readable.fromWeb(res.body as ReadableStream)
    const out = event.node.res
    out.on('close', () => file.destroy())
    file.on('error', () => out.destroy()) // half a file must not look whole
    return file
  }
  return new Uint8Array(await res.arrayBuffer())
})
