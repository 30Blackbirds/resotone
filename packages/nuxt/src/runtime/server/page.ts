import types from '#resotone/types'
import { defineEventHandler, getQuery, getRouterParam } from 'h3'
import { first } from '../address.ts'
import { answer, resotone } from './resotone.ts'

/** A published page, of a type the site shows. */
export default defineEventHandler((event) =>
  answer(event, async () => {
    const type = getRouterParam(event, 'type')!
    if (!types.includes(type)) {
      if (import.meta.dev) console.warn(`[@resotone/nuxt] "${type}" is not in resotone.types of nuxt.config, so the site does not show it`)
      return null
    }
    const page = await resotone().page(getRouterParam(event, '_', { decode: true }) ?? '', { type, locale: first(getQuery(event).locale) })
    return page && { page }
  }),
)
