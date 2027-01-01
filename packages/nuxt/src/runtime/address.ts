// The addresses of a site, and what they ask Resotone for.

/** An address, or its parts, without what is only its spelling: `/releases/caf%C3%A9/` is `releases/café`. */
export function slugOf(address: string | readonly string[]): string {
  let path = [address].flat().join('/')
  try {
    path = decodeURIComponent(path)
  } catch {
    // No page has a "%" in its address.
  }
  return path.split('/').filter(Boolean).join('/')
}

/** A slug as it is written in an address. */
export const pathOf = (slug: string) => slug.split('/').map(encodeURIComponent).join('/')

/** What a preview address such as `/preview/page/releases/midnat-havn` is about. */
export function previewOf(address: string | readonly string[]): { type: string; slug: string } | undefined {
  const [, type, slug] = /^preview\/([^/]+)\/(.+)$/.exec(slugOf(address)) ?? []
  return type && slug ? { type, slug } : undefined
}

/**
 * Where the visitor of `address` finds the page that was asked for as `asked` and has the slug
 * `slug` now, or undefined when it is where it should be. What the site has before the slug stays:
 * `/blog/old` becomes `/blog/new`. An address that does not end with the slug is the site's own
 * choice, such as `/` for the page `home`.
 */
export function movedTo(address: string, asked: string, slug: string): string | undefined {
  const at = `/${slugOf(address)}`
  if (asked === slug || !at.endsWith(`/${asked}`)) return undefined
  return `/${pathOf(at.slice(1, at.length - asked.length) + slug)}`
}

/** One value of a query, also when it is there twice. */
export const first = (value: unknown) => [value].flat().find((v) => typeof v === 'string') as string | undefined
