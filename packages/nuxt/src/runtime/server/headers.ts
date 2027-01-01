import { appendResponseHeader, defineEventHandler, getQuery, setResponseHeader } from 'h3'
import { previewOf } from '../address.ts'
import { resotone } from './resotone.ts'

/** Gives every answer of a preview address its headers, also an error or a page without a draft. */
export default defineEventHandler((event) => {
  // Nuxt draws an error with a request to itself, and the headers of that one win.
  const asked = event.path.startsWith('/__nuxt_error?') ? String(getQuery(event).url) : event.path
  if (!previewOf(asked.split('?')[0]!)) return
  setResponseHeader(event, 'Cache-Control', 'no-store')
  let headers: Record<string, string>
  try {
    headers = resotone().previewHeaders()
  } catch {
    return // RESOTONE_STUDIO is not set. The draft's route says so, and gives no draft.
  }
  for (const [name, value] of Object.entries(headers)) {
    // A policy of the site's own stays, and both apply.
    if (name === 'Content-Security-Policy') appendResponseHeader(event, name, value)
    else setResponseHeader(event, name, value)
  }
})
