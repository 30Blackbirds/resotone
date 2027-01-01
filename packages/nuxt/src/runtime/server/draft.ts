import { defineEventHandler, getQuery, getRouterParam, setResponseHeader } from 'h3'
import { first } from '../address.ts'
import { answer, resotone } from './resotone.ts'

/** The draft a preview token opens, and what connects the page to Studio. */
export default defineEventHandler((event) => {
  setResponseHeader(event, 'Cache-Control', 'no-store')
  return answer(event, async () => {
    const { token, locale } = getQuery(event)
    const client = resotone()
    const page = await client.draft({
      type: getRouterParam(event, 'type', { decode: true })!,
      slug: getRouterParam(event, '_', { decode: true }) ?? '',
      token: first(token),
      locale: first(locale),
    })
    return page && { page, bridge: client.bridge() }
  })
})
