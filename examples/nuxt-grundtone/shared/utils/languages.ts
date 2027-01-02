// The languages of the site, and how an address says which one it is in. The first is at the root.
// A page has the same slug in all of them: /about and /da/about.

export const languages = {
  en: { name: 'English', prefix: '' },
  da: { name: 'Dansk', prefix: '/da' },
} as const

export type Language = keyof typeof languages

export const isLanguage = (value: unknown): value is Language => typeof value === 'string' && Object.hasOwn(languages, value)

/** Reads `/da/about` as the page `about` in Danish. The front page is the page `home`. */
export function readAddress(path: string): { language: Language; slug: string } {
  const [first, ...rest] = path.split('/').filter(Boolean)
  if (first !== 'en' && isLanguage(first)) return { language: first, slug: rest.join('/') || 'home' }
  return { language: 'en', slug: [first, ...rest].filter(Boolean).join('/') || 'home' }
}

/** The address of a page in a language. */
export const addressOf = (slug: string, language: Language) => `${languages[language].prefix}/${slug === 'home' ? '' : slug}`

/**
 * What an editor typed as a link, as an `href`: `/about` stays in the language of the page. Anything
 * that is no address, such as a script, is no link.
 */
export function hrefOf(typed: string, language: Language): string | undefined {
  if (typed.startsWith('/') && !typed.startsWith('//')) return addressOf(typed.slice(1) || 'home', language)
  return /^(https?:|mailto:|tel:|#)/i.test(typed) ? typed : undefined
}
