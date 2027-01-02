import type { Page } from '@resotone/nuxt'

/**
 * The global settings and the menus, in one language. The key stays here on the server, but anybody
 * can read the answer: every field of `SiteSettings`. So put nothing there a visitor must not see.
 */
export default defineEventHandler(async (event): Promise<Site> => {
  const asked = getQuery(event).language
  const language = isLanguage(asked) ? asked : 'en'

  const read = async <Data>(name: string) => {
    try {
      const page = await $fetch<Page<Data>>(`/delivery/v1/singleton/${name}`, {
        baseURL: process.env.RESOTONE_URL,
        headers: { Authorization: `Bearer ${process.env.RESOTONE_TOKEN}` },
        query: { locale: language },
        timeout: 5000,
      })
      return page.data
    } catch (error) {
      if ((error as { status?: number }).status === 404) return undefined // not made, or not published
      console.error(`[site] "${name}" could not be read: ${(error as Error).message}`)
      throw createError({ statusCode: 503, statusMessage: 'The content is not available' })
    }
  }
  // The label of a menu item has no languages in Resotone, so each language has its own menu.
  // One without a menu shows the English.
  const menu = async (name: string) => {
    const own = language === 'en' ? undefined : await read<{ items?: MenuItem[] }>(`${name}-${language}`)
    return (own ?? (await read<{ items?: MenuItem[] }>(name)))?.items ?? []
  }

  const [settings, header, footer] = await Promise.all([read<Omit<Site, 'header' | 'footer'>>('SiteSettings'), menu('Header'), menu('Footer')])
  return { ...settings, header, footer }
})
