import { type H3Event, setResponseStatus } from 'h3'
import { createClient } from '../../../../client/src/index.ts'

/** The client, with the settings this server was started with. */
export const resotone = () =>
  createClient({
    url: process.env.RESOTONE_URL,
    key: process.env.RESOTONE_TOKEN,
    previewKey: process.env.RESOTONE_PREVIEW_TOKEN,
    studio: process.env.RESOTONE_STUDIO,
    locale: process.env.RESOTONE_LOCALE,
  })

/**
 * Answers with what `read` finds, 404 for null, and 503 when it fails. The reason is for the log
 * only. Nothing is thrown: Nitro's own error answers repeat the address, and so the token.
 */
export async function answer(event: H3Event, read: () => Promise<object | null>): Promise<object> {
  try {
    const found = await read()
    if (found) return found
    setResponseStatus(event, 404)
    return { message: 'Page not found' }
  } catch (error) {
    console.error(`[@resotone/nuxt] ${(error as Error).message}`)
    setResponseStatus(event, 503)
    return { message: 'The content is not available' }
  }
}
