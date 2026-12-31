// Minimal frontend for trying visual editing locally — and the reference for
// what a real site (a learning platform, a blog) has to do. No dependencies: node server.mjs.
//
//   RESONANS_URL   Resotone API origin        (default http://localhost:3999)
//   STUDIO_ORIGIN  the ONLY origin the bridge talks to (default http://localhost:3000)
//   PORT           this site's port           (default 4100)
//
//   RESONANS_DELIVERY_KEY  a delivery key with access "Drafts and published". It stays
//                          here on the server (default: none, which only a Resotone
//                          that runs with RESONANS_DEV_AUTH answers, and only for drafts)
//
// Preview address to enter in Studio → Project settings → Preview:
//   http://localhost:4100/preview/{type}/{slug}?token={token}&locale={locale}
//
// A real site does the same three things:
//   1. render the DRAFT server-side from GET /delivery/v1/preview/{type}/{slug}?token=…
//   2. load the bridge script on the preview route only, with its own studioOrigin
//   3. mark components and values (ResotoneBridge.attrs) and draw again on onUpdate
// and shows anyone without a valid token what every visitor sees: the published
// page, with no bridge. The key reads drafts, but the site shows one only with a
// token, which Studio makes for one page and 15 minutes.
import { createServer } from 'node:http'
import { readFile } from 'node:fs/promises'

const RESONANS_URL = process.env.RESONANS_URL || 'http://localhost:3999'
const STUDIO_ORIGIN = process.env.STUDIO_ORIGIN || 'http://localhost:3000'
const DELIVERY_KEY = process.env.RESONANS_DELIVERY_KEY || ''
const PORT = Number(process.env.PORT || 4100)
const STARTED = Date.now()

const file = (name) => readFile(new URL(name, import.meta.url), 'utf8')
const [page, previewPart] = await Promise.all([file('./index.html'), file('./preview.html')])

/** The envelope of a page, or null when Resotone does not give it. */
async function envelopeOf(path) {
  const answer = await fetch(`${RESONANS_URL}/delivery/v1/${path}`, {
    headers: DELIVERY_KEY ? { Authorization: `Bearer ${DELIVERY_KEY}` } : {},
  })
  if (answer.ok) return answer.json()
  // Never the address: it has the token in it.
  console.warn(`Resotone answered ${answer.status} for ${path.split('?')[0]}`)
  return null
}

/** The page with its content, and in a preview with the bridge. */
function render(envelope, preview) {
  // `?started=` busts the browser cache when Resotone is restarted with a new
  // bridge during local development; a real site can load the plain URL.
  const bridge = `${RESONANS_URL}/bridge/v2/resotone-bridge.js?started=${STARTED}`
  // Functions, since "$&" in a text means something to replace(). "<" is
  // escaped so a draft string cannot close the script tag.
  return page
    .replace('__PREVIEW__', () => (preview ? previewPart.replace('__BRIDGE__', () => bridge).replace('__STUDIO_ORIGIN__', () => JSON.stringify(STUDIO_ORIGIN)) : ''))
    .replace('__ENVELOPE__', () => JSON.stringify(envelope).replace(/</g, '\\u003c'))
}

createServer(async (req, res) => {
  const url = new URL(req.url, `http://localhost:${PORT}`)
  const m = url.pathname.match(/^(\/preview)?\/([A-Za-z0-9_-]+)\/([a-z0-9-]+(?:\/[a-z0-9-]+)*)$/) // a page in a folder has "/" in its slug
  const [, isPreview, type, slug] = m ?? []
  const token = isPreview && url.searchParams.get('token')
  const locale = encodeURIComponent(url.searchParams.get('locale') || 'da')
  // (1) Server-side draft fetch: the token never needs CORS and the envelope
  // arrives in the first paint, exactly like an SSR site.
  const draft = token ? await envelopeOf(`preview/${type}/${slug}?token=${encodeURIComponent(token)}&locale=${locale}`) : null
  const envelope = draft ?? (m ? await envelopeOf(`${type}/${slug}?locale=${locale}`) : null)
  res.writeHead(envelope ? 200 : 404, {
    'Content-Type': 'text/html; charset=utf-8',
    'Cache-Control': 'no-store',
    // Only the Studio may frame the site.
    'Content-Security-Policy': `frame-ancestors ${STUDIO_ORIGIN}`,
    'Referrer-Policy': 'no-referrer',
  })
  res.end(render(envelope ?? { error: 'This page is not on the site' }, !!draft))
}).listen(PORT, 'localhost', () => {
  console.log(`visual-editing example on http://localhost:${PORT} (Resotone ${RESONANS_URL}, Studio ${STUDIO_ORIGIN})`)
})
