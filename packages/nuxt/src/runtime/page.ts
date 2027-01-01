import { createError, navigateTo, useAsyncData, useNuxtApp, useResponseHeader, useRoute } from 'nuxt/app'
import { onBeforeUnmount, onMounted, shallowRef, type ShallowRef } from 'vue'
import type { Page } from '../../../client/src/types.ts'
import { first, movedTo, pathOf, previewOf, slugOf } from './address.ts'

export interface ResotonePageOptions {
  /** The content type: `page` when left out. Others must be in `resotone.types` of nuxt.config. */
  type?: string | undefined
  /** The language. Without one it is RESOTONE_LOCALE, or the default language of the project. */
  locale?: string | undefined
}

/** What the routes of this module answer with. */
interface Answer<Data> {
  page?: Page<Data>
  bridge?: { src: string; studioOrigin: string }
  status?: number
}

/**
 * The page with this address. It is a 404 when there is none and a 503 when Resotone does not
 * answer, and the visitor of a page that has moved is sent on. Under `/preview/<type>/<slug>` it is
 * the draft that Studio asks for, and follows each change made there.
 */
export async function useResotonePage<Data = Record<string, unknown>>(path: string | readonly string[], options: ResotonePageOptions = {}): Promise<ShallowRef<Page<Data>>> {
  const nuxtApp = useNuxtApp()
  // As it is now: the visitor can be on the way to another page when the answer is here.
  const { path: address, query, hash } = useRoute()
  const preview = previewOf(address) && previewOf(path)
  const { type, slug } = preview ?? { type: options.type ?? 'page', slug: slugOf(path) }
  const locale = (preview && first(query.locale)) || options.locale

  const page = shallowRef() as ShallowRef<Page<Data>>
  let bridge: Answer<Data>['bridge']
  // Before the first await: after it Vue no longer knows which component this is.
  if (preview) {
    let stop: (() => void) | undefined
    let left = false
    onMounted(async () => {
      const { start } = await import('../../../client/src/bridge.ts')
      if (bridge && !left) stop = start<Data>({ ...bridge, onUpdate: (changed) => (page.value = changed) })
    })
    onBeforeUnmount(() => {
      left = true
      stop?.()
    })
  }

  const kind = preview ? 'draft' : 'page'
  const { data } = await useAsyncData(`resotone:${kind}:${type}/${slug}:${locale ?? ''}`, () =>
    $fetch<Answer<Data>>(`/_resotone/${kind}/${encodeURIComponent(type)}/${pathOf(slug)}`, {
      query: { locale, ...(preview && { token: first(query.token) }) },
    // Not the error itself: its text has the address in it, and so the token.
    }).catch((error: { status?: number }): Answer<Data> => ({ status: error.status ?? 503 })),
  )
  const answer = data.value as Answer<Data> | undefined
  if (!answer?.page) {
    const missing = answer?.status === 404
    throw createError({
      statusCode: missing ? 404 : 503,
      statusMessage: missing ? (preview ? 'Open the preview from Studio' : 'Page not found') : 'The content is not available',
      // In the browser only that shows the error page. On the server it would log the address.
      fatal: import.meta.client,
    })
  }
  page.value = answer.page
  bridge = answer.bridge

  const target = preview ? undefined : movedTo(address, slug, answer.page.slug)
  if (target) {
    await nuxtApp.runWithContext(() => {
      // Asked for again each time: an editor can move the page back, or put another one here.
      if (import.meta.server) useResponseHeader('Cache-Control').value = 'no-cache'
      return navigateTo({ path: target, query, hash }, { redirectCode: 301, replace: true })
    })
  }
  return page
}
